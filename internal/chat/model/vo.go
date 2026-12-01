package model

import "example.com/base/pkg/types"

// ConversationVO 仅返回公开会话字段。
type ConversationVO struct {
	ID      types.BigInt `json:"id" swaggertype:"string"`
	Kind    string       `json:"kind"`
	Name    string       `json:"name"`
	OwnerID types.BigInt `json:"ownerId" swaggertype:"string"`
}

// MessageVO 是 HTTP 确认与实时推送使用的同一消息结构。
type MessageVO struct {
	ID             types.BigInt    `json:"id" swaggertype:"string"`
	ConversationID types.BigInt    `json:"conversationId" swaggertype:"string"`
	SenderID       types.BigInt    `json:"senderId" swaggertype:"string"`
	ClientID       string          `json:"clientId"`
	Content        string          `json:"content"`
	CreateTime     types.LocalTime `json:"createTime"`
}

// HistoryVO 返回游标分页，首次历史查询为倒序，afterId 补拉为正序。
type HistoryVO struct {
	List       []MessageVO  `json:"list"`
	HasMore    bool         `json:"hasMore"`
	NextCursor types.BigInt `json:"nextCursor" swaggertype:"string"`
}

// Event 是 WebSocket 服务端事件信封。
type Event struct {
	Type string    `json:"type"`
	Data MessageVO `json:"data"`
}

// TicketVO 是短时单次使用的 WebSocket 升级凭证。
type TicketVO struct {
	Ticket    string `json:"ticket"`
	ExpiresIn int    `json:"expiresIn"`
}
