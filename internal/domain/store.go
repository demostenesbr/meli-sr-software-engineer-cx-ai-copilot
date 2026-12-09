// Package domain holds the (fake) CRM data the copilot works on.
// It is intentionally an in-memory store: the point of this repo is the
// copilot/tooling layer, not persistence. Swap it behind the same methods
// for Postgres/Redis when needed.
package domain

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid operation")
)

type Order struct {
	ID            string   `json:"id"`
	CustomerID    string   `json:"customer_id"`
	Status        string   `json:"status"`
	TotalCents    int64    `json:"total_cents"`
	RefundedCents int64    `json:"refunded_cents"`
	Items         []string `json:"items"`
}

type Ticket struct {
	ID         string   `json:"id"`
	OrderID    string   `json:"order_id"`
	CustomerID string   `json:"customer_id"`
	Subject    string   `json:"subject"`
	Status     string   `json:"status"` // open | pending | solved
	Messages   []string `json:"messages"`
}

type Store struct {
	mu      sync.Mutex
	orders  map[string]Order
	tickets map[string]Ticket
}

// NewSeeded returns a store with deterministic fictional data (no real customers).
func NewSeeded() *Store {
	return &Store{
		orders: map[string]Order{
			"ORD-1001": {ID: "ORD-1001", CustomerID: "C-1", Status: "delivered", TotalCents: 25000, Items: []string{"Fone Bluetooth"}},
			"ORD-1002": {ID: "ORD-1002", CustomerID: "C-2", Status: "shipped", TotalCents: 8990, Items: []string{"Capa de celular", "Película"}},
		},
		tickets: map[string]Ticket{
			"TCK-2001": {ID: "TCK-2001", OrderID: "ORD-1001", CustomerID: "C-1", Subject: "Produto chegou com defeito", Status: "open",
				Messages: []string{"O fone não liga.", "Já tentei carregar por 3 horas."}},
			"TCK-2002": {ID: "TCK-2002", OrderID: "ORD-1002", CustomerID: "C-2", Subject: "Onde está meu pedido?", Status: "pending",
				Messages: []string{"O rastreio não atualiza há 4 dias."}},
		},
	}
}

func (s *Store) GetOrder(id string) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return Order{}, fmt.Errorf("order %s: %w", id, ErrNotFound)
	}
	o.Items = append([]string(nil), o.Items...)
	return o, nil
}

func (s *Store) GetTicket(id string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tickets[id]
	if !ok {
		return Ticket{}, fmt.Errorf("ticket %s: %w", id, ErrNotFound)
	}
	t.Messages = append([]string(nil), t.Messages...)
	return t, nil
}

// Refund registers a (partial) refund. It never exceeds what is still refundable.
func (s *Store) Refund(orderID string, cents int64) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[orderID]
	if !ok {
		return Order{}, fmt.Errorf("order %s: %w", orderID, ErrNotFound)
	}
	if cents <= 0 {
		return Order{}, fmt.Errorf("amount must be positive: %w", ErrInvalid)
	}
	if cents > o.TotalCents-o.RefundedCents {
		return Order{}, fmt.Errorf("amount exceeds refundable balance: %w", ErrInvalid)
	}
	o.RefundedCents += cents
	s.orders[orderID] = o
	return o, nil
}

func (s *Store) SetTicketStatus(id, status string) (Ticket, error) {
	switch status {
	case "open", "pending", "solved":
	default:
		return Ticket{}, fmt.Errorf("status %q: %w", status, ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tickets[id]
	if !ok {
		return Ticket{}, fmt.Errorf("ticket %s: %w", id, ErrNotFound)
	}
	t.Status = status
	s.tickets[id] = t
	return t, nil
}
