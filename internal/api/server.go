// Package api exposes the copilot over HTTP. Identity comes from headers here
// for simplicity; in production this is where the CRM session / JWT is verified.
package api

import (
	"encoding/json"
	"errors"
	"expvar"
	"log/slog"
	"net/http"
	"time"

	"cxcopilot/internal/copilot"
	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

type Server struct {
	Orchestrator *copilot.Orchestrator
	Registry     *tools.Registry
	Log          *slog.Logger
}

var (
	reqCount = expvar.NewInt("http_requests_total")
	errCount = expvar.NewInt("http_errors_total")
)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.Handle("GET /debug/vars", expvar.Handler())
	mux.HandleFunc("POST /v1/chat", s.chat)
	mux.HandleFunc("POST /v1/actions/{id}/confirm", s.confirm)
	mux.HandleFunc("POST /v1/actions/{id}/reject", s.reject)
	mux.HandleFunc("GET /v1/audit", s.audit)
	return s.logging(mux)
}

func caller(r *http.Request) (tools.Caller, bool) {
	id := r.Header.Get("X-User-ID")
	if id == "" {
		return tools.Caller{}, false
	}
	role := tools.Role(r.Header.Get("X-Role"))
	if role != tools.RoleSupervisor {
		role = tools.RoleAgent // least privilege by default
	}
	return tools.Caller{UserID: id, Role: role}, true
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	c, ok := caller(r)
	if !ok {
		writeErr(w, 401, "missing X-User-ID")
		return
	}
	var body struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || body.Message == "" {
		writeErr(w, 400, "body must be {\"message\": \"...\"}")
		return
	}
	reply, err := s.Orchestrator.Run(r.Context(), c, body.Message)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, reply)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	c, ok := caller(r)
	if !ok {
		writeErr(w, 401, "missing X-User-ID")
		return
	}
	res, err := s.Registry.Confirm(r.Context(), c, r.PathValue("id"))
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) reject(w http.ResponseWriter, r *http.Request) {
	c, ok := caller(r)
	if !ok {
		writeErr(w, 401, "missing X-User-ID")
		return
	}
	if err := s.Registry.Reject(c, r.PathValue("id")); err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"status": "rejected"})
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	c, ok := caller(r)
	if !ok {
		writeErr(w, 401, "missing X-User-ID")
		return
	}
	if c.Role != tools.RoleSupervisor {
		writeErr(w, 403, "supervisor role required")
		return
	}
	writeJSON(w, 200, s.Registry.Audit())
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, tools.ErrActionNotFound), errors.Is(err, domain.ErrNotFound):
		return 404
	case errors.Is(err, tools.ErrActionExpired):
		return 410
	case errors.Is(err, tools.ErrNotRequester), errors.Is(err, tools.ErrForbidden):
		return 403
	case errors.Is(err, tools.ErrInvalidArgs), errors.Is(err, domain.ErrInvalid):
		return 422
	default:
		return 500
	}
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) { w.code = code; w.ResponseWriter.WriteHeader(code) }

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		next.ServeHTTP(sw, r)
		reqCount.Add(1)
		if sw.code >= 500 {
			errCount.Add(1)
		}
		if s.Log != nil {
			s.Log.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.code, "dur_ms", time.Since(start).Milliseconds(), "user", r.Header.Get("X-User-ID"))
		}
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
