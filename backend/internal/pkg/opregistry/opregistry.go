package opregistry

import "sync"

type Operation struct {
	Code        string
	Domain      string
	Description string
}

type Registry struct {
	mu  sync.RWMutex
	ops map[string]Operation
}

func New(initial ...Operation) *Registry {
	r := &Registry{ops: make(map[string]Operation, len(initial))}
	for _, op := range initial {
		r.ops[op.Code] = op
	}
	return r
}

func (r *Registry) Exists(code string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.ops[code]
	return ok
}

func (r *Registry) All() []Operation {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Operation, 0, len(r.ops))
	for _, op := range r.ops {
		out = append(out, op)
	}
	return out
}

// Default declares all admin RBAC permission points across the 5 standard domains.
var Default = New(
	Operation{Code: "dashboard:read", Domain: "dashboard", Description: "View revenue, credit consumption, and provider health"},
	Operation{Code: "billing:read", Domain: "billing", Description: "View plans, credit packs, subscriptions, orders, redeems, and ledger"},
	Operation{Code: "billing:write", Domain: "billing", Description: "Manage plans, credit packs, order refunds, invoices, and redeem batches"},
	Operation{Code: "models:read", Domain: "models", Description: "View model catalog, provider keys, and generation tasks"},
	Operation{Code: "models:write", Domain: "models", Description: "Configure model catalog, pricing matrices, providers, and task retries/refunds"},
	Operation{Code: "content:read", Domain: "content", Description: "View prompt templates, moderation records, announcements, and app releases"},
	Operation{Code: "content:write", Domain: "content", Description: "Publish prompt templates, review moderation, announcements, and app releases"},
	Operation{Code: "system:read", Domain: "system", Description: "View platform users, RBAC roles, audit logs, and system settings"},
	Operation{Code: "system:write", Domain: "system", Description: "Adjust user credits/subscriptions/devices, manage roles, and update settings"},
)
