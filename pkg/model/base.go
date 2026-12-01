package model

import "example.com/base/pkg/types"

// BaseEntity 采用显式软删除与审计字段。
type BaseEntity struct {
	CreateBy   *types.BigInt   `gorm:"column:create_by" json:"createBy,omitempty"`
	CreateTime types.LocalTime `gorm:"column:create_time;autoCreateTime" json:"createTime"`
	UpdateBy   *types.BigInt   `gorm:"column:update_by" json:"updateBy,omitempty"`
	UpdateTime types.LocalTime `gorm:"column:update_time;autoUpdateTime" json:"updateTime"`
	IsDeleted  int             `gorm:"column:is_deleted;default:0" json:"-"`
}

// BaseQuery 约束分页边界。
type BaseQuery struct {
	PageNum  int `form:"pageNum,default=1" binding:"min=1,max=1000000"`
	PageSize int `form:"pageSize,default=20" binding:"min=1,max=100"`
}

// PagedData 是统一分页载荷。
type PagedData[T any] struct {
	List     []T   `json:"list"`
	Total    int64 `json:"total"`
	PageNum  int   `json:"pageNum"`
	PageSize int   `json:"pageSize"`
}
