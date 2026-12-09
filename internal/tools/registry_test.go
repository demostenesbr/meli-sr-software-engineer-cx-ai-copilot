package tools

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"cxcopilot/internal/domain"
)

func TestConfirmationLifecycle(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := domain.NewStore()
	r := NewRegistry(s, func() time.Time { return now })
	alice := Caller{UserID: "alice", Role: "agent"}
	propose := func(amount string) Result {
		t.Helper()
		result, err := r.Call(alice, "refund_order", json.RawMessage(`{"order_id":"ORD-100","amount_cents":`+amount+`}`))
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	p := propose("10000")
	order, _ := s.Order("ORD-100")
	if order.RefundedCents != 0 {
		t.Fatal("proposal changed order")
	}
	if _, err := r.Confirm(Caller{UserID: "bob"}, p.Pending.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("wrong user: %v", err)
	}
	if _, err := r.Confirm(alice, p.Pending.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Confirm(alice, p.Pending.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("replay: %v", err)
	}
	order, _ = s.Order("ORD-100")
	if order.RefundedCents != 10000 {
		t.Fatalf("refund = %d", order.RefundedCents)
	}
	p = propose("100")
	if _, err := r.Reject(alice, p.Pending.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Confirm(alice, p.Pending.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	p = propose("100")
	now = now.Add(10 * time.Minute)
	if _, err := r.Confirm(alice, p.Pending.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range r.Audit() {
		seen[e.Type] = true
	}
	for _, kind := range []string{"proposed", "confirm_failed", "confirmed", "executed", "rejected"} {
		if !seen[kind] {
			t.Errorf("missing event %s", kind)
		}
	}
}

func TestAuthorizationAndInvalidArguments(t *testing.T) {
	r := NewRegistry(domain.NewStore(), nil)
	agent := Caller{UserID: "a", Role: "unknown"}
	raw := json.RawMessage(`{"order_id":"ORD-100","amount_cents":50001}`)
	if _, err := r.Call(agent, "refund_order", raw); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	supervisor := Caller{UserID: "a", Role: "supervisor"}
	p, err := r.Call(supervisor, "refund_order", raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Confirm(agent, p.Pending.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("role not rechecked: %v", err)
	}
	for _, input := range []string{`{"order_id":"ORD-100","extra":1}`, `null`, `{}`, `{"order_id":"ORD-100"} {}`} {
		if _, err := r.Call(agent, "get_order", json.RawMessage(input)); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
	if r.Audit()[0].Type != "denied" {
		t.Fatal("missing denial")
	}
}

func TestExcessRefundAndConcurrentConfirmation(t *testing.T) {
	r := NewRegistry(domain.NewStore(), nil)
	c := Caller{UserID: "a"}
	p, err := r.Call(c, "refund_order", json.RawMessage(`{"order_id":"ORD-200","amount_cents":30000}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Confirm(c, p.Pending.ID); err == nil {
		t.Fatal("excess refund succeeded")
	}
	p, err = r.Call(c, "refund_order", json.RawMessage(`{"order_id":"ORD-200","amount_cents":10000}`))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := r.Confirm(c, p.Pending.ID); results <- err }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("successes: %d", success)
	}
}
