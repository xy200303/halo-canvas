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

var rolePermissions = map[string]map[string]bool{
	"super_admin": {"*": true},
	"operator": {
		"dashboard:read": true,
		"billing:read":   true,
		"models:read":    true,
		"models:write":   true,
		"content:read":   true,
		"content:write":  true,
		"system:read":    true,
	},
	"finance": {
		"dashboard:read": true,
		"billing:read":   true,
		"billing:write":  true,
		"system:read":    true,
	},
}

type Access struct {
	jwtSecret string
}

func NewAccess(jwtSecret string) *Access {
	return &Access{jwtSecret: jwtSecret}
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
		c.Set(CtxKeyRole, claims.Role)
		c.Next()
	}
}

// Require enforces an Admin RBAC permission code registered in opregistry.Default.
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
		perms := rolePermissions[claims.Role]
		if len(perms) == 0 || (!perms["*"] && !perms[permCode]) {
			response.Fail(c, errs.Forbidden(errs.CodeForbidden))
			c.Abort()
			return
		}
		c.Set(CtxKeyUserID, claims.UserID)
		c.Set(CtxKeyRole, claims.Role)
		c.Next()
	}
}

func (a *Access) parseBearer(c *gin.Context) (*crypto.SessionClaims, error) {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if !strings.HasPrefix(header, "Bearer ") {
		return nil, crypto.ErrInvalidToken
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	return crypto.VerifyHS256(a.jwtSecret, token, time.Now())
}
