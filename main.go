// Package main 启动 HTTP 服务并管理基础设施生命周期。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"example.com/base/internal/chat/realtime"
	"example.com/base/internal/common/auth"
	"example.com/base/internal/common/config"
	"example.com/base/internal/common/database"
	"example.com/base/internal/common/logger"
	redisClient "example.com/base/internal/common/redis"
	"example.com/base/internal/router"
)

// @title Base API
// @version 1.0
// @description Gin 分层后端基础框架。
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
func main() {
	path := flag.String("config", "configs/dev.yaml", "配置文件路径")
	flag.Parse()
	if err := run(*path); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(path string) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	log, cleanup, err := logger.New(cfg.Log)
	if err != nil {
		return err
	}
	defer cleanup()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	hub := realtime.NewHub(log)
	deps := router.Dependencies{Config: cfg, Log: log, ChatHub: hub}
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if cfg.Database.Enabled {
		db, pool, err := database.Open(startup, cfg.Database)
		if err != nil {
			return err
		}
		deps.DB = db
		deps.Pool = pool
		defer pool.Close()
	} else {
		log.Warn("database is disabled; registration, login and chat APIs are unavailable", zap.String("config", path), zap.String("setting", "database.enabled / BASE_DATABASE_ENABLED"))
	}
	if cfg.Redis.Enabled {
		client, err := redisClient.Open(startup, cfg.Redis)
		if err != nil {
			return err
		}
		deps.Redis = client
		defer client.Close()
	}
	tokens, err := auth.NewTokenManager(cfg.Security, deps.Redis)
	if err != nil {
		return err
	}
	deps.Tokens = tokens
	defer hub.Close()
	engine, err := router.New(deps)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: cfg.Server.Addr, Handler: engine, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: cfg.Server.ReadTimeout, WriteTimeout: cfg.Server.WriteTimeout, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	listener, err := net.Listen("tcp", cfg.Server.Addr)
	if err != nil {
		return fmt.Errorf("监听 HTTP 地址 %s 失败: %w", cfg.Server.Addr, err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Info("HTTP server started", zap.String("addr", cfg.Server.Addr))
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	hub.Close()
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancelShutdown()
	if err := server.Shutdown(shutdown); err != nil {
		_ = server.Close()
		return fmt.Errorf("关闭 HTTP 服务: %w", err)
	}
	log.Info("HTTP server stopped")
	return nil
}
