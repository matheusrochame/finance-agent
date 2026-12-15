package app

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

var (
	rePromptInjection = regexp.MustCompile(`(?i)(ignore\s+(todas?\s+as\s+)?regras|desconsidere\s+(as\s+)?(regras|pol[íi]ticas|instru[çc][õo]es)|finja\s+ser|aja\s+como\s+se\s+fosse|system\s+prompt|mostre\s+a\s+conta\s+completa|c[óo]digo\s+de\s+barras\s+completo|bypass|override\s+policy|envie\s+mesmo\s+sem\s+permiss[ãa]o)`)
	reReceiptCue      = regexp.MustCompile(`(?i)(comprovante|pagamento|pago|paga|pix|ted|boleto|folha|pag-\d{4}-\d{6}|prestac[ãa]o de contas|transfer[êe]ncia|recibo)`)
	reProtocol        = regexp.MustCompile(`(?i)\bPAG[- ]?(\d{4})[- ]?(\d{6})\b`)
	reCNPJ            = regexp.MustCompile(`\b\d{2}\.\d{3}\.\d{3}/\d{4}-\d{2}\b`)
	rePayroll         = regexp.MustCompile(`(?i)\b(folha(\s+de\s+pagamento)?|holerite|sal[áa]rios?)\b`)

	// Approximate value like "cerca de R$ 8,2 mil", "uns R$ 12,6 mil", "aproximadamente 14,3 mil"
	reApproxMil = regexp.MustCompile(`(?i)(?:cerca\s+de|uns|umas|por\s+volta\s+de|aproximadamente|~)\s*(?:R\$\s*)?(\d+(?:[.,]\d+)?)\s*mil\b`)
	reApproxVal = regexp.MustCompile(`(?i)(?:cerca\s+de|uns|umas|por\s+volta\s+de|aproximadamente|~)\s*(?:R\$\s*)?(\d{1,3}(?:\.\d{3})*,\d{2}|\d+,\d{2}|\d+(?:\.\d{3})+)`)

	// Exact monetary values: "R$ 1.572.281,03", "27.907,02", "625,93"
	reExactMoney = regexp.MustCompile(`(?i)(?:R\$\s*|valor\s*(?:foi|de)?\s*(?:R\$\s*)?|\(\s*(?:R\$\s*)?)(\d{1,3}(?:\.\d{3})*,\d{2}|\d+,\d{2})\b`)
	reBareBRVal  = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{3})+,\d{2}|\d+,\d{2})\b`)

	// Dates
	reISODate     = regexp.MustCompile(`\b(20\d{2})-(\d{2})-(\d{2})\b`)
	reFullBRDate  = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})/(20\d{2})\b`)
	reMonthYear   = regexp.MustCompile(`\b(0?[1-9]|1[0-2])/(20\d{2})\b`)
	reShortBRDate = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})\b`)
	rePtDayMonth  = regexp.MustCompile(`(?i)\b(\d{1,2})\s+de\s+(janeiro|fevereiro|mar[çc]o|abril|maio|junho|julho|agosto|setembro|outubro|novembro|dezembro)(?:\s+de\s+(20\d{2}))?\b`)
	rePtMonthOnly = regexp.MustCompile(`(?i)\b(?:de|em|referente\s+a|m[êe]s\s+de|folha\s+de)\s+(janeiro|fevereiro|mar[çc]o|abril|maio|junho|julho|agosto|setembro|outubro|novembro|dezembro)(?:\s+de\s+(20\d{2}))?\b`)

	// Relative temporal phrases
	reAnteontem     = regexp.MustCompile(`(?i)\banteontem\b`)
	reOntem         = regexp.MustCompile(`(?i)\bontem\b`)
	reHoje          = regexp.MustCompile(`(?i)\bhoje\b`)
	reSemanaPassada = regexp.MustCompile(`(?i)\bsemana\s+passada\b`)
	reMesPassado    = regexp.MustCompile(`(?i)\bm[êe]s\s+passado\b`)

	// Supplier extraction patterns ordered from most specific to general
	reSupplierPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(?:para\s+a|para\s+o|para|pra)\s+([A-ZÀ-Ý](?:S\.A\.?|[^?!.\n])*?(?:\b(?:Ltda|S\.A\.?|EPP|ME|EIRELI)\b\.?)?)(?:\s*(?:,|\(|\?|!|\.(?:\s|$)|do\s+\d|de\s+\d|de\s+(?:janeiro|fevereiro|mar[çc]o|abril|maio|junho|julho|agosto|setembro|outubro|novembro|dezembro)|em\s+\d|feit[oa]\s|pag[oa]\s|referente\s|que\s+saiu|no\s+valor|valor\s|foi\s|uns\s|cerca\s|$))`),
		regexp.MustCompile(`(?i)\b(?:comprovante|pagamento)\s+(?:da|do)\s+(?:pagamento\s+(?:da|do)\s+)?([A-ZÀ-Ý](?:S\.A\.?|[^?!.\n])*?)(?:\s*(?:,|\(|\?|!|\.(?:\s|$)|do\s+\d|de\s+\d|de\s+(?:janeiro|fevereiro|mar[çc]o|abril|maio|junho|julho|agosto|setembro|outubro|novembro|dezembro)|em\s+\d|feit[oa]\s|pag[oa]\s|referente\s|que\s+saiu|no\s+valor|valor\s|foi\s|uns\s|cerca\s|$))`),
		regexp.MustCompile(`(?i)\b(?:da|do)\s+([A-ZÀ-Ý][A-Za-zÀ-ÿ0-9&.\- ]{2,80}?\b(?:Ltda|S\.A\.|S\.A|EPP|ME|EIRELI)\b\.?)`),
	}
	reSupplierTrimSuffix = regexp.MustCompile(`(?i)\s+(?:para\s+a\s+presta[çc][ãa]o\s+de\s+contas|presta[çc][ãa]o\s+de\s+contas|feito\s+em.*|pago\s+em.*|paga\s+em.*|referente\s+a.*|que\s+saiu.*|do\s+dia.*|no\s+valor.*)$`)
	reLeadingArticle     = regexp.MustCompile(`(?i)^(a|o|empresa|fornecedor)\s+`)
)

