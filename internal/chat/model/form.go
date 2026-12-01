package model

import "example.com/base/pkg/types"

// DirectForm 指定单聊对象，不接受客户端指定发送人。
type DirectForm struct {
	PeerID types.BigInt `json:"peerId" binding:"required,gt=0" swaggertype:"string"`
}

// GroupForm 创建邀请制群聊，创建人自动成为成员。
type GroupForm struct {
	Name      string         `json:"name" binding:"required,max=100"`
	MemberIDs []types.BigInt `json:"memberIds" binding:"required,min=1,max=99,dive,gt=0" swaggertype:"array,string"`
}

// MembersForm 允许群主追加成员。
type MembersForm struct {
	UserIDs []types.BigInt `json:"userIds" binding:"required,min=1,max=99,dive,gt=0" swaggertype:"array,string"`
}

// MessageForm 使用客户端生成且重试时保持不变的消息 ID。
type MessageForm struct {
	ClientID string `json:"clientId" binding:"required,min=1,max=64"`
	Content  string `json:"content" binding:"required,max=2000"`
}
