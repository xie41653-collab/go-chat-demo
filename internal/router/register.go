package router

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
	"gorm.io/gorm"

	_ "example.com/base/api"
	accounthandler "example.com/base/internal/auth/handler"
	accountrepo "example.com/base/internal/auth/repository"
	accountservice "example.com/base/internal/auth/service"
	"example.com/base/internal/chat"
	"example.com/base/internal/chat/realtime"
	response "example.com/base/internal/common"
	"example.com/base/internal/common/auth"
	"example.com/base/internal/common/config"
	appContext "example.com/base/internal/common/context"
	"example.com/base/internal/middleware"
	"example.com/base/pkg/errs"
)

// Dependencies 集中描述路由装配需要的外部资源。
type Dependencies struct {
	Config  *config.Config
	Log     *zap.Logger
	DB      *gorm.DB
	Pool    *sql.DB
	Redis   *redis.Client
	Tokens  auth.TokenManager
	ChatHub *realtime.Hub
}

// New 创建完成中间件和业务装配的引擎。
func New(d Dependencies) (*gin.Engine, error) {
	gin.SetMode(d.Config.Server.Mode)
	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	r.HandleMethodNotAllowed = true
	r.Use(middleware.AccessLog(d.Log), middleware.ErrorHandler(d.Log), middleware.Recovery(), middleware.RequestID(), middleware.BodyLimit(d.Config.Server.MaxBodyBytes))
	r.GET("/healthz", health)
	r.GET("/readyz", ready(d))
	if d.Config.Server.Swagger {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	requireDB := func(c *gin.Context) {
		if d.DB == nil {
			_ = c.Error(errs.Unavailable())
			c.Abort()
			return
		}
		c.Next()
	}
	accounts, err := accountservice.NewService(accountrepo.NewRepository(d.DB), d.Tokens)
	if err != nil {
		return nil, err
	}
	accountHandler := accounthandler.NewHandler(accounts)
	public := r.Group("/api/v1/auth", requireDB, middleware.RateLimit(60, time.Minute, func(c *gin.Context) string { return c.ClientIP() }))
	accountHandler.RegisterPublicRoutes(public)
	chatProtected := r.Group("/api/v1", auth.Middleware(d.Tokens), requireDB, accountHandler.RequireActive(), middleware.RateLimit(120, time.Minute, func(c *gin.Context) string {
		u, _ := appContext.GetCurrentUserID(c)
		return strconv.FormatInt(int64(u), 10)
	}))
	accountHandler.RegisterRoutes(chatProtected)
	hub := d.ChatHub
	if hub == nil {
		hub = realtime.NewHub(d.Log)
	}
	chat.Register(chatProtected, r.Group("/api/v1", requireDB), d.DB, accounts, hub)
	r.NoRoute(func(c *gin.Context) { _ = c.Error(errs.NotFound()) })
	r.NoMethod(func(c *gin.Context) {
		_ = c.Error(&errs.AppError{Code: "A0405", Msg: "请求方法不支持", HTTPStatus: 405})
	})
	return r, nil
}

// health 检查进程存活，不依赖外部服务。
// @Summary 存活检查
// @Tags 00.运行状态
// @Success 200 {object} common.Result
// @Router /healthz [get]
func health(c *gin.Context) { response.Ok(c, gin.H{"status": "up"}) }

// ready 检查所有已启用依赖。
// @Summary 就绪检查
// @Tags 00.运行状态
// @Success 200 {object} common.Result
// @Failure 503 {object} common.Result
// @Router /readyz [get]
func ready(d Dependencies) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 账户与聊天都依赖数据库，HTTP 存活不能代表业务已就绪。
		if d.DB == nil || d.Pool == nil {
			e := errs.Unavailable()
			e.Msg = "数据库服务未初始化"
			_ = c.Error(e)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if d.Pool != nil {
			if err := d.Pool.PingContext(ctx); err != nil {
				e := errs.Unavailable()
				e.Err = err
				_ = c.Error(e)
				return
			}
		}
		if d.Redis != nil {
			if err := d.Redis.Ping(ctx).Err(); err != nil {
				e := errs.Unavailable()
				e.Err = err
				_ = c.Error(e)
				return
			}
		}
		response.Ok(c, gin.H{"status": "ready"})
	}
}
