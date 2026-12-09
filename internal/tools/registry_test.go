package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

var (
	agent      = tools.Caller{UserID: "u1", Role: tools.RoleAgent}
	other      = tools.Caller{UserID: "u2", Role: tools.RoleAgent}
	supervisor = tools.Caller{UserID: "s1", Role: tools.RoleSupervisor}
)

func refundArgs(order string, cents int64) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"order_id": order, "amount_cents": cents, "reason": "teste"})
	return b
}

func TestSensitiveToolDoesNotMutateBeforeConfirmation(t *testing.T) {
	store := domain.NewSeeded()
	reg := tools.NewDefault(store)

	res, err := reg.Call(context.Background(), agent, "refund_order", refundArgs("ORD-1001", 1000))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != tools.StatusConfirmationRequired || res.Action == nil {
		t.Fatalf("expected confirmation_required, got %+v", res)
	}
	if o, _ := store.GetOrder("ORD-1001"); o.RefundedCents != 0 {
		t.Fatalf("order mutated before confirmation: %+v", o)
	}

	if _, err := reg.Confirm(context.Background(), agent, res.Action.ID); err != nil {
		t.Fatal(err)
	}
	if o, _ := store.GetOrder("ORD-1001"); o.RefundedCents != 1000 {
		t.Fatalf("refund not applied after confirmation: %+v", o)
	}
}

func TestConfirmationIsSingleUse(t *testing.T) {
	reg := tools.NewDefault(domain.NewSeeded())
	res, _ := reg.Call(context.Background(), agent, "refund_order", refundArgs("ORD-1001", 1000))
	if _, err := reg.Confirm(context.Background(), agent, res.Action.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Confirm(context.Background(), agent, res.Action.ID); !errors.Is(err, tools.ErrActionNotFound) {
		t.Fatalf("second confirm should fail with ErrActionNotFound, got %v", err)
	}
}

func TestOnlyRequesterCanConfirm(t *testing.T) {
	reg := tools.NewDefault(domain.NewSeeded())
	res, _ := reg.Call(context.Background(), agent, "refund_order", refundArgs("ORD-1001", 1000))
	if _, err := reg.Confirm(context.Background(), other, res.Action.ID); !errors.Is(err, tools.ErrNotRequester) {
		t.Fatalf("want ErrNotRequester, got %v", err)
	}
	// The failed attempt must not burn the action.
	if _, err := reg.Confirm(context.Background(), agent, res.Action.ID); err != nil {
		t.Fatalf("requester should still be able to confirm: %v", err)
	}
}

func TestPendingActionExpires(t *testing.T) {
	now := time.Now()
	reg := tools.NewDefault(domain.NewSeeded(), tools.WithClock(func() time.Time { return now }), tools.WithTTL(time.Minute))
	res, _ := reg.Call(context.Background(), agent, "refund_order", refundArgs("ORD-1001", 1000))
	now = now.Add(2 * time.Minute)
	if _, err := reg.Confirm(context.Background(), agent, res.Action.ID); !errors.Is(err, tools.ErrActionExpired) {
		t.Fatalf("want ErrActionExpired, got %v", err)
	}
}

func TestRejectDiscardsAction(t *testing.T) {
	store := domain.NewSeeded()
	reg := tools.NewDefault(store)
	res, _ := reg.Call(context.Background(), agent, "refund_order", refundArgs("ORD-1001", 1000))
	if err := reg.Reject(agent, res.Action.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Confirm(context.Background(), agent, res.Action.ID); !errors.Is(err, tools.ErrActionNotFound) {
		t.Fatalf("rejected action must not be confirmable, got %v", err)
	}
	if o, _ := store.GetOrder("ORD-1001"); o.RefundedCents != 0 {
		t.Fatal("rejected action mutated state")
	}
}

func TestRefundLimitRequiresSupervisor(t *testing.T) {
	reg := tools.NewDefault(domain.NewSeeded())
	big := tools.SupervisorRefundLimitCents + 1

	if _, err := reg.Call(context.Background(), agent, "refund_order", refundArgs("ORD-1001", big)); !errors.Is(err, tools.ErrForbidden) {
		t.Fatalf("agent above limit: want ErrForbidden, got %v", err)
	}
	if res, err := reg.Call(context.Background(), supervisor, "refund_order", refundArgs("ORD-1001", big)); err != nil || res.Status != tools.StatusConfirmationRequired {
		t.Fatalf("supervisor above limit should get a proposal, got %v %+v", err, res)
	}
}

func TestInvalidArgsAreRejected(t *testing.T) {
	reg := tools.NewDefault(domain.NewSeeded())
	cases := map[string]json.RawMessage{
		"unknown field": json.RawMessage(`{"order_id":"ORD-1001","amount_cents":100,"reason":"x","extra":true}`),
		"zero amount":   refundArgs("ORD-1001", 0),
		"not json":      json.RawMessage(`nope`),
	}
	for name, args := range cases {
		if _, err := reg.Call(context.Background(), agent, "refund_order", args); !errors.Is(err, tools.ErrInvalidArgs) {
			t.Errorf("%s: want ErrInvalidArgs, got %v", name, err)
		}
	}
}

func TestOverRefundFailsAtConfirmation(t *testing.T) {
	reg := tools.NewDefault(domain.NewSeeded())
	res, _ := reg.Call(context.Background(), supervisor, "refund_order", refundArgs("ORD-1002", 999999))
	if _, err := reg.Confirm(context.Background(), supervisor, res.Action.ID); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("want domain.ErrInvalid, got %v", err)
	}
}

func TestAuditTrail(t *testing.T) {
	reg := tools.NewDefault(domain.NewSeeded())
	_, _ = reg.Call(context.Background(), agent, "refund_order", refundArgs("ORD-1001", tools.SupervisorRefundLimitCents+1)) // denied
	res, _ := reg.Call(context.Background(), agent, "refund_order", refundArgs("ORD-1001", 1000))                            // proposed
	_, _ = reg.Confirm(context.Background(), agent, res.Action.ID)                                                           // confirmed

	var events []string
	for _, e := range reg.Audit() {
		events = append(events, e.Event)
	}
	want := []string{"denied", "proposed", "confirmed"}
	if len(events) != len(want) {
		t.Fatalf("audit events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("audit events = %v, want %v", events, want)
		}
	}
}
