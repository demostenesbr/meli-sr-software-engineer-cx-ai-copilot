// Package tools is the single boundary through which the copilot (or any MCP
// client) can act on the CRM. It enforces three things:
//
//  1. Authorization: every call is checked against the caller's role.
//  2. Confirmation: sensitive tools never execute directly. They return a
//     PendingAction that only the requesting human can confirm out-of-band.
//  3. Audit: every proposal, denial, confirmation and rejection is recorded.
package tools

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Role string

const (
	RoleAgent      Role = "agent"
	RoleSupervisor Role = "supervisor"
)

type Caller struct {
	UserID string `json:"user_id"`
	Role   Role   `json:"role"`
}

var (
	ErrUnknownTool    = errors.New("unknown tool")
	ErrForbidden      = errors.New("forbidden")
	ErrInvalidArgs    = errors.New("invalid arguments")
	ErrActionNotFound = errors.New("pending action not found")
	ErrActionExpired  = errors.New("pending action expired")
	ErrNotRequester   = errors.New("only the requesting user can resolve this action")
)

type Tool struct {
	Name        string
	Description string
	InputSchema map[string]any
	// Sensitive tools require explicit human confirmation before running.
	Sensitive bool
	// Authorize is evaluated at proposal time and again at confirmation time.
	Authorize func(c Caller, args json.RawMessage) error
	// Describe renders a human-readable summary shown in the confirmation prompt.
	Describe func(args json.RawMessage) string
	Handler  func(ctx context.Context, args json.RawMessage) (any, error)
}

type ToolInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Sensitive   bool           `json:"sensitive"`
}

type Status string

const (
	StatusOK                   Status = "ok"
	StatusConfirmationRequired Status = "confirmation_required"
)

type PendingAction struct {
	ID          string          `json:"id"`
	Tool        string          `json:"tool"`
	Args        json.RawMessage `json:"args"`
	Summary     string          `json:"summary"`
	RequestedBy string          `json:"requested_by"`
	ExpiresAt   time.Time       `json:"expires_at"`
}

type Result struct {
	Status Status         `json:"status"`
	Data   any            `json:"data,omitempty"`
	Action *PendingAction `json:"action,omitempty"`
}

type AuditEntry struct {
	Time     time.Time `json:"time"`
	Event    string    `json:"event"` // proposed | executed | denied | confirmed | confirm_failed | rejected
	Tool     string    `json:"tool"`
	UserID   string    `json:"user_id"`
	ActionID string    `json:"action_id,omitempty"`
	Detail   string    `json:"detail,omitempty"`
}

type Registry struct {
	mu      sync.Mutex
	tools   map[string]Tool
	names   []string
	pending map[string]*PendingAction
	audit   []AuditEntry
	now     func() time.Time
	ttl     time.Duration
}

type Option func(*Registry)

func WithClock(f func() time.Time) Option { return func(r *Registry) { r.now = f } }
func WithTTL(d time.Duration) Option      { return func(r *Registry) { r.ttl = d } }

func NewRegistry(opts ...Option) *Registry {
	r := &Registry{
		tools:   map[string]Tool{},
		pending: map[string]*PendingAction{},
		now:     time.Now,
		ttl:     10 * time.Minute,
	}
	for _, o := range opts {
		o(r)
	}
	return r
}

func (r *Registry) Register(t Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[t.Name]; !exists {
		r.names = append(r.names, t.Name)
	}
	r.tools[t.Name] = t
}

func (r *Registry) List() []ToolInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]ToolInfo, 0, len(r.names))
	for _, n := range r.names {
		t := r.tools[n]
		out = append(out, ToolInfo{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema, Sensitive: t.Sensitive})
	}
	return out
}

// Call runs a tool on behalf of caller. Sensitive tools only produce a
// PendingAction; nothing is mutated until Confirm succeeds.
func (r *Registry) Call(ctx context.Context, c Caller, name string, args json.RawMessage) (*Result, error) {
	r.mu.Lock()
	t, ok := r.tools[name]
	r.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownTool, name)
	}
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	if t.Authorize != nil {
		if err := t.Authorize(c, args); err != nil {
			r.record("denied", t.Name, c.UserID, "", err.Error())
			return nil, err
		}
	}
	if !t.Sensitive {
		data, err := t.Handler(ctx, args)
		if err != nil {
			return nil, err
		}
		r.record("executed", t.Name, c.UserID, "", "")
		return &Result{Status: StatusOK, Data: data}, nil
	}

	summary := t.Name
	if t.Describe != nil {
		summary = t.Describe(args)
	}
	pa := &PendingAction{
		ID:          newID(),
		Tool:        t.Name,
		Args:        append(json.RawMessage(nil), args...),
		Summary:     summary,
		RequestedBy: c.UserID,
		ExpiresAt:   r.now().Add(r.ttl),
	}
	r.mu.Lock()
	r.pending[pa.ID] = pa
	r.mu.Unlock()
	r.record("proposed", t.Name, c.UserID, pa.ID, summary)
	return &Result{Status: StatusConfirmationRequired, Action: pa}, nil
}

// Confirm executes a pending action. It is single-use, expires, and can only be
// resolved by the user who requested it. It is deliberately NOT exposed as an
// MCP tool, so a model cannot confirm its own proposals.
func (r *Registry) Confirm(ctx context.Context, c Caller, id string) (*Result, error) {
	pa, t, err := r.take(c, id)
	if err != nil {
		return nil, err
	}
	if t.Authorize != nil {
		if err := t.Authorize(c, pa.Args); err != nil {
			r.record("denied", t.Name, c.UserID, id, err.Error())
			return nil, err
		}
	}
	data, err := t.Handler(ctx, pa.Args)
	if err != nil {
		r.record("confirm_failed", t.Name, c.UserID, id, err.Error())
		return nil, err
	}
	r.record("confirmed", t.Name, c.UserID, id, pa.Summary)
	return &Result{Status: StatusOK, Data: data}, nil
}

func (r *Registry) Reject(c Caller, id string) error {
	pa, _, err := r.take(c, id)
	if err != nil {
		return err
	}
	r.record("rejected", pa.Tool, c.UserID, id, pa.Summary)
	return nil
}

func (r *Registry) Audit() []AuditEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]AuditEntry(nil), r.audit...)
}

func (r *Registry) take(c Caller, id string) (*PendingAction, Tool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pa, ok := r.pending[id]
	if !ok {
		return nil, Tool{}, ErrActionNotFound
	}
	if r.now().After(pa.ExpiresAt) {
		delete(r.pending, id)
		return nil, Tool{}, ErrActionExpired
	}
	if pa.RequestedBy != c.UserID {
		return nil, Tool{}, ErrNotRequester
	}
	delete(r.pending, id)
	return pa, r.tools[pa.Tool], nil
}

func (r *Registry) record(event, tool, user, actionID, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.audit = append(r.audit, AuditEntry{Time: r.now(), Event: event, Tool: tool, UserID: user, ActionID: actionID, Detail: detail})
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "act_" + hex.EncodeToString(b)
}
