//go:build !plugaccess

package main

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	accessapp "zweb-server/internal/application/access"
	controlapp "zweb-server/internal/application/control"
	deviceapp "zweb-server/internal/application/device"
	eventapp "zweb-server/internal/application/event"
	playbackapp "zweb-server/internal/application/playback"
	previewapp "zweb-server/internal/application/preview"
	"zweb-server/internal/config"
	"zweb-server/internal/infrastructure/token"
)

// registerPluginAccess 在未启用 plugaccess 编译开关时为空实现：
// 核心不包括「插件与代理接入」能力，路由不注册，能力位保持 false。
func registerPluginAccess(_ *gin.Engine, _ *gorm.DB, _ *config.Config, _ *token.Issuer, _ *deviceapp.Service, _ *accessapp.Service, _ *previewapp.Service, _ *eventapp.Service, _ *playbackapp.Service, _ *controlapp.Service) {
}
