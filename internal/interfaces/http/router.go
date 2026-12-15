package http

import (
	"github.com/gin-gonic/gin"

	"zweb-server/internal/infrastructure/token"
	"zweb-server/internal/interfaces/http/handler"
	"zweb-server/internal/interfaces/http/middleware"
	"zweb-server/internal/interfaces/http/response"
)

// PluginAccess 是否编入「插件接入」能力（随 plugaccess 编译开关由 wiring 置位）。
// 前端经 /api/v1/server/capabilities 读取，据此隐藏未编入的功能入口。
var PluginAccess bool

// NewRouter 组装 HTTP 路由。
func NewRouter(
	authHandler *handler.AuthHandler,
	deviceHandler *handler.DeviceHandler,
	channelHandler *handler.ChannelHandler,
	dictHandler *handler.DictHandler,
	accessHandler *handler.AccessHandler,
	eventHandler *handler.EventHandler,
	gbConfigHandler *handler.GBConfigHandler,
	mediaHandler *handler.MediaHandler,
	previewHandler *handler.PreviewHandler,
	recordHandler *handler.RecordHandler,
	infraHandler *handler.InfraHandler,
	catalogHandler *handler.CatalogHandler,
	gbCodeHandler *handler.GBCodeHandler,
	mapConfigHandler *handler.MapConfigHandler,
	userHandler *handler.UserHandler,
	roleHandler *handler.RoleHandler,
	accessTokenHandler *handler.AccessTokenHandler,
	clientHandler *handler.ClientHandler,
	issuer *token.Issuer,
) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), middleware.CORS())

	r.GET("/health", func(c *gin.Context) { response.OK(c, gin.H{"status": "up"}) })

	// 节点自注册/心跳 hook（ZMS/ZCS 回调，plain HTTP，无鉴权）。
	// on_record_object（兼容旧 on_record_ps）为 ZCS 录像封口回调，分派给录制处理器登记云端录像片段。
	r.POST("/index/hook/:event", func(c *gin.Context) {
		switch c.Param("event") {
		case handler.HookEventRecordObject, handler.HookEventRecordPS:
			recordHandler.HookRecordObject(c)
		default:
			mediaHandler.Hook(c)
		}
	})

	v1 := r.Group("/api/v1")
	{
		auth := v1.Group("/auth")
		{
			auth.POST("/login", authHandler.Login)
			auth.GET("/profile", middleware.Auth(issuer), authHandler.Profile)
			auth.POST("/logout", middleware.Auth(issuer), authHandler.Logout)
		}

		api := v1.Group("")
		api.Use(middleware.Auth(issuer))
		{
			// 桌面客户端 API（契约见 api/openapi.json）。
			client := api.Group("/client")
			{
				client.GET("/catalog/children", clientHandler.CatalogChildren)
				client.GET("/catalog/summary", clientHandler.CatalogSummary)
				chans := client.Group("/channels/:channelId")
				{
					chans.POST("/live/start", clientHandler.LiveStart)
					chans.POST("/live/heartbeat", clientHandler.LiveHeartbeat)
					chans.POST("/live/stop", clientHandler.LiveStop)
					chans.POST("/ptz", clientHandler.PTZ)
					chans.GET("/ptz/status", clientHandler.PTZStatus)
					chans.POST("/ptz/absolute", clientHandler.PTZAbsolute)
					chans.POST("/ptz/relative", clientHandler.PTZRelative)
					chans.GET("/presets", clientHandler.PresetList)
					chans.POST("/presets", clientHandler.PresetSave)
					chans.POST("/presets/:presetId/goto", clientHandler.PresetGoto)
					chans.DELETE("/presets/:presetId", clientHandler.PresetDelete)
					chans.GET("/cruise/tracks", clientHandler.CruiseTracks)
					chans.POST("/cruise/tracks", clientHandler.CruiseTrackCreate)
					chans.DELETE("/cruise/tracks/:trackId", clientHandler.CruiseTrackDelete)
					chans.POST("/cruise/tracks/:trackId/points", clientHandler.CruisePointAdd)
					chans.DELETE("/cruise/tracks/:trackId/points/:presetId", clientHandler.CruisePointDelete)
					chans.POST("/cruise/tracks/:trackId/start", clientHandler.CruiseStart)
					chans.POST("/cruise/stop", clientHandler.CruiseStop)
					chans.GET("/playback/segments", clientHandler.PlaybackSegments)
					chans.POST("/playback/start", clientHandler.PlaybackStart)
					chans.POST("/playback/stop", clientHandler.PlaybackStop)
				}
			}

			devices := api.Group("/devices")
			{
				devices.GET("", deviceHandler.List)
				devices.POST("", deviceHandler.Create)
				devices.GET("/:id", deviceHandler.Get)
				devices.PUT("/:id", deviceHandler.Update)
				devices.DELETE("/:id", deviceHandler.Delete)
				devices.GET("/:id/channels", channelHandler.ListByDevice)
				devices.POST("/:id/sync", accessHandler.Sync)
				devices.GET("/:id/subscriptions", accessHandler.ListSubscriptions)
				devices.PUT("/:id/subscriptions/:kind", accessHandler.SetSubscription)
			}
			channels := api.Group("/channels")
			{
				channels.GET("/:id", channelHandler.Get)
				channels.PUT("/:id", channelHandler.Update)
				channels.POST("/:id/live/start", previewHandler.Start)
				channels.POST("/:id/live/heartbeat", previewHandler.Heartbeat)
				channels.POST("/:id/live/stop", previewHandler.Stop)
			}
			api.GET("/media-sessions", previewHandler.ListSessions)
			dicts := api.Group("/dict")
			{
				dicts.GET("/items", dictHandler.Items)
				dicts.POST("/items", dictHandler.CreateItem)
				dicts.PUT("/items/:id", dictHandler.UpdateItem)
				dicts.DELETE("/items/:id", dictHandler.DeleteItem)
				dicts.GET("/types", dictHandler.ListTypes)
				dicts.POST("/types", dictHandler.CreateType)
				dicts.PUT("/types/:id", dictHandler.UpdateType)
				dicts.DELETE("/types/:id", dictHandler.DeleteType)
			}
			api.GET("/events", eventHandler.ListEvents)
			api.GET("/events/:id", eventHandler.GetEvent)
			api.POST("/events/:id/playback", eventHandler.EventPlayback)
			api.POST("/events/purge", eventHandler.PurgeEvents)
			api.GET("/event-types", eventHandler.EventTypes)
			api.GET("/alarms", eventHandler.ListAlarms)
			api.GET("/alarms/:id", eventHandler.GetAlarm)
			api.POST("/alarms/:id/playback", eventHandler.AlarmPlayback)
			api.POST("/alarms/purge", eventHandler.PurgeAlarms)
			api.PUT("/alarms/:id/disposal", eventHandler.DisposeAlarm)
			api.GET("/map/devices", deviceHandler.MapLocations)
			api.GET("/map/config", mapConfigHandler.Get)
			api.PUT("/map/config", mapConfigHandler.Save)

			gbConfig := api.Group("/gb-config")
			{
				gbConfig.GET("", gbConfigHandler.Get)
				gbConfig.PUT("", gbConfigHandler.Save)
			}

			mediaServers := api.Group("/media-servers")
			{
				mediaServers.GET("", mediaHandler.ListMediaServers)
				mediaServers.PUT("/:id", mediaHandler.RenameMediaServer)
				mediaServers.DELETE("/:id", mediaHandler.DeleteMediaServer)
			}
			storageNodes := api.Group("/storage-nodes")
			{
				storageNodes.GET("", mediaHandler.ListStorageNodes)
				storageNodes.PUT("/:id", mediaHandler.RenameStorageNode)
				storageNodes.DELETE("/:id", mediaHandler.DeleteStorageNode)
			}

			recordPlans := api.Group("/record/plans")
			{
				recordPlans.GET("", recordHandler.ListDevices)
				recordPlans.GET("/:deviceId/channels", recordHandler.DeviceChannels)
				recordPlans.POST("/:deviceId/enable", recordHandler.Enable)
				recordPlans.POST("/:deviceId/disable", recordHandler.Disable)
				recordPlans.GET("/:deviceId/schedule", recordHandler.GetPlan)
				recordPlans.PUT("/:deviceId/schedule", recordHandler.SavePlan)
			}
			api.GET("/cloud-records", recordHandler.ListCloud)
			api.POST("/cloud-records/purge", recordHandler.PurgeCloud)
			api.DELETE("/cloud-records/:id", recordHandler.DeleteCloud)

			infra := api.Group("/infra")
			{
				infra.GET("/database", infraHandler.DatabaseOverview)
				infra.PUT("/mysql", infraHandler.SaveMySQL)
				infra.PUT("/redis", infraHandler.SaveRedis)
				infra.GET("/object-store", infraHandler.GetObjectStore)
				infra.PUT("/object-store", infraHandler.SaveObjectStore)
				infra.POST("/object-store/check", infraHandler.CheckObjectStore)
				infra.GET("/mqtt", infraHandler.GetMQTT)
				infra.PUT("/mqtt", infraHandler.SaveMQTT)
				infra.POST("/mqtt/check", infraHandler.CheckMQTT)
			}

			// C 切片：目录与归属（行政区划 / 业务分组 / 设备挂载 / 区划编码映射）。
			regions := api.Group("/regions")
			{
				regions.GET("/children", catalogHandler.RegionChildren)
				regions.POST("", catalogHandler.RegionCreate)
				regions.POST("/from-civil-code", catalogHandler.RegionBuildFromCivilCode)
				regions.GET("/civil-codes", catalogHandler.RegionCivilChildren)
				regions.GET("/code-mappings", catalogHandler.ListMappings)
				regions.PUT("/code-mappings", catalogHandler.UpsertMapping)
				regions.DELETE("/code-mappings/:id", catalogHandler.DeleteMapping)
				regions.PUT("/:id", catalogHandler.RegionUpdate)
				regions.PUT("/:id/parent", catalogHandler.RegionMove)
				regions.DELETE("/:id", catalogHandler.RegionDelete)
				regions.GET("/:id/devices", catalogHandler.RegionDevices)
				regions.POST("/:id/devices", catalogHandler.RegionMountDevices)
				regions.DELETE("/:id/devices", catalogHandler.RegionUnmountDevices)
			}
			groups := api.Group("/groups")
			{
				groups.GET("/children", catalogHandler.GroupChildren)
				groups.POST("", catalogHandler.GroupCreate)
				groups.PUT("/:id", catalogHandler.GroupUpdate)
				groups.PUT("/:id/parent", catalogHandler.GroupMove)
				groups.DELETE("/:id", catalogHandler.GroupDelete)
				groups.GET("/:id/devices", catalogHandler.GroupDevices)
				groups.POST("/:id/devices", catalogHandler.GroupMountDevices)
				groups.DELETE("/:id/devices", catalogHandler.GroupUnmountDevices)
			}
			// 国标目录预览（区划/分组/区划下挂载通道）。
			api.GET("/catalog/preview", catalogHandler.CatalogPreview)
			// 国标编码字典（行业 / 类型 / 网络，编码生成器用）。
			api.GET("/gbcode/dicts", gbCodeHandler.Dicts)

			// G 切片：用户 / 角色 / 接入鉴权。
			users := api.Group("/users")
			{
				users.GET("", userHandler.List)
				users.POST("", userHandler.Create)
				users.PUT("/:id", userHandler.Update)
				users.PUT("/:id/password", userHandler.ResetPassword)
				users.DELETE("/:id", userHandler.Delete)
			}
			roles := api.Group("/roles")
			{
				roles.GET("", roleHandler.List)
				roles.GET("/menus", roleHandler.Menus)
				roles.POST("", roleHandler.Create)
				roles.PUT("/:id", roleHandler.Update)
				roles.DELETE("/:id", roleHandler.Delete)
			}
			tokens := api.Group("/access-tokens")
			{
				tokens.GET("", accessTokenHandler.List)
				tokens.POST("", accessTokenHandler.Create)
				tokens.PUT("/:id", accessTokenHandler.Update)
				tokens.PUT("/:id/enabled", accessTokenHandler.SetEnabled)
				tokens.POST("/:id/reset", accessTokenHandler.Reset)
				tokens.DELETE("/:id", accessTokenHandler.Delete)
			}

			// 服务端能力位：前端据此隐藏未编入核的功能入口（如插件接入）。
			api.GET("/server/capabilities", func(c *gin.Context) {
				response.OK(c, gin.H{"pluginAccess": PluginAccess})
			})
		}
	}
	return r
}
