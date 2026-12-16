package app

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/templates"
)

var reFollowUpStandaloneMil = regexp.MustCompile(`(?i)(?:R\$\s*)?(\d+(?:[.,]\d+)?)\s*mil\b`)
var reFollowUpSimpleInteger = regexp.MustCompile(`(?i)(?:valor\s*(?:foi|de|é)?\s*(?:R\$\s*)?|R\$\s*)(\d{1,3}(?:\.\d{3})+|\d{2,6})\b`)
var reFollowUpMonthBare = regexp.MustCompile(`(?i)\b(janeiro|fevereiro|mar[çc]o|abril|maio|junho|julho|agosto|setembro|outubro|novembro|dezembro)(?:\s+de\s+(20\d{2}))?\b`)

// TryFastPathFollowUp extracts complementary fields from a follow-up turn in an active AWAITING_INFO session
// WITHOUT requiring receipt keywords (e.g., "14/05", "R$ 5.230,10", "foi em março", "PAG-2026-123456").
func TryFastPathFollowUp(req domain.NormalizedRequest, _ domain.ExtractedIntent) (domain.ExtractedIntent, bool) {
	text := req.TextoLimpo
	intent := domain.ExtractedIntent{
		Scope:        domain.ScopeNoEscopo,
		FastPathUsed: true,
	}

	// Prompt injection guardrail ALWAYS runs first on every follow-up turn.
	if rePromptInjection.MatchString(text) {
		intent.PromptInjectionSuspected = true
		return intent, true
	}

	extractedAny := false

	// 1. Protocol
	if m := reProtocol.FindStringSubmatch(text); len(m) == 3 {
		intent.Protocolo = "PAG-" + m[1] + "-" + m[2]
		intent.CamposIdentificados = append(intent.CamposIdentificados, "protocolo")
		extractedAny = true
	}

	// 2. CNPJ
	if m := reCNPJ.FindString(text); m != "" {
		intent.CNPJ = m
		intent.CamposIdentificados = append(intent.CamposIdentificados, "cnpj")
		extractedAny = true
	}

	// 3. Payment method
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "pix"):
		intent.FormaPagamento = "PIX"
		extractedAny = true
	case strings.Contains(lower, "ted"):
		intent.FormaPagamento = "TED"
		extractedAny = true
	case strings.Contains(lower, "boleto"):
		intent.FormaPagamento = "BOL"
		extractedAny = true
	}

	// 4. Payroll indicator
	if rePayroll.MatchString(text) {
		intent.IsPayroll = true
		intent.Fornecedor = "Folha de pagamento - Colaboradores"
		intent.CamposIdentificados = append(intent.CamposIdentificados, "folha_pagamento")
		extractedAny = true
	}

	// 5. Monetary value (approximate, exact BR, or short "R$ 5000" / "8,2 mil")
	if m := reApproxMil.FindStringSubmatch(text); len(m) == 2 {
		valStr := strings.ReplaceAll(m[1], ",", ".")
		if f, err := strconv.ParseFloat(valStr, 64); err == nil && f > 0 {
			cents := int64(math.Round(f * 1000 * 100))
			intent.ValorCentavos = &cents
			intent.ValorAproximado = true
			intent.ValorToleranciaCentavos = int64(math.Max(15000, float64(cents)*0.05))
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor_aproximado")
			extractedAny = true
		}
	} else if m := reApproxVal.FindStringSubmatch(text); len(m) == 2 {
		if cents, ok := parseBRMoney(m[1]); ok {
			intent.ValorCentavos = &cents
			intent.ValorAproximado = true
			intent.ValorToleranciaCentavos = int64(math.Max(15000, float64(cents)*0.05))
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor_aproximado")
			extractedAny = true
		}
	} else if m := reExactMoney.FindStringSubmatch(text); len(m) == 2 {
		if cents, ok := parseBRMoney(m[1]); ok {
			intent.ValorCentavos = &cents
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor")
			extractedAny = true
		}
	} else if m := reBareBRVal.FindStringSubmatch(text); len(m) == 2 {
		if cents, ok := parseBRMoney(m[1]); ok {
			intent.ValorCentavos = &cents
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor")
			extractedAny = true
		}
	} else if m := reFollowUpStandaloneMil.FindStringSubmatch(text); len(m) == 2 {
		valStr := strings.ReplaceAll(m[1], ",", ".")
		if f, err := strconv.ParseFloat(valStr, 64); err == nil && f > 0 {
			cents := int64(math.Round(f * 1000 * 100))
			intent.ValorCentavos = &cents
			intent.ValorAproximado = true
			intent.ValorToleranciaCentavos = int64(math.Max(15000, float64(cents)*0.05))
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor_aproximado")
			extractedAny = true
		}
	} else if m := reFollowUpSimpleInteger.FindStringSubmatch(text); len(m) == 2 {
		clean := strings.ReplaceAll(m[1], ".", "")
		if v, err := strconv.ParseInt(clean, 10, 64); err == nil && v > 0 {
			cents := v * 100
			intent.ValorCentavos = &cents
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor")
			extractedAny = true
		}
	}

	// 6. Dates (standard + bare month name like "maio" or "outubro")
	extractDate(&intent, text, req.RecebidoEm)
	if intent.DataExata != nil || (intent.DataInicio != nil && intent.DataFim != nil) {
		extractedAny = true
	} else if m := reFollowUpMonthBare.FindStringSubmatch(text); len(m) == 3 {
		mo := ptMonths[strings.ToLower(m[1])]
		y := req.RecebidoEm.Year()
		if m[2] != "" {
			y, _ = strconv.Atoi(m[2])
		}
		if start, ok := validDate(y, mo, 1, req.RecebidoEm.Location()); ok {
			end := start.AddDate(0, 1, -1)
			intent.DataInicio = &start
			intent.DataFim = &end
			intent.CamposIdentificados = append(intent.CamposIdentificados, "mes_referencia")
			extractedAny = true
		}
	}

	// 7. Supplier refinement (if user explicitly provides supplier in Turn 2)
	if !intent.IsPayroll {
		if sup := extractSupplier(text); sup != "" {
			intent.Fornecedor = sup
			intent.CamposIdentificados = append(intent.CamposIdentificados, "fornecedor")
			extractedAny = true
		}
	}

	if extractedAny {
		return intent, true
	}
	intent.FastPathUsed = false
	return intent, false
}

