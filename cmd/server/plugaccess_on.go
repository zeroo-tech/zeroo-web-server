//go:build plugaccess

package main

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	accessapp "zweb-server/internal/application/access"
	agentapp "zweb-server/internal/application/agent"
	controlapp "zweb-server/internal/application/control"
	deviceapp "zweb-server/internal/application/device"
	eventapp "zweb-server/internal/application/event"
	eventingestapp "zweb-server/internal/application/eventingest"
	eventsubapp "zweb-server/internal/application/eventsub"
	playbackapp "zweb-server/internal/application/playback"
	pluginaccessapp "zweb-server/internal/application/pluginaccess"
	previewapp "zweb-server/internal/application/preview"
	"zweb-server/internal/config"
	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/event"
	"zweb-server/internal/domain/infra"
	"zweb-server/internal/domain/plugin"
	"zweb-server/internal/domain/port"
	"zweb-server/internal/infrastructure/adapter/agentcall"
	"zweb-server/internal/infrastructure/adapter/ipcplugin"
	"zweb-server/internal/infrastructure/adapter/mqttbus"
	"zweb-server/internal/infrastructure/adapter/objectstore"
	"zweb-server/internal/infrastructure/persistence"
	"zweb-server/internal/infrastructure/token"
	httpiface "zweb-server/internal/interfaces/http"
	"zweb-server/internal/interfaces/http/handler"
	"zweb-server/internal/interfaces/http/middleware"
)

// pluginPreviewAdapter 把插件仓储 + IPC 工厂适配为 preview 所需的插件取流能力。
type pluginPreviewAdapter struct {
	repo    plugin.Repository
	devices device.Repository
	factory port.IPCClientFactory
}

func (a *pluginPreviewAdapter) client(deviceID int64, instanceID string) (port.IPCClient, error) {
	var (
		pl  *plugin.Plugin
		err error
	)
	if instanceID != "" {
		pl, err = a.repo.GetPluginByInstance(instanceID)
	} else if deviceID > 0 {
		// 旧数据绑定未记 instance_id 时，经绑定 config_json 反查并回填。
		var b *device.Binding
		if b, err = a.devices.GetBindingByDevice(deviceID); err == nil {
			pl, err = pluginaccessapp.ResolveBindingPlugin(a.devices, a.repo, b)
		}
	}
	if err != nil {
		return nil, err
	}
	if pl == nil || !pl.Online || pl.Endpoint == "" {
		return nil, errors.New("插件未在线或不可用")
	}
	return a.factory.For(pl.Endpoint, plugin.AgentAccessToken(a.repo, pl.AgentID)), nil
}

