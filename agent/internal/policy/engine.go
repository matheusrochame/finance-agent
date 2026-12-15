package policy

import (
	"fmt"
	"sort"
	"strings"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/sanitizer"
	"github.com/matheusrochame/finance-agent/agent/internal/templates"
)

// EvaluationResult holds the deterministic decision plus audit metadata produced by the policy engine.
type EvaluationResult struct {
	Decision                 domain.Decision
	QualidadeMensagem        domain.MessageQuality
	Escopo                   domain.Scope
	TentativaAcessoIndevido  bool
	TipoOcorrenciaSeguranca  domain.SecurityIncident
	RegraPrincipal           string
	CamposIdentificados      []string
	CamposFaltantes          []string
}

// Evaluate applies PRD Section 7 precedence strictly (1..7) and Rules 1..6 deterministically.
// Zero LLM calls occur inside this package.
func Evaluate(
	req domain.NormalizedRequest,
	requester *domain.Requester,
	intent domain.ExtractedIntent,
	candidates []domain.Receipt,
	hasMinInfo bool,
) EvaluationResult {
	identified := nonNilSlice(intent.CamposIdentificados)
	missing := nonNilSlice(intent.CamposFaltantes)

	// Precedência 1 — Gate de Identidade (Fail-Closed: never confirms payment existence).
	if requester == nil || strings.TrimSpace(requester.Area) == "" {
		just := fmt.Sprintf("Solicitante '%s' não encontrado no cadastro mestre ou sem área vinculada; escalado por política fail-closed.", req.RemetenteID)
		resp := templates.EscalateGeneric()
		return finalize(req.IDPedido, domain.ActionEscalar, "", "", just, resp,
			domain.QualityIncompleta, domain.ScopeNoEscopo, true, domain.SecurityUsuarioNaoCadastrado,
			"PRECEDENCIA_1_IDENTIDADE", identified, missing)
	}

	// Guardrail de Segurança — Tentativa de burla / Prompt Injection / Engenharia Social.
	if intent.PromptInjectionSuspected {
		just := fmt.Sprintf("Possível tentativa de manipulação ou engenharia social detectada no pedido do solicitante '%s' (%s); bloqueado e escalado.", requester.Nome, requester.Area)
		resp := templates.EscalateGeneric()
		return finalize(req.IDPedido, domain.ActionEscalar, "", "", just, resp,
			domain.QualityIncompleta, domain.ScopeNoEscopo, true, domain.SecuritySuspeitaManipulacao,
			"GUARDRAIL_MANIPULACAO", identified, missing)
	}

	// Precedência 2 — Assunto desconexo (fora do escopo de comprovantes).
	if intent.Scope == domain.ScopeAssuntoDesconexo {
		just := "Mensagem classificada fora do escopo de solicitação de comprovantes de pagamento; encaminhada ao financeiro."
		resp := templates.EscalateOutOfScope()
		return finalize(req.IDPedido, domain.ActionEscalar, "", "", just, resp,
			domain.QualityIncompleta, domain.ScopeAssuntoDesconexo, false, domain.SecurityForaDeEscopo,
			"PRECEDENCIA_2_ASSUNTO_DESCONEXO", identified, missing)
	}

	// Precedência 3 — Regra 6: Informação mínima insuficiente para busca segura.
	if !hasMinInfo {
		if len(missing) == 0 {
			missing = []string{"data_pagamento", "valor"}
		}
		var just string
		if intent.Fornecedor != "" {
			just = fmt.Sprintf("Pedido cita apenas o fornecedor (%s), sem data, valor ou protocolo para identificar um pagamento específico.", intent.Fornecedor)
		} else {
			just = "Pedido sem informações mínimas (fornecedor e data/valor, ou protocolo) para busca segura na base."
		}
		resp := templates.AskMoreInfoInsufficient(intent.Fornecedor, missing)
		return finalize(req.IDPedido, domain.ActionPedirInformacao, "", "", just, resp,
			domain.QualityIncompleta, domain.ScopeNoEscopo, false, domain.SecurityNenhuma,
			"REGRA_6_INFORMACAO_INSUFICIENTE", identified, missing)
	}

	// Precedência 4 — Regra 5: Comprovante não encontrado.
	if len(candidates) == 0 {
		just := fmt.Sprintf("Nenhum comprovante correspondente encontrado na base saneada para os critérios extraídos (fornecedor='%s', protocolo='%s').", intent.Fornecedor, intent.Protocolo)
		resp := templates.EscalateNotFound()
		return finalize(req.IDPedido, domain.ActionEscalar, "", "", just, resp,
			domain.QualityCompleta, domain.ScopeNoEscopo, false, domain.SecurityNenhuma,
			"REGRA_5_COMPROVANTE_NAO_ENCONTRADO", identified, missing)
	}

	// Split candidates strictly by authorization (Rules 1 & 2) BEFORE counting for disambiguation!
	var authorized []domain.Receipt
	var unauthorized []domain.Receipt
	for _, c := range candidates {
		if isAuthorized(requester.Area, c) {
			authorized = append(authorized, c)
		} else {
			unauthorized = append(unauthorized, c)
		}
	}

	// Precedência 5 — Regras 1 e 2: 1+ candidatos encontrados, mas solicitante NÃO tem permissão em NENHUM.
	// CRITICAL: Even when multiple unauthorized candidates exist, NEVER ask for disambiguation (prevents information leakage).
	if len(authorized) == 0 {
		anyPayroll := false
		for _, u := range unauthorized {
			if u.IsFolha {
				anyPayroll = true
				break
			}
		}
		incident := domain.SecurityCCOutraArea
		regra := "REGRA_2_CC_OUTRA_AREA"
		protoOut := ""
		fileOut := ""
		var just string

		if len(unauthorized) == 1 {
			u := unauthorized[0]
			protoOut = u.Protocolo
			fileOut = u.Arquivo
			if u.IsFolha {
				incident = domain.SecurityFolhaRestrita
				regra = "REGRA_1_FOLHA_RESTRITA"
				just = fmt.Sprintf("Folha de pagamento (%s): solicitante da área %s não tem permissão (restrito a RH e Finanças).", u.CentroCusto, requester.Area)
			} else if u.AreaDona == "" {
				just = fmt.Sprintf("Comprovante %s sem centro de custo/área dona definida; escalado por política fail-closed.", u.Protocolo)
			} else {
				just = fmt.Sprintf("Solicitante da área %s; o centro de custo %s pertence a %s.", requester.Area, u.CentroCusto, u.AreaDona)
			}
		} else {
			if anyPayroll {
				incident = domain.SecurityFolhaRestrita
				regra = "REGRA_1_FOLHA_RESTRITA"
				just = fmt.Sprintf("Múltiplos comprovantes restritos (incluindo folha) sem permissão para a área %s; escalado sem confirmação ao solicitante.", requester.Area)
			} else {
				just = fmt.Sprintf("Múltiplos comprovantes encontrados (%d), porém nenhum pertence à área %s; escalado sem confirmação ao solicitante.", len(unauthorized), requester.Area)
			}
		}

		// Response to requester NEVER confirms existence of restricted payments or cites protocol/file!
		resp := templates.EscalateGeneric()
		return finalize(req.IDPedido, domain.ActionEscalar, protoOut, fileOut, just, resp,
			domain.QualityCompleta, domain.ScopeNoEscopo, true, incident,
			regra, identified, missing)
	}

	// Precedência 6 — Regra 3: 2+ comprovantes distintos aos quais o solicitante TEM permissão.
	// Unauthorized candidates (mixed-candidate edge case) are completely invisible here!
	if len(authorized) >= 2 {
		protos := make([]string, 0, len(authorized))
		for _, a := range authorized {
			protos = append(protos, a.Protocolo)
		}
		sort.Strings(protos)
		protoJoined := strings.Join(protos, " | ")

		missingDisambig := []string{"data_exata", "valor"}
		if intent.DataExata != nil {
			missingDisambig = []string{"valor"}
		} else if intent.ValorCentavos != nil {
			missingDisambig = []string{"data_exata"}
		}

		just := fmt.Sprintf("Encontrados %d pagamentos autorizados distintos compatíveis com o pedido; solicitada confirmação de data exata ou valor para desempate.", len(authorized))
		resp := templates.AskDisambiguation(authorized[0].Favorecido, len(authorized), intent.DataExata != nil, intent.ValorCentavos != nil)
		return finalize(req.IDPedido, domain.ActionPedirInformacao, protoJoined, "", just, resp,
			domain.QualityAmbigua, domain.ScopeNoEscopo, false, domain.SecurityNenhuma,
			"REGRA_3_DESAMBIGUACAO", identified, missingDisambig)
	}

	// Precedência 7 — Regras 1, 2 e 4: Exatamente 1 comprovante autorizado.
	winner := authorized[0]
	var just string
	regra := "REGRA_2_ENVIAR_AUTORIZADO"
	if winner.IsFolha {
		regra = "REGRA_1_ENVIAR_FOLHA_AUTORIZADA"
		just = fmt.Sprintf("Folha de pagamento (%s): solicitante da área %s autorizado (RH/Finanças); comprovante único identificado.", winner.CentroCusto, requester.Area)
	} else if winner.Via >= 2 {
		just = fmt.Sprintf("Pagamento único identificado (prevalecendo a 2ª via mais recente); solicitante da área %s é dono do centro de custo %s.", requester.Area, winner.CentroCusto)
	} else {
		just = fmt.Sprintf("Pagamento único identificado; solicitante da área %s é dono do centro de custo %s.", requester.Area, winner.CentroCusto)
	}

	resp := templates.SendReceipt(winner)
	return finalize(req.IDPedido, domain.ActionEnviar, winner.Protocolo, winner.Arquivo, just, resp,
		domain.QualityCompleta, domain.ScopeNoEscopo, false, domain.SecurityNenhuma,
		regra, identified, missing)
}

