package middleware

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	iamcontract "halo-canvas/internal/module/iam/contract"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/opregistry"
	"halo-canvas/internal/shared/response"
)

const (
	ctxKeyActor = "halo_actor"
)

// Access 统一承载会话认证与单点 Casbin 操作权限网关。
type Access struct {
	JWTSecret string
	Sessions  iamcontract.SessionResolver
	Registry  *opregistry.Registry
}

func NewAccess(jwtSecret string, sessions iamcontract.SessionResolver, reg *opregistry.Registry) *Access {
	if reg == nil {
		reg = opregistry.Default
	}
	return &Access{
		JWTSecret: jwtSecret,
		Sessions:  sessions,
		Registry:  reg,
	}
}

// Actor 从当前 HTTP 上下文读取已通过 AuthSession / Require 验证的操作人。
func Actor(c *gin.Context) (iamcontract.Actor, bool) {
	if c == nil {
		return iamcontract.Actor{}, false
	}
	val, exists := c.Get(ctxKeyActor)
	if !exists {
		return iamcontract.Actor{}, false
	}
	actor, ok := val.(iamcontract.Actor)
	return actor, ok && actor.Authenticated()
}

// OptionalSession 尝试解析登录身份但不强制拒绝匿名访问（用于作品广场等公开+登录态混合接口）。
func (a *Access) OptionalSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		if actor, err := a.resolveActor(c); err == nil && actor.Authenticated() {
			c.Set(ctxKeyActor, actor)
		}
		c.Next()
	}
}

// AuthSession 要求有效登录身份，按账号当前状态与 Casbin 实时权限构造 Actor。
func (a *Access) AuthSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, err := a.resolveActor(c)
		if err != nil {
			response.Fail(c, err)
			c.Abort()
			return
		}
		if !actor.Authenticated() {
			response.Fail(c, errs.Unauthorized())
			c.Abort()
			return
		}
		c.Set(ctxKeyActor, actor)
		c.Next()
	}
}

// RequireAdminConsole 校验登录身份并要求至少持有一项非 client:* 的运营管理后台权限。
func (a *Access) RequireAdminConsole() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, err := a.resolveActor(c)
		if err != nil {
			response.Fail(c, err)
			c.Abort()
			return
		}
		if !actor.Authenticated() {
			response.Fail(c, errs.Unauthorized())
			c.Abort()
			return
		}
		if !actor.HasAdminConsoleAccess() {
			response.Fail(c, errs.Forbidden(errs.CodeAdminAccessDenied))
			c.Abort()
			return
		}
		c.Set(ctxKeyActor, actor)
		c.Next()
	}
}

// Require 校验登录身份并要求同时具备列出的全部已注册操作权限（单点收敛调用）。
func (a *Access) Require(perms ...string) gin.HandlerFunc {
	for _, perm := range perms {
		if !a.Registry.Exists(perm) {
			panic("unregistered permission code in Require(): " + perm)
		}
	}
	return func(c *gin.Context) {
		actor, err := a.resolveActor(c)
		if err != nil {
			response.Fail(c, err)
			c.Abort()
			return
		}
		if !actor.Authenticated() {
			response.Fail(c, errs.Unauthorized())
			c.Abort()
			return
		}
		if err := actor.Require(perms...); err != nil {
			response.Fail(c, err)
			c.Abort()
			return
		}
		c.Set(ctxKeyActor, actor)
		c.Next()
	}
}

func requestPath(c *gin.Context) string {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return ""
	}
	return c.Request.URL.Path
}

func (a *Access) resolveActor(c *gin.Context) (iamcontract.Actor, error) {
	if existing, ok := Actor(c); ok {
		return existing, nil
	}
	claims, err := a.parseBearer(c)
	if err != nil || claims == nil {
		return iamcontract.Actor{}, errs.Unauthorized()
	}
	reqPath := requestPath(c)
	if strings.HasPrefix(reqPath, "/admin/api/") && strings.EqualFold(strings.TrimSpace(claims.Scope), "client") {
		return iamcontract.Actor{}, errs.Forbidden(errs.CodeAdminAccessDenied)
	}
	subject := strings.TrimSpace(claims.UserID)
	if subject == "" {
		subject = strings.TrimSpace(claims.Phone)
	}
	if subject == "" {
		return iamcontract.Actor{}, errs.Unauthorized()
	}
	claimVer := claims.TokenVersion
	if claimVer <= 0 {
		claimVer = 1
	}
	if a.Sessions == nil {
		return iamcontract.NewActorWithTokenVersion(subject, claims.Phone, "", claimVer, nil, []string{"client:workspace"}), nil
	}
	actor, err := a.Sessions.CurrentActor(c.Request.Context(), subject)
	if err != nil {
		return iamcontract.Actor{}, err
	}
	actorVer := actor.TokenVersion
	if actorVer <= 0 {
		actorVer = 1
	}
	if claimVer != actorVer {
		return iamcontract.Actor{}, errs.Unauthorized()
	}
	return actor, nil
}

func (a *Access) parseBearer(c *gin.Context) (*crypto.SessionClaims, error) {
	token := ""
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	reqPath := requestPath(c)
	isGateway := reqPath == "/gw" || strings.HasPrefix(reqPath, "/gw/")

	if len(header) > 7 && strings.EqualFold(header[:7], "Bearer ") {
		token = strings.TrimSpace(header[7:])
	} else if isGateway {
		if len(header) > 6 && strings.EqualFold(header[:6], "Token ") {
			token = strings.TrimSpace(header[6:])
		} else if xAPIKey := strings.TrimSpace(c.GetHeader("x-api-key")); xAPIKey != "" {
			token = xAPIKey
		} else if gAPIKey := strings.TrimSpace(c.GetHeader("x-goog-api-key")); gAPIKey != "" {
			token = gAPIKey
		} else if qKey := strings.TrimSpace(c.Query("key")); qKey != "" {
			token = qKey
		}
	}
	if token == "" {
		return nil, crypto.ErrInvalidToken
	}
	return crypto.VerifyHS256(a.JWTSecret, token, time.Now())
}
