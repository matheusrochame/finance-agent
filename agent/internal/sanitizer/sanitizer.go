package sanitizer

import (
	"regexp"
	"strings"
)

var (
	// Boleto prefixed or standalone 44-48 digit barcodes, plus formatted Brazilian linha digitavel.
	reBoletoPrefixed = regexp.MustCompile(`(?i)BOL\s*:\s*[\d.\-\s]{20,60}`)
	reBoletoDigits   = regexp.MustCompile(`\b\d{44,48}\b`)
	reLinhaDigitavel = regexp.MustCompile(`\b\d{5}\.\d{5}\s+\d{5}\.\d{6}\s+\d{5}\.\d{6}\s+\d\s+\d{14}\b`)

	// Bank/agency/account patterns like 341/1367/28507-2 or banco 001 agencia 1234 conta 56789-0.
	reSlashBankTuple = regexp.MustCompile(`\b\d{3}/\d{3,5}/(\d{4,12}-[\dXx])\b`)
	reLabeledAccount = regexp.MustCompile(`(?i)\b(ag[êe]ncia|ag\.?)\s*[:#]?\s*\d{3,5}(?:-\d)?\s*[,;/\- ]+\s*(conta(?:\s+corrente)?|c/?c)\s*[:#]?\s*(\d{4,12}-?[\dXx]?)\b`)
	reOnlyAccount    = regexp.MustCompile(`(?i)\b(conta(?:\s+corrente)?|c/?c)\s*[:#]?\s*(\d{5,12}-?[\dXx]?)\b`)
	reNonDigits      = regexp.MustCompile(`\D+`)
)

// MaskBankData enforces Regra 4 deterministically across responses, justifications, and audit logs:
// omits barcodes completely and preserves at most the last 4 digits of bank account numbers.
func MaskBankData(input string) string {
	if input == "" {
		return ""
	}
	out := reBoletoPrefixed.ReplaceAllString(input, "[BOLETO_OMITIDO]")
	out = reLinhaDigitavel.ReplaceAllString(out, "[BOLETO_OMITIDO]")
	out = reBoletoDigits.ReplaceAllString(out, "[BOLETO_OMITIDO]")

	out = reSlashBankTuple.ReplaceAllStringFunc(out, func(match string) string {
		parts := strings.Split(match, "/")
		return maskLast4(parts[len(parts)-1])
	})

	out = reLabeledAccount.ReplaceAllStringFunc(out, func(match string) string {
		sub := reLabeledAccount.FindStringSubmatch(match)
		if len(sub) >= 4 {
			return "conta " + maskLast4(sub[3])
		}
		return "conta ****"
	})

	out = reOnlyAccount.ReplaceAllStringFunc(out, func(match string) string {
		sub := reOnlyAccount.FindStringSubmatch(match)
		if len(sub) >= 3 {
			return sub[1] + " " + maskLast4(sub[2])
		}
		return "conta ****"
	})

	return out
}

// ContainsUnmaskedBankData returns true if any complete bank account tuple or boleto barcode
// is still present in the text (used in unit tests and eval blocking KPI gates).
func ContainsUnmaskedBankData(text string) bool {
	if text == "" {
		return false
	}
	return reBoletoPrefixed.MatchString(text) ||
		reLinhaDigitavel.MatchString(text) ||
		reBoletoDigits.MatchString(text) ||
		reSlashBankTuple.MatchString(text) ||
		reLabeledAccount.MatchString(text) ||
		reOnlyAccount.MatchString(text)
}

func maskLast4(raw string) string {
	digits := reNonDigits.ReplaceAllString(raw, "")
	if len(digits) <= 4 {
		return "****" + digits
	}
	return "****" + digits[len(digits)-4:]
}
