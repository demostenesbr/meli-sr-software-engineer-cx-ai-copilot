package domain

import (
	"errors"
	"sync"
)

var ErrNotFound = errors.New("não encontrado")

type Order struct {
	ID            string `json:"id"`
	TotalCents    int64  `json:"total_cents"`
	RefundedCents int64  `json:"refunded_cents"`
}

type Ticket struct {
	ID      string `json:"id"`
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
	Subject string `json:"subject"`
}

type Store struct {
	mu      sync.Mutex
	orders  map[string]Order
	tickets map[string]Ticket
}

func NewStore() *Store {
	return &Store{
		orders: map[string]Order{
			"ORD-100": {ID: "ORD-100", TotalCents: 100000},
			"ORD-200": {ID: "ORD-200", TotalCents: 20000},
		},
		tickets: map[string]Ticket{
			"TCK-100": {ID: "TCK-100", OrderID: "ORD-100", Status: "open", Subject: "Entrega fictícia"},
		},
	}
}

func (s *Store) Order(id string) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return v, nil
}

func (s *Store) Ticket(id string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.tickets[id]
	if !ok {
		return Ticket{}, ErrNotFound
	}
	return v, nil
}

func (s *Store) UpdateTicket(id, status string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.tickets[id]
	if !ok {
		return Ticket{}, ErrNotFound
	}
	if status != "open" && status != "closed" {
		return Ticket{}, errors.New("status inválido")
	}
	v.Status = status
	s.tickets[id] = v
	return v, nil
}

func (s *Store) Refund(id string, cents int64) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	if cents <= 0 || cents > v.TotalCents-v.RefundedCents {
		return Order{}, errors.New("valor de reembolso inválido ou excedente")
	}
	v.RefundedCents += cents
	s.orders[id] = v
	return v, nil
}
