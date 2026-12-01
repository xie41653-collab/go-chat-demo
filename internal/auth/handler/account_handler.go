package handler

import (
	"github.com/gin-gonic/gin"

	"example.com/base/internal/auth/model"
	"example.com/base/internal/auth/service"
	response "example.com/base/internal/common"
	appContext "example.com/base/internal/common/context"
	"example.com/base/internal/common/validator"
)

// Handler 处理账户 HTTP 边界。
type Handler struct{ svc *service.Service }

// NewHandler 注入账户业务。
func NewHandler(svc *service.Service) *Handler { return &Handler{svc: svc} }

// RegisterPublicRoutes 装配注册与登录。
func (h *Handler) RegisterPublicRoutes(r *gin.RouterGroup) {
	r.POST("/register", h.Register)
	r.POST("/login", h.Login)
}

// RegisterRoutes 装配登录后的账户接口。
func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/auth/me", h.Get)
	r.GET("/chat/users", h.Page)
}

// RequireActive 在每次聊天请求前检查账户是否仍可用。
func (h *Handler) RequireActive() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := appContext.GetCurrentUserID(c)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		if _, err := h.svc.Get(c.Request.Context(), id); err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		c.Next()
	}
}

// Register 创建账户。
// @Summary 注册聊天账户
// @Tags 01.账户接口
// @Accept json
// @Param body body model.RegisterForm true "注册信息"
// @Success 200 {object} common.Result{data=model.UserVO}
// @Router /api/v1/auth/register [post]
func (h *Handler) Register(c *gin.Context) {
	var f model.RegisterForm
	if err := validator.BindJSON(c, &f); err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.Register(c.Request.Context(), &f)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// Login 签发访问令牌。
// @Summary 用户登录
// @Tags 01.账户接口
// @Accept json
// @Param body body model.LoginForm true "登录信息"
// @Success 200 {object} common.Result{data=model.LoginVO}
// @Router /api/v1/auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var f model.LoginForm
	if err := validator.BindJSON(c, &f); err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.Login(c.Request.Context(), &f)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// Get 返回当前账户。
// @Summary 获取当前用户
// @Tags 01.账户接口
// @Security BearerAuth
// @Success 200 {object} common.Result{data=model.UserVO}
// @Router /api/v1/auth/me [get]
func (h *Handler) Get(c *gin.Context) {
	id, err := appContext.GetCurrentUserID(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// Page 查询通讯录。
// @Summary 分页查询聊天用户
// @Tags 03.聊天接口
// @Security BearerAuth
// @Param query query model.Query false "查询条件"
// @Success 200 {object} common.Result
// @Router /api/v1/chat/users [get]
func (h *Handler) Page(c *gin.Context) {
	var q model.Query
	if err := validator.BindQuery(c, &q); err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.Page(c.Request.Context(), &q)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.OkPaged(c, out)
}
