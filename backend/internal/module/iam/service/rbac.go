package service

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
	iamcontract "halo-canvas/internal/module/iam/contract"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/opregistry"
	"halo-canvas/internal/shared/uuidv7"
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

func permsSubset(have, want []string) error {
	allowed := make(map[string]struct{}, len(have))
	for _, p := range have {
		allowed[strings.TrimSpace(p)] = struct{}{}
	}
	for _, req := range want {
		trimmed := strings.TrimSpace(req)
		if trimmed == "" || !opregistry.Default.Exists(trimmed) {
			continue
		}
		if _, ok := allowed[trimmed]; !ok {
			return errs.Forbidden(errs.CodeForbidden)
		}
	}
	return nil
}

func sanitizePerms(code string, raw []string) []string {
	if code == "user" {
		return []string{"client:workspace"}
	}
	uniq := make(map[string]struct{}, len(raw))
	for _, p := range raw {
		trimmed := strings.TrimSpace(p)
		if opregistry.Default.Exists(trimmed) {
			uniq[trimmed] = struct{}{}
		}
	}
	if code == "admin" {
		for _, required := range opregistry.Default.AllCodes() {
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

func (s *Service) initBaselineRolesAndPolicies(ctx context.Context) {
	now := time.Now()
	s.roles["admin"] = &RoleRecord{
		ID:          SeedRoleAdminID,
		Code:        "admin",
		Name:        "管理员",
		Description: "拥有运营管理后台全部五大业务域菜单与管理操作权限",
		IsBuiltin:   true,
		Status:      "active",
		UpdatedAt:   now,
	}
	s.roles["user"] = &RoleRecord{
		ID:          SeedRoleUserID,
		Code:        "user",
		Name:        "普通用户",
		Description: "拥有桌面客户端工作台创作权限（无运营后台权限；软件会员权益由订阅模块独立判断）",
		IsBuiltin:   true,
		Status:      "active",
		UpdatedAt:   now,
	}

	if s.store != nil {
		_ = s.store.BindCasbin(s.enforcer)
		if dbRoles, err := s.store.ListRoles(ctx); err == nil {
			for _, rr := range dbRoles {
				cp := rr
				s.roles[cp.Code] = &cp
			}
		}
		for _, r := range s.roles {
			_ = s.store.SaveRole(ctx, *r)
		}
	}

	if existingAdminPerms := s.rolePermissionsLocked("admin"); len(existingAdminPerms) == 0 {
		s.setRolePermissionsCasbinLocked("admin", opregistry.Default.AllCodes())
	} else {
		merged := sanitizePerms("admin", existingAdminPerms)
		if len(merged) != len(existingAdminPerms) {
			s.setRolePermissionsCasbinLocked("admin", merged)
		}
	}
	if existingUserPerms := s.rolePermissionsLocked("user"); len(existingUserPerms) == 0 {
		s.setRolePermissionsCasbinLocked("user", []string{"client:workspace"})
	}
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

// assignUserRoleCasbinLocked 严格以 user.ID（UUIDv7）作为 casbin_rule g 规则的 v0 主体。
func (s *Service) assignUserRoleCasbinLocked(userID, phone, roleCode string) string {
	uid := strings.TrimSpace(userID)
	ph := strings.TrimSpace(phone)
	code := normalizeRole(roleCode)
	if uid == "" {
		return code
	}
	if ph != "" && ph != uid {
		_, _ = s.enforcer.RemoveFilteredGroupingPolicy(0, ph)
	}
	current, _ := s.enforcer.GetRolesForUser(uid)
	targetSub := roleSubject(code)
	if len(current) == 1 && current[0] == targetSub {
		return code
	}
	if len(current) > 0 {
		_, _ = s.enforcer.RemoveFilteredGroupingPolicy(0, uid)
	}
	_, _ = s.enforcer.AddGroupingPolicy(uid, targetSub)
	return code
}

func (s *Service) userRolesByIDLocked(userID, phone string) []string {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return []string{"user"}
	}
	raw, _ := s.enforcer.GetRolesForUser(uid)
	if len(raw) == 0 && phone != "" && phone != uid {
		raw, _ = s.enforcer.GetRolesForUser(phone)
	}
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

func (s *Service) primaryRoleByIDLocked(userID, phone string) string {
	roles := s.userRolesByIDLocked(userID, phone)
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

func (s *Service) userEffectivePermissionsByIDLocked(userID, phone string) []string {
	roles := s.userRolesByIDLocked(userID, phone)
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

func (s *Service) userHasAdminAccessByIDLocked(userID, phone string) bool {
	for _, p := range s.userEffectivePermissionsByIDLocked(userID, phone) {
		if !strings.HasPrefix(p, "client:") {
			return true
		}
	}
	return false
}

func (s *Service) enrichUserLocked(u User) User {
	roles := s.userRolesByIDLocked(u.ID, u.Phone)
	u.Roles = roles
	u.Role = s.primaryRoleByIDLocked(u.ID, u.Phone)
	u.AvatarURL = s.resolveAvatarURL(u.AvatarURL)
	u.WeChatBound = u.WeChatOpenID != "" || u.WeChatUnionID != ""
	u.PhoneChangeEnabled = s.smsSender != nil && s.smsSender.Enabled()
	return u
}

func (s *Service) userToAdminProfileLocked(u User) AdminProfile {
	roles := s.userRolesByIDLocked(u.ID, u.Phone)
	primary := s.primaryRoleByIDLocked(u.ID, u.Phone)
	perms := s.userEffectivePermissionsByIDLocked(u.ID, u.Phone)
	isSuper := slices.Contains(roles, "admin")
	return AdminProfile{
		ID:                 u.ID,
		Phone:              u.Phone,
		Name:               u.Nickname,
		Nickname:           u.Nickname,
		Signature:          u.Signature,
		AvatarURL:          s.resolveAvatarURL(u.AvatarURL),
		PhoneChangeEnabled: s.smsSender != nil && s.smsSender.Enabled(),
		Role:               primary,
		Roles:              roles,
		Permissions:        perms,
		IsSuperAdmin:       isSuper,
		IsActive:           u.Status == "active",
		Status:             u.Status,
		CreatedAt:          u.CreatedAt,
	}
}

func (s *Service) hasAdminInitializedLocked(ctx context.Context) bool {
	if s.store == nil {
		return false
	}
	candidateIDs := make([]string, 0, 8)
	for code, r := range s.roles {
		if r == nil || r.Status != "active" {
			continue
		}
		hasAdmPerm := false
		for _, p := range s.rolePermissionsLocked(code) {
			if !strings.HasPrefix(p, "client:") {
				hasAdmPerm = true
				break
			}
		}
		if !hasAdmPerm {
			continue
		}
		members, _ := s.enforcer.GetUsersForRole(roleSubject(code))
		for _, m := range members {
			if !strings.HasPrefix(m, "role:") && !slices.Contains(candidateIDs, m) {
				candidateIDs = append(candidateIDs, m)
			}
		}
	}
	if len(candidateIDs) == 0 {
		return false
	}
	users, err := s.store.GetUsersByKeys(ctx, candidateIDs)
	if err != nil {
		return false
	}
	for _, u := range users {
		if u.Status == "active" && s.userHasAdminAccessByIDLocked(u.ID, u.Phone) {
			return true
		}
	}
	return false
}

// CurrentActor 实现 iamcontract.SessionResolver，支持按 user.ID（UUIDv7）或兼容手机号实时构造 Actor。
func (s *Service) CurrentActor(ctx context.Context, subject string) (iamcontract.Actor, error) {
	sub := strings.TrimSpace(subject)
	if sub == "" || s.store == nil {
		return iamcontract.Actor{}, errs.Unauthorized()
	}
	u, err := s.store.GetUser(ctx, sub)
	if err != nil || u == nil {
		return iamcontract.Actor{}, errs.Unauthorized()
	}
	if u.Status != "active" {
		return iamcontract.Actor{}, errs.Forbidden(errs.CodeAccountDisabled)
	}
	s.mu.RLock()
	roles := s.userRolesByIDLocked(u.ID, u.Phone)
	perms := s.userEffectivePermissionsByIDLocked(u.ID, u.Phone)
	s.mu.RUnlock()
	return iamcontract.NewActorWithTokenVersion(u.ID, u.Phone, u.Nickname, max(1, u.TokenVersion), roles, perms), nil
}

// CheckPermission 实现 iamcontract.SessionResolver，同时兼容 user.ID、手机号与 role:<code>。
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

	var resolvedUser *User
	if s.store != nil {
		u, err := s.store.GetUser(context.Background(), sub)
		if err == nil && u != nil {
			resolvedUser = u
		}
	}

	s.mu.RLock()
	_, isKnownRole := s.roles[sub]
	s.mu.RUnlock()

	if resolvedUser != nil {
		if resolvedUser.Status != "active" {
			return false
		}
		if roles, _ := s.enforcer.GetRolesForUser(resolvedUser.ID); len(roles) > 0 {
			ok, err := s.enforcer.Enforce(resolvedUser.ID, perm, "exec")
			return err == nil && ok
		}
		if resolvedUser.Phone != "" {
			if roles, _ := s.enforcer.GetRolesForUser(resolvedUser.Phone); len(roles) > 0 {
				ok, err := s.enforcer.Enforce(resolvedUser.Phone, perm, "exec")
				return err == nil && ok
			}
		}
		ok, err := s.enforcer.Enforce("role:user", perm, "exec")
		return err == nil && ok
	}

	if isKnownRole {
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

func (s *Service) GetAdminProfile(ctx context.Context, idOrPhone string) (*AdminProfile, error) {
	if s.store == nil {
		return nil, errs.Unauthorized()
	}
	u, err := s.store.GetUser(ctx, strings.TrimSpace(idOrPhone))
	if err != nil || u == nil || u.Status != "active" {
		return nil, errs.Unauthorized()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.userHasAdminAccessByIDLocked(u.ID, u.Phone) {
		return nil, errs.Forbidden(errs.CodeAdminAccessDenied)
	}
	prof := s.userToAdminProfileLocked(*u)
	return &prof, nil
}

func (s *Service) ListRoles(ctx context.Context) ([]RoleRecord, error) {
	var users []User
	if s.store != nil {
		users, _ = s.store.ListUsers(ctx, "")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	counts := make(map[string]int, len(s.roles))
	for _, u := range users {
		for _, rc := range s.userRolesByIDLocked(u.ID, u.Phone) {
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

func (s *Service) resolveOperatorAndTarget(ctx context.Context, operatorKey, targetKey string) (op *User, tgt *User) {
	if s.store == nil {
		return nil, nil
	}
	if strings.TrimSpace(operatorKey) != "" {
		op, _ = s.store.GetUser(ctx, strings.TrimSpace(operatorKey))
	}
	if strings.TrimSpace(targetKey) != "" {
		tgt, _ = s.store.GetUser(ctx, strings.TrimSpace(targetKey))
	}
	return op, tgt
}

func (s *Service) validateRoleGrantLocked(op *User, rawOperatorKey, targetRoleCode string, grantedPerms []string, tgt *User, rawTargetKey string) error {
	opKey := strings.TrimSpace(rawOperatorKey)
	tgtKey := strings.TrimSpace(rawTargetKey)
	if op != nil && tgt != nil && op.ID == tgt.ID {
		return errs.Forbidden(errs.CodeSelfRoleChangeForbidden)
	}
	if opKey != "" && tgtKey != "" && opKey == tgtKey {
		return errs.Forbidden(errs.CodeSelfRoleChangeForbidden)
	}
	if opKey == "" && op == nil {
		return nil
	}

	opID, opPhone := opKey, ""
	if op != nil {
		opID, opPhone = op.ID, op.Phone
	}
	opRoles := s.userRolesByIDLocked(opID, opPhone)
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
	if tgtRole != "" && slices.Contains(opRoles, tgtRole) {
		return errs.Forbidden(errs.CodeSelfRoleChangeForbidden)
	}
	if tgt != nil && slices.Contains(s.userRolesByIDLocked(tgt.ID, tgt.Phone), "admin") {
		return errs.Forbidden(errs.CodeForbidden)
	}

	opPerms := s.userEffectivePermissionsByIDLocked(opID, opPhone)
	if tgtRole != "" {
		if _, exists := s.roles[tgtRole]; exists {
			if err := permsSubset(opPerms, s.rolePermissionsLocked(tgtRole)); err != nil {
				return err
			}
		}
	}
	if tgt != nil {
		if err := permsSubset(opPerms, s.userEffectivePermissionsByIDLocked(tgt.ID, tgt.Phone)); err != nil {
			return err
		}
	}

	checkPerms := grantedPerms
	if len(checkPerms) == 0 && tgtRole != "" {
		checkPerms = s.rolePermissionsLocked(tgtRole)
	}
	return permsSubset(opPerms, checkPerms)
}

func (s *Service) UpsertRole(ctx context.Context, operatorIDOrPhone string, in UpsertRoleInput) (*RoleRecord, error) {
	code := normalizeRole(in.Code)
	if !validRoleCodeRegexp.MatchString(code) {
		return nil, errs.BadRequest()
	}
	if code == "user" {
		return nil, errs.Forbidden(errs.CodeBuiltinRoleProtected)
	}
	if code == "admin" && len(in.Permissions) > 0 {
		if err := permsSubset(in.Permissions, opregistry.Default.AdminCodes()); err != nil {
			return nil, errs.Forbidden(errs.CodeBuiltinRoleProtected)
		}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errs.BadRequest()
	}
	op, _ := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, "")

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.validateRoleGrantLocked(op, operatorIDOrPhone, code, in.Permissions, nil, ""); err != nil {
		return nil, err
	}

	if existing, exists := s.roles[code]; exists {
		existing.Name = name
		existing.Description = strings.TrimSpace(in.Description)
		existing.UpdatedAt = time.Now()
		if s.store != nil {
			_ = s.store.SaveRole(ctx, *existing)
		}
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
		ID:          uuidv7.New(),
		Code:        code,
		Name:        name,
		Description: strings.TrimSpace(in.Description),
		IsBuiltin:   false,
		Status:      "active",
		UpdatedAt:   time.Now(),
	}
	s.roles[code] = rec
	if s.store != nil {
		_ = s.store.SaveRole(ctx, *rec)
	}
	s.setRolePermissionsCasbinLocked(code, perms)
	cp := *rec
	cp.Permissions = s.rolePermissionsLocked(code)
	return &cp, nil
}

func (s *Service) UpdateRolePermissions(ctx context.Context, operatorIDOrPhone, roleCode string, perms []string) (*RoleRecord, error) {
	code := normalizeRole(roleCode)
	if code == "user" {
		return nil, errs.Forbidden(errs.CodeBuiltinRoleProtected)
	}
	if code == "admin" {
		if err := permsSubset(perms, opregistry.Default.AdminCodes()); err != nil {
			return nil, errs.Forbidden(errs.CodeBuiltinRoleProtected)
		}
	}
	op, _ := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, "")

	s.mu.Lock()
	defer s.mu.Unlock()

	rec, exists := s.roles[code]
	if !exists {
		return nil, errs.NotFound()
	}
	if err := s.validateRoleGrantLocked(op, operatorIDOrPhone, code, perms, nil, ""); err != nil {
		return nil, err
	}
	rec.UpdatedAt = time.Now()
	if s.store != nil {
		_ = s.store.SaveRole(ctx, *rec)
	}
	s.setRolePermissionsCasbinLocked(code, perms)

	cp := *rec
	cp.Permissions = s.rolePermissionsLocked(code)
	return &cp, nil
}

func (s *Service) DeleteRole(ctx context.Context, operatorIDOrPhone, roleCode string) error {
	code := normalizeRole(roleCode)
	op, _ := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, "")

	s.mu.Lock()
	defer s.mu.Unlock()

	rec, exists := s.roles[code]
	if !exists {
		return errs.NotFound()
	}
	if rec.IsBuiltin {
		return errs.New(errs.CodeBuiltinRoleProtected, http.StatusBadRequest, nil)
	}
	if err := s.validateRoleGrantLocked(op, operatorIDOrPhone, code, nil, nil, ""); err != nil {
		return err
	}

	sub := roleSubject(code)
	affectedUsers, _ := s.enforcer.GetUsersForRole(sub)
	_, _ = s.enforcer.RemoveFilteredPolicy(0, sub)
	_, _ = s.enforcer.RemoveFilteredGroupingPolicy(1, sub)

	delete(s.roles, code)
	if s.store != nil {
		_ = s.store.DeleteRole(ctx, code)
	}

	for _, uid := range affectedUsers {
		if strings.HasPrefix(uid, "role:") {
			continue
		}
		if remaining, _ := s.enforcer.GetRolesForUser(uid); len(remaining) == 0 {
			_, _ = s.enforcer.AddGroupingPolicy(uid, "role:user")
		}
	}
	return nil
}

func (s *Service) SetUserRole(ctx context.Context, operatorIDOrPhone, targetIDOrPhone, roleCode string) (*User, error) {
	code := normalizeRole(roleCode)
	op, tgt := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, targetIDOrPhone)
	if tgt == nil {
		return nil, errs.NotFound()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.roles[code]; !ok {
		return nil, errs.BadRequest()
	}
	if err := s.validateRoleGrantLocked(op, operatorIDOrPhone, code, nil, tgt, targetIDOrPhone); err != nil {
		return nil, err
	}
	s.assignUserRoleCasbinLocked(tgt.ID, tgt.Phone, code)
	enriched := s.enrichUserLocked(*tgt)
	return &enriched, nil
}