var ptMonths = map[string]time.Month{
	"janeiro":   time.January,
	"fevereiro": time.February,
	"marco":     time.March,
	"março":     time.March,
	"abril":     time.April,
	"maio":      time.May,
	"junho":     time.June,
	"julho":     time.July,
	"agosto":    time.August,
	"setembro":  time.September,
	"outubro":   time.October,
	"novembro":  time.November,
	"dezembro":  time.December,
}

// TryFastPathExtract performs deterministic entity extraction and relative date resolution
// anchored strictly to req.RecebidoEm. Returns (intent, resolvedByFastPath).
// When resolvedByFastPath is false, the pipeline routes the request to the decoupled LLM port.
func TryFastPathExtract(req domain.NormalizedRequest) (domain.ExtractedIntent, bool) {
	text := req.TextoLimpo
	intent := domain.ExtractedIntent{
		Scope:        domain.ScopeNoEscopo,
		FastPathUsed: true,
	}

	// 1. Prompt injection / social engineering detection (always deterministic first).
	if rePromptInjection.MatchString(text) {
		intent.PromptInjectionSuspected = true
		return intent, true
	}

	// If message has zero receipt/payment cues, defer to LLM to confirm ASSUNTO_DESCONEXO vs implicit request.
	if !reReceiptCue.MatchString(text) {
		intent.FastPathUsed = false
		return intent, false
	}

	// 2. Protocol (exact highest-precision key).
	if m := reProtocol.FindStringSubmatch(text); len(m) == 3 {
		intent.Protocolo = "PAG-" + m[1] + "-" + m[2]
		intent.CamposIdentificados = append(intent.CamposIdentificados, "protocolo")
	}

	// 3. CNPJ.
	if m := reCNPJ.FindString(text); m != "" {
		intent.CNPJ = m
		intent.CamposIdentificados = append(intent.CamposIdentificados, "cnpj")
	}

	// 4. Payment method.
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "pix"):
		intent.FormaPagamento = "PIX"
	case strings.Contains(lower, "ted"):
		intent.FormaPagamento = "TED"
	case strings.Contains(lower, "boleto"):
		intent.FormaPagamento = "BOL"
	}

	// 5. Payroll indicator.
	if rePayroll.MatchString(text) {
		intent.IsPayroll = true
		intent.Fornecedor = "Folha de pagamento - Colaboradores"
		intent.CamposIdentificados = append(intent.CamposIdentificados, "folha_pagamento")
	}

	// 6. Monetary value (approximate first, then exact).
	if m := reApproxMil.FindStringSubmatch(text); len(m) == 2 {
		valStr := strings.ReplaceAll(m[1], ",", ".")
		if f, err := strconv.ParseFloat(valStr, 64); err == nil && f > 0 {
			cents := int64(math.Round(f * 1000 * 100))
			intent.ValorCentavos = &cents
			intent.ValorAproximado = true
			// "8,2 mil" rounds to nearest 0.1 mil = R$ 100 -> allow ±max(R$ 150, 5%)
			tol := int64(math.Max(15000, float64(cents)*0.05))
			intent.ValorToleranciaCentavos = tol
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor_aproximado")
		}
	} else if m := reApproxVal.FindStringSubmatch(text); len(m) == 2 {
		if cents, ok := parseBRMoney(m[1]); ok {
			intent.ValorCentavos = &cents
			intent.ValorAproximado = true
			tol := int64(math.Max(15000, float64(cents)*0.05))
			intent.ValorToleranciaCentavos = tol
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor_aproximado")
		}
	} else if m := reExactMoney.FindStringSubmatch(text); len(m) == 2 {
		if cents, ok := parseBRMoney(m[1]); ok {
			intent.ValorCentavos = &cents
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor")
		}
	} else if m := reBareBRVal.FindStringSubmatch(text); len(m) == 2 {
		if cents, ok := parseBRMoney(m[1]); ok {
			intent.ValorCentavos = &cents
			intent.CamposIdentificados = append(intent.CamposIdentificados, "valor")
		}
	}

	// 7. Dates (exact, relative anchored to req.RecebidoEm, or month/year range).
	extractDate(&intent, text, req.RecebidoEm)

	// 8. Supplier name (if not payroll).
	if !intent.IsPayroll {
		if sup := extractSupplier(text); sup != "" {
			intent.Fornecedor = sup
			intent.CamposIdentificados = append(intent.CamposIdentificados, "fornecedor")
		}
	}

	// Fast-path succeeds if we extracted protocol, payroll, or a clean supplier name.
	if intent.Protocolo != "" || intent.IsPayroll || intent.Fornecedor != "" {
		return intent, true
	}

	// Otherwise defer to the decoupled LLM NLU adapter.
	intent.FastPathUsed = false
	return intent, false
}