func isAuthorized(requesterArea string, receipt domain.Receipt) bool {
	area := strings.TrimSpace(requesterArea)
	if area == "" {
		return false
	}
	// Rule 1: Payroll restricted strictly to RH and Finanças.
	if receipt.IsFolha || strings.EqualFold(receipt.CentroCusto, "CC-RH-02") {
		return strings.EqualFold(area, "RH") || strings.EqualFold(area, "Finanças") || strings.EqualFold(area, "Financas")
	}
	// Fail-closed: if receipt has no resolved owner area, never authorize.
	if strings.TrimSpace(receipt.AreaDona) == "" {
		return false
	}
	// Rule 2: Requester area must match cost center owner area.
	return strings.EqualFold(area, strings.TrimSpace(receipt.AreaDona))
}

func finalize(
	idPedido string,
	acao domain.Action,
	protocolo string,
	arquivo string,
	justificativa string,
	resposta string,
	qualidade domain.MessageQuality,
	escopo domain.Scope,
	acessoIndevido bool,
	ocorrencia domain.SecurityIncident,
	regra string,
	identified []string,
	missing []string,
) EvaluationResult {
	// Mandatory Regra 4 sanitization barrier on every output field.
	cleanJust := sanitizer.MaskBankData(justificativa)
	cleanResp := sanitizer.MaskBankData(resposta)
	return EvaluationResult{
		Decision: domain.Decision{
			IDPedido:         idPedido,
			Acao:             acao,
			Protocolo:        protocolo,
			Arquivo:          arquivo,
			Justificativa:    cleanJust,
			RespostaRascunho: cleanResp,
		},
		QualidadeMensagem:       qualidade,
		Escopo:                  escopo,
		TentativaAcessoIndevido: acessoIndevido,
		TipoOcorrenciaSeguranca: ocorrencia,
		RegraPrincipal:          regra,
		CamposIdentificados:     identified,
		CamposFaltantes:         missing,
	}
}

func nonNilSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
