package validator

import (
	"github.com/gin-gonic/gin"

	"example.com/base/pkg/errs"
)

// BindJSON 避免 Gin 自动写入未经统一处理的错误响应。
func BindJSON(c *gin.Context, v any) error {
	if err := c.ShouldBindJSON(v); err != nil {
		e := errs.BadRequest("请求体格式或字段校验失败")
		e.Err = err
		return e
	}
	return nil
}

// BindQuery 将绑定错误交由统一错误中间件处理。
func BindQuery(c *gin.Context, v any) error {
	if err := c.ShouldBindQuery(v); err != nil {
		e := errs.BadRequest("查询参数格式或字段校验失败")
		e.Err = err
		return e
	}
	return nil
}
