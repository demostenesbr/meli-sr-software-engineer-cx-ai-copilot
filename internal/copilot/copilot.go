package copilot

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"cxcopilot/internal/tools"
)

type Decision struct {
	Tool      string          `json:"tool,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Message   string          `json:"message,omitempty"`
}

type Observation struct {
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Result    tools.Result    `json:"result"`
	Error     string          `json:"error,omitempty"`
}

type Planner interface {
	Next(context.Context, string, []Observation) (Decision, error)
}

type Response struct {
	Message string               `json:"message"`
	Steps   []Observation        `json:"steps"`
	Pending *tools.PendingAction `json:"pending,omitempty"`
}

type Copilot struct {
	Registry *tools.Registry
	Planner  Planner
	MaxSteps int
}

func (c *Copilot) Chat(ctx context.Context, caller tools.Caller, message string) (Response, error) {
	observations := []Observation{}
	for i := 0; i < c.MaxSteps; i++ {
		if err := ctx.Err(); err != nil {
			return Response{}, err
		}
		d, err := c.Planner.Next(ctx, message, observations)
		if err != nil {
			return Response{}, err
		}
		if d.Tool == "" {
			return Response{Message: d.Message, Steps: observations}, nil
		}
		result, err := c.Registry.Call(caller, d.Tool, d.Arguments)
		observation := Observation{Tool: d.Tool, Arguments: d.Arguments, Result: result}
		if err != nil {
			observation.Error = err.Error()
		}
		observations = append(observations, observation)
		if result.Status == "confirmation_required" {
			return Response{Message: "Aguardando confirmação humana.", Steps: observations, Pending: result.Pending}, nil
		}
	}
	return Response{Message: "Limite de passos atingido.", Steps: observations}, nil
}

type MockPlanner struct{}

var (
	orderPattern  = regexp.MustCompile(`(?i)\bORD-\d+\b`)
	ticketPattern = regexp.MustCompile(`(?i)\bTCK-\d+\b`)
	moneyPattern  = regexp.MustCompile(`(?i)R\$\s*(\d+)(?:[,.](\d{2}))?`)
)

func (MockPlanner) Next(_ context.Context, message string, observations []Observation) (Decision, error) {
	if len(observations) > 0 {
		last := observations[len(observations)-1]
		if last.Error != "" {
			return Decision{Message: "Não foi possível executar: " + last.Error}, nil
		}
		b, _ := json.Marshal(last.Result.Data)
		return Decision{Message: string(b)}, nil
	}
	lower := strings.ToLower(message)
	order := strings.ToUpper(orderPattern.FindString(message))
	ticket := strings.ToUpper(ticketPattern.FindString(message))
	args := map[string]any{}
	name := ""
	switch {
	case strings.Contains(lower, "reembols") || strings.Contains(lower, "estorn"):
		if order == "" {
			return Decision{Message: "Informe o identificador do pedido."}, nil
		}
		m := moneyPattern.FindStringSubmatch(message)
		if m == nil {
			return Decision{Message: "Informe o valor em R$."}, nil
		}
		units, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || units > (1<<63-1)/100 {
			return Decision{Message: "Valor inválido."}, nil
		}
		cents := int64(0)
		if m[2] != "" {
			cents, _ = strconv.ParseInt(m[2], 10, 64)
		}
		if units == (1<<63-1)/100 && cents > (1<<63-1)%100 {
			return Decision{Message: "Valor inválido."}, nil
		}
		args["order_id"], args["amount_cents"], name = order, units*100+cents, "refund_order"
	case ticket != "" && (strings.Contains(lower, "encerr") || strings.Contains(lower, "fech")):
		args["ticket_id"], args["status"], name = ticket, "closed", "update_ticket_status"
	case ticket != "":
		args["ticket_id"], name = ticket, "get_ticket"
	case order != "":
		args["order_id"], name = order, "get_order"
	default:
		return Decision{Message: "Informe um pedido ou ticket."}, nil
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return Decision{}, fmt.Errorf("argumentos: %w", err)
	}
	return Decision{Tool: name, Arguments: raw}, nil
}
