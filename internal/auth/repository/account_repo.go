package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/base/internal/auth/model"
	"example.com/base/pkg/types"
)

// Repository 持久化账户，不进行密码比较。
type Repository struct{ db *gorm.DB }

// NewRepository 注入数据库。
func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

// Create 通过唯一索引防止重复注册。
func (r *Repository) Create(ctx context.Context, u *model.User) error {
	if err := r.db.WithContext(ctx).Create(u).Error; err != nil {
		return fmt.Errorf("创建账户: %w", err)
	}
	return nil
}

// GetByUsername 仅返回未删除账户。
func (r *Repository) GetByUsername(ctx context.Context, name string) (*model.User, error) {
	var u model.User
	if err := r.db.WithContext(ctx).Where("username = ? AND is_deleted = ?", name, 0).First(&u).Error; err != nil {
		return nil, fmt.Errorf("查询账户: %w", err)
	}
	return &u, nil
}

// Get 返回当前账户状态，避免仅凭旧令牌访问已禁用用户。
func (r *Repository) Get(ctx context.Context, id types.BigInt) (*model.User, error) {
	var u model.User
	if err := r.db.WithContext(ctx).Where("id = ? AND is_deleted = ?", id, 0).First(&u).Error; err != nil {
		return nil, fmt.Errorf("获取账户: %w", err)
	}
	return &u, nil
}

// Page 返回可聊天账户，排除哈希字段。
func (r *Repository) Page(ctx context.Context, q *model.Query) ([]model.User, int64, error) {
	db := r.db.WithContext(ctx).Model(&model.User{}).Where("enabled = ? AND is_deleted = ?", true, 0)
	if q.Keyword != "" {
		db = db.Where("username LIKE ? OR nickname LIKE ?", "%"+q.Keyword+"%", "%"+q.Keyword+"%")
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	list := make([]model.User, 0)
	if err := db.Select("id", "username", "nickname").Order("id ASC").Offset((q.PageNum - 1) * q.PageSize).Limit(q.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}
