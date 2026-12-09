package mcp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

func TestProtocol(t *testing.T) {
	s := Server{Registry: tools.NewRegistry(domain.NewStore(), nil), Caller: tools.Caller{UserID: "alice"}}
	for _, tc := range []struct{ input, want string }{
		{`{`, `-32700`},
		{`{"jsonrpc":"2.0","id":1,"method":"missing"}`, `-32601`},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{}}`, `-32602`},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_order","arguments":{"bad":1}}}`, `"isError":true`},
		{`{"jsonrpc":"2.0","id":1,"method":"initialize"}`, `"protocolVersion"`},
		{`{"jsonrpc":"2.0","id":1,"method":"ping"}`, `"result":{}`},
	} {
		b, err := json.Marshal(s.Handle([]byte(tc.input)))
		if err != nil || !strings.Contains(string(b), tc.want) {
			t.Errorf("%s: %s (%v)", tc.input, b, err)
		}
	}
	b, _ := json.Marshal(s.Handle([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)))
	if strings.Contains(string(b), "confirm_action") || !strings.Contains(string(b), "refund_order") {
		t.Fatal(string(b))
	}
	var out bytes.Buffer
	if err := s.Serve(strings.NewReader("{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"), &out); err != nil || out.Len() != 0 {
		t.Fatalf("notification: %q %v", out.String(), err)
	}
}
