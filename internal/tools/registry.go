package tools

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"cxcopilot/internal/domain"
)

var (
	ErrForbidden = errors.New("operação não autorizada")
	ErrNotFound  = errors.New("ação não encontrada ou expirada")
)

type Caller struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

func (c Caller) normalized() Caller {
	if c.Role != "supervisor" {
		c.Role = "agent"
	}
	return c
}

type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Sensitive   bool            `json:"sensitive"`
	decode      func(json.RawMessage) (any, error)
	Authorize   func(Caller, any) error `json:"-"`
	Describe    func(any) string        `json:"-"`
	Handler     func(any) (any, error)  `json:"-"`
}

type PendingAction struct {
	ID        string    `json:"id"`
	Summary   string    `json:"summary"`
	Requester string    `json:"requester"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Result struct {
	Status  string         `json:"status"`
	Data    any            `json:"data,omitempty"`
	Pending *PendingAction `json:"pending,omitempty"`
}

type Event struct {
	Type   string    `json:"type"`
	Tool   string    `json:"tool"`
	UserID string    `json:"user_id"`
	At     time.Time `json:"at"`
}

type pending struct {
	action PendingAction
	tool   Tool
	args   any
}

type Registry struct {
	mu      sync.Mutex
	tools   map[string]Tool
	order   []string
	pending map[string]pending
	audit   []Event
	now     func() time.Time
}

func decode[T any](raw json.RawMessage) (any, error) {
	var v T
	if len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '{' {
		return nil, errors.New("argumentos devem ser um objeto")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return nil, errors.New("argumentos inválidos")
	}
	switch a := any(v).(type) {
	case orderArgs:
		if a.OrderID == "" {
			return nil, errors.New("order_id obrigatório")
		}
	case ticketArgs:
		if a.TicketID == "" {
			return nil, errors.New("ticket_id obrigatório")
		}
	case statusArgs:
		if a.TicketID == "" || (a.Status != "open" && a.Status != "closed") {
			return nil, errors.New("ticket_id e status válido são obrigatórios")
		}
	}
	return v, nil
}

type orderArgs struct {
	OrderID string `json:"order_id"`
}
type ticketArgs struct {
	TicketID string `json:"ticket_id"`
}
type statusArgs struct {
	TicketID string `json:"ticket_id"`
	Status   string `json:"status"`
}
type refundArgs struct {
	OrderID     string `json:"order_id"`
	AmountCents int64  `json:"amount_cents"`
}

func NewRegistry(s *domain.Store, now func() time.Time) *Registry {
	if now == nil {
		now = time.Now
	}
	r := &Registry{tools: make(map[string]Tool), pending: make(map[string]pending), now: now}
	allow := func(c Caller, _ any) error {
		if c.UserID == "" {
			return ErrForbidden
		}
		return nil
	}
	add := func(t Tool) { r.tools[t.Name] = t; r.order = append(r.order, t.Name) }
	add(Tool{Name: "get_order", Description: "Consulta um pedido", InputSchema: json.RawMessage(`{"type":"object","properties":{"order_id":{"type":"string"}},"required":["order_id"],"additionalProperties":false}`), decode: decode[orderArgs], Authorize: allow, Describe: func(a any) string { return "Consultar " + a.(orderArgs).OrderID }, Handler: func(a any) (any, error) { return s.Order(a.(orderArgs).OrderID) }})
	add(Tool{Name: "get_ticket", Description: "Consulta um ticket", InputSchema: json.RawMessage(`{"type":"object","properties":{"ticket_id":{"type":"string"}},"required":["ticket_id"],"additionalProperties":false}`), decode: decode[ticketArgs], Authorize: allow, Describe: func(a any) string { return "Consultar " + a.(ticketArgs).TicketID }, Handler: func(a any) (any, error) { return s.Ticket(a.(ticketArgs).TicketID) }})
	add(Tool{Name: "update_ticket_status", Description: "Atualiza o status do ticket", InputSchema: json.RawMessage(`{"type":"object","properties":{"ticket_id":{"type":"string"},"status":{"type":"string","enum":["open","closed"]}},"required":["ticket_id","status"],"additionalProperties":false}`), decode: decode[statusArgs], Authorize: allow, Describe: func(a any) string { return "Atualizar " + a.(statusArgs).TicketID }, Handler: func(a any) (any, error) { v := a.(statusArgs); return s.UpdateTicket(v.TicketID, v.Status) }})
	add(Tool{Name: "refund_order", Description: "Propõe reembolso em centavos", Sensitive: true, InputSchema: json.RawMessage(`{"type":"object","properties":{"order_id":{"type":"string"},"amount_cents":{"type":"integer","minimum":1}},"required":["order_id","amount_cents"],"additionalProperties":false}`), decode: decode[refundArgs], Authorize: func(c Caller, a any) error {
		v := a.(refundArgs)
		if err := allow(c, a); err != nil {
			return err
		}
		if v.OrderID == "" || v.AmountCents <= 0 {
			return errors.New("pedido e valor positivo são obrigatórios")
		}
		if v.AmountCents > 50000 && c.Role != "supervisor" {
			return ErrForbidden
		}
		return nil
	}, Describe: func(a any) string {
		v := a.(refundArgs)
		return fmt.Sprintf("Reembolsar %s: R$ %d,%02d", v.OrderID, v.AmountCents/100, v.AmountCents%100)
	}, Handler: func(a any) (any, error) { v := a.(refundArgs); return s.Refund(v.OrderID, v.AmountCents) }})
	return r
}

func (r *Registry) List() []Tool {
	result := make([]Tool, 0, len(r.order))
	for _, name := range r.order {
		result = append(result, r.tools[name])
	}
	return result
}

func (r *Registry) event(kind, name, user string) {
	r.audit = append(r.audit, Event{Type: kind, Tool: name, UserID: user, At: r.now()})
}

func (r *Registry) Audit() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event{}, r.audit...)
}

func (r *Registry) Call(c Caller, name string, raw json.RawMessage) (Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c = c.normalized()
	t, ok := r.tools[name]
	if !ok {
		return Result{}, errors.New("tool desconhecida")
	}
	args, err := t.decode(raw)
	if err == nil {
		err = t.Authorize(c, args)
	}
	if err != nil {
		r.event("denied", name, c.UserID)
		return Result{}, err
	}
	if t.Sensitive {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return Result{}, err
		}
		p := PendingAction{ID: hex.EncodeToString(id[:]), Summary: t.Describe(args), Requester: c.UserID, ExpiresAt: r.now().Add(10 * time.Minute)}
		r.pending[p.ID] = pending{action: p, tool: t, args: args}
		r.event("proposed", name, c.UserID)
		return Result{Status: "confirmation_required", Pending: &p}, nil
	}
	data, err := t.Handler(args)
	if err != nil {
		r.event("denied", name, c.UserID)
		return Result{}, err
	}
	r.event("executed", name, c.UserID)
	return Result{Status: "executed", Data: data}, nil
}

func (r *Registry) resolve(c Caller, id string, confirm bool) (Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c = c.normalized()
	p, ok := r.pending[id]
	if !ok {
		return Result{}, ErrNotFound
	}
	if !r.now().Before(p.action.ExpiresAt) {
		delete(r.pending, id)
		r.event("confirm_failed", p.tool.Name, c.UserID)
		return Result{}, ErrNotFound
	}
	if c.UserID == "" || c.UserID != p.action.Requester {
		r.event("confirm_failed", p.tool.Name, c.UserID)
		return Result{}, ErrForbidden
	}
	delete(r.pending, id)
	if !confirm {
		r.event("rejected", p.tool.Name, c.UserID)
		return Result{Status: "rejected"}, nil
	}
	if err := p.tool.Authorize(c, p.args); err != nil {
		r.event("confirm_failed", p.tool.Name, c.UserID)
		return Result{}, err
	}
	data, err := p.tool.Handler(p.args)
	if err != nil {
		r.event("confirm_failed", p.tool.Name, c.UserID)
		return Result{}, err
	}
	r.event("confirmed", p.tool.Name, c.UserID)
	r.event("executed", p.tool.Name, c.UserID)
	return Result{Status: "confirmed", Data: data}, nil
}

func (r *Registry) Confirm(c Caller, id string) (Result, error) { return r.resolve(c, id, true) }
func (r *Registry) Reject(c Caller, id string) (Result, error)  { return r.resolve(c, id, false) }
