package iam

import (
	"context"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/halocanvas/halo-canvas/backend/internal/middleware"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/opregistry"
)

const casbinModelConf = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = r.sub == p.sub && r.obj == p.obj && r.act == p.act
`

var validRoleCodeRegexp = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

// RoleRecord represents a Casbin RBAC role (`role:<code>` subject).
// Software membership tiers (free / monthly / lifetime, etc.) are intentionally decoupled in module/billing.
type RoleRecord struct {
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsBuiltin   bool      `json:"is_builtin"`
	Status      string    `json:"status"`
	UserCount   int       `json:"user_count"`
	Permissions []string  `json:"permissions"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type UpsertRoleInput struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions,omitempty"`
}

func normalizeRole(raw string) string {
	code := strings.TrimSpace(raw)
	if code == "super_admin" {
		return "admin"
	}
	if code == "" {
		return "user"
	}
	return code
}

func newCasbinEnforcer() *casbin.SyncedEnforcer {
	m, err := model.NewModelFromString(casbinModelConf)
	if err != nil {
		panic("invalid casbin model: " + err.Error())
	}
	enf, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		panic("init casbin enforcer: " + err.Error())
	}
	return enf
}

func (s *Service) initBaselineCasbinRolesLocked() {
	now := time.Now()
	s.roles["admin"] = &RoleRecord{
		Code:        "admin",
		Name:        "管理员",
		Description: "拥有运营管理后台全部五大业务域菜单与管理操作权限",
		IsBuiltin:   true,
		Status:      "active",
		Permissions: opregistry.Default.AllCodes(),
		UpdatedAt:   now,
	}
	s.roles["user"] = &RoleRecord{
		Code:        "user",
		Name:        "普通用户",
		Description: "拥有桌面客户端工作台创作权限（无运营后台权限；软件会员权益由订阅模块独立判断）",
		IsBuiltin:   true,
		Status:      "active",
		Permissions: []string{"client:workspace"},
		UpdatedAt:   now,
	}
	s.reloadCasbinPoliciesLocked()
}

func (s *Service) reloadCasbinPoliciesLocked() {
	s.enforcer.ClearPolicy()
	for _, r := range s.roles {
		if r.Status != "active" {
			continue
		}
		sub := "role:" + r.Code
		for _, perm := range r.Permissions {
			if opregistry.Default.Exists(perm) {
				_, _ = s.enforcer.AddPolicy(sub, perm, "exec")
			}
		}
	}
}

// HasPermission satisfies middleware.PolicyEvaluator via Casbin SyncedEnforcer.
func (s *Service) HasPermission(roleCode, permCode string) bool {
	sub := "role:" + normalizeRole(roleCode)
	ok, err := s.enforcer.Enforce(sub, permCode, "exec")
	return err == nil && ok
}

func (s *Service) rolePermissionsLocked(roleCode string) []string {
	r, ok := s.roles[normalizeRole(roleCode)]
	if !ok || r.Status != "active" {
		return []string{}
	}
	cp := make([]string, len(r.Permissions))
	copy(cp, r.Permissions)
	sort.Strings(cp)
	return cp
}

func (s *Service) roleHasAdminAccessLocked(roleCode string) bool {
	for _, p := range s.rolePermissionsLocked(roleCode) {
		if !strings.HasPrefix(p, "client:") {
			return true
		}
	}
	return false
}

func (s *Service) GetAdminProfile(_ context.Context, phone string) (*AdminUser, error) {
	phone = strings.TrimSpace(phone)
	s.mu.RLock()
	defer s.mu.RUnlock()

	if adm, ok := s.admins[phone]; ok && adm.IsActive {
		roleCode := normalizeRole(adm.Role)
		if !s.roleHasAdminAccessLocked(roleCode) {
			return nil, errs.Forbidden(errs.CodeAdminAccessDenied)
		}
		cp := *adm
		cp.Role = roleCode
		cp.Permissions = s.rolePermissionsLocked(roleCode)
		return &cp, nil
	}

	if u, ok := s.users[phone]; ok && u.Status == "active" {
		roleCode := normalizeRole(u.Role)
		if !s.roleHasAdminAccessLocked(roleCode) {
			return nil, errs.Forbidden(errs.CodeAdminAccessDenied)
		}
		return &AdminUser{
			Phone:       u.Phone,
			Name:        u.Nickname,
			Role:        roleCode,
			IsActive:    true,
			CreatedAt:   u.CreatedAt,
			Permissions: s.rolePermissionsLocked(roleCode),
		}, nil
	}

	return nil, errs.Unauthorized()
}

func (s *Service) ListRoles(_ context.Context) ([]RoleRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	counts := make(map[string]int, len(s.roles))
	seen := make(map[string]bool)
	for phone, a := range s.admins {
		if a.IsActive {
			rc := normalizeRole(a.Role)
			counts[rc]++
			seen[phone+":"+rc] = true
		}
	}
	for phone, u := range s.users {
		rc := normalizeRole(u.Role)
		if !seen[phone+":"+rc] {
			counts[rc]++
		}
	}

	out := make([]RoleRecord, 0, len(s.roles))
	for _, r := range s.roles {
		cp := *r
		cp.UserCount = counts[r.Code]
		cp.Permissions = s.rolePermissionsLocked(r.Code)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsBuiltin != out[j].IsBuiltin {
			return out[i].IsBuiltin
		}
		return out[i].Code < out[j].Code
	})
	return out, nil
}

