package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"cxcopilot/internal/domain"
	"cxcopilot/internal/mcp"
	"cxcopilot/internal/tools"
)

func run(t *testing.T, role tools.Role, lines ...string) []map[string]any {
	t.Helper()
	s := &mcp.Server{
		Registry: tools.NewDefault(domain.NewSeeded()),
		Caller:   tools.Caller{UserID: "u1", Role: role},
		Name:     "test", Version: "0",
	}
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var resps []map[string]any
	dec := json.NewDecoder(&out)
	for dec.More() {
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			t.Fatal(err)
		}
		resps = append(resps, m)
	}
	return resps
}

func toolText(t *testing.T, resp map[string]any) (string, bool) {
	t.Helper()
	res := resp["result"].(map[string]any)
	content := res["content"].([]any)[0].(map[string]any)
	return content["text"].(string), res["isError"].(bool)
}

func TestInitializeAndList(t *testing.T) {
	resps := run(t, tools.RoleAgent,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`, // notification: no reply
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	)
	if len(resps) != 2 {
		t.Fatalf("want 2 responses (notification gets none), got %d", len(resps))
	}
	list := resps[1]["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, it := range list {
		names[it.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"get_order", "get_ticket", "update_ticket_status", "refund_order"} {
		if !names[want] {
			t.Errorf("tool %s not listed", want)
		}
	}
	if names["confirm_action"] {
		t.Error("confirmation must never be exposed as an MCP tool")
	}
}

func TestToolCallReadAndSensitive(t *testing.T) {
	resps := run(t, tools.RoleAgent,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_order","arguments":{"order_id":"ORD-1001"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"refund_order","arguments":{"order_id":"ORD-1001","amount_cents":1000,"reason":"x"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"refund_order","arguments":{"order_id":"ORD-1001","amount_cents":99999,"reason":"x"}}}`,
	)
	if txt, isErr := toolText(t, resps[0]); isErr || !strings.Contains(txt, "ORD-1001") {
		t.Errorf("get_order: %v %s", isErr, txt)
	}
	if txt, isErr := toolText(t, resps[1]); isErr || !strings.Contains(txt, "confirmation_required") {
		t.Errorf("refund should require confirmation: %v %s", isErr, txt)
	}
	if txt, isErr := toolText(t, resps[2]); !isErr || !strings.Contains(txt, "forbidden") {
		t.Errorf("agent over limit should be forbidden: %v %s", isErr, txt)
	}
}

func TestProtocolErrors(t *testing.T) {
	resps := run(t, tools.RoleAgent,
		`{"jsonrpc":"2.0","id":1,"method":"nope"}`,
		`not json`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{}}`,
	)
	codes := []float64{-32601, -32700, -32602}
	for i, want := range codes {
		got := resps[i]["error"].(map[string]any)["code"].(float64)
		if got != want {
			t.Errorf("resp %d: code %v, want %v", i, got, want)
		}
	}
}
