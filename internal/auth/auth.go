package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"ecopytick/internal/model"
)

// JWTClaims 自定义 JWT 载荷
type JWTClaims struct {
	Sub  string     `json:"sub"`  // 账号 ID（master/slave/admin）
	Role model.Role `json:"role"` // 角色
	jwt.RegisteredClaims
}

type Auth struct {
	secret []byte
	ttl    time.Duration
}

func New(secret string, ttlMinutes int) *Auth {
	if ttlMinutes <= 0 {
		ttlMinutes = 1440
	}
	return &Auth{secret: []byte(secret), ttl: time.Duration(ttlMinutes) * time.Minute}
}

// IssueToken 为指定账号签发 JWT
func (a *Auth) IssueToken(sub string, role model.Role) (string, error) {
	now := time.Now()
	claims := JWTClaims{
		Sub:  sub,
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(a.ttl)),
			Subject:   sub,
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(a.secret)
}

// ParseToken 校验并解析 JWT
func (a *Auth) ParseToken(t string) (*JWTClaims, error) {
	parsed, err := jwt.ParseWithClaims(t, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return a.secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*JWTClaims)
	if !ok || !parsed.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
