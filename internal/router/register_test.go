package router

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"example.com/base/internal/common/auth"
	"example.com/base/internal/common/config"
	appContext "example.com/base/internal/common/context"
)

func TestHTTPBoundaries(t *testing.T) {
	cfg := &config.Config{Server: config.Server{Mode: "test", MaxBodyBytes: 1024}, Security: config.Security{Mode: "jwt", Secret: "01234567890123456789012345678901", Issuer: "test", Audience: "api", TTL: time.Hour}}
	tokens, err := auth.NewTokenManager(cfg.Security, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(Dependencies{Config: cfg, Log: zap.NewNop(), Tokens: tokens})
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range r.Routes() {
		if strings.HasPrefix(route.Path, "/api/v1/") && !strings.HasPrefix(route.Path, "/api/v1/auth/") && !strings.HasPrefix(route.Path, "/api/v1/chat/") {
			t.Fatalf("unexpected business route: %s %s", route.Method, route.Path)
		}
	}
	raw, err := tokens.Issue(context.Background(), appContext.User{ID: 1, Permissions: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, token, code string
		status                    int
	}{
		{"GET", "/healthz", "", "00000", 200},
		{"GET", "/readyz", "", "B0503", 503},
		{"POST", "/api/v1/auth/register", "", "B0503", 503},
		{"GET", "/missing", "", "A0404", 404},
		{"POST", "/healthz", "", "A0405", 405},
		{"GET", "/api/v1/chat/conversations", "", "A0301", 401},
		{"GET", "/api/v1/chat/conversations", raw, "B0503", 503},
	} {
		t.Run(tc.method+tc.path+tc.token[:min(4, len(tc.token))], func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			var body struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || body.Code != tc.code {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if w.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing request ID")
			}
		})
	}
	r.GET("/panic", func(c *gin.Context) { panic("secret detail") })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if w.Code != 500 || strings.Contains(w.Body.String(), "secret detail") {
		t.Fatalf("panic response: %d %s", w.Code, w.Body.String())
	}
}
