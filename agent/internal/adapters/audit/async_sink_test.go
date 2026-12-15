package audit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

func TestAsyncAuditSinkNonBlockingFallbackWhenDBUnavailable(t *testing.T) {
	fallback := filepath.Join(t.TempDir(), "audit_fallback.jsonl")
	// Empty DSN simulates unavailable audit DB: agent MUST NOT block or fail, and events MUST land in fallback JSONL.
	sink, err := NewAsyncPostgresSink(context.Background(), "", fallback, 8)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sink.Record(domain.AuditEvent{
		EventID:                      "evt-1",
		IDPedido:                     "PED-TEST",
		Canal:                        domain.ChannelCSV,
		RemetenteID:                  "user@example.com",
		RecebidoEm:                   time.Now(),
		ConcluidoEm:                  time.Now(),
		QualidadeMensagem:            domain.QualityCompleta,
		Escopo:                       domain.ScopeNoEscopo,
		TipoOcorrenciaSeguranca:      domain.SecurityNenhuma,
		MascaramentoBancarioAplicado: true,
		Acao:                         domain.ActionEnviar,
		RegraPrincipal:               "REGRA_2_ENVIAR_AUTORIZADO",
		Justificativa:                "ok",
		MensagemEntradaSanitizada:    "ok",
		RespostaSaidaSanitizada:      "ok",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sink.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	b, err := os.ReadFile(fallback)
	if err != nil {
		t.Fatalf("expected fallback file to be written: %v", err)
	}
	if !strings.Contains(string(b), `"id_pedido":"PED-TEST"`) {
		t.Fatalf("expected event in fallback JSONL, got %s", string(b))
	}
}
