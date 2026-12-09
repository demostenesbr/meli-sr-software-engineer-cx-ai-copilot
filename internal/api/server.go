package api

import (
	"encoding/json"
	"errors"
	"expvar"
	"io"
	"net/http"
	"strings"

	"cxcopilot/internal/copilot"
	"cxcopilot/internal/tools"
)

type Server struct {
	Copilot  *copilot.Copilot
	Registry *tools.Registry
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func caller(r *http.Request) tools.Caller {
	return tools.Caller{UserID: r.Header.Get("X-User-ID"), Role: r.Header.Get("X-Role")}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		write(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("GET /debug/vars", expvar.Handler())
	mux.HandleFunc("POST /v1/chat", func(w http.ResponseWriter, r *http.Request) {
		c := caller(r)
		if c.UserID == "" {
			write(w, 401, map[string]string{"error": "identidade obrigatória"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		var body struct {
			Message string `json:"message"`
		}
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields()
		if err := d.Decode(&body); err != nil || strings.TrimSpace(body.Message) == "" {
			write(w, 400, map[string]string{"error": "body inválido"})
			return
		}
		if err := d.Decode(new(any)); err != io.EOF {
			write(w, 400, map[string]string{"error": "body inválido"})
			return
		}
		result, err := s.Copilot.Chat(r.Context(), c, body.Message)
		if err != nil {
			write(w, 500, map[string]string{"error": "falha no copiloto"})
			return
		}
		write(w, 200, result)
	})
	for _, action := range []string{"confirm", "reject"} {
		action := action
		mux.HandleFunc("POST /v1/actions/{id}/"+action, func(w http.ResponseWriter, r *http.Request) {
			c := caller(r)
			if c.UserID == "" {
				write(w, 401, map[string]string{"error": "identidade obrigatória"})
				return
			}
			var result tools.Result
			var err error
			if action == "confirm" {
				result, err = s.Registry.Confirm(c, r.PathValue("id"))
			} else {
				result, err = s.Registry.Reject(c, r.PathValue("id"))
			}
			if err != nil {
				status := 400
				if errors.Is(err, tools.ErrForbidden) {
					status = 403
				} else if errors.Is(err, tools.ErrNotFound) {
					status = 404
				}
				write(w, status, map[string]string{"error": err.Error()})
				return
			}
			write(w, 200, result)
		})
	}
	mux.HandleFunc("GET /v1/audit", func(w http.ResponseWriter, r *http.Request) {
		c := caller(r)
		if c.UserID == "" || c.Role != "supervisor" {
			write(w, 403, map[string]string{"error": "operação não autorizada"})
			return
		}
		write(w, 200, s.Registry.Audit())
	})
	return mux
}
