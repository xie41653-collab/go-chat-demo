package common

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"example.com/base/pkg/constant"
	"example.com/base/pkg/errs"
	"example.com/base/pkg/model"
)

// Result 是所有 API 的统一响应信封。
type Result struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

// Ok 输出成功结果。
func Ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Result{Code: constant.Success, Msg: "成功", Data: data})
}

// OkMsg 输出业务成功提示。
func OkMsg(c *gin.Context, msg string) {
	c.JSON(http.StatusOK, Result{Code: constant.Success, Msg: msg})
}

// OkPaged 输出带分页信息的数据。
func OkPaged[T any](c *gin.Context, data *model.PagedData[T]) { Ok(c, data) }

// FromAppError 仅由全局错误中间件调用。
func FromAppError(c *gin.Context, e *errs.AppError) {
	c.AbortWithStatusJSON(e.HTTPStatus, Result{Code: e.Code, Msg: e.Msg})
}
