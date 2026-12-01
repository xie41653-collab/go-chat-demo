package auth

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"example.com/base/internal/common/config"
	appContext "example.com/base/internal/common/context"
)

func TestTokenValidation(t *testing.T) {
	cfg := config.Security{Mode: "jwt", Secret: "01234567890123456789012345678901", Issuer: "test", Audience: "api", TTL: time.Hour}
	manager, err := NewTokenManager(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := manager.Issue(context.Background(), appContext.User{ID: 42, Permissions: []string{"chat:message:send"}})
	if err != nil {
		t.Fatal(err)
	}
	u, err := manager.Parse(context.Background(), raw)
	if err != nil || u.ID != 42 {
		t.Fatalf("round trip: %+v %v", u, err)
	}
	for _, tc := range []struct {
		name     string
		method   jwt.SigningMethod
		issuer   string
		audience string
		expires  time.Time
	}{
		{"wrong algorithm", jwt.SigningMethodHS384, "test", "api", time.Now().Add(time.Hour)},
		{"wrong issuer", jwt.SigningMethodHS256, "other", "api", time.Now().Add(time.Hour)},
		{"wrong audience", jwt.SigningMethodHS256, "test", "other", time.Now().Add(time.Hour)},
		{"expired", jwt.SigningMethodHS256, "test", "api", time.Now().Add(-time.Minute)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := jwt.NewWithClaims(tc.method, Claims{RegisteredClaims: jwt.RegisteredClaims{Issuer: tc.issuer, Audience: jwt.ClaimStrings{tc.audience}, Subject: "42", ID: "abc", ExpiresAt: jwt.NewNumericDate(tc.expires)}})
			raw, err := token.SignedString([]byte(cfg.Secret))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := manager.Parse(context.Background(), raw); err == nil {
				t.Fatal("invalid token accepted")
			}
		})
	}
}
