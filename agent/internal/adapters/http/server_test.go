package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/eval"
	"github.com/matheusrochame/finance-agent/agent/internal/reports"
)

type stubReports struct {
	lastAuditFilter      reports.AuditFilter
	lastQuarantineFilter reports.QuarantineFilter
}

func (s *stubReports) Overview(context.Context) (reports.OverviewReport, error) {
	return reports.OverviewReport{
		TotalAuditedEvents: 8000,
		ByAction:           map[string]int{"enviar": 3996, "escalar": 2011, "pedir_informacao": 1993},
	}, nil
}

func (s *stubReports) DataQuality(context.Context) (reports.DataQualityResponse, error) {
	return reports.DataQualityResponse{Available: true, Source: "file"}, nil
}

func (s *stubReports) Quarantine(_ context.Context, f reports.QuarantineFilter) (reports.QuarantinePage, error) {
	s.lastQuarantineFilter = f
	return reports.QuarantinePage{Total: 1, Limit: f.Limit, Offset: f.Offset, Items: []reports.QuarantineItem{{ID: 1, Motivo: "MISSING_PROTOCOL"}}}, nil
}

func (s *stubReports) AuditEvents(_ context.Context, f reports.AuditFilter) (reports.AuditPage, error) {
	s.lastAuditFilter = f
	return reports.AuditPage{Total: 1, Limit: f.Limit, Offset: f.Offset, Items: []domain.AuditEvent{{IDPedido: "PED-0001", Acao: domain.ActionEnviar}}}, nil
}

func (s *stubReports) Eval(context.Context) (reports.EvalResponse, error) {
	return reports.EvalResponse{Available: true, Report: &eval.EvalReport{TotalEvaluated: 200, BlockingKPIsPassed: true}}, nil
}

func TestReportEndpointsAndFilters(t *testing.T) {
	stub := &stubReports{}
	srv := New(nil, stub)

	for _, path := range []string{
		"/v1/reports/overview",
		"/v1/reports/data-quality",
		"/v1/reports/quarantine?reason=MISSING_PROTOCOL&format=txt&limit=25&offset=5",
		"/v1/reports/audit-events?acao=escalar&canal=slack&seguranca=FOLHA_RESTRITA&q=PED-1&limit=10&offset=2",
		"/v1/reports/eval",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d: %s", path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Fatalf("GET %s missing CORS header", path)
		}
		var js any
		if err := json.Unmarshal(rec.Body.Bytes(), &js); err != nil {
			t.Fatalf("GET %s returned invalid JSON: %v", path, err)
		}
	}

	if stub.lastQuarantineFilter.Reason != "MISSING_PROTOCOL" || stub.lastQuarantineFilter.Limit != 25 || stub.lastQuarantineFilter.Offset != 5 {
		t.Fatalf("unexpected quarantine filter: %+v", stub.lastQuarantineFilter)
	}
	if stub.lastAuditFilter.Acao != "escalar" || stub.lastAuditFilter.Canal != "slack" || stub.lastAuditFilter.Seguranca != "FOLHA_RESTRITA" || stub.lastAuditFilter.Query != "PED-1" {
		t.Fatalf("unexpected audit filter: %+v", stub.lastAuditFilter)
	}
}
