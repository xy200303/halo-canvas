package iam

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	"github.com/halocanvas/halo-canvas/backend/internal/middleware"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/opregistry"
)

const casbinModelConf = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act
`

var validRoleCodeRegexp = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

// RoleRecord represents a Casbin RBAC role (`role:<code>` subject).
// `sys_roles` stores display metadata only; all `p` and `g` policies live exclusively in `casbin_rule`.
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
	code := strings.TrimPrefix(strings.TrimSpace(raw), "role:")
	if code == "super_admin" {
		return "admin"
	}
	if code == "" {
		return "user"
	}
	return code
}

func roleSubject(roleCode string) string {
	return "role:" + normalizeRole(roleCode)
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
		UpdatedAt:   now,
	}
	s.roles["user"] = &RoleRecord{
		Code:        "user",
		Name:        "普通用户",
		Description: "拥有桌面客户端工作台创作权限（无运营后台权限；软件会员权益由订阅模块独立判断）",
		IsBuiltin:   true,
		Status:      "active",
		UpdatedAt:   now,
	}
	s.setRolePermissionsCasbinLocked("admin", opregistry.Default.AllCodes())
	s.setRolePermissionsCasbinLocked("user", []string{"client:workspace"})
}

func (s *Service) setRolePermissionsCasbinLocked(roleCode string, perms []string) []string {
	code := normalizeRole(roleCode)
	clean := sanitizePerms(code, perms)
	sub := roleSubject(code)
	_, _ = s.enforcer.RemoveFilteredPolicy(0, sub)
	if r, ok := s.roles[code]; ok && r.Status != "active" {
		return []string{}
	}
	if len(clean) > 0 {
		rules := make([][]string, 0, len(clean))
		for _, perm := range clean {
			rules = append(rules, []string{sub, perm, "exec"})
		}
		_, _ = s.enforcer.AddPolicies(rules)
	}
	return clean
}

func (s *Service) assignUserRoleCasbinLocked(phone, roleCode string) string {
	ph := strings.TrimSpace(phone)
	code := normalizeRole(roleCode)
	if ph == "" {
		return code
	}
	current, _ := s.enforcer.GetRolesForUser(ph)
	targetSub := roleSubject(code)
	if len(current) == 1 && current[0] == targetSub {
		if u, ok := s.users[ph]; ok {
			u.Role = code
		}
		return code
	}
	if len(current) > 0 {
		_, _ = s.enforcer.RemoveFilteredGroupingPolicy(0, ph)
	}
	_, _ = s.enforcer.AddGroupingPolicy(ph, targetSub)
	if u, ok := s.users[ph]; ok {
		u.Role = code
	}
	return code
}

func (s *Service) userRolesLocked(phone string) []string {
	ph := strings.TrimSpace(phone)
	if ph == "" {
		return []string{"user"}
	}
	raw, _ := s.enforcer.GetRolesForUser(ph)
	out := make([]string, 0, len(raw))
	for _, sub := range raw {
		if strings.HasPrefix(sub, "role:") {
			code := normalizeRole(sub)
			if r, ok := s.roles[code]; ok && r.Status == "active" && !slices.Contains(out, code) {
				out = append(out, code)
			}
		}
	}
	if len(out) == 0 {
		return []string{"user"}
	}
	return out
}

func (s *Service) primaryRoleLocked(phone string) string {
	roles := s.userRolesLocked(phone)
	if slices.Contains(roles, "admin") {
		return "admin"
	}
	for _, r := range roles {
		if r != "user" {
			return r
		}
	}
	return "user"
}

func (s *Service) rolePermissionsLocked(roleCode string) []string {
	code := normalizeRole(roleCode)
	r, ok := s.roles[code]
	if !ok || r.Status != "active" {
		return []string{}
	}
	policies, _ := s.enforcer.GetFilteredPolicy(0, roleSubject(code))
	uniq := make(map[string]struct{}, len(policies))
	for _, p := range policies {
		if len(p) >= 2 && opregistry.Default.Exists(p[1]) {
			uniq[p[1]] = struct{}{}
		}
	}
	out := make([]string, 0, len(uniq))
	for perm := range uniq {
		out = append(out, perm)
	}
	sort.Strings(out)
	return out
}

func (s *Service) userEffectivePermissionsLocked(phone string) []string {
	roles := s.userRolesLocked(phone)
	uniq := make(map[string]struct{})
	for _, rc := range roles {
		for _, perm := range s.rolePermissionsLocked(rc) {
			uniq[perm] = struct{}{}
		}
	}
	out := make([]string, 0, len(uniq))
	for perm := range uniq {
		out = append(out, perm)
	}
	sort.Strings(out)
	return out
}

func (s *Service) userHasAdminAccessLocked(phone string) bool {
	for _, p := range s.userEffectivePermissionsLocked(phone) {
		if !strings.HasPrefix(p, "client:") {
			return true
		}
	}
	return false
}

// CheckPermission is the single authorization entry point satisfying middleware.PolicyEvaluator.
// `subject` may be a user phone primary key (live HTTP requests) or an explicit `role:<code>` subject.
func (s *Service) CheckPermission(subject, permCode string) bool {
	sub := strings.TrimSpace(subject)
	perm := strings.TrimSpace(permCode)
	if sub == "" || perm == "" || !opregistry.Default.Exists(perm) {
		return false
	}
	if strings.HasPrefix(sub, "role:") {
		ok, err := s.enforcer.Enforce(roleSubject(sub), perm, "exec")
		return err == nil && ok
	}

	s.mu.RLock()
	if u, exists := s.users[sub]; exists && u.Status != "active" {
		s.mu.RUnlock()
		return false
	}
	_, isKnownRole := s.roles[sub]
	_, isKnownUser := s.users[sub]
	s.mu.RUnlock()

	if isKnownRole && !isKnownUser {
		ok, err := s.enforcer.Enforce(roleSubject(sub), perm, "exec")
		return err == nil && ok
	}

	if roles, _ := s.enforcer.GetRolesForUser(sub); len(roles) == 0 {
		ok, err := s.enforcer.Enforce("role:user", perm, "exec")
		return err == nil && ok
	}
	ok, err := s.enforcer.Enforce(sub, perm, "exec")
	return err == nil && ok
}

func (s *Service) GetAdminProfile(_ context.Context, phone string) (*AdminUser, error) {
	phone = strings.TrimSpace(phone)
	s.mu.RLock()
	defer s.mu.RUnlock()

	if u, ok := s.users[phone]; ok && u.Status == "active" {
		if !s.userHasAdminAccessLocked(phone) {
			return nil, errs.Forbidden(errs.CodeAdminAccessDenied)
		}
		admView := s.userToAdminViewLocked(u)
		return &admView, nil
	}

	return nil, errs.Unauthorized()
}

func (s *Service) ListRoles(_ context.Context) ([]RoleRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	counts := make(map[string]int, len(s.roles))
	for phone := range s.users {
		for _, rc := range s.userRolesLocked(phone) {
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

// validateRoleGrantLocked centralizes all anti-escalation & anti-self-lockout rules inside module/iam:
//  1. An operator can NEVER modify or delete their own account's role.
//  2. Non-admin custom roles cannot modify/assign the built-in `admin` role or mutate an `admin` user.
//  3. Any permissions granted or role assigned must be a strict subset of the operator's live Casbin permissions.
func (s *Service) validateRoleGrantLocked(operatorPhone, targetRoleCode string, grantedPerms []string, targetUserPhone string) error {
	opPhone := strings.TrimSpace(operatorPhone)
	tgtPhone := strings.TrimSpace(targetUserPhone)
	if opPhone != "" && tgtPhone != "" && opPhone == tgtPhone {
		return errs.Forbidden(errs.CodeSelfRoleChangeForbidden)
	}
	if opPhone == "" {
		return nil
	}

	opRoles := s.userRolesLocked(opPhone)
	if slices.Contains(opRoles, "admin") {
		return nil
	}

	tgtRole := ""
	if strings.TrimSpace(targetRoleCode) != "" {
		tgtRole = normalizeRole(targetRoleCode)
	}
	if tgtRole == "admin" {
		return errs.Forbidden(errs.CodeForbidden)
	}
	if tgtPhone != "" && slices.Contains(s.userRolesLocked(tgtPhone), "admin") {
		return errs.Forbidden(errs.CodeForbidden)
	}

	opPerms := s.userEffectivePermissionsLocked(opPhone)
	checkPerms := grantedPerms
	if len(checkPerms) == 0 && tgtRole != "" {
		checkPerms = s.rolePermissionsLocked(tgtRole)
	}
	return middleware.PermsSubset(opPerms, checkPerms)
}

func (s *Service) UpsertRole(_ context.Context, operatorPhone string, in UpsertRoleInput) (*RoleRecord, error) {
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

	if err := s.validateRoleGrantLocked(operatorPhone, code, in.Permissions, ""); err != nil {
		return nil, err
	}

	existing, exists := s.roles[code]
	if exists {
		existing.Name = name
		existing.Description = strings.TrimSpace(in.Description)
		existing.UpdatedAt = time.Now()
		s.persistRoleLocked(existing)
		if len(in.Permissions) > 0 {
			s.setRolePermissionsCasbinLocked(code, in.Permissions)
		}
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
		UpdatedAt:   time.Now(),
	}
	s.roles[code] = rec
	s.persistRoleLocked(rec)
	s.setRolePermissionsCasbinLocked(code, perms)
	cp := *rec
	cp.Permissions = s.rolePermissionsLocked(code)
	return &cp, nil
}

func (s *Service) UpdateRolePermissions(_ context.Context, operatorPhone, roleCode string, perms []string) (*RoleRecord, error) {
	code := normalizeRole(roleCode)
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, exists := s.roles[code]
	if !exists {
		return nil, errs.NotFound()
	}
	if err := s.validateRoleGrantLocked(operatorPhone, code, perms, ""); err != nil {
		return nil, err
	}
	rec.UpdatedAt = time.Now()
	s.persistRoleLocked(rec)
	s.setRolePermissionsCasbinLocked(code, perms)

	cp := *rec
	cp.Permissions = s.rolePermissionsLocked(code)
	return &cp, nil
}

func (s *Service) DeleteRole(_ context.Context, operatorPhone, roleCode string) error {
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
	if err := s.validateRoleGrantLocked(operatorPhone, code, nil, ""); err != nil {
		return err
	}

	sub := roleSubject(code)
	affectedUsers, _ := s.enforcer.GetUsersForRole(sub)
	_, _ = s.enforcer.RemoveFilteredPolicy(0, sub)
	_, _ = s.enforcer.RemoveFilteredGroupingPolicy(1, sub)

	delete(s.roles, code)
	s.deletePersistedRoleLocked(code)

	for _, ph := range affectedUsers {
		if strings.HasPrefix(ph, "role:") {
			continue
		}
		if remaining, _ := s.enforcer.GetRolesForUser(ph); len(remaining) == 0 {
			_, _ = s.enforcer.AddGroupingPolicy(ph, "role:user")
		}
		if u, ok := s.users[ph]; ok {
			u.Role = s.primaryRoleLocked(ph)
		}
	}
	return nil
}

func (s *Service) SetUserRole(_ context.Context, operatorPhone, phone, roleCode string) (*User, error) {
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
	if err := s.validateRoleGrantLocked(operatorPhone, code, nil, phone); err != nil {
		return nil, err
	}

	s.assignUserRoleCasbinLocked(phone, code)
	cp := *u
	return &cp, nil
}
