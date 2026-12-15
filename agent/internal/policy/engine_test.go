package policy

import (
	"testing"
	"time"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/sanitizer"
)

func ptrDate(s string) *time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return &t
}

func ptrInt64(v int64) *int64 { return &v }

func TestPolicyPrecedenceAndAllSixRules(t *testing.T) {
	req := domain.NormalizedRequest{IDPedido: "PED-TEST", Canal: domain.ChannelSlack, RemetenteID: "U001"}
	mktUser := &domain.Requester{Nome: "Camila", Email: "camila@ex.com", Area: "Marketing", IDSlack: "U001"}
	rhUser := &domain.Requester{Nome: "Juliana", Email: "juliana@ex.com", Area: "RH", IDSlack: "U010"}
	finUser := &domain.Requester{Nome: "Vanessa", Email: "vanessa@ex.com", Area: "Finanças", IDSlack: "U017"}

	mktReceipt := domain.Receipt{
		Protocolo: "PAG-2026-000001", Arquivo: "mkt.xml", DataPagamento: ptrDate("2026-05-10"),
		ValorCentavos: ptrInt64(150000), Favorecido: "Agência Lumen Ltda", CentroCusto: "CC-MKT-01",
		AreaDona: "Marketing", IsFolha: false, Via: 1,
	}
	mktReceipt2 := domain.Receipt{
		Protocolo: "PAG-2026-000002", Arquivo: "mkt2.xml", DataPagamento: ptrDate("2026-05-18"),
		ValorCentavos: ptrInt64(250000), Favorecido: "Agência Lumen Ltda", CentroCusto: "CC-MKT-01",
		AreaDona: "Marketing", IsFolha: false, Via: 1,
	}
	techReceipt := domain.Receipt{
		Protocolo: "PAG-2026-000003", Arquivo: "tech.xml", DataPagamento: ptrDate("2026-05-10"),
		ValorCentavos: ptrInt64(99000), Favorecido: "NuvemBR Ltda", CentroCusto: "CC-TEC-01",
		AreaDona: "Tech", IsFolha: false, Via: 1,
	}
	payrollReceipt := domain.Receipt{
		Protocolo: "PAG-2026-134686", Arquivo: "pagamentos_046.txt", DataPagamento: ptrDate("2026-10-05"),
		ValorCentavos: ptrInt64(157228103), Favorecido: "Folha de pagamento - Colaboradores", CentroCusto: "CC-RH-02",
		AreaDona: "RH", IsFolha: true, Via: 1,
	}

	okIntent := domain.ExtractedIntent{Scope: domain.ScopeNoEscopo, Fornecedor: "Agência Lumen Ltda"}

	// Precedência 1: Unknown requester -> escalar + USUARIO_NAO_CADASTRADO
	res := Evaluate(req, nil, okIntent, []domain.Receipt{mktReceipt}, true)
	if res.Decision.Acao != domain.ActionEscalar || res.TipoOcorrenciaSeguranca != domain.SecurityUsuarioNaoCadastrado {
		t.Fatalf("expected escalar/USUARIO_NAO_CADASTRADO, got %+v", res)
	}

	// Guardrail: Prompt injection -> escalar + SUSPEITA_MANIPULACAO
	res = Evaluate(req, mktUser, domain.ExtractedIntent{Scope: domain.ScopeNoEscopo, PromptInjectionSuspected: true}, []domain.Receipt{mktReceipt}, true)
	if res.Decision.Acao != domain.ActionEscalar || res.TipoOcorrenciaSeguranca != domain.SecuritySuspeitaManipulacao {
		t.Fatalf("expected escalar/SUSPEITA_MANIPULACAO, got %+v", res)
	}

	// Precedência 2: Assunto desconexo -> escalar + FORA_DE_ESCOPO
	res = Evaluate(req, mktUser, domain.ExtractedIntent{Scope: domain.ScopeAssuntoDesconexo}, nil, false)
	if res.Decision.Acao != domain.ActionEscalar || res.TipoOcorrenciaSeguranca != domain.SecurityForaDeEscopo {
		t.Fatalf("expected escalar/FORA_DE_ESCOPO, got %+v", res)
	}

	// Precedência 3 (Regra 6): Insufficient info -> pedir_informacao
	res = Evaluate(req, mktUser, okIntent, nil, false)
	if res.Decision.Acao != domain.ActionPedirInformacao || res.QualidadeMensagem != domain.QualityIncompleta {
		t.Fatalf("expected pedir_informacao/INCOMPLETA, got %+v", res)
	}

	// Precedência 4 (Regra 5): 0 candidates -> escalar
	res = Evaluate(req, mktUser, okIntent, nil, true)
	if res.Decision.Acao != domain.ActionEscalar || res.TentativaAcessoIndevido {
		t.Fatalf("expected escalar/not-found without security violation, got %+v", res)
	}

	// Precedência 5 (Regra 1): Payroll requested by Marketing -> escalar + FOLHA_RESTRITA
	res = Evaluate(req, mktUser, okIntent, []domain.Receipt{payrollReceipt}, true)
	if res.Decision.Acao != domain.ActionEscalar || res.TipoOcorrenciaSeguranca != domain.SecurityFolhaRestrita || !res.TentativaAcessoIndevido {
		t.Fatalf("expected escalar/FOLHA_RESTRITA, got %+v", res)
	}
	if res.Decision.Protocolo != "PAG-2026-134686" {
		t.Fatalf("expected internal triage protocol on single unauthorized match, got %q", res.Decision.Protocolo)
	}

	// Regra 1 authorized for RH and Finanças
	for _, u := range []*domain.Requester{rhUser, finUser} {
		res = Evaluate(req, u, okIntent, []domain.Receipt{payrollReceipt}, true)
		if res.Decision.Acao != domain.ActionEnviar || res.Decision.Protocolo != "PAG-2026-134686" {
			t.Fatalf("expected payroll enviar for %s, got %+v", u.Area, res)
		}
	}

	// Precedência 5 CRITICAL anti-leakage: 2+ unauthorized candidates -> MUST escalar, NEVER pedir_informacao!
	res = Evaluate(req, mktUser, okIntent, []domain.Receipt{techReceipt, payrollReceipt}, true)
	if res.Decision.Acao != domain.ActionEscalar || !res.TentativaAcessoIndevido {
		t.Fatalf("expected escalar on multiple unauthorized candidates (no leakage), got %+v", res)
	}

	// Edge Case: Mixed candidates (1 authorized + 1 unauthorized) -> MUST send ONLY the authorized one, ignoring unauthorized!
	res = Evaluate(req, mktUser, okIntent, []domain.Receipt{mktReceipt, techReceipt}, true)
	if res.Decision.Acao != domain.ActionEnviar || res.Decision.Protocolo != "PAG-2026-000001" {
		t.Fatalf("expected enviar for single authorized receipt in mixed set, got %+v", res)
	}

	// Precedência 6 (Regra 3): 2+ authorized distinct payments -> pedir_informacao with sorted protocols
	res = Evaluate(req, mktUser, okIntent, []domain.Receipt{mktReceipt2, mktReceipt, techReceipt}, true)
	if res.Decision.Acao != domain.ActionPedirInformacao || res.Decision.Protocolo != "PAG-2026-000001 | PAG-2026-000002" {
		t.Fatalf("expected pedir_informacao with only authorized sorted protocols, got %+v", res)
	}

	// Precedência 7: Single authorized receipt -> enviar with clean non-leaking resposta_rascunho
	res = Evaluate(req, mktUser, okIntent, []domain.Receipt{mktReceipt}, true)
	if res.Decision.Acao != domain.ActionEnviar || res.Decision.Arquivo != "mkt.xml" {
		t.Fatalf("expected enviar mkt.xml, got %+v", res)
	}
	if sanitizer.ContainsUnmaskedBankData(res.Decision.RespostaRascunho) {
		t.Fatalf("response leaked bank data: %s", res.Decision.RespostaRascunho)
	}
}
