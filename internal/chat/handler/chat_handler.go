package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	accountservice "example.com/base/internal/auth/service"
	"example.com/base/internal/chat/model"
	"example.com/base/internal/chat/realtime"
	"example.com/base/internal/chat/service"
	response "example.com/base/internal/common"
	appContext "example.com/base/internal/common/context"
	"example.com/base/internal/common/validator"
	"example.com/base/pkg/errs"
	"example.com/base/pkg/types"
)

// Handler 将 HTTP 请求映射到聊天业务，成员权限由 Service 检查。
type Handler struct {
	svc      *service.Service
	accounts *accountservice.Service
	hub      *realtime.Hub
}

// NewHandler 显式注入业务、身份验证与在线连接管理器。
func NewHandler(svc *service.Service, accounts *accountservice.Service, hub *realtime.Hub) *Handler {
	return &Handler{svc: svc, accounts: accounts, hub: hub}
}

// RegisterRoutes 注册仅登录用户可访问的聊天接口。
func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.POST("/chat/direct-conversations", h.CreateDirect)
	r.POST("/chat/group-conversations", h.CreateGroup)
	r.GET("/chat/conversations", h.Page)
	r.GET("/chat/conversations/:conversationId/members", h.Members)
	r.POST("/chat/conversations/:conversationId/members", h.AddMembers)
	r.DELETE("/chat/conversations/:conversationId/members/me", h.Leave)
	r.GET("/chat/conversations/:conversationId/messages", h.History)
	r.POST("/chat/conversations/:conversationId/messages", h.Send)
	r.POST("/chat/ws-tickets", h.Ticket)
}

// RegisterWebSocket 使用单次凭证认证，不能直接附加长期令牌。
func (h *Handler) RegisterWebSocket(r *gin.RouterGroup) { r.GET("/chat/ws", h.Connect) }
func identity(c *gin.Context) (types.BigInt, error)     { return appContext.GetCurrentUserID(c) }
func ids(c *gin.Context) (types.BigInt, types.BigInt, error) {
	user, err := identity(c)
	if err != nil {
		return 0, 0, err
	}
	id, err := strconv.ParseInt(c.Param("conversationId"), 10, 64)
	if err != nil || id <= 0 {
		return 0, 0, errs.BadRequest("会话 ID 必须为正整数")
	}
	return types.BigInt(id), user, nil
}