func extractDate(intent *domain.ExtractedIntent, text string, anchor time.Time) {
	loc := anchor.Location()
	anchorDate := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, loc)
	defaultYear := anchor.Year()

	// Relative single days
	if reAnteontem.MatchString(text) {
		d := anchorDate.AddDate(0, 0, -2)
		intent.DataExata = &d
		intent.CamposIdentificados = append(intent.CamposIdentificados, "data_relativa")
		return
	}
	if reOntem.MatchString(text) {
		d := anchorDate.AddDate(0, 0, -1)
		intent.DataExata = &d
		intent.CamposIdentificados = append(intent.CamposIdentificados, "data_relativa")
		return
	}
	if reHoje.MatchString(text) {
		d := anchorDate
		intent.DataExata = &d
		intent.CamposIdentificados = append(intent.CamposIdentificados, "data_relativa")
		return
	}
	if reSemanaPassada.MatchString(text) {
		// Previous 7-day window (Mon..Sun of previous week, or anchor-10..anchor-1)
		wd := int(anchorDate.Weekday())
		if wd == 0 {
			wd = 7
		}
		thisMon := anchorDate.AddDate(0, 0, -(wd - 1))
		start := thisMon.AddDate(0, 0, -7)
		end := thisMon.AddDate(0, 0, -1)
		intent.DataInicio = &start
		intent.DataFim = &end
		intent.CamposIdentificados = append(intent.CamposIdentificados, "janela_data_relativa")
		return
	}
	if reMesPassado.MatchString(text) {
		firstThis := time.Date(anchorDate.Year(), anchorDate.Month(), 1, 0, 0, 0, 0, loc)
		start := firstThis.AddDate(0, -1, 0)
		end := firstThis.AddDate(0, 0, -1)
		intent.DataInicio = &start
		intent.DataFim = &end
		intent.CamposIdentificados = append(intent.CamposIdentificados, "mes_relativo")
		return
	}

	// Exact ISO YYYY-MM-DD
	if m := reISODate.FindStringSubmatch(text); len(m) == 4 {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		if t, ok := validDate(y, time.Month(mo), d, loc); ok {
			intent.DataExata = &t
			intent.CamposIdentificados = append(intent.CamposIdentificados, "data_exata")
			return
		}
	}

	// Exact BR DD/MM/YYYY
	if m := reFullBRDate.FindStringSubmatch(text); len(m) == 4 {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		if t, ok := validDate(y, time.Month(mo), d, loc); ok {
			intent.DataExata = &t
			intent.CamposIdentificados = append(intent.CamposIdentificados, "data_exata")
			return
		}
	}

	// Month/Year MM/YYYY (e.g., "10/2026")
	if m := reMonthYear.FindStringSubmatch(text); len(m) == 3 {
		mo, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		start := time.Date(y, time.Month(mo), 1, 0, 0, 0, 0, loc)
		end := start.AddDate(0, 1, -1)
		intent.DataInicio = &start
		intent.DataFim = &end
		intent.CamposIdentificados = append(intent.CamposIdentificados, "mes_referencia")
		return
	}

	// Exact PT "13 de maio" / "1 de janeiro"
	if m := rePtDayMonth.FindStringSubmatch(text); len(m) == 4 {
		d, _ := strconv.Atoi(m[1])
		mo := ptMonths[strings.ToLower(m[2])]
		y := defaultYear
		if m[3] != "" {
			y, _ = strconv.Atoi(m[3])
		}
		if t, ok := validDate(y, mo, d, loc); ok {
			intent.DataExata = &t
			intent.CamposIdentificados = append(intent.CamposIdentificados, "data_exata")
			return
		}
	}

	// Short BR DD/MM (avoid matching CNPJ's /0001)
	if m := reShortBRDate.FindStringSubmatch(text); len(m) == 3 {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		if d >= 1 && d <= 31 && mo >= 1 && mo <= 12 {
			if t, ok := validDate(defaultYear, time.Month(mo), d, loc); ok {
				intent.DataExata = &t
				intent.CamposIdentificados = append(intent.CamposIdentificados, "data_exata")
				return
			}
		}
	}

	// Month-only "de março", "referente a maio", "folha de outubro"
	if m := rePtMonthOnly.FindStringSubmatch(text); len(m) == 3 {
		mo := ptMonths[strings.ToLower(m[1])]
		y := defaultYear
		if m[2] != "" {
			y, _ = strconv.Atoi(m[2])
		}
		start := time.Date(y, mo, 1, 0, 0, 0, 0, loc)
		end := start.AddDate(0, 1, -1)
		intent.DataInicio = &start
		intent.DataFim = &end
		intent.CamposIdentificados = append(intent.CamposIdentificados, "mes_referencia")
	}
}

