package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cxcopilot/internal/api"
	"cxcopilot/internal/copilot"
	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

func setup() (http.Handler, *domain.Store) {
	store := domain.NewSeeded()
	reg := tools.NewDefault(store)
	s := &api.Server{Orchestrator: &copilot.Orchestrator{Planner: copilot.MockPlanner{}, Registry: reg}, Registry: reg}
	return s.Handler(), store
}

func do(h http.Handler, method, path, user, role, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		req.Header.Set("X-User-ID", user)
	}
	if role != "" {
		req.Header.Set("X-Role", role)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestChatRequiresIdentity(t *testing.T) {
	h, _ := setup()
	if rec := do(h, "POST", "/v1/chat", "", "", `{"message":"oi"}`); rec.Code != 401 {
		t.Fatalf("want 401, got %d", rec.Code)
	}
}

func TestEndToEndRefundWithHumanConfirmation(t *testing.T) {
	h, store := setup()

	rec := do(h, "POST", "/v1/chat", "u1", "agent", `{"message":"Reembolsar R$ 40,00 do pedido ORD-1001"}`)
	if rec.Code != 200 {
		t.Fatalf("chat: %d %s", rec.Code, rec.Body)
	}
	var reply copilot.Reply
	_ = json.Unmarshal(rec.Body.Bytes(), &reply)
	if reply.Pending == nil {
		t.Fatalf("expected pending action: %s", rec.Body)
	}
	id := reply.Pending.ID

	// Another user cannot confirm.
	if rec := do(h, "POST", "/v1/actions/"+id+"/confirm", "u2", "agent", ""); rec.Code != 403 {
		t.Fatalf("other user: want 403, got %d", rec.Code)
	}
	// Requester can.
	if rec := do(h, "POST", "/v1/actions/"+id+"/confirm", "u1", "agent", ""); rec.Code != 200 {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if o, _ := store.GetOrder("ORD-1001"); o.RefundedCents != 4000 {
		t.Fatalf("refund not applied: %+v", o)
	}
	// Replay is rejected.
	if rec := do(h, "POST", "/v1/actions/"+id+"/confirm", "u1", "agent", ""); rec.Code != 404 {
		t.Fatalf("replay: want 404, got %d", rec.Code)
	}
}

func TestRoleHeaderDefaultsToLeastPrivilege(t *testing.T) {
	h, _ := setup()
	rec := do(h, "POST", "/v1/chat", "u1", "root", `{"message":"Reembolsar R$ 900,00 do pedido ORD-1001"}`)
	var reply copilot.Reply
	_ = json.Unmarshal(rec.Body.Bytes(), &reply)
	if reply.Pending != nil || reply.Steps[0].Status != "error" {
		t.Fatalf("unknown role must be treated as agent: %s", rec.Body)
	}
}

func TestAuditIsSupervisorOnly(t *testing.T) {
	h, _ := setup()
	if rec := do(h, "GET", "/v1/audit", "u1", "agent", ""); rec.Code != 403 {
		t.Fatalf("want 403, got %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/audit", "s1", "supervisor", ""); rec.Code != 200 {
		t.Fatalf("want 200, got %d", rec.Code)
	}
}
