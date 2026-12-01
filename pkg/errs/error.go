package errs

import (
	"net/http"

	"example.com/base/pkg/constant"
)

// AppError 将公开消息与内部错误分离。
type AppError struct {
	Code       string `json:"code"`
	Msg        string `json:"msg"`
	HTTPStatus int    `json:"-"`
	Err        error  `json:"-"`
	Stack      string `json:"-"`
}

// Error 实现 error 接口，仅供服务端记录。
func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}
	return e.Msg
}

// Unwrap 支持 errors.Is/As。
func (e *AppError) Unwrap() error { return e.Err }

// BadRequest 表示参数或业务规则不满足。
func BadRequest(msg string) *AppError {
	return &AppError{Code: constant.InvalidArgument, Msg: msg, HTTPStatus: http.StatusBadRequest}
}

// Unauthorized 表示身份无效。
func Unauthorized(msg string) *AppError {
	return &AppError{Code: constant.Unauthenticated, Msg: msg, HTTPStatus: http.StatusUnauthorized}
}

// Forbidden 表示缺少权限。
func Forbidden() *AppError {
	return &AppError{Code: constant.Forbidden, Msg: "无权访问", HTTPStatus: http.StatusForbidden}
}

// NotFound 表示资源不存在。
func NotFound() *AppError {
	return &AppError{Code: constant.NotFound, Msg: "资源不存在", HTTPStatus: http.StatusNotFound}
}

// Conflict 表示唯一键冲突。
func Conflict() *AppError {
	return &AppError{Code: constant.Conflict, Msg: "资源编码已存在", HTTPStatus: http.StatusConflict}
}

// Internal 隐藏内部错误详情。
func Internal(err error) *AppError {
	return &AppError{Code: constant.Internal, Msg: "服务内部错误", HTTPStatus: http.StatusInternalServerError, Err: err}
}

// Unavailable 表示依赖尚未就绪。
func Unavailable() *AppError {
	return &AppError{Code: constant.Unavailable, Msg: "服务依赖未就绪", HTTPStatus: http.StatusServiceUnavailable}
}
