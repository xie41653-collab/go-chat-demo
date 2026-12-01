package model

import basemodel "example.com/base/pkg/model"

// Query 约束通讯录分页和关键词。
type Query struct {
	basemodel.BaseQuery
	Keyword string `form:"keyword" binding:"max=50"`
}
