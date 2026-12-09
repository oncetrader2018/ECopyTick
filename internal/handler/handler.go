package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"ecopytick/internal/auth"
	"ecopytick/internal/config"
	"ecopytick/internal/model"
	"ecopytick/internal/service"
)

// Handlers 聚合所有 HTTP 处理函数
type Handlers struct {
	svc  *service.Service
	auth *auth.Auth
	cfg  *config.Config
}

func New(svc *service.Service, a *auth.Auth, cfg *config.Config) *Handlers {
	return &Handlers{svc: svc, auth: a, cfg: cfg}
}

// claimsKey 用于在上下文中传递 JWT 声明
type ctxKey string

const claimsCtxKey ctxKey = "claims"

// JWTAuth 鉴权中间件（PRD A-03）
func (h *Handlers) JWTAuth(roles ...model.Role) gin.HandlerFunc {
	allowed := map[model.Role]bool{}
	for _, r := range roles {
		allowed[r] = true
	}
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing authorization"})
			return
		}
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization format"})
			return
		}
		claims, err := h.auth.ParseToken(parts[1])
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		if len(allowed) > 0 && !allowed[claims.Role] {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "role not permitted"})
			return
		}
		c.Set(string(claimsCtxKey), claims)
		c.Next()
	}
}

func claimsOf(c *gin.Context) *auth.JWTClaims {
	v, ok := c.Get(string(claimsCtxKey))
	if !ok {
		return nil
	}
	return v.(*auth.JWTClaims)
}

func nowMillis() int64 { return time.Now().UnixMilli() }

func mustJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
