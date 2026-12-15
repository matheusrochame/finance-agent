package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/policy"
	"github.com/matheusrochame/finance-agent/agent/internal/ports"
	"github.com/matheusrochame/finance-agent/agent/internal/sanitizer"
	"github.com/matheusrochame/finance-agent/agent/internal/templates"
)

// Pipeline orchestrates the 6 real-time stages of Fluxo B while delegating NLU, DB, and Audit to hexagonal ports.
type Pipeline struct {
	repo  ports.ReceiptRepository
	nlu   ports.NLUExtractor
	audit ports.AuditSink
}

func NewPipeline(repo ports.ReceiptRepository, nlu ports.NLUExtractor, audit ports.AuditSink) *Pipeline {
	return &Pipeline{
		repo:  repo,
		nlu:   nlu,
		audit: audit,
	}
}

// Process executes a single stateless real-time request through all 6 stages.
// Audit is always emitted asynchronously via AuditSink and can never fail or block the primary flow.
func (p *Pipeline) Process(ctx context.Context, req domain.NormalizedRequest) (domain.Decision, error) {
	started := time.Now()
	stages := make(map[string]float64, 5)
	var usage domain.TokenUsage

	// Stage 2: Gate de Identidade (Precedência 1)
	t0 := time.Now()
	requester, err := p.repo.FindRequester(ctx, req.Canal, req.RemetenteID)
	stages["identidade_ms"] = msSince(t0)
	if err != nil {
		// DB error on identity check -> return error so caller/HTTP returns 503 (never guess permissions!).
		return domain.Decision{}, fmt.Errorf("identity lookup failed: %w", err)
	}
	if requester == nil || strings.TrimSpace(requester.Area) == "" {
		res := policy.Evaluate(req, nil, domain.ExtractedIntent{Scope: domain.ScopeNoEscopo}, nil, false)
		p.emitAudit(req, "", started, stages, usage, res)
		return res.Decision, nil
	}

	// Stage 3: Hybrid NLU (Deterministic Fast-Path -> Decoupled LLM fallback)
	t0 = time.Now()
	intent, fastResolved := TryFastPathExtract(req)
	if !fastResolved {
		if p.nlu == nil {
			// Fail-closed: no NLU available for complex/ambiguous free text -> escalate safely.
			stages["nlu_ms"] = msSince(t0)
			res := failClosedTechnicalEscalate(req, requester, "NLU externo não configurado para interpretar mensagem livre fora do fast-path; escalado em modo fail-closed.")
			p.emitAudit(req, requester.Area, started, stages, usage, res)
			return res.Decision, nil
		}
		extracted, tokUsage, nluErr := p.nlu.Extract(ctx, req)
		usage = tokUsage
		stages["nlu_ms"] = msSince(t0)
		if nluErr != nil {
			// Fail-closed operational degradation: never guess when LLM fails after retries.
			res := failClosedTechnicalEscalate(req, requester, fmt.Sprintf("Falha técnica no provedor NLU (%s): %v; escalado em modo fail-closed.", p.nlu.Name(), nluErr))
			p.emitAudit(req, requester.Area, started, stages, usage, res)
			return res.Decision, nil
		}
		intent = extracted
	} else {
		stages["nlu_ms"] = msSince(t0)
	}

	// Short-circuit before DB search on Prompt Injection or Out-of-Scope
	if intent.PromptInjectionSuspected || intent.Scope == domain.ScopeAssuntoDesconexo {
		res := policy.Evaluate(req, requester, intent, nil, false)
		p.emitAudit(req, requester.Area, started, stages, usage, res)
		return res.Decision, nil
	}

	// Stage 4: Minimum info validation + deterministic DB search
	hasMin := hasMinimumInfo(intent)
	var candidates []domain.Receipt
	if hasMin {
		t0 = time.Now()
		if intent.Protocolo != "" {
			candidates, err = p.repo.FindByProtocol(ctx, intent.Protocolo)
		} else {
			criteria := domain.SearchCriteria{
				Protocolo:               intent.Protocolo,
				IsPayroll:               intent.IsPayroll,
				FornecedorNormalizado:   NormalizeSearchText(intent.Fornecedor),
				CNPJ:                    intent.CNPJ,
				ValorCentavos:           intent.ValorCentavos,
				ValorAproximado:         intent.ValorAproximado,
				ValorToleranciaCentavos: intent.ValorToleranciaCentavos,
				DataExata:               intent.DataExata,
				DataInicio:              intent.DataInicio,
				DataFim:                 intent.DataFim,
				FormaPagamento:          intent.FormaPagamento,
			}
			candidates, err = p.repo.SearchReceipts(ctx, criteria)
		}
		stages["busca_ms"] = msSince(t0)
		if err != nil {
			// DB error on receipt search -> return error (HTTP 503) so caller/replay can retry cleanly.
			return domain.Decision{}, fmt.Errorf("receipt search failed: %w", err)
		}
	}

	// Stage 5 & 6: Deterministic Policy Engine + Template Rendering + Regra 4 Masking
	t0 = time.Now()
	res := policy.Evaluate(req, requester, intent, candidates, hasMin)
	stages["politica_e_redacao_ms"] = msSince(t0)

	// Emit non-blocking background audit event (Regra 4 sanitized).
	p.emitAudit(req, requester.Area, started, stages, usage, res)
	return res.Decision, nil
}

