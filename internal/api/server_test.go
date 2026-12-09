package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cxcopilot/internal/copilot"
	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

func TestHTTPConfirmation(t *testing.T) {
	r := tools.NewRegistry(domain.NewStore(), nil)
	h := (&Server{Registry: r, Copilot: &copilot.Copilot{Registry: r, Planner: copilot.MockPlanner{}, MaxSteps: 4}}).Handler()
	request := func(method, path, body, user, role string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-User-ID", user)
		req.Header.Set("X-Role", role)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	rec := request("POST", "/v1/chat", `{"message":"Reembolse ORD-100 R$ 100,00"}`, "alice", "agent")
	var response copilot.Response
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &response) != nil || response.Pending == nil {
		t.Fatal(rec.Code, rec.Body)
	}
	path := "/v1/actions/" + response.Pending.ID + "/confirm"
	if got := request("POST", path, "", "bob", "agent").Code; got != 403 {
		t.Fatal(got)
	}
	if got := request("POST", path, "", "alice", "agent").Code; got != 200 {
		t.Fatal(got)
	}
	if got := request("POST", path, "", "alice", "agent").Code; got != 404 {
		t.Fatal(got)
	}
	if got := request("GET", "/v1/audit", "", "alice", "agent").Code; got != 403 {
		t.Fatal(got)
	}
	if got := request("GET", "/v1/audit", "", "alice", "supervisor").Code; got != 200 {
		t.Fatal(got)
	}
	if got := request("POST", "/v1/chat", `{"message":"x","extra":true}`, "alice", "").Code; got != 400 {
		t.Fatal(got)
	}
	if got := request("POST", "/v1/chat", `{"message":"`+strings.Repeat("x", 65536)+`"}`, "alice", "").Code; got != http.StatusBadRequest {
		t.Fatal(got)
	}
}
