package opregistry

import (
	"sort"
	"strings"
	"sync"
)

type Operation struct {
	Code        string `json:"code"`
	Domain      string `json:"domain"`
	Kind        string `json:"kind"` // menu | action | client
	Description string `json:"description"`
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
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

func (r *Registry) AdminCodes() []string {
	all := r.All()
	out := make([]string, 0, len(all))
	for _, op := range all {
		if !strings.HasPrefix(op.Code, "client:") {
			out = append(out, op.Code)
		}
	}
	return out
}

func (r *Registry) AllCodes() []string {
	all := r.All()
	out := make([]string, 0, len(all))
	for _, op := range all {
		out = append(out, op.Code)
	}
	return out
}

// Default declares all Casbin RBAC permission points across the 5 admin domains + client workspace.
// NOTE: Software membership entitlements (BYOK, credits discount, device quota, watermark-free) are
// strictly governed by module/billing EntitlementGuard and MUST NOT be mixed into RBAC permissions.
var Default = New(
	// Client Foreground Workspace (assigned to both `user` and `admin`)
	Operation{Code: "client:workspace", Domain: "client", Kind: "client", Description: "Use desktop infinite canvas, studio tools, and account center"},

	// 1. 数据看板 (Dashboard)
	Operation{Code: "menu.dashboard", Domain: "dashboard", Kind: "menu", Description: "Access dashboard menu"},
	Operation{Code: "dashboard:read", Domain: "dashboard", Kind: "action", Description: "View revenue, credit consumption, and provider health"},

	// 2. 商业计费 (Billing)
	Operation{Code: "menu.billing.plans", Domain: "billing", Kind: "menu", Description: "Access subscription plans menu"},
	Operation{Code: "menu.billing.packs", Domain: "billing", Kind: "menu", Description: "Access credit packs menu"},
	Operation{Code: "menu.billing.subscriptions", Domain: "billing", Kind: "menu", Description: "Access subscriptions menu"},
	Operation{Code: "menu.billing.orders", Domain: "billing", Kind: "menu", Description: "Access orders & refunds menu"},
	Operation{Code: "menu.billing.invoices", Domain: "billing", Kind: "menu", Description: "Access electronic invoices menu"},
	Operation{Code: "menu.billing.redeems", Domain: "billing", Kind: "menu", Description: "Access redeem codes menu"},
	Operation{Code: "menu.billing.ledger", Domain: "billing", Kind: "menu", Description: "Access credit ledger menu"},
	Operation{Code: "billing:read", Domain: "billing", Kind: "action", Description: "View plans, credit packs, subscriptions, orders, redeems, and ledger"},
	Operation{Code: "billing:write", Domain: "billing", Kind: "action", Description: "Manage plans, credit packs, order refunds, invoices, and redeem batches"},

	// 3. 模型管理 (Models)
	Operation{Code: "menu.models.catalog", Domain: "models", Kind: "menu", Description: "Access model catalog menu"},
	Operation{Code: "menu.models.providers", Domain: "models", Kind: "menu", Description: "Access upstream providers menu"},
	Operation{Code: "menu.models.tasks", Domain: "models", Kind: "menu", Description: "Access generation task monitor menu"},
	Operation{Code: "models:read", Domain: "models", Kind: "action", Description: "View model catalog, provider keys, and generation tasks"},
	Operation{Code: "models:write", Domain: "models", Kind: "action", Description: "Configure model catalog, pricing matrices, providers, and task retries/refunds"},

	// 4. 内容运营 (Content)
	Operation{Code: "menu.content.community", Domain: "content", Kind: "menu", Description: "Access community shared canvases menu"},
	Operation{Code: "menu.content.prompts", Domain: "content", Kind: "menu", Description: "Access prompt templates menu"},
	Operation{Code: "menu.content.moderation", Domain: "content", Kind: "menu", Description: "Access content moderation menu"},
	Operation{Code: "menu.content.announcements", Domain: "content", Kind: "menu", Description: "Access announcements menu"},
	Operation{Code: "menu.content.releases", Domain: "content", Kind: "menu", Description: "Access client releases menu"},
	Operation{Code: "content:read", Domain: "content", Kind: "action", Description: "View prompt templates, moderation records, announcements, and app releases"},
	Operation{Code: "content:write", Domain: "content", Kind: "action", Description: "Publish prompt templates, review moderation, announcements, and app releases"},

	// 5. 系统管理 (System)
	Operation{Code: "menu.system.users", Domain: "system", Kind: "menu", Description: "Access user management menu"},
	Operation{Code: "menu.system.roles", Domain: "system", Kind: "menu", Description: "Access Casbin role & permission tree menu"},
	Operation{Code: "menu.system.dicts", Domain: "system", Kind: "menu", Description: "Access data dictionary management menu"},
	Operation{Code: "menu.system.audit", Domain: "system", Kind: "menu", Description: "Access audit logs menu"},
	Operation{Code: "menu.system.settings", Domain: "system", Kind: "menu", Description: "Access system settings menu"},
	Operation{Code: "system:read", Domain: "system", Kind: "action", Description: "View platform users, Casbin roles, audit logs, and system settings"},
	Operation{Code: "system:write", Domain: "system", Kind: "action", Description: "Manage users, Casbin roles/permissions, and update system settings"},
)
