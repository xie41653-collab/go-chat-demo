package middleware

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"example.com/base/pkg/errs"
)

type window struct {
	start time.Time
	count int
}

// RateLimit 限制单实例中的固定时间窗请求数，并限制内存中的键总数。
func RateLimit(limit int, period time.Duration, key func(*gin.Context) string) gin.HandlerFunc {
	var mu sync.Mutex
	entries := make(map[string]window)
	return func(c *gin.Context) {
		now := time.Now()
		k := key(c)
		mu.Lock()
		w := entries[k]
		if w.start.IsZero() || now.Sub(w.start) >= period {
			if len(entries) >= 4096 {
				for id, item := range entries {
					if now.Sub(item.start) >= period {
						delete(entries, id)
					}
				}
			}
			w = window{start: now}
		}
		allowed := w.count < limit && (len(entries) < 4096 || entries[k].count > 0)
		if allowed {
			w.count++
			entries[k] = w
		}
		mu.Unlock()
		if !allowed {
			c.Header("Retry-After", "60")
			_ = c.Error(&errs.AppError{Code: "A0429", Msg: "请求过于频繁，请稍后再试", HTTPStatus: 429})
			c.Abort()
			return
		}
		c.Next()
	}
}