func sanitizePerms(code string, raw []string) []string {
	uniq := make(map[string]struct{}, len(raw))
	for _, p := range raw {
		trimmed := strings.TrimSpace(p)
		if opregistry.Default.Exists(trimmed) {
			uniq[trimmed] = struct{}{}
		}
	}
	// Anti-lockout invariant: built-in `admin` role always retains role/system read+write & dashboard
	if code == "admin" {
		for _, required := range []string{"menu.dashboard", "dashboard:read", "menu.system.roles", "menu.system.users", "system:read", "system:write"} {
			uniq[required] = struct{}{}
		}
	}
	out := make([]string, 0, len(uniq))
	for k := range uniq {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Service) UpsertRole(_ context.Context, in UpsertRoleInput) (*RoleRecord, error) {
	code := normalizeRole(in.Code)
	if !validRoleCodeRegexp.MatchString(code) {
		return nil, errs.BadRequest()
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	existing, exists := s.roles[code]
	if exists {
		existing.Name = name
		existing.Description = strings.TrimSpace(in.Description)
		if len(in.Permissions) > 0 {
			existing.Permissions = sanitizePerms(code, in.Permissions)
		}
		existing.UpdatedAt = time.Now()
		s.persistRoleLocked(existing)
		s.reloadCasbinPoliciesLocked()
		cp := *existing
		cp.Permissions = s.rolePermissionsLocked(code)
		return &cp, nil
	}

	perms := sanitizePerms(code, in.Permissions)
	if len(perms) == 0 {
		perms = []string{"client:workspace"}
	}
	rec := &RoleRecord{
		Code:        code,
		Name:        name,
		Description: strings.TrimSpace(in.Description),
		IsBuiltin:   false,
		Status:      "active",
		Permissions: perms,
		UpdatedAt:   time.Now(),
	}
	s.roles[code] = rec
	s.persistRoleLocked(rec)
	s.reloadCasbinPoliciesLocked()
	cp := *rec
	return &cp, nil
}

func (s *Service) UpdateRolePermissions(_ context.Context, roleCode string, perms []string) (*RoleRecord, error) {
	code := normalizeRole(roleCode)
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, exists := s.roles[code]
	if !exists {
		return nil, errs.NotFound()
	}
	rec.Permissions = sanitizePerms(code, perms)
	rec.UpdatedAt = time.Now()
	s.persistRoleLocked(rec)
	s.reloadCasbinPoliciesLocked()

	cp := *rec
	cp.Permissions = s.rolePermissionsLocked(code)
	return &cp, nil
}

func (s *Service) DeleteRole(_ context.Context, roleCode string) error {
	code := normalizeRole(roleCode)
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, exists := s.roles[code]
	if !exists {
		return errs.NotFound()
	}
	if rec.IsBuiltin {
		return errs.New(errs.CodeBuiltinRoleProtected, http.StatusBadRequest, nil)
	}
	delete(s.roles, code)
	s.deletePersistedRoleLocked(code)
	for _, u := range s.users {
		if normalizeRole(u.Role) == code {
			u.Role = "user"
			s.persistUserLocked(u)
		}
	}
	for _, a := range s.admins {
		if normalizeRole(a.Role) == code {
			a.Role = "user"
			a.IsActive = false
			s.persistAdminLocked(a)
		}
	}
	s.reloadCasbinPoliciesLocked()
	return nil
}

func (s *Service) SetUserRole(_ context.Context, phone, roleCode string) (*User, error) {
	phone = strings.TrimSpace(phone)
	code := normalizeRole(roleCode)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.roles[code]; !ok {
		return nil, errs.BadRequest()
	}
	u, exists := s.users[phone]
	if !exists {
		return nil, errs.NotFound()
	}
	u.Role = code
	s.persistUserLocked(u)
	if s.roleHasAdminAccessLocked(code) {
		s.admins[phone] = &AdminUser{
			Phone:        u.Phone,
			Name:         u.Nickname,
			Role:         code,
			IsActive:     true,
			CreatedAt:    u.CreatedAt,
			passwordHash: u.passwordHash,
		}
		s.persistAdminLocked(s.admins[phone])
	} else if adm, ok := s.admins[phone]; ok && phone != strings.TrimSpace(s.cfg.AdminPhone) {
		adm.Role = code
		adm.IsActive = false
		s.persistAdminLocked(adm)
	}
	cp := *u
	return &cp, nil
}

// ValidateRoleGrant enforces the anti-escalation rules inherited from Aether PM Hub:
//  1. An operator can NEVER modify their own account's role (prevents self-demotion lockout & self-escalation).
//  2. Non-admin custom roles cannot modify the built-in `admin` role or assign `admin` to others.
//  3. Any permissions granted or role assigned must be a strict subset of the operator's own Casbin permissions.
func (s *Service) ValidateRoleGrant(operatorPhone, operatorRole, targetRoleCode string, grantedPerms []string, targetUserPhone string) error {
	opPhone := strings.TrimSpace(operatorPhone)
	tgtPhone := strings.TrimSpace(targetUserPhone)
	if opPhone != "" && tgtPhone != "" && opPhone == tgtPhone {
		return errs.Forbidden(errs.CodeSelfRoleChangeForbidden)
	}

	opRole := normalizeRole(operatorRole)
	tgtRole := normalizeRole(targetRoleCode)
	if opRole == "admin" {
		return nil
	}
	if tgtRole == "admin" {
		return errs.Forbidden(errs.CodeForbidden)
	}

	s.mu.RLock()
	opPerms := s.rolePermissionsLocked(opRole)
	checkPerms := grantedPerms
	if len(checkPerms) == 0 && tgtRole != "" {
		checkPerms = s.rolePermissionsLocked(tgtRole)
	}
	s.mu.RUnlock()

	return middleware.PermsSubset(opPerms, checkPerms)
}