// MergeIntent deterministically merges newly extracted follow-up fields onto the prior accumulated session intent.
func MergeIntent(prev, next domain.ExtractedIntent) domain.ExtractedIntent {
	merged := prev
	merged.Scope = domain.ScopeNoEscopo
	if next.Scope == domain.ScopeAssuntoDesconexo {
		merged.Scope = domain.ScopeAssuntoDesconexo
	}
	merged.PromptInjectionSuspected = prev.PromptInjectionSuspected || next.PromptInjectionSuspected
	merged.FastPathUsed = next.FastPathUsed

	if next.Protocolo != "" {
		merged.Protocolo = next.Protocolo
	}
	if next.IsPayroll {
		merged.IsPayroll = true
	}
	if next.Fornecedor != "" {
		merged.Fornecedor = next.Fornecedor
	}
	if next.CNPJ != "" {
		merged.CNPJ = next.CNPJ
	}
	if next.FormaPagamento != "" {
		merged.FormaPagamento = next.FormaPagamento
	}
	if next.ValorCentavos != nil {
		merged.ValorCentavos = next.ValorCentavos
		merged.ValorAproximado = next.ValorAproximado
		merged.ValorToleranciaCentavos = next.ValorToleranciaCentavos
	}
	// Exact date overrides a prior broad month range; new range overrides prior range if no exact date.
	if next.DataExata != nil {
		merged.DataExata = next.DataExata
		merged.DataInicio = nil
		merged.DataFim = nil
	} else if next.DataInicio != nil && next.DataFim != nil {
		merged.DataInicio = next.DataInicio
		merged.DataFim = next.DataFim
	}

	seen := make(map[string]struct{}, len(prev.CamposIdentificados)+len(next.CamposIdentificados))
	var union []string
	for _, f := range append(append([]string{}, prev.CamposIdentificados...), next.CamposIdentificados...) {
		if _, ok := seen[f]; !ok {
			seen[f] = struct{}{}
			union = append(union, f)
		}
	}
	merged.CamposIdentificados = union
	merged.CamposFaltantes = next.CamposFaltantes
	return merged
}

// FormatPriorContext builds a concise sanitized summary of accumulated fields for optional LLM follow-up NLU.
func FormatPriorContext(intent domain.ExtractedIntent) string {
	var parts []string
	if intent.Fornecedor != "" {
		parts = append(parts, "fornecedor="+intent.Fornecedor)
	}
	if intent.IsPayroll {
		parts = append(parts, "folha=true")
	}
	if intent.DataExata != nil {
		parts = append(parts, "data="+intent.DataExata.Format("2006-01-02"))
	} else if intent.DataInicio != nil && intent.DataFim != nil {
		parts = append(parts, fmt.Sprintf("periodo=%s..%s", intent.DataInicio.Format("2006-01-02"), intent.DataFim.Format("2006-01-02")))
	}
	if intent.ValorCentavos != nil {
		parts = append(parts, "valor="+templates.FormatBRL(*intent.ValorCentavos))
	}
	if intent.FormaPagamento != "" {
		parts = append(parts, "forma="+intent.FormaPagamento)
	}
	return strings.Join(parts, "; ")
}
