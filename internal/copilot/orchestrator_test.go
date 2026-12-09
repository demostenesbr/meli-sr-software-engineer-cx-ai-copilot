package copilot_test

import (
	"context"
	"strings"
	"testing"

	"cxcopilot/internal/copilot"
	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

func newOrch() (*copilot.Orchestrator, *domain.Store) {
	store := domain.NewSeeded()
	return &copilot.Orchestrator{Planner: copilot.MockPlanner{}, Registry: tools.NewDefault(store)}, store
}

var agent = tools.Caller{UserID: "u1", Role: tools.RoleAgent}

func TestRefundStopsAtConfirmation(t *testing.T) {
	orch, store := newOrch()
	reply, err := orch.Run(context.Background(), agent, "Reembolsar R$ 50,00 do pedido ORD-1001")
	if err != nil {
		t.Fatal(err)
	}
	if reply.Pending == nil || reply.Pending.Tool != "refund_order" {
		t.Fatalf("expected pending refund, got %+v", reply)
	}
	if o, _ := store.GetOrder("ORD-1001"); o.RefundedCents != 0 {
		t.Fatal("copilot must not execute a sensitive action on its own")
	}
	if !strings.Contains(reply.Pending.Summary, "R$ 50,00") {
		t.Errorf("summary should show amount, got %q", reply.Pending.Summary)
	}
}

func TestReadFlowReturnsAnswer(t *testing.T) {
	orch, _ := newOrch()
	reply, err := orch.Run(context.Background(), agent, "status do ORD-1002?")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply.Text, "shipped") || len(reply.Steps) != 1 {
		t.Fatalf("unexpected reply: %+v", reply)
	}
}

func TestToolErrorIsSurfacedNotCrashed(t *testing.T) {
	orch, _ := newOrch()
	reply, err := orch.Run(context.Background(), agent, "Reembolsar R$ 900,00 do pedido ORD-1001")
	if err != nil {
		t.Fatal(err)
	}
	if reply.Pending != nil || reply.Steps[0].Status != "error" {
		t.Fatalf("over-limit refund must be denied: %+v", reply)
	}
}

func TestMoneyParsing(t *testing.T) {
	orch, _ := newOrch()
	for msg, want := range map[string]string{
		"reembolsa R$ 12,34 em ORD-1001": "R$ 12,34",
		"reembolsa R$12 em ORD-1001":     "R$ 12,00",
		"refund R$ 7.5 for ORD-1001":     "R$ 7,50",
	} {
		reply, err := orch.Run(context.Background(), agent, msg)
		if err != nil || reply.Pending == nil || !strings.Contains(reply.Pending.Summary, want) {
			t.Errorf("%q: want %s in summary, got %+v (err %v)", msg, want, reply, err)
		}
	}
}
