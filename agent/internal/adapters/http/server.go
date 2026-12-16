package httpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/matheusrochame/finance-agent/agent/internal/adapters/channels"
	"github.com/matheusrochame/finance-agent/agent/internal/app"
	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/reports"
)

// Server exposes stateless real-time ingestion endpoints for all 3 channels plus read-only report APIs.
type Server struct {
	pipeline *app.Pipeline
	reports  reports.Provider
	router   chi.Router
}

func New(pipeline *app.Pipeline, reportsProvider reports.Provider) *Server {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware)

	s := &Server{
		pipeline: pipeline,
		reports:  reportsProvider,
		router:   r,
	}

	r.Get("/healthz", s.handleHealth)
	r.Post("/v1/ingest/csv", s.handleCSV)
	r.Post("/v1/ingest/slack", s.handleSlack)
	r.Post("/v1/ingest/email", s.handleEmail)

	r.Get("/v1/reports/overview", s.handleReportOverview)
	r.Get("/v1/reports/data-quality", s.handleReportDataQuality)
	r.Get("/v1/reports/quarantine", s.handleReportQuarantine)
	r.Get("/v1/reports/audit-events", s.handleReportAuditEvents)
	r.Get("/v1/reports/eval", s.handleReportEval)
	return s
}

func (s *Server) Handler() http.Handler {
	return s.router
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Pedido-ID")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleCSV(w http.ResponseWriter, r *http.Request) {
	var payload channels.CSVPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid csv json payload"})
		return
	}
	req, err := channels.NormalizeCSV(payload)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.processAndRespond(w, r, req)
}

func (s *Server) handleSlack(w http.ResponseWriter, r *http.Request) {
	var payload channels.SlackPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid slack json payload"})
		return
	}
	req, err := channels.NormalizeSlack(payload)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.processAndRespond(w, r, req)
}

func (s *Server) handleEmail(w http.ResponseWriter, r *http.Request) {
	var idPedido string
	var rawEML []byte

	if ct := r.Header.Get("Content-Type"); ct == "message/rfc822" || ct == "text/plain" {
		idPedido = r.Header.Get("X-Pedido-ID")
		b, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed reading raw eml"})
			return
		}
		rawEML = b
	} else {
		var payload channels.EmailPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid email json payload"})
			return
		}
		idPedido = payload.IDPedido
		rawEML = []byte(payload.RawEML)
	}

	req, err := channels.NormalizeEmail(idPedido, rawEML)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.processAndRespond(w, r, req)
}

func (s *Server) handleReportOverview(w http.ResponseWriter, r *http.Request) {
	if s.reports == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "reports service unavailable"})
		return
	}
	data, err := s.reports.Overview(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleReportDataQuality(w http.ResponseWriter, r *http.Request) {
	if s.reports == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "reports service unavailable"})
		return
	}
	data, err := s.reports.DataQuality(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleReportQuarantine(w http.ResponseWriter, r *http.Request) {
	if s.reports == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "reports service unavailable"})
		return
	}
	q := r.URL.Query()
	page, err := s.reports.Quarantine(r.Context(), reports.QuarantineFilter{
		Reason: q.Get("reason"),
		Format: q.Get("format"),
		Query:  q.Get("q"),
		Limit:  parseIntParam(q.Get("limit"), 50),
		Offset: parseIntParam(q.Get("offset"), 0),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleReportAuditEvents(w http.ResponseWriter, r *http.Request) {
	if s.reports == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "reports service unavailable"})
		return
	}
	q := r.URL.Query()
	page, err := s.reports.AuditEvents(r.Context(), reports.AuditFilter{
		Acao:      q.Get("acao"),
		Canal:     q.Get("canal"),
		Seguranca: q.Get("seguranca"),
		Qualidade: q.Get("qualidade"),
		Query:     q.Get("q"),
		Limit:     parseIntParam(q.Get("limit"), 50),
		Offset:    parseIntParam(q.Get("offset"), 0),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleReportEval(w http.ResponseWriter, r *http.Request) {
	if s.reports == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "reports service unavailable"})
		return
	}
	data, err := s.reports.Eval(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) processAndRespond(w http.ResponseWriter, r *http.Request, req domain.NormalizedRequest) {
	decision, err := s.pipeline.Process(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, decision)
}

func parseIntParam(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