// hasMinimumInfo implements Regra 6:
// Sufficient info requires:
//   - explicit protocol, OR
//   - payroll with a date/month/value filter, OR
//   - supplier (or CNPJ) combined with at least one discriminating filter (exact date, date range/month, or monetary value).
// Supplier-only requests (e.g. "Qual o comprovante da Litoral Telecom ME?") have insufficient info -> pedir_informacao.
func hasMinimumInfo(intent domain.ExtractedIntent) bool {
	if intent.Protocolo != "" {
		return true
	}
	hasTime := intent.DataExata != nil || (intent.DataInicio != nil && intent.DataFim != nil)
	hasValue := intent.ValorCentavos != nil
	if intent.IsPayroll {
		return hasTime || hasValue
	}
	hasSupplier := strings.TrimSpace(intent.Fornecedor) != "" || strings.TrimSpace(intent.CNPJ) != ""
	return hasSupplier && (hasTime || hasValue)
}

func failClosedTechnicalEscalate(req domain.NormalizedRequest, requester *domain.Requester, reason string) policy.EvaluationResult {
	just := sanitizer.MaskBankData(reason)
	resp := sanitizer.MaskBankData(templates.EscalateGeneric())
	return policy.EvaluationResult{
		Decision: domain.Decision{
			IDPedido:         req.IDPedido,
			Acao:             domain.ActionEscalar,
			Protocolo:        "",
			Arquivo:          "",
			Justificativa:    just,
			RespostaRascunho: resp,
		},
		QualidadeMensagem:       domain.QualityIncompleta,
		Escopo:                  domain.ScopeNoEscopo,
		TentativaAcessoIndevido: false,
		TipoOcorrenciaSeguranca: domain.SecurityNenhuma,
		RegraPrincipal:          "FAIL_CLOSED_ERRO_TECNICO_NLU",
		CamposIdentificados:     []string{},
		CamposFaltantes:         []string{},
	}
}

func (p *Pipeline) emitAudit(
	req domain.NormalizedRequest,
	area string,
	started time.Time,
	stages map[string]float64,
	usage domain.TokenUsage,
	res policy.EvaluationResult,
) {
	if p.audit == nil {
		return
	}
	finished := time.Now()
	ev := domain.AuditEvent{
		EventID:                      uuid.NewString(),
		IDPedido:                     req.IDPedido,
		Canal:                        req.Canal,
		RemetenteID:                  req.RemetenteID,
		SolicitanteArea:              area,
		RecebidoEm:                   req.RecebidoEm,
		ConcluidoEm:                  finished,
		QualidadeMensagem:            res.QualidadeMensagem,
		Escopo:                       res.Escopo,
		CamposIdentificados:          res.CamposIdentificados,
		CamposFaltantes:              res.CamposFaltantes,
		TentativaAcessoIndevido:      res.TentativaAcessoIndevido,
		TipoOcorrenciaSeguranca:      res.TipoOcorrenciaSeguranca,
		MascaramentoBancarioAplicado: true,
		DuracaoTotalMs:               msSince(started),
		DuracaoEtapasMs:              stages,
		IAAcionada:                   usage.UsedAI,
		ModeloIA:                     usage.Model,
		TokensEntrada:                usage.InputTokens,
		TokensSaida:                  usage.OutputTokens,
		CustoEstimadoUSD:             usage.EstimatedCostUSD,
		Acao:                         res.Decision.Acao,
		RegraPrincipal:               res.RegraPrincipal,
		Protocolo:                    res.Decision.Protocolo,
		Arquivo:                      res.Decision.Arquivo,
		Justificativa:                sanitizer.MaskBankData(res.Decision.Justificativa),
		MensagemEntradaSanitizada:    sanitizer.MaskBankData(req.TextoLimpo),
		RespostaSaidaSanitizada:      sanitizer.MaskBankData(res.Decision.RespostaRascunho),
	}
	p.audit.Record(ev)
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t).Microseconds()) / 1000.0
}