// CreateDirect 创建或复用单聊。
// @Summary 创建或复用单聊
// @Tags 03.聊天接口
// @Security BearerAuth
// @Accept json
// @Param body body model.DirectForm true "请求参数"
// @Success 200 {object} common.Result{data=model.ConversationVO}
// @Router /api/v1/chat/direct-conversations [post]
func (h *Handler) CreateDirect(c *gin.Context) {
	user, err := identity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var f model.DirectForm
	if err := validator.BindJSON(c, &f); err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.CreateDirect(appContext.OperatorCtx(c), user, &f)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// CreateGroup 创建群聊。
// @Summary 创建群聊
// @Tags 03.聊天接口
// @Security BearerAuth
// @Accept json
// @Param body body model.GroupForm true "请求参数"
// @Success 200 {object} common.Result{data=model.ConversationVO}
// @Router /api/v1/chat/group-conversations [post]
func (h *Handler) CreateGroup(c *gin.Context) {
	user, err := identity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var f model.GroupForm
	if err := validator.BindJSON(c, &f); err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.CreateGroup(appContext.OperatorCtx(c), user, &f)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// Page 查询本人会话。
// @Summary 分页查询本人会话
// @Tags 03.聊天接口
// @Security BearerAuth
// @Param query query model.Query false "分页参数"
// @Success 200 {object} common.Result
// @Router /api/v1/chat/conversations [get]
func (h *Handler) Page(c *gin.Context) {
	user, err := identity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var q model.Query
	if err := validator.BindQuery(c, &q); err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.Page(c.Request.Context(), user, &q)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.OkPaged(c, out)
}

// Members 查询会话成员。
// @Summary 查询会话成员
// @Tags 03.聊天接口
// @Security BearerAuth
// @Param conversationId path string true "会话 ID"
// @Success 200 {object} common.Result
// @Router /api/v1/chat/conversations/{conversationId}/members [get]
func (h *Handler) Members(c *gin.Context) {
	id, user, err := ids(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.Members(c.Request.Context(), id, user)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// AddMembers 由群主邀请成员。
// @Summary 邀请群成员
// @Tags 03.聊天接口
// @Security BearerAuth
// @Accept json
// @Param conversationId path string true "会话 ID"
// @Param body body model.MembersForm true "成员列表"
// @Success 200 {object} common.Result
// @Router /api/v1/chat/conversations/{conversationId}/members [post]
func (h *Handler) AddMembers(c *gin.Context) {
	id, user, err := ids(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var f model.MembersForm
	if err := validator.BindJSON(c, &f); err != nil {
		_ = c.Error(err)
		return
	}
	if err := h.svc.AddMembers(appContext.OperatorCtx(c), id, user, &f); err != nil {
		_ = c.Error(err)
		return
	}
	response.OkMsg(c, "邀请成功")
}

// Leave 退出群聊。
// @Summary 退出群聊
// @Tags 03.聊天接口
// @Security BearerAuth
// @Param conversationId path string true "会话 ID"
// @Success 200 {object} common.Result
// @Router /api/v1/chat/conversations/{conversationId}/members/me [delete]
func (h *Handler) Leave(c *gin.Context) {
	id, user, err := ids(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	if err := h.svc.Leave(appContext.OperatorCtx(c), id, user); err != nil {
		_ = c.Error(err)
		return
	}
	response.OkMsg(c, "已退出群聊")
}

// Send 保存消息并确认，接收方由 WebSocket 实时获取。
// @Summary 发送文本消息
// @Tags 03.聊天接口
// @Security BearerAuth
// @Accept json
// @Param conversationId path string true "会话 ID"
// @Param body body model.MessageForm true "消息"
// @Success 200 {object} common.Result{data=model.MessageVO}
// @Router /api/v1/chat/conversations/{conversationId}/messages [post]
func (h *Handler) Send(c *gin.Context) {
	id, user, err := ids(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var f model.MessageForm
	if err := validator.BindJSON(c, &f); err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.Send(appContext.OperatorCtx(c), id, user, &f)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// History 按游标查询历史消息或补拉离线消息。
// @Summary 查询历史或补拉新消息
// @Tags 03.聊天接口
// @Security BearerAuth
// @Param conversationId path string true "会话 ID"
// @Param query query model.HistoryQuery false "游标参数"
// @Success 200 {object} common.Result{data=model.HistoryVO}
// @Router /api/v1/chat/conversations/{conversationId}/messages [get]
func (h *Handler) History(c *gin.Context) {
	id, user, err := ids(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var q model.HistoryQuery
	if err := validator.BindQuery(c, &q); err != nil {
		_ = c.Error(err)
		return
	}
	out, err := h.svc.History(c.Request.Context(), id, user, &q)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// Ticket 创建浏览器可用的一次性连接凭证。
// @Summary 获取 WebSocket 一次性凭证
// @Tags 03.聊天接口
// @Security BearerAuth
// @Success 200 {object} common.Result{data=model.TicketVO}
// @Router /api/v1/chat/ws-tickets [post]
func (h *Handler) Ticket(c *gin.Context) {
	user, err := identity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	parts := strings.Fields(c.GetHeader("Authorization"))
	if len(parts) != 2 {
		_ = c.Error(errs.Unauthorized("缺少令牌"))
		return
	}
	out, err := h.hub.IssueTicket(user, parts[1])
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Ok(c, out)
}

// Connect 升级为只接收实时事件的 WebSocket。
// @Summary 建立 WebSocket 连接
// @Tags 03.聊天接口
// @Param ticket query string true "30 秒有效且仅能使用一次的凭证"
// @Success 101 {string} string "WebSocket 升级成功"
// @Router /api/v1/chat/ws [get]
func (h *Handler) Connect(c *gin.Context) {
	if err := h.hub.Serve(c.Writer, c.Request, h.accounts.Validate); err != nil {
		_ = c.Error(realtime.HTTPError(err))
		return
	}
}
