package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"

	"example.com/base/internal/common/config"
	appContext "example.com/base/internal/common/context"
	"example.com/base/pkg/types"
)

// Claims 绑定用户权限和标准 JWT 校验字段。
type Claims struct {
	Permissions []string `json:"permissions"`
	jwt.RegisteredClaims
}

// TokenManager 在 JWT 与有状态 Redis 会话间提供统一契约。
type TokenManager interface {
	Issue(context.Context, appContext.User) (string, error)
	Parse(context.Context, string) (appContext.User, error)
}
type manager struct {
	cfg   config.Security
	redis *redis.Client
}

// NewTokenManager 显式注入可选 Redis 客户端。
func NewTokenManager(c config.Security, client *redis.Client) (TokenManager, error) {
	if len(c.Secret) < 32 || c.TTL < time.Second || c.Issuer == "" || c.Audience == "" {
		return nil, fmt.Errorf("令牌配置无效")
	}
	if c.Mode != "jwt" && c.Mode != "redis" {
		return nil, fmt.Errorf("令牌模式无效")
	}
	if c.Mode == "redis" && client == nil {
		return nil, fmt.Errorf("Redis 会话缺少客户端")
	}
	return &manager{cfg: c, redis: client}, nil
}
func (m *manager) Issue(ctx context.Context, u appContext.User) (string, error) {
	if u.ID <= 0 {
		return "", fmt.Errorf("用户 ID 无效")
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	id := hex.EncodeToString(buf)
	now := time.Now()
	exp := now.Add(m.cfg.TTL)
	claims := Claims{Permissions: u.Permissions, RegisteredClaims: jwt.RegisteredClaims{Issuer: m.cfg.Issuer, Subject: strconv.FormatInt(int64(u.ID), 10), Audience: jwt.ClaimStrings{m.cfg.Audience}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(exp), ID: id}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(m.cfg.Secret))
	if err != nil {
		return "", err
	}
	if m.cfg.Mode == "redis" {
		if err := m.redis.Set(ctx, "base:auth:session:"+id, claims.Subject, time.Until(exp)).Err(); err != nil {
			return "", fmt.Errorf("保存会话: %w", err)
		}
	}
	return token, nil
}
func (m *manager) Parse(ctx context.Context, raw string) (appContext.User, error) {
	var claims Claims
	_, err := jwt.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) { return []byte(m.cfg.Secret), nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(m.cfg.Issuer), jwt.WithAudience(m.cfg.Audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil {
		return appContext.User{}, err
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 || claims.ID == "" {
		return appContext.User{}, fmt.Errorf("无效令牌身份")
	}
	if m.cfg.Mode == "redis" {
		subject, err := m.redis.Get(ctx, "base:auth:session:"+claims.ID).Result()
		if err != nil || subject != claims.Subject {
			return appContext.User{}, fmt.Errorf("会话失效")
		}
	}
	return appContext.User{ID: types.BigInt(id), Permissions: claims.Permissions}, nil
}
