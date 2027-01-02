package contract

import (
	"context"
	"strings"

	"halo-canvas/internal/shared/errs"
)

// Actor 表示经统一鉴权网关校验后的当前请求或任务操作人快照。
// 任何业务域的 service 用例均通过 Actor.Require / Actor.Owns 复核权限与数据归属，不再自行解析令牌。
type Actor struct {
	UserID       string
	Phone        string
	Nickname     string
	TokenVersion int
	Roles        []string
	IsSuperAdmin bool
	permSet      map[string]struct{}
}

func NewActor(userID, phone, nickname string, roles, perms []string) Actor {
	return NewActorWithTokenVersion(userID, phone, nickname, 1, roles, perms)
}

func NewActorWithTokenVersion(userID, phone, nickname string, tokenVersion int, roles, perms []string) Actor {
	set := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			set[trimmed] = struct{}{}
		}
	}
	isSuper := false
	for _, r := range roles {
		if r == "admin" || r == "super_admin" {
			isSuper = true
			break
		}
	}
	if tokenVersion <= 0 {
		tokenVersion = 1
	}
	return Actor{
		UserID:       strings.TrimSpace(userID),
		Phone:        strings.TrimSpace(phone),
		Nickname:     strings.TrimSpace(nickname),
		TokenVersion: tokenVersion,
		Roles:        roles,
		IsSuperAdmin: isSuper,
		permSet:      set,
	}
}

func (a Actor) HasAdminConsoleAccess() bool {
	if !a.Authenticated() {
		return false
	}
	for p := range a.permSet {
		if !strings.HasPrefix(p, "client:") {
			return true
		}
	}
	return false
}

func (a Actor) Authenticated() bool {
	return a.UserID != ""
}

func (a Actor) Permissions() []string {
	out := make([]string, 0, len(a.permSet))
	for p := range a.permSet {
		out = append(out, p)
	}
	return out
}

// Allows 判断操作人是否同时具备列出的全部操作权限。
func (a Actor) Allows(perms ...string) bool {
	if !a.Authenticated() {
		return false
	}
	for _, perm := range perms {
		if _, ok := a.permSet[perm]; !ok {
			return false
		}
	}
	return true
}

// Require 校验操作人是否具备列出的全部权限，缺任一项即拒绝。
func (a Actor) Require(perms ...string) error {
	if !a.Authenticated() {
		return errs.Unauthorized()
	}
	if !a.Allows(perms...) {
		return errs.Forbidden(errs.CodeForbidden)
	}
	return nil
}

// Owns 判断操作人是否为资源归属人或拥有系统管理写权限。
func (a Actor) Owns(ownerUserID string) bool {
	target := strings.TrimSpace(ownerUserID)
	if !a.Authenticated() || target == "" {
		return false
	}
	if a.UserID == target || (a.Phone != "" && a.Phone == target) {
		return true
	}
	return a.Allows("system:write")
}

// SessionResolver 由 IAM 领域实现，为 HTTP 中间件与后台任务提供唯一实时权限与身份解析入口。
type SessionResolver interface {
	CurrentActor(ctx context.Context, subject string) (Actor, error)
	CheckPermission(subject, permCode string) bool
}
