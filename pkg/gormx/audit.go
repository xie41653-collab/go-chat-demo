package gormx

import (
	"context"

	"gorm.io/gorm"

	"example.com/base/pkg/types"
)

type operatorKey struct{}

// WithOperator 使用私有类型键传递审计操作人。
func WithOperator(ctx context.Context, id types.BigInt) context.Context {
	return context.WithValue(ctx, operatorKey{}, id)
}

// RegisterAudit 为所有具备审计字段的模型填充操作人。
func RegisterAudit(db *gorm.DB) error {
	set := func(tx *gorm.DB, create bool) {
		id, ok := tx.Statement.Context.Value(operatorKey{}).(types.BigInt)
		if !ok || tx.Statement.Schema == nil {
			return
		}
		if create && tx.Statement.Schema.LookUpField("CreateBy") != nil {
			tx.Statement.SetColumn("CreateBy", &id)
		}
		if tx.Statement.Schema.LookUpField("UpdateBy") != nil {
			tx.Statement.SetColumn("UpdateBy", &id)
		}
	}
	if err := db.Callback().Create().Before("gorm:create").Register("base:create_audit", func(tx *gorm.DB) { set(tx, true) }); err != nil {
		return err
	}
	return db.Callback().Update().Before("gorm:update").Register("base:update_audit", func(tx *gorm.DB) { set(tx, false) })
}
