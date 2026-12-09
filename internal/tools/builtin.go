package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"cxcopilot/internal/domain"
)

// SupervisorRefundLimitCents: refunds above this amount need the supervisor role.
const SupervisorRefundLimitCents int64 = 50000

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, fmt.Errorf("%w: %v", ErrInvalidArgs, err)
	}
	return v, nil
}

type orderArgs struct {
	OrderID string `json:"order_id"`
}
type ticketArgs struct {
	TicketID string `json:"ticket_id"`
}
type refundArgs struct {
	OrderID     string `json:"order_id"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}
type ticketStatusArgs struct {
	TicketID string `json:"ticket_id"`
	Status   string `json:"status"`
}

func obj(props map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

// NewDefault wires the CRM tools. These are the same tools exposed over MCP
// and used by the in-process copilot orchestrator.
func NewDefault(store *domain.Store, opts ...Option) *Registry {
	r := NewRegistry(opts...)

	r.Register(Tool{
		Name:        "get_order",
		Description: "Consulta um pedido pelo ID (ex.: ORD-1001). Somente leitura.",
		InputSchema: obj(map[string]any{"order_id": str("ID do pedido")}, "order_id"),
		Handler: func(_ context.Context, raw json.RawMessage) (any, error) {
			a, err := decode[orderArgs](raw)
			if err != nil {
				return nil, err
			}
			return store.GetOrder(a.OrderID)
		},
	})

	r.Register(Tool{
		Name:        "get_ticket",
		Description: "Consulta um ticket de atendimento pelo ID (ex.: TCK-2001), incluindo mensagens. Somente leitura.",
		InputSchema: obj(map[string]any{"ticket_id": str("ID do ticket")}, "ticket_id"),
		Handler: func(_ context.Context, raw json.RawMessage) (any, error) {
			a, err := decode[ticketArgs](raw)
			if err != nil {
				return nil, err
			}
			return store.GetTicket(a.TicketID)
		},
	})

	r.Register(Tool{
		Name:        "update_ticket_status",
		Description: "Altera o status de um ticket (open, pending, solved). Reversível, não exige confirmação.",
		InputSchema: obj(map[string]any{
			"ticket_id": str("ID do ticket"),
			"status":    map[string]any{"type": "string", "enum": []string{"open", "pending", "solved"}},
		}, "ticket_id", "status"),
		Handler: func(_ context.Context, raw json.RawMessage) (any, error) {
			a, err := decode[ticketStatusArgs](raw)
			if err != nil {
				return nil, err
			}
			return store.SetTicketStatus(a.TicketID, a.Status)
		},
	})

	r.Register(Tool{
		Name:        "refund_order",
		Description: "SENSÍVEL: propõe um reembolso (parcial ou total). Não executa: retorna uma ação pendente que um humano precisa confirmar fora do modelo.",
		InputSchema: obj(map[string]any{
			"order_id":     str("ID do pedido"),
			"amount_cents": map[string]any{"type": "integer", "minimum": 1, "description": "Valor em centavos"},
			"reason":       str("Motivo do reembolso"),
		}, "order_id", "amount_cents", "reason"),
		Sensitive: true,
		Authorize: func(c Caller, raw json.RawMessage) error {
			a, err := decode[refundArgs](raw)
			if err != nil {
				return err
			}
			if a.OrderID == "" || a.AmountCents <= 0 {
				return fmt.Errorf("%w: order_id and a positive amount_cents are required", ErrInvalidArgs)
			}
			if a.AmountCents > SupervisorRefundLimitCents && c.Role != RoleSupervisor {
				return fmt.Errorf("%w: refunds above %s require the supervisor role", ErrForbidden, FormatBRL(SupervisorRefundLimitCents))
			}
			return nil
		},
		Describe: func(raw json.RawMessage) string {
			a, _ := decode[refundArgs](raw)
			return fmt.Sprintf("Reembolsar %s no pedido %s (motivo: %s)", FormatBRL(a.AmountCents), a.OrderID, a.Reason)
		},
		Handler: func(_ context.Context, raw json.RawMessage) (any, error) {
			a, err := decode[refundArgs](raw)
			if err != nil {
				return nil, err
			}
			return store.Refund(a.OrderID, a.AmountCents)
		},
	})

	return r
}

// FormatBRL renders cents as "R$ 250,00".
func FormatBRL(cents int64) string {
	return fmt.Sprintf("R$ %d,%02d", cents/100, cents%100)
}
