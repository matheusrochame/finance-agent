package channels

import (
	"testing"
)

func TestNormalizeEmailStripsSignatureAndPreservesAnchor(t *testing.T) {
	rawEML := `From: Alice Exemplo <alice.exemplo@example.test>
To: financeiro@example.test
Date: Wed, 04 Nov 2026 11:06:00 -0300
Subject: Comprovante - urgente

Olá, time financeiro,

Pessoal, consegue o comprovante daquele pagamento de R$ 5.926,66 pra Exemplo Tecnologia EPP?

Obrigado,
Alice Exemplo
Tech
`
	req, err := NormalizeEmail("PED-0001", []byte(rawEML))
	if err != nil {
		t.Fatalf("NormalizeEmail failed: %v", err)
	}
	if req.RemetenteID != "alice.exemplo@example.test" {
		t.Fatalf("unexpected sender: %q", req.RemetenteID)
	}
	if req.RecebidoEm.Format("2006-01-02") != "2026-11-04" {
		t.Fatalf("unexpected anchor date: %s", req.RecebidoEm)
	}
	expected := "Pessoal, consegue o comprovante daquele pagamento de R$ 5.926,66 pra Exemplo Tecnologia EPP?"
	if req.TextoLimpo != expected {
		t.Fatalf("expected cleaned body %q, got %q", expected, req.TextoLimpo)
	}
}

func TestNormalizeSlackStripsMentionsAndConvertsTS(t *testing.T) {
	req, err := NormalizeSlack(SlackPayload{
		PedidoID: "PED-0003",
		TS:       "1794859380.644030",
		User:     "U005FICT05",
		UserName: "Aline Barros",
		Text:     "<@U999FIN> bom dia, preciso do comprovante que saiu ontem.",
	})
	if err != nil {
		t.Fatalf("NormalizeSlack failed: %v", err)
	}
	if req.RemetenteID != "U005FICT05" {
		t.Fatalf("unexpected slack sender: %q", req.RemetenteID)
	}
	if req.TextoLimpo != "bom dia, preciso do comprovante que saiu ontem." {
		t.Fatalf("unexpected cleaned slack text: %q", req.TextoLimpo)
	}
}
