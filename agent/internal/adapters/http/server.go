package httpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/matheusrochame/finance-agent/agent/internal/adapters/channels"
	"github.com/matheusrochame/finance-agent/agent/internal/app"
	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/ports"
	"github.com/matheusrochame/finance-agent/agent/internal/reports"
)

// Server exposes stateless & multi-turn real-time ingestion endpoints plus read-only report/session APIs.
type Server struct {
	pipeline  *app.Pipeline
	reports   reports.Provider
	convStore ports.ConversationStore
	router    chi.Router
}

func New(pipeline *app.Pipeline, reportsProvider reports.Provider, convStore ...ports.ConversationStore) *Server {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware)

	var cs ports.ConversationStore
	if len(convStore) > 0 {
		cs = convStore[0]
	}

	s := &Server{
		pipeline:  pipeline,
		reports:   reportsProvider,
		convStore: cs,
		router:    r,
	}

	r.Get("/healthz", s.handleHealth)
	r.Post("/v1/ingest/csv", s.handleCSV)
	r.Post("/v1/ingest/slack", s.handleSlack)
	r.Post("/v1/ingest/email", s.handleEmail)

	r.Get("/v1/conversations/{thread_id}", s.handleGetConversation)

	r.Get("/v1/reports/overview", s.handleReportOverview)
	r.Get("/v1/reports/data-quality", s.handleReportDataQuality)
	r.Get("/v1/reports/quarantine", s.handleReportQuarantine)
	r.Get("/v1/reports/audit-events", s.handleReportAuditEvents)
	r.Get("/v1/reports/eval", s.handleReportEval)
	r.Get("/v1/reports/requesters", s.handleReportRequesters)
	return s
}

func (s *Server) Handler() http.Handler {
	return s.router
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Pedido-ID, X-Thread-ID")
		w.Header().Set("Access-Control-Expose-Headers", "X-Thread-ID, X-Turn-Number, X-Session-Status")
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
	if payload.ThreadID == "" {
		payload.ThreadID = strings.TrimSpace(r.Header.Get("X-Thread-ID"))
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
	if payload.ThreadID == "" && payload.ThreadTS == "" {
		payload.ThreadID = strings.TrimSpace(r.Header.Get("X-Thread-ID"))
	}
	req, err := channels.NormalizeSlack(payload)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.processAndRespond(w, r, req)
}

func (s *Server) handleEmail(w http.ResponseWriter, r *http.Request) {
	var idPedido, overrideThread string
	var rawEML []byte

	if ct := r.Header.Get("Content-Type"); ct == "message/rfc822" || ct == "text/plain" {
		idPedido = r.Header.Get("X-Pedido-ID")
		overrideThread = strings.TrimSpace(r.Header.Get("X-Thread-ID"))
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
		overrideThread = strings.TrimSpace(payload.ThreadID)
		if overrideThread == "" {
			overrideThread = strings.TrimSpace(r.Header.Get("X-Thread-ID"))
		}
		rawEML = []byte(payload.RawEML)
	}

	req, err := channels.NormalizeEmail(idPedido, rawEML)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if overrideThread != "" {
		req.ThreadID = overrideThread
	}
	s.processAndRespond(w, r, req)
}

func (s *Server) handleGetConversation(w http.ResponseWriter, r *http.Request) {
	if s.convStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "conversation store unavailable"})
		return
	}
	threadID := strings.TrimSpace(chi.URLParam(r, "thread_id"))
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "thread_id required"})
		return
	}
	sess, err := s.convStore.Get(r.Context(), threadID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if sess == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "conversation not found"})
		return
	}
	writeJSON(w, http.StatusOK, sess)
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
		ThreadID:  q.Get("thread_id"),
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

func (s *Server) handleReportRequesters(w http.ResponseWriter, r *http.Request) {
	if s.reports == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "reports service unavailable"})
		return
	}
	items, err := s.reports.Requesters(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) processAndRespond(w http.ResponseWriter, r *http.Request, req domain.NormalizedRequest) {
	res, err := s.pipeline.ProcessWithMeta(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	if res.ThreadID != "" {
		w.Header().Set("X-Thread-ID", res.ThreadID)
		w.Header().Set("X-Turn-Number", strconv.Itoa(res.TurnNumber))
		if res.SessionStatus != "" {
			w.Header().Set("X-Session-Status", string(res.SessionStatus))
		}
	}
	writeJSON(w, http.StatusOK, res.Decision)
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