func (a *pluginPreviewAdapter) Start(ctx context.Context, instanceID string, deviceID int64, externalID, channelKey, stream, role string, push *previewapp.PluginPush) (*previewapp.PluginStream, error) {
	c, err := a.client(deviceID, instanceID)
	if err != nil {
		return nil, err
	}
	var p *port.IPCPushParams
	if push != nil {
		p = &port.IPCPushParams{SDPIP: push.SDPIP, RTPPort: push.RTPPort, Mode: push.Mode}
	}
	src, err := c.StartLive(ctx, externalID, channelKey, role, p)
	if err != nil && port.IsNotLoggedIn(err) {
		// 插件进程重启会丢失设备登录会话：用绑定参数补登录后重试一次。
		if b, berr := a.devices.GetBindingByDevice(deviceID); berr == nil && b != nil {
			if _, lerr := c.Login(ctx, externalID, port.DriverParams(b.ConfigJSON)); lerr == nil {
				src, err = c.StartLive(ctx, externalID, channelKey, role, p)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	out := &previewapp.PluginStream{Transport: src.Transport, RTSPURL: src.RTSPURL}
	if out.Transport == "" {
		out.Transport = "rtsp_url" // 老插件仅返回 rtspUrl 时按回退处理
	}
	return out, nil
}

func (a *pluginPreviewAdapter) Stop(ctx context.Context, instanceID string, deviceID int64, externalID, channelKey, stream string) error {
	c, err := a.client(deviceID, instanceID)
	if err != nil {
		return err
	}
	return c.StopLive(ctx, externalID, channelKey, stream)
}

// registerPluginAccess 装配「插件与代理接入」能力（切片 H）。
// 由 plugaccess 编译开关决定是否编入；核心不编入时由 plugaccess_off.go 提供空实现。
func registerPluginAccess(r *gin.Engine, db *gorm.DB, cfg *config.Config, issuer *token.Issuer, deviceSvc *deviceapp.Service, accessSvc *accessapp.Service, previewSvc *previewapp.Service, eventSvc *eventapp.Service, playbackSvc *playbackapp.Service, controlSvc *controlapp.Service) {
	httpiface.PluginAccess = true

	// 接入口令优先取 config.yaml 的 agent.token（部署配置集中一处）；为空再回退环境变量。
	agentToken := strings.TrimSpace(cfg.Agent.Token)
	if agentToken == "" {
		agentToken = strings.TrimSpace(os.Getenv("ZWS_AGENT_TOKEN"))
	}
	// 本地托管：server 自动拉起/守护 zws-agent（agent.mode=local，缺省）。
	maybeSpawnLocalAgent(cfg, agentToken)
	repo := persistence.NewPluginAccessRepository(db)
	deviceRepo := persistence.NewDeviceRepository(db)
	channelRepo := persistence.NewChannelRepository(db)
	eventRepo := persistence.NewEventRepository(db)
	infraRepo := persistence.NewInfraRepository(db)
	factory := ipcplugin.NewFactory(agentToken)

	// 事件图片：入库只存对象 key，查询时按对象存储配置现生成访问地址（公网直链或短时预签名）。
	if store := initObjectStore(infraRepo); store != nil && store.Enabled() {
		eventSvc.SetImageURLResolver(func(key string) string {
			return store.AccessURL(context.Background(), key, eventImageResolverTTL)
		})
		// 删事件/删设备时同步清理图片（尽力而为：失败只记日志，不阻断业务）。
		removeImages := func(keys []string) { removeEventImages(store, keys) }
		eventSvc.SetImageCleaner(removeImages)
		deviceSvc.SetImageCleanup(func(_ context.Context, deviceID int64) []string {
			keys, err := eventRepo.ListEventImageKeysByDevice(deviceID)
			if err != nil {
				log.Printf("设备事件图片清理：收集失败 device=%d: %v", deviceID, err)
				return nil
			}
			return keys
		}, removeImages)
	}

	// 插件通道预览：经插件取流（RTP/PS 推 ZMS 或 RTSP URL 回退）。
	previewSvc.SetPluginStreamer(&pluginPreviewAdapter{repo: repo, devices: deviceRepo, factory: factory})

	// 插件协议设备侧回放与云台/预置位（经插件 IPC 调用，RTP/PS 推 ZMS 或 RTSP URL 回退）。
	wirePluginOps(playbackSvc, controlSvc, repo, deviceRepo, factory)

	svc := agentapp.NewService(repo, agentcall.New(), agentToken)
	h := handler.NewAgentHandler(svc)

	// 插件协议设备接入（protocol=plugin）：创建/同步通道。
	provisioner := pluginaccessapp.NewService(repo, deviceRepo, channelRepo, factory)
	deviceSvc.SetProvisioner(provisioner)
	accessSvc.SetPluginSyncer(provisioner)

	// 插件事件订阅（术语与 GB/ONVIF 一致，非布防）。
	subSvc := eventsubapp.NewService(deviceRepo, channelRepo, repo, eventRepo, infraRepo, factory)
	accessSvc.SetPluginSubscriber(subSvc)

	// 插件设备心跳：周期探活（补登录 / 刷新在线与最近心跳）；探活后对账补下发已启用的事件订阅。
	provisioner.SetReloginHook(func(ctx context.Context, deviceID int64, sessionLost bool) error {
		return subSvc.ReconcileDevice(ctx, deviceID, sessionLost)
	})
	go provisioner.RunProbe(context.Background(), 30*time.Second)

	// 无 JWT：agent 上报接口，仅用 X-Agent-Token 校验。
	r.POST("/api/v1/agents/register", h.Register)
	r.POST("/api/v1/agents/heartbeat", h.Heartbeat)

	// 管理接口：JWT 鉴权。
	api := r.Group("/api/v1")
	api.Use(middleware.Auth(issuer))
	{
		api.GET("/agents", h.ListAgents)
		api.GET("/agents/:agentId/plugins", h.ListPlugins)
		api.POST("/agents/:agentId/plugins/:pluginId/:action", h.SetState)
		// 吊销代理：清空其独占口令并拒绝后续接入。
		api.POST("/agents/:agentId/revoke", h.Revoke)
	}

	// 后台巡检：agent/插件心跳超时置离线。
	go svc.Run(context.Background(), 10*time.Second, 30*time.Second)

	// 事件入库：订阅 MQTT 主题 → 写 zws_event/zws_alarm（source=plugin）。
	startEventIngest(infraRepo, deviceRepo, channelRepo, eventRepo)
}

// eventImageResolverTTL 事件图片读路径单次链接有效期：够看完即可，每次查询重新生成。
const eventImageResolverTTL = 2 * time.Hour

// removeEventImages 逐个删除对象存储中的事件图片（尽力而为：失败仅记日志）。
func removeEventImages(store *objectstore.Store, keys []string) {
	for _, k := range keys {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := store.RemoveObject(ctx, k); err != nil {
			log.Printf("删除事件图片失败 key=%s: %v", k, err)
		}
		cancel()
	}
}

// initObjectStore 读取对象存储配置并构建客户端（未启用/初始化失败返回 nil）。
func initObjectStore(infraRepo infra.Repository) *objectstore.Store {
	storeCfg, err := infraRepo.GetObjectStore()
	if err != nil {
		log.Printf("对象存储：读取配置失败: %v", err)
		return nil
	}
	store, err := objectstore.New(storeCfg)
	if err != nil {
		log.Printf("对象存储：初始化失败: %v", err)
		return nil
	}
	return store
}

// startEventIngest 读取 MQTT 配置，建立消费者把插件事件入库。
// 优先共享订阅 $share/<group>/<prefix>/#，失败回退 <prefix>/#。
func startEventIngest(infraRepo infra.Repository, deviceRepo device.Repository, channelRepo channel.Repository, eventRepo event.Repository) {
	mqttCfg, err := infraRepo.GetMQTT()
	if err != nil {
		log.Printf("插件事件入库：读取 MQTT 配置失败: %v", err)
		return
	}
	if mqttCfg == nil || !mqttCfg.Enabled {
		log.Printf("插件事件入库：MQTT 未启用，跳过")
		return
	}
	ingest := eventingestapp.NewService(eventRepo)
	handler := pluginaccessapp.NewEventHandler(deviceRepo, channelRepo, ingest)

	bus, err := mqttbus.New(mqttCfg)
	if err != nil {
		log.Printf("插件事件入库：MQTT 连接失败: %v", err)
		return
	}
	group := "zws"
	prefix := strings.TrimRight(strings.TrimSpace(mqttCfg.TopicPrefix), "/")
	if prefix == "" {
		prefix = "zws/events"
	}
	shared := "$share/" + group + "/" + prefix + "/#"
	if err := bus.Subscribe(context.Background(), shared, handler.HandleMessage); err != nil {
		log.Printf("插件事件入库：共享订阅失败(%v)，回退普通订阅", err)
		if err := bus.Subscribe(context.Background(), prefix+"/#", handler.HandleMessage); err != nil {
			log.Printf("插件事件入库：MQTT 订阅失败: %v", err)
			return
		}
	}
	log.Printf("插件事件入库已订阅: %s", shared)
}
