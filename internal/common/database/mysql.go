package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlog "gorm.io/gorm/logger"

	"example.com/base/internal/common/config"
	"example.com/base/pkg/gormx"
)

// Open 检查连接后返回 GORM 与底层连接池，由入口负责关闭。
func Open(ctx context.Context, c config.Database) (*gorm.DB, *sql.DB, error) {
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: c.DSN, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true, TranslateError: true, Logger: gormlog.Default.LogMode(gormlog.Silent)})
	if err != nil {
		return nil, nil, fmt.Errorf("初始化 MySQL: %w", err)
	}
	pool, err := db.DB()
	if err != nil {
		return nil, nil, err
	}
	pool.SetMaxOpenConns(c.MaxOpen)
	pool.SetMaxIdleConns(c.MaxIdle)
	pool.SetConnMaxLifetime(30 * time.Minute)
	if err := pool.PingContext(ctx); err != nil {
		_ = pool.Close()
		return nil, nil, fmt.Errorf("连接 MySQL: %w", err)
	}
	if err := gormx.RegisterAudit(db); err != nil {
		_ = pool.Close()
		return nil, nil, err
	}
	return db, pool, nil
}
