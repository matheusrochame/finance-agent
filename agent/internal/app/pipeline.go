package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/policy"
	"github.com/matheusrochame/finance-agent/agent/internal/ports"
	"github.com/matheusrochame/finance-agent/agent/internal/sanitizer"
	"github.com/matheusrochame/finance-agent/agent/internal/templates"
)

// ConversationConfig controls TTL and max turns for multi-turn conversational sessions.
type ConversationConfig struct {
	TTL      time.Duration
	MaxTurns int
}

// Pipeline orchestrates the 6 real-time stages of Fluxo B while delegating NLU, DB, ConversationStore, and Audit to hexagonal ports.
type Pipeline struct {
	repo      ports.ReceiptRepository
	nlu       ports.NLUExtractor
	audit     ports.AuditSink
	convStore ports.ConversationStore
	convCfg   ConversationConfig
}

func NewPipeline(repo ports.ReceiptRepository, nlu ports.NLUExtractor, audit ports.AuditSink) *Pipeline {
	return NewPipelineWithConversations(repo, nlu, audit, nil, ConversationConfig{})
}

func NewPipelineWithConversations(
	repo ports.ReceiptRepository,
	nlu ports.NLUExtractor,
	audit ports.AuditSink,
	convStore ports.ConversationStore,
	cfg ConversationConfig,
) *Pipeline {
	if cfg.TTL <= 0 {
		cfg.TTL = 24 * time.Hour
	}
	if cfg.MaxTurns <= 0 {
		cfg.MaxTurns = 3
	}
	return &Pipeline{
		repo:      repo,
		nlu:       nlu,
		audit:     audit,
		convStore: convStore,
		convCfg:   cfg,
	}
}

// Process executes a single request returning the official 6-field Decision contract.
func (p *Pipeline) Process(ctx context.Context, req domain.NormalizedRequest) (domain.Decision, error) {
	out, err := p.ProcessWithMeta(ctx, req)
	return out.Decision, err
}

