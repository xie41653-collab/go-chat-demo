package context

import (
	"context"

	"github.com/gin-gonic/gin"

	"example.com/base/pkg/errs"
	"example.com/base/pkg/gormx"
	"example.com/base/pkg/types"
)

const userKey = "base.current_user"

// User 是通过令牌认证的最小身份。
type User struct {
	ID          types.BigInt `json:"id"`
	Permissions []string     `json:"permissions"`
}

// SetCurrentUser 只由认证中间件写入可信身份。
func SetCurrentUser(c *gin.Context, u User) { c.Set(userKey, u) }

// GetCurrentUser 拒绝缺失或不合法的身份。
func GetCurrentUser(c *gin.Context) (User, error) {
	v, ok := c.Get(userKey)
	if !ok {
		return User{}, errs.Unauthorized("请先登录")
	}
	u, ok := v.(User)
	if !ok || u.ID <= 0 {
		return User{}, errs.Unauthorized("身份无效")
	}
	return u, nil
}

// GetCurrentUserID 返回已认证用户 ID。
func GetCurrentUserID(c *gin.Context) (types.BigInt, error) {
	u, err := GetCurrentUser(c)
	return u.ID, err
}

// OperatorCtx 将当前身份传递给不依赖 Gin 的审计回调。
func OperatorCtx(c *gin.Context) context.Context {
	u, err := GetCurrentUser(c)
	if err != nil {
		return c.Request.Context()
	}
	return gormx.WithOperator(c.Request.Context(), u.ID)
}