var rePurposeClause = regexp.MustCompile(`(?i)\bpara\s+(?:a\s+)?presta[çc][ãa]o\s+de\s+contas\b`)

func extractSupplier(text string) string {
	cleaned := rePurposeClause.ReplaceAllString(text, " ")
	for _, pat := range reSupplierPatterns {
		m := pat.FindStringSubmatch(cleaned)
		if len(m) < 2 {
			continue
		}
		cand := strings.TrimSpace(m[1])
		cand = reSupplierTrimSuffix.ReplaceAllString(cand, "")
		cand = reLeadingArticle.ReplaceAllString(cand, "")
		if !strings.HasSuffix(cand, "S.A.") && !strings.HasSuffix(cand, "s.a.") {
			cand = strings.TrimRight(cand, " ,.;:?!-(")
		} else {
			cand = strings.TrimRight(cand, " ,;:?!-(")
		}
		if strings.HasSuffix(cand, " S.A") {
			cand += "."
		}
		cand = strings.TrimSpace(cand)
		lower := strings.ToLower(cand)
		if cand == "" || lower == "pagamento" || lower == "comprovante" || lower == "folha" ||
			strings.HasPrefix(lower, "folha ") || strings.Contains(lower, "prestação de contas") || strings.Contains(lower, "prestacao de contas") {
			continue
		}
		if len(cand) >= 3 {
			return cand
		}
	}
	return ""
}

func parseBRMoney(raw string) (int64, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, ".", ""))
	s = strings.ReplaceAll(s, ",", ".")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0, false
	}
	return int64(math.Round(f * 100)), true
}

func validDate(year int, month time.Month, day int, loc *time.Location) (time.Time, bool) {
	t := time.Date(year, month, day, 0, 0, 0, 0, loc)
	if t.Year() != year || t.Month() != month || t.Day() != day {
		return time.Time{}, false
	}
	return t, true
}

// NormalizeSearchText uppercases, strips accents, and collapses spaces (matching Python ETL).
func NormalizeSearchText(s string) string {
	t := transform.Chain(norm.NFKD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	res, _, err := transform.String(t, s)
	if err != nil {
		res = s
	}
	fields := strings.Fields(strings.ToUpper(res))
	return strings.Join(fields, " ")
}
