package auth

import (
	"strings"

	"github.com/gin-gonic/gin"

	appContext "example.com/base/internal/common/context"
	"example.com/base/pkg/errs"
)

// Middleware 校验 Bearer 令牌后才允许业务访问身份。
func Middleware(tokens TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			_ = c.Error(errs.Unauthorized("缺少有效的 Bearer 令牌"))
			c.Abort()
			return
		}
		u, err := tokens.Parse(c.Request.Context(), parts[1])
		if err != nil {
			_ = c.Error(errs.Unauthorized("令牌无效或已过期"))
			c.Abort()
			return
		}
		appContext.SetCurrentUser(c, u)
		c.Next()
	}
}

// RequirePermission 使用精确权限点匹配，默认拒绝访问。
func RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, err := appContext.GetCurrentUser(c)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		for _, p := range u.Permissions {
			if p == permission {
				c.Next()
				return
			}
		}
		_ = c.Error(errs.Forbidden())
		c.Abort()
	}
}