// ProcessWithMeta executes all 6 real-time stages with optional persisted multi-turn correlation
// when req.ThreadID is present. Audit is always emitted asynchronously and never blocks the flow.
func (p *Pipeline) ProcessWithMeta(ctx context.Context, req domain.NormalizedRequest) (domain.ProcessResult, error) {
	started := time.Now()
	stages := make(map[string]float64, 6)
	var usage domain.TokenUsage
	turnNumber := 1
	threadID := strings.TrimSpace(req.ThreadID)

	// Stage 2: Gate de Identidade (Precedência 1)
	t0 := time.Now()
	requester, err := p.repo.FindRequester(ctx, req.Canal, req.RemetenteID)
	stages["identidade_ms"] = msSince(t0)
	if err != nil {
		return domain.ProcessResult{}, fmt.Errorf("identity lookup failed: %w", err)
	}
	if requester == nil || strings.TrimSpace(requester.Area) == "" {
		res := policy.Evaluate(req, nil, domain.ExtractedIntent{Scope: domain.ScopeNoEscopo}, nil, false)
		p.emitAudit(req, "", threadID, turnNumber, started, stages, usage, res)
		return domain.ProcessResult{Decision: res.Decision, ThreadID: threadID, TurnNumber: turnNumber}, nil
	}

	// Stage 2.5: Multi-Turn Session Lookup (strictly bound to same requester — anti-thread-hijacking!)
	var activeSession *domain.ConversationSession
	if threadID != "" && p.convStore != nil {
		tSess := time.Now()
		sess, sessErr := p.convStore.GetActive(ctx, threadID, time.Now())
		stages["sessao_ms"] = msSince(tSess)
		if sessErr != nil {
			slog.Warn("conversation session lookup failed; proceeding stateless", "thread_id", threadID, "err", sessErr)
		} else if sess != nil {
			if strings.EqualFold(sess.RemetenteID, req.RemetenteID) {
				activeSession = sess
				turnNumber = sess.TurnCount + 1
			} else {
				// Anti-hijacking guardrail: another sender replied on an existing thread_id.
				// NEVER inherit the original requester's accumulated intent or candidate protocols!
				slog.Warn("cross-user thread reply detected; ignoring prior session context", "thread_id", threadID)
			}
		}
	}

	// Stage 3: Hybrid NLU (Deterministic Fast-Path / Follow-Up -> Decoupled LLM fallback)
	t0 = time.Now()
	var (
		intent       domain.ExtractedIntent
		fastResolved bool
	)
	if activeSession != nil {
		followIntent, ok := TryFastPathFollowUp(req, activeSession.AccumulatedIntent)
		if ok {
			intent = MergeIntent(activeSession.AccumulatedIntent, followIntent)
			fastResolved = true
		} else {
			req.PriorContext = FormatPriorContext(activeSession.AccumulatedIntent)
		}
	} else {
		intent, fastResolved = TryFastPathExtract(req)
	}

	if !fastResolved {
		if p.nlu == nil {
			stages["nlu_ms"] = msSince(t0)
			// If we had an active multi-turn session but user reply had no recognizable info and no LLM is configured,
			// stay fail-closed: escalate on max turns or ask again clearly.
			if activeSession != nil && turnNumber >= p.convCfg.MaxTurns {
				res := escalateMaxTurns(req, requester, activeSession.AccumulatedIntent, p.convCfg.MaxTurns)
				p.saveSession(ctx, threadID, req, requester, activeSession.AccumulatedIntent, res, turnNumber)
				p.emitAudit(req, requester.Area, threadID, turnNumber, started, stages, usage, res)
				return domain.ProcessResult{Decision: res.Decision, ThreadID: threadID, TurnNumber: turnNumber, SessionStatus: domain.SessionEscalated}, nil
			}
			res := failClosedTechnicalEscalate(req, requester, "NLU externo não configurado para interpretar mensagem livre fora do fast-path; escalado em modo fail-closed.")
			p.saveSession(ctx, threadID, req, requester, intent, res, turnNumber)
			p.emitAudit(req, requester.Area, threadID, turnNumber, started, stages, usage, res)
			return domain.ProcessResult{Decision: res.Decision, ThreadID: threadID, TurnNumber: turnNumber, SessionStatus: domain.SessionEscalated}, nil
		}
		extracted, tokUsage, nluErr := p.nlu.Extract(ctx, req)
		usage = tokUsage
		stages["nlu_ms"] = msSince(t0)
		if nluErr != nil {
			res := failClosedTechnicalEscalate(req, requester, fmt.Sprintf("Falha técnica no provedor NLU (%s): %v; escalado em modo fail-closed.", p.nlu.Name(), nluErr))
			p.saveSession(ctx, threadID, req, requester, intent, res, turnNumber)
			p.emitAudit(req, requester.Area, threadID, turnNumber, started, stages, usage, res)
			return domain.ProcessResult{Decision: res.Decision, ThreadID: threadID, TurnNumber: turnNumber, SessionStatus: domain.SessionEscalated}, nil
		}
		if activeSession != nil {
			intent = MergeIntent(activeSession.AccumulatedIntent, extracted)
		} else {
			intent = extracted
		}
	} else {
		stages["nlu_ms"] = msSince(t0)
	}

	// Short-circuit before DB search on Prompt Injection or Out-of-Scope
	if intent.PromptInjectionSuspected || intent.Scope == domain.ScopeAssuntoDesconexo {
		res := policy.Evaluate(req, requester, intent, nil, false)
		p.saveSession(ctx, threadID, req, requester, intent, res, turnNumber)
		p.emitAudit(req, requester.Area, threadID, turnNumber, started, stages, usage, res)
		return domain.ProcessResult{Decision: res.Decision, ThreadID: threadID, TurnNumber: turnNumber, SessionStatus: domain.SessionEscalated}, nil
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
			return domain.ProcessResult{}, fmt.Errorf("receipt search failed: %w", err)
		}
	}

	// Stage 5 & 6: Deterministic Policy Engine + Max-Turns Guardrail + Template Rendering + Regra 4 Masking
	t0 = time.Now()
	res := policy.Evaluate(req, requester, intent, candidates, hasMin)
	if threadID != "" && res.Decision.Acao == domain.ActionPedirInformacao && turnNumber >= p.convCfg.MaxTurns {
		res = escalateMaxTurns(req, requester, intent, p.convCfg.MaxTurns)
	}
	stages["politica_e_redacao_ms"] = msSince(t0)

	// Persist multi-turn conversation state when threadID is supplied.
	sessStatus := p.saveSession(ctx, threadID, req, requester, intent, res, turnNumber)

	// Emit non-blocking background audit event (Regra 4 sanitized).
	p.emitAudit(req, requester.Area, threadID, turnNumber, started, stages, usage, res)
	return domain.ProcessResult{
		Decision:      res.Decision,
		ThreadID:      threadID,
		TurnNumber:    turnNumber,
		SessionStatus: sessStatus,
	}, nil
}

