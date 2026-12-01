package model

import "example.com/base/pkg/types"

// UserVO 是通讯录与个人信息可公开的账户字段。
type UserVO struct {
	ID       types.BigInt `json:"id" swaggertype:"string"`
	Username string       `json:"username"`
	Nickname string       `json:"nickname"`
}

// LoginVO 返回 Bearer 令牌与当前用户。
type LoginVO struct {
	AccessToken string `json:"accessToken"`
	TokenType   string `json:"tokenType"`
	User        UserVO `json:"user"`
}
