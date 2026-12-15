package templates

import (
	"fmt"
	"strings"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/sanitizer"
)

// SendReceipt builds a concise (<= 5 lines) Portuguese response citing supplier, date, and value,
// strictly masking bank account data (Regra 4).
func SendReceipt(r domain.Receipt) string {
	dateStr := "data não informada"
	if r.DataPagamento != nil {
		dateStr = r.DataPagamento.Format("02/01/2026")
		dateStr = r.DataPagamento.Format("02/01/2006")
	}
	valStr := "valor não informado"
	if r.ValorCentavos != nil {
		valStr = FormatBRL(*r.ValorCentavos)
	}
	viaNote := ""
	if r.Via >= 2 {
		viaNote = " (2ª via)"
	}
	msg := fmt.Sprintf(
		"Olá! Segue o comprovante solicitado%s:\nFornecedor: %s | Data: %s | Valor: %s.\nProtocolo: %s (arquivo: %s).\nFicamos à disposição para qualquer dúvida.",
		viaNote,
		r.Favorecido,
		dateStr,
		valStr,
		r.Protocolo,
		r.Arquivo,
	)
	return sanitizer.MaskBankData(msg)
}

// AskMoreInfoInsufficient asks clearly for the missing fields (Regra 6).
func AskMoreInfoInsufficient(fornecedor string, missing []string) string {
	if fornecedor != "" {
		return fmt.Sprintf(
			"Olá! Para localizar o comprovante correto de %s, você pode informar a data do pagamento e/ou o valor exato (ou o número do protocolo)?\nAssim que confirmar esses dados, envio o comprovante em seguida.",
			fornecedor,
		)
	}
	return "Olá! Para localizar o comprovante solicitado, você pode informar o nome do fornecedor, a data do pagamento e o valor aproximado (ou o número do protocolo)?\nAssim que receber essas informações, sigo com o atendimento."
}

// AskDisambiguation asks for date or value to disambiguate multiple authorized payments (Regra 3).
func AskDisambiguation(fornecedor string, count int, hasDate, hasValue bool) string {
	need := "a data exata ou o valor"
	if hasDate && !hasValue {
		need = "o valor exato"
	} else if !hasDate && hasValue {
		need = "a data exata"
	}
	return fmt.Sprintf(
		"Olá! Encontrei %d pagamentos distintos para %s compatíveis com o seu pedido.\nPara garantir o envio do comprovante correto, você poderia confirmar %s do pagamento?\nAssim que informar, encaminho o arquivo imediatamente.",
		count,
		fornecedor,
		need,
	)
}

// EscalateNotFound notifies the user that finance will investigate (Regra 5).
func EscalateNotFound() string {
	return "Olá! Não localizei automaticamente um comprovante correspondente aos dados informados na base.\nEncaminhei sua solicitação para o time financeiro, que fará a verificação e retornará em breve."
}

// EscalateGeneric escalates without confirming existence of restricted payments (fail-closed).
func EscalateGeneric() string {
	return "Olá! Encaminhei sua solicitação para atendimento do time financeiro para validação.\nNossa equipe retornará em breve por este canal."
}

// EscalateOutOfScope handles off-topic messages safely.
func EscalateOutOfScope() string {
	return "Olá! Este atendimento é dedicado a solicitações de comprovantes de pagamento.\nEncaminhei sua mensagem para o time financeiro avaliar e retornar em breve."
}

// FormatBRL formats int64 cents as Brazilian currency (e.g., 123456 -> "R$ 1.234,56").
func FormatBRL(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	reais := cents / 100
	centavos := cents % 100

	s := fmt.Sprintf("%d", reais)
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(s[i : i+3])
	}
	if neg {
		return fmt.Sprintf("-R$ %s,%02d", b.String(), centavos)
	}
	return fmt.Sprintf("R$ %s,%02d", b.String(), centavos)
}
