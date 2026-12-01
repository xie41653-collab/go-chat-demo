package chat

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	accountservice "example.com/base/internal/auth/service"
	"example.com/base/internal/chat/handler"
	"example.com/base/internal/chat/realtime"
	"example.com/base/internal/chat/repository"
	"example.com/base/internal/chat/service"
)

// Register 在模块边界装配持久化、业务及实时推送。
func Register(protected, upgrade *gin.RouterGroup, db *gorm.DB, accounts *accountservice.Service, hub *realtime.Hub) {
	h := handler.NewHandler(service.NewService(repository.NewRepository(db), hub), accounts, hub)
	h.RegisterRoutes(protected)
	h.RegisterWebSocket(upgrade)
}