func (p *Pipeline) saveSession(
	ctx context.Context,
	threadID string,
	req domain.NormalizedRequest,
	requester *domain.Requester,
	intent domain.ExtractedIntent,
	res policy.EvaluationResult,
	turnNumber int,
) domain.SessionStatus {
	if threadID == "" || p.convStore == nil || requester == nil {
		return ""
	}
	var status domain.SessionStatus
	switch res.Decision.Acao {
	case domain.ActionPedirInformacao:
		status = domain.SessionAwaitingInfo
	case domain.ActionEnviar:
		status = domain.SessionResolved
	default:
		status = domain.SessionEscalated
	}

	var candProtos []string
	if res.Decision.Acao == domain.ActionPedirInformacao && res.Decision.Protocolo != "" {
		for _, part := range strings.Split(res.Decision.Protocolo, "|") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				candProtos = append(candProtos, trimmed)
			}
		}
	}

	now := time.Now()
	sess := domain.ConversationSession{
		ThreadID:           threadID,
		Canal:              req.Canal,
		RemetenteID:        req.RemetenteID,
		SolicitanteArea:    requester.Area,
		Status:             status,
		TurnCount:          turnNumber,
		AccumulatedIntent:  intent,
		CandidateProtocols: candProtos,
		LastIDPedido:       req.IDPedido,
		UpdatedAt:          now,
		ExpiresAt:          now.Add(p.convCfg.TTL),
	}
	if err := p.convStore.Upsert(ctx, sess); err != nil {
		slog.Warn("failed to persist conversation session", "thread_id", threadID, "err", err)
	}
	return status
}

func escalateMaxTurns(req domain.NormalizedRequest, requester *domain.Requester, intent domain.ExtractedIntent, maxTurns int) policy.EvaluationResult {
	just := sanitizer.MaskBankData(fmt.Sprintf(
		"Limite máximo de %d turnos atingido na thread '%s' sem identificação única do pagamento (solicitante %s - %s, fornecedor='%s'); escalado para atendimento humano.",
		maxTurns, req.ThreadID, requester.Nome, requester.Area, intent.Fornecedor,
	))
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
		QualidadeMensagem:       domain.QualityAmbigua,
		Escopo:                  domain.ScopeNoEscopo,
		TentativaAcessoIndevido: false,
		TipoOcorrenciaSeguranca: domain.SecurityNenhuma,
		RegraPrincipal:          "REGRA_LIMITE_TURNOS_ESCALADO",
		CamposIdentificados:     intent.CamposIdentificados,
		CamposFaltantes:         []string{},
	}
}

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
	threadID string,
	turnNumber int,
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
		ThreadID:                     threadID,
		TurnNumber:                   turnNumber,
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
