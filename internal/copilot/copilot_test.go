package copilot

import (
	"context"
	"encoding/json"
	"testing"

	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

type repeatedPlanner struct{ calls int }

func (p *repeatedPlanner) Next(_ context.Context, _ string, _ []Observation) (Decision, error) {
	p.calls++
	return Decision{Tool: "refund_order", Arguments: json.RawMessage(`{"order_id":"ORD-100","amount_cents":100}`)}, nil
}

func TestStopsAtConfirmation(t *testing.T) {
	r := tools.NewRegistry(domain.NewStore(), nil)
	p := &repeatedPlanner{}
	c := Copilot{Registry: r, Planner: p, MaxSteps: 5}
	result, err := c.Chat(context.Background(), tools.Caller{UserID: "a"}, "x")
	if err != nil || result.Pending == nil || p.calls != 1 || len(result.Steps) != 1 {
		t.Fatalf("%+v %d %v", result, p.calls, err)
	}
}
