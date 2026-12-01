package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	accountmodel "example.com/base/internal/auth/model"
	"example.com/base/internal/chat/model"
	"example.com/base/pkg/types"
)

// Repository 通过成员作用域约束所有会话数据访问。
type Repository struct{ db *gorm.DB }

// NewRepository 注入数据库。
func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }
func scoped(db *gorm.DB, id, user types.BigInt) *gorm.DB {
	return db.Model(&model.Conversation{}).Where("id = ? AND is_deleted = ?", id, 0).Where("id IN (?)", db.Model(&model.Member{}).Select("conversation_id").Where("user_id = ? AND is_deleted = ?", user, 0))
}
func locked(tx *gorm.DB, id, user types.BigInt, owner bool) (*model.Conversation, error) {
	var room model.Conversation
	db := scoped(tx, id, user)
	if owner {
		db = db.Where("kind = ? AND owner_id = ?", model.Group, user)
	}
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&room).Error; err != nil {
		return nil, err
	}
	return &room, nil
}

// CountUsers 只统计可用账户。
func (r *Repository) CountUsers(ctx context.Context, ids []types.BigInt) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&accountmodel.User{}).Where("id IN ? AND enabled = ? AND is_deleted = ?", ids, true, 0).Count(&n).Error
	return n, err
}

// Create 将会话与成员原子写入；单聊由数据库唯一键保证复用。
func (r *Repository) Create(ctx context.Context, room *model.Conversation, ids []types.BigInt) (*model.Conversation, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if room.Kind == model.Direct {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(room).Error; err != nil {
				return err
			}
			var existing model.Conversation
			if err := tx.Where("direct_key = ? AND is_deleted = ?", *room.DirectKey, 0).First(&existing).Error; err != nil {
				return err
			}
			*room = existing
		} else if err := tx.Create(room).Error; err != nil {
			return err
		}
		for _, id := range ids {
			member := model.Member{ConversationID: room.ID, UserID: id}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("创建会话: %w", err)
	}
	return room, nil
}

// Get 限定当前用户为有效成员。
func (r *Repository) Get(ctx context.Context, id, user types.BigInt) (*model.Conversation, error) {
	var room model.Conversation
	if err := scoped(r.db.WithContext(ctx), id, user).First(&room).Error; err != nil {
		return nil, err
	}
	return &room, nil
}

// Page 只列出用户参与的会话。
func (r *Repository) Page(ctx context.Context, user types.BigInt, q *model.Query) ([]model.Conversation, int64, error) {
	db := r.db.WithContext(ctx).Model(&model.Conversation{}).Where("is_deleted = ?", 0).Where("id IN (?)", r.db.WithContext(ctx).Model(&model.Member{}).Select("conversation_id").Where("user_id = ? AND is_deleted = ?", user, 0))
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	list := make([]model.Conversation, 0)
	err := db.Order("id DESC").Offset((q.PageNum - 1) * q.PageSize).Limit(q.PageSize).Find(&list).Error
	return list, total, err
}

// Members 返回已加入会话的可用账户。
func (r *Repository) Members(ctx context.Context, id, user types.BigInt) ([]accountmodel.UserVO, error) {
	if _, err := r.Get(ctx, id, user); err != nil {
		return nil, err
	}
	list := make([]accountmodel.UserVO, 0)
	err := r.db.WithContext(ctx).Model(&accountmodel.User{}).Select("id", "username", "nickname").Where("enabled = ? AND is_deleted = ?", true, 0).Where("id IN (?)", r.db.WithContext(ctx).Model(&model.Member{}).Select("user_id").Where("conversation_id = ? AND is_deleted = ?", id, 0)).Order("id ASC").Scan(&list).Error
	return list, err
}

// AddMembers 在会话行锁内追加或恢复成员，避免与退群和发送交错。
func (r *Repository) AddMembers(ctx context.Context, id, owner types.BigInt, ids []types.BigInt) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := locked(tx, id, owner, true); err != nil {
			return err
		}
		for _, user := range ids {
			member := model.Member{ConversationID: id, UserID: user}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "conversation_id"}, {Name: "user_id"}}, DoUpdates: clause.Assignments(map[string]any{"is_deleted": 0, "update_time": time.Now(), "update_by": owner})}).Create(&member).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// Leave 仅通过数据库作用域更新普通群成员。
func (r *Repository) Leave(ctx context.Context, id, user types.BigInt) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		room, err := locked(tx, id, user, false)
		if err != nil {
			return err
		}
		var allowed int64
		if err := tx.Model(&model.Conversation{}).Where("id = ? AND kind = ? AND owner_id <> ? AND is_deleted = ?", room.ID, model.Group, user, 0).Count(&allowed).Error; err != nil {
			return err
		}
		if allowed == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&model.Member{}).Where("conversation_id = ? AND user_id = ? AND is_deleted = ?", id, user, 0).Updates(map[string]any{"is_deleted": 1, "update_time": time.Now()}).Error
	})
}

// Send 锁定会话直至提交，使同一会话的消息 ID 与提交顺序一致。
func (r *Repository) Send(ctx context.Context, id, user types.BigInt, f *model.MessageForm) (*model.Message, []types.BigInt, bool, error) {
	var message model.Message
	var recipients []types.BigInt
	created := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := locked(tx, id, user, false); err != nil {
			return err
		}
		err := tx.Where("sender_id = ? AND client_id = ? AND is_deleted = ?", user, f.ClientID, 0).First(&message).Error
		if err == nil {
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		message = model.Message{ConversationID: id, SenderID: user, ClientID: f.ClientID, Content: f.Content}
		if err := tx.Create(&message).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Member{}).Where("conversation_id = ? AND is_deleted = ?", id, 0).Pluck("user_id", &recipients).Error; err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return nil, nil, false, fmt.Errorf("保存消息: %w", err)
	}
	return &message, recipients, created, nil
}

// History 查询前检查成员资格，并在消息 SQL 中再次限定有效成员。
func (r *Repository) History(ctx context.Context, id, user types.BigInt, q *model.HistoryQuery) ([]model.Message, error) {
	if _, err := r.Get(ctx, id, user); err != nil {
		return nil, err
	}
	db := r.db.WithContext(ctx).Where("conversation_id = ? AND is_deleted = ?", id, 0).Where("conversation_id IN (?)", r.db.WithContext(ctx).Model(&model.Member{}).Select("conversation_id").Where("user_id = ? AND is_deleted = ?", user, 0))
	if q.BeforeID > 0 {
		db = db.Where("id < ?", q.BeforeID)
	}
	if q.AfterID > 0 {
		db = db.Where("id > ?", q.AfterID).Order("id ASC")
	} else {
		db = db.Order("id DESC")
	}
	list := make([]model.Message, 0)
	err := db.Limit(q.Limit + 1).Find(&list).Error
	return list, err
}
