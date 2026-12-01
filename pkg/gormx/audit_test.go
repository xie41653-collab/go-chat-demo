package gormx_test

import (
	"context"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"example.com/base/pkg/gormx"
	"example.com/base/pkg/model"
	"example.com/base/pkg/types"
)

type auditEntity struct {
	ID   types.BigInt `gorm:"primaryKey"`
	Name string
	model.BaseEntity
}

func TestAuditCreateAndMapUpdate(t *testing.T) {
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: "test:test@tcp(localhost:3306)/test", SkipInitializeWithVersion: true}), &gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := gormx.RegisterAudit(db); err != nil {
		t.Fatal(err)
	}
	ctx := gormx.WithOperator(context.Background(), 42)
	entity := auditEntity{Name: "test"}
	tx := db.WithContext(ctx).Create(&entity)
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if entity.CreateBy == nil || *entity.CreateBy != 42 || entity.UpdateBy == nil || *entity.UpdateBy != 42 {
		t.Fatalf("missing audit identity: %+v", entity.BaseEntity)
	}
	tx = db.WithContext(ctx).Model(&auditEntity{}).Where("id = ? AND is_deleted = ?", 1, 0).Updates(map[string]any{"is_deleted": 1})
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	sql := tx.Statement.SQL.String()
	if !strings.Contains(sql, "`update_by`=?") || !strings.Contains(sql, "is_deleted = ?") {
		t.Fatalf("soft-delete audit SQL: %s", sql)
	}
	found := false
	for _, v := range tx.Statement.Vars {
		if id, ok := v.(*types.BigInt); ok && *id == 42 {
			found = true
		}
	}
	if !found {
		t.Fatalf("operator missing from update arguments: %#v", tx.Statement.Vars)
	}
}
