package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	response "example.com/base/internal/common"
	"example.com/base/pkg/errs"
)

// ErrorHandler 统一输出错误并在请求边界记录一次。
func ErrorHandler(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}
		err := c.Errors.Last().Err
		var ae *errs.AppError
		if !errors.As(err, &ae) {
			ae = errs.Internal(err)
		}
		if ae.HTTPStatus >= 500 {
			log.Error("request failed", zap.String("requestId", c.GetString("requestId")), zap.String("path", c.Request.URL.Path), zap.Error(err), zap.String("stack", ae.Stack))
		}
		if !c.Writer.Written() {
			response.FromAppError(c, ae)
		}
	}
}

// Recovery 将 panic 交给外层 ErrorHandler，避免泄漏堆栈。
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if v := recover(); v != nil {
				e := errs.Internal(fmt.Errorf("panic: %v", v))
				e.Stack = string(debug.Stack())
				_ = c.Error(e)
				c.Abort()
			}
		}()
		c.Next()
	}
}

// RequestID 为日志与响应生成服务端可信的请求标识。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		id := hex.EncodeToString(b[:])
		c.Set("requestId", id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

// AccessLog 不记录请求体、查询串和令牌。
func AccessLog(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info("request", zap.String("requestId", c.GetString("requestId")), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Int("status", c.Writer.Status()), zap.Duration("duration", time.Since(start)))
	}
}

// BodyLimit 防止 JSON 请求体无界读取。
func BodyLimit(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) { c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit); c.Next() }
}
