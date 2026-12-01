package model

// RegisterForm 只接受注册所需字段，不允许客户端授予权限。
type RegisterForm struct {
	Username string `json:"username" binding:"required,min=3,max=32,alphanum"`
	Nickname string `json:"nickname" binding:"required,max=50"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

// LoginForm 承接登录凭据。
type LoginForm struct {
	Username string `json:"username" binding:"required,min=3,max=32,alphanum"`
	Password string `json:"password" binding:"required,max=72"`
}
