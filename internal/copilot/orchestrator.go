// Package copilot runs the agent loop: a Planner decides the next tool call,
// the Registry executes it under the caller's permissions, and the loop stops
// as soon as a sensitive action needs human confirmation.
package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"cxcopilot/internal/tools"
)

// Decision is either a tool call or a final answer.
type Decision struct {
	Tool  string          `json:"tool,omitempty"`
	Args  json.RawMessage `json:"args,omitempty"`
	Final string          `json:"final,omitempty"`
}

type Observation struct {
	Tool   string
	Result *tools.Result
	Err    error
}

// Planner is the seam where an LLM plugs in (tool calling). MockPlanner is a
// deterministic implementation used for tests and the eval harness.
type Planner interface {
	Next(ctx context.Context, message string, obs []Observation) (Decision, error)
}

type Step struct {
	Tool   string          `json:"tool"`
	Args   json.RawMessage `json:"args,omitempty"`
	Status string          `json:"status"` // ok | confirmation_required | error
	Error  string          `json:"error,omitempty"`
}

type Reply struct {
	Text    string               `json:"text"`
	Steps   []Step               `json:"steps"`
	Pending *tools.PendingAction `json:"pending_action,omitempty"`
}

type Orchestrator struct {
	Planner  Planner
	Registry *tools.Registry
	MaxSteps int
}

func (o *Orchestrator) Run(ctx context.Context, caller tools.Caller, message string) (*Reply, error) {
	max := o.MaxSteps
	if max <= 0 {
		max = 5
	}
	reply := &Reply{}
	var obs []Observation
	for i := 0; i < max; i++ {
		d, err := o.Planner.Next(ctx, message, obs)
		if err != nil {
			return nil, fmt.Errorf("planner: %w", err)
		}
		if d.Tool == "" {
			reply.Text = d.Final
			return reply, nil
		}
		res, err := o.Registry.Call(ctx, caller, d.Tool, d.Args)
		step := Step{Tool: d.Tool, Args: d.Args}
		switch {
		case err != nil:
			step.Status, step.Error = "error", err.Error()
		default:
			step.Status = string(res.Status)
		}
		reply.Steps = append(reply.Steps, step)
		obs = append(obs, Observation{Tool: d.Tool, Result: res, Err: err})

		if err == nil && res.Status == tools.StatusConfirmationRequired {
			// Stop: the human decides. The planner never sees past this point.
			reply.Pending = res.Action
			reply.Text = fmt.Sprintf("Ação proposta, aguardando sua confirmação: %s (id %s).", res.Action.Summary, res.Action.ID)
			return reply, nil
		}
	}
	return reply, errors.New("max steps reached without a final answer")
}
