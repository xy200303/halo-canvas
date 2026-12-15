package middleware

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/opregistry"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
)

const (
	CtxKeyUserID = "halo_user_id"
	CtxKeyRole   = "halo_role"
)

// PolicyEvaluator decouples HTTP route guards from the underlying Casbin SyncedEnforcer in module/iam.
// Software membership tiers (free / monthly / lifetime, etc.) are intentionally excluded from RBAC.
type PolicyEvaluator interface {
	HasPermission(roleCode, permCode string) bool
}

type Access struct {
	jwtSecret string
	evaluator PolicyEvaluator
}

func NewAccess(jwtSecret string, evaluator ...PolicyEvaluator) *Access {
	var ev PolicyEvaluator
	if len(evaluator) > 0 {
		ev = evaluator[0]
	}
	return &Access{
		jwtSecret: jwtSecret,
		evaluator: ev,
	}
}

func NormalizeRoleCode(raw string) string {
	r := strings.TrimSpace(raw)
	if r == "super_admin" {
		return "admin"
	}
	if r == "" {
		return "user"
	}
	return r
}

func (a *Access) OptionalUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		if claims, err := a.parseBearer(c); err == nil && claims != nil {
			c.Set(CtxKeyUserID, claims.UserID)
			c.Set(CtxKeyRole, NormalizeRoleCode(claims.Role))
		}
		c.Next()
	}
}

func (a *Access) RequireUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, err := a.parseBearer(c)
		if err != nil {
			response.Fail(c, errs.Unauthorized())
			c.Abort()
			return
		}
		c.Set(CtxKeyUserID, claims.UserID)
		c.Set(CtxKeyRole, NormalizeRoleCode(claims.Role))
		c.Next()
	}
}

// Require enforces an Admin RBAC permission code registered in opregistry.Default via Casbin.
func (a *Access) Require(permCode string) gin.HandlerFunc {
	if !opregistry.Default.Exists(permCode) {
		panic("unregistered permission code: " + permCode)
	}
	return func(c *gin.Context) {
		claims, err := a.parseBearer(c)
		if err != nil {
			response.Fail(c, errs.Unauthorized())
			c.Abort()
			return
		}
		roleCode := NormalizeRoleCode(claims.Role)
		allowed := false
		if a.evaluator != nil {
			allowed = a.evaluator.HasPermission(roleCode, permCode)
		} else {
			allowed = roleCode == "admin"
		}
		if !allowed {
			response.Fail(c, errs.Forbidden(errs.CodeForbidden))
			c.Abort()
			return
		}
		c.Set(CtxKeyUserID, claims.UserID)
		c.Set(CtxKeyRole, roleCode)
		c.Next()
	}
}

// OwnsPhone performs fail-closed row-level ownership verification by user phone primary key.
func (a *Access) OwnsPhone(c *gin.Context, ownerPhone string) bool {
	target := strings.TrimSpace(ownerPhone)
	caller := strings.TrimSpace(c.GetString(CtxKeyUserID))
	if target == "" || caller == "" {
		return false
	}
	if NormalizeRoleCode(c.GetString(CtxKeyRole)) == "admin" {
		return true
	}
	return caller == target
}

func (a *Access) CheckOwner(c *gin.Context, ownerPhone string) error {
	if !a.OwnsPhone(c, ownerPhone) {
		return errs.Forbidden(errs.CodeForbidden)
	}
	return nil
}

// PermsSubset enforces the anti-privilege-escalation rule: granted permissions must be a subset of operator's own permissions.
func PermsSubset(operatorPerms, grantedPerms []string) error {
	owned := make(map[string]struct{}, len(operatorPerms))
	for _, p := range operatorPerms {
		owned[strings.TrimSpace(p)] = struct{}{}
	}
	for _, g := range grantedPerms {
		trimmed := strings.TrimSpace(g)
		if trimmed == "" {
			continue
		}
		if _, ok := owned[trimmed]; !ok {
			return errs.Forbidden(errs.CodeForbidden)
		}
	}
	return nil
}

func (a *Access) parseBearer(c *gin.Context) (*crypto.SessionClaims, error) {
	token := ""
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	} else if strings.HasPrefix(header, "Token ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Token "))
	} else if xAPIKey := strings.TrimSpace(c.GetHeader("x-api-key")); xAPIKey != "" {
		token = xAPIKey
	} else if gAPIKey := strings.TrimSpace(c.GetHeader("x-goog-api-key")); gAPIKey != "" {
		token = gAPIKey
	} else if qKey := strings.TrimSpace(c.Query("key")); qKey != "" {
		token = qKey
	}
	if token == "" {
		return nil, crypto.ErrInvalidToken
	}
	return crypto.VerifyHS256(a.jwtSecret, token, time.Now())
}
