package model

import (
	basemodel "example.com/base/pkg/model"
	"example.com/base/pkg/types"
)

// User 是 chat_user 表唯一实体定义，密码哈希永不序列化。
type User struct {
	ID           types.BigInt `gorm:"column:id;primaryKey;autoIncrement" json:"id" swaggertype:"string"`
	Username     string       `gorm:"column:username;size:32;uniqueIndex;not null" json:"username"`
	Nickname     string       `gorm:"column:nickname;size:50;not null" json:"nickname"`
	PasswordHash string       `gorm:"column:password_hash;size:100;not null" json:"-"`
	Enabled      bool         `gorm:"column:enabled;not null" json:"-"`
	basemodel.BaseEntity
}

// TableName 固定账户表名。
func (User) TableName() string { return "chat_user" }
