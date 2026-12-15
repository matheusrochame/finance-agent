package httpserver

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/matheusrochame/finance-agent/agent/internal/adapters/channels"
	"github.com/matheusrochame/finance-agent/agent/internal/app"
	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

// Server exposes stateless real-time ingestion endpoints for all 3 channels.
type Server struct {
	pipeline *app.Pipeline
	router   chi.Router
}

func New(pipeline *app.Pipeline) *Server {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	s := &Server{
		pipeline: pipeline,
		router:   r,
	}

	r.Get("/healthz", s.handleHealth)
	r.Post("/v1/ingest/csv", s.handleCSV)
	r.Post("/v1/ingest/slack", s.handleSlack)
	r.Post("/v1/ingest/email", s.handleEmail)
	return s
}

func (s *Server) Handler() http.Handler {
	return s.router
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

func (s *Server) processAndRespond(w http.ResponseWriter, r *http.Request, req domain.NormalizedRequest) {
	decision, err := s.pipeline.Process(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, decision)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
