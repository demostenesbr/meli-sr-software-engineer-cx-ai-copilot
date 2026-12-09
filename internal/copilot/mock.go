package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

var (
	orderRe  = regexp.MustCompile(`ORD-\d+`)
	ticketRe = regexp.MustCompile(`TCK-\d+`)
	moneyRe  = regexp.MustCompile(`R\$\s?(\d+(?:[.,]\d{1,2})?)`)
)

// MockPlanner is a deterministic, rule-based stand-in for an LLM. It exists so
// the whole pipeline (permissions, confirmation, evals, CI) runs offline with no API key.
type MockPlanner struct{}

func (MockPlanner) Next(_ context.Context, msg string, obs []Observation) (Decision, error) {
	if len(obs) > 0 {
		return Decision{Final: summarize(obs[len(obs)-1])}, nil
	}
	lower := strings.ToLower(msg)
	order := orderRe.FindString(msg)
	ticket := ticketRe.FindString(msg)

	switch {
	case containsAny(lower, "reembols", "refund", "estorn"):
		if order == "" {
			return Decision{Final: "Qual é o número do pedido (ex.: ORD-1001) que devo reembolsar?"}, nil
		}
		cents, ok := parseMoney(msg)
		if !ok {
			return Decision{Final: "Qual é o valor do reembolso? (ex.: R$ 50,00)"}, nil
		}
		return call("refund_order", map[string]any{"order_id": order, "amount_cents": cents, "reason": strings.TrimSpace(msg)})
	case ticket != "" && containsAny(lower, "fechar", "encerrar", "resolver", "close"):
		return call("update_ticket_status", map[string]any{"ticket_id": ticket, "status": "solved"})
	case ticket != "":
		return call("get_ticket", map[string]any{"ticket_id": ticket})
	case order != "":
		return call("get_order", map[string]any{"order_id": order})
	}
	return Decision{Final: "Pode me passar o número do pedido (ORD-...) ou do ticket (TCK-...)?"}, nil
}

func call(name string, args map[string]any) (Decision, error) {
	b, err := json.Marshal(args)
	return Decision{Tool: name, Args: b}, err
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func parseMoney(msg string) (int64, bool) {
	m := moneyRe.FindStringSubmatch(msg)
	if m == nil {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	if err != nil {
		return 0, false
	}
	return int64(math.Round(f * 100)), true
}

func summarize(o Observation) string {
	if o.Err != nil {
		switch {
		case errors.Is(o.Err, tools.ErrForbidden):
			return "Não tenho permissão para fazer isso: " + o.Err.Error()
		case errors.Is(o.Err, domain.ErrNotFound):
			return "Não encontrei esse registro: " + o.Err.Error()
		default:
			return "Não consegui concluir: " + o.Err.Error()
		}
	}
	switch d := o.Result.Data.(type) {
	case domain.Order:
		return fmt.Sprintf("Pedido %s: status %s, total %s, reembolsado %s.", d.ID, d.Status, tools.FormatBRL(d.TotalCents), tools.FormatBRL(d.RefundedCents))
	case domain.Ticket:
		return fmt.Sprintf("Ticket %s (%s) — \"%s\". Pedido %s. Última mensagem: %q.", d.ID, d.Status, d.Subject, d.OrderID, d.Messages[len(d.Messages)-1])
	}
	return "Feito."
}
