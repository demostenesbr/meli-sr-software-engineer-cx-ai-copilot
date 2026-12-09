package copilot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

func TestLLMPlannerToolCalling(t *testing.T) {
	r := tools.NewRegistry(domain.NewStore(), nil)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls++
		var body struct {
			Messages []json.RawMessage `json:"messages"`
			Tools    []json.RawMessage `json:"tools"`
		}
		if req.Header.Get("Authorization") != "Bearer "+"test-key" {
			t.Error("invalid authorization header")
		}
		if json.NewDecoder(req.Body).Decode(&body) != nil {
			t.Error("invalid request")
		}
		if len(body.Tools) != len(r.List()) || len(body.Messages) == 0 || !strings.Contains(string(body.Messages[0]), "não confiável") {
			t.Error("missing registry schemas or system prompt")
		}
		if calls == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"tool_calls":[{"function":{"name":"get_ticket","arguments":"{\"ticket_id\":\"TCK-100\"}"}}]}}]}`))
		} else {
			if len(body.Messages) != 4 || !strings.Contains(string(body.Messages[3]), "TCK-100") {
				t.Error("missing observation")
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Ticket consultado"}}]}`))
		}
	}))
	defer server.Close()
	p := &LLMPlanner{Registry: r, Key: "test-key", Model: "test", Client: server.Client(), endpoint: server.URL}
	result, err := (&Copilot{Registry: r, Planner: p, MaxSteps: 3}).Chat(context.Background(), tools.Caller{UserID: "a"}, "Consulte o ticket")
	if err != nil || calls != 2 || result.Message != "Ticket consultado" || len(result.Steps) != 1 {
		t.Fatalf("%+v %d %v", result, calls, err)
	}
}

func TestPlannerConfiguration(t *testing.T) {
	r := tools.NewRegistry(domain.NewStore(), nil)
	t.Setenv("OPENAI_API_KEY", "")
	p, err := PlannerFromEnv(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(MockPlanner); !ok {
		t.Fatal("expected mock")
	}
	t.Setenv("OPENAI_API_KEY", "test-key")
	t.Setenv("LLM_PROVIDER", "unknown")
	if _, err := PlannerFromEnv(r); err == nil {
		t.Fatal("unknown provider accepted")
	}
}
