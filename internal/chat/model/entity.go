package model

import (
	basemodel "example.com/base/pkg/model"
	"example.com/base/pkg/types"
)

// 会话类型用于区分唯一的双人会话与群聊。
const (
	Direct = "direct"
	Group  = "group"
)

// Conversation 保存会话元数据；单聊使用规范化双方 ID 唯一键。
type Conversation struct {
	ID        types.BigInt `gorm:"column:id;primaryKey;autoIncrement" json:"id" swaggertype:"string"`
	Kind      string       `gorm:"column:kind;size:10;not null" json:"kind"`
	Name      string       `gorm:"column:name;size:100;not null" json:"name"`
	OwnerID   types.BigInt `gorm:"column:owner_id;not null" json:"ownerId" swaggertype:"string"`
	DirectKey *string      `gorm:"column:direct_key;size:64;uniqueIndex" json:"-"`
	basemodel.BaseEntity
}

// TableName 固定会话表。
func (Conversation) TableName() string { return "chat_conversation" }

// Member 保存成员资格，退出采用软删除。
type Member struct {
	ID             types.BigInt `gorm:"column:id;primaryKey;autoIncrement" json:"id" swaggertype:"string"`
	ConversationID types.BigInt `gorm:"column:conversation_id;uniqueIndex:uk_member;not null" json:"conversationId" swaggertype:"string"`
	UserID         types.BigInt `gorm:"column:user_id;uniqueIndex:uk_member;not null" json:"userId" swaggertype:"string"`
	basemodel.BaseEntity
}

// TableName 固定成员表。
func (Member) TableName() string { return "chat_member" }

// Message 通过发送者与客户端消息 ID 唯一约束实现重试去重。
type Message struct {
	ID             types.BigInt `gorm:"column:id;primaryKey;autoIncrement" json:"id" swaggertype:"string"`
	ConversationID types.BigInt `gorm:"column:conversation_id;index:idx_message_cursor;not null" json:"conversationId" swaggertype:"string"`
	SenderID       types.BigInt `gorm:"column:sender_id;uniqueIndex:uk_message_client;not null" json:"senderId" swaggertype:"string"`
	ClientID       string       `gorm:"column:client_id;size:64;uniqueIndex:uk_message_client;not null" json:"clientId"`
	Content        string       `gorm:"column:content;type:text;not null" json:"content"`
	basemodel.BaseEntity
}

// TableName 固定消息表。
func (Message) TableName() string { return "chat_message" }
