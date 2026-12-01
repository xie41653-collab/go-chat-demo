package model

import basemodel "example.com/base/pkg/model"

// Query 约束会话列表分页。
type Query struct{ basemodel.BaseQuery }

// HistoryQuery 的 beforeId 查询旧消息，afterId 补拉新消息，二者互斥。
type HistoryQuery struct {
	BeforeID int64 `form:"beforeId" binding:"min=0"`
	AfterID  int64 `form:"afterId" binding:"min=0"`
	Limit    int   `form:"limit,default=20" binding:"min=1,max=100"`
}
