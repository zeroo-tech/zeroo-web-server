//go:build plugaccess

// Package eventsub 插件事件订阅：经 agent 反代开启/关闭插件的「事件订阅」
// （术语与 GB/ONVIF 一致，不用「布防/撤防」），状态落 zws_event_subscription。切片 H。
package eventsub

import (
	"context"
	"errors"
	"strings"
	"time"

	pluginaccessapp "zweb-server/internal/application/pluginaccess"
	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/event"
	"zweb-server/internal/domain/infra"
	"zweb-server/internal/domain/plugin"
	"zweb-server/internal/domain/port"
)

var (
	ErrNotPluginDevice = errors.New("仅插件设备支持该订阅")
	ErrPluginOffline   = errors.New("插件未在线或不可用")
	ErrBusDisabled     = errors.New("MQTT 消息总线未启用")
	ErrStoreDisabled   = errors.New("对象存储未启用")
)

const timeLayout = "2006-01-02 15:04:05"

// Service 插件事件订阅服务（实现 access.PluginSubscriber）。
type Service struct {
	devices  device.Repository
	channels channel.Repository
	plugins  plugin.Repository
	events   event.Repository
	infra    infra.Repository
	factory  port.IPCClientFactory
}

func NewService(devices device.Repository, channels channel.Repository, plugins plugin.Repository, events event.Repository, infraRepo infra.Repository, factory port.IPCClientFactory) *Service {
	return &Service{devices: devices, channels: channels, plugins: plugins, events: events, infra: infraRepo, factory: factory}
}

// SetSubscription 开启/关闭插件事件订阅（kind 仅支持 event）。
func (s *Service) SetSubscription(ctx context.Context, deviceID int64, kind string, enabled bool) (*event.Subscription, error) {
	if kind != event.SubEvent {
		return nil, errors.New("插件仅支持事件订阅（event）")
	}
	b, err := s.devices.GetBindingByDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if b == nil || b.Protocol != device.ProtocolPlugin {
		return nil, ErrNotPluginDevice
	}
	dev, err := s.devices.GetDevice(deviceID)
	if err != nil || dev == nil {
		return nil, ErrNotPluginDevice
	}
	pl, err := pluginaccessapp.ResolveBindingPlugin(s.devices, s.plugins, b)
	if err != nil {
		return nil, err
	}
	if pl == nil || !pl.Online || pl.Endpoint == "" {
		return nil, ErrPluginOffline
	}
	client := s.factory.For(pl.Endpoint, plugin.AgentAccessToken(s.plugins, pl.AgentID))

	if !enabled {
		if cur, _ := s.events.GetSubscription(deviceID, kind); cur != nil && cur.RemoteID != "" {
			_ = client.DisableEventSubscription(ctx, b.ExternalID, cur.RemoteID)
		}
		sub := &event.Subscription{
			DeviceID: deviceID, Protocol: device.ProtocolPlugin, Kind: kind,
			Enabled: false, Status: event.SubStatusEnded, UpdateTime: time.Now().Format(timeLayout),
		}
		if err := s.events.UpsertSubscription(sub); err != nil {
			return nil, err
		}
		return s.events.GetSubscription(deviceID, kind)
	}

	mqttCfg, err := s.infra.GetMQTT()
	if err != nil {
		return nil, err
	}
	if mqttCfg == nil || !mqttCfg.Enabled {
		return nil, ErrBusDisabled
	}
	storeCfg, err := s.infra.GetObjectStore()
	if err != nil {
		return nil, err
	}
	if storeCfg == nil || !storeCfg.Enabled {
		return nil, ErrStoreDisabled
	}

	channels, _, err := s.channels.ListChannels(deviceID, 1, 1000, "")
	if err != nil {
		return nil, err
	}
	subChannels := make([]port.EventSubscriptionChannel, 0, len(channels))
	for _, ch := range channels {
		subChannels = append(subChannels, port.EventSubscriptionChannel{
			ChannelID: ch.ExternalKey, InternalCode: ch.InternalCode,
		})
	}
	req := port.EventSubscriptionRequest{
		DeviceUID:          b.ExternalID,
		DeviceInternalCode: dev.InternalCode,
		Channels:           subChannels,
		EventTypes:         pl.EventTypes,
		MQTT: &port.EventSubscriptionMQTT{
			Broker:      strings.TrimSpace(mqttCfg.Broker),
			Username:    mqttCfg.Username,
			Password:    mqttCfg.Password,
			TopicPrefix: mqttCfg.TopicPrefix,
			QoS:         1,
		},
		ObjectStore: &port.EventSubscriptionObjectStore{
			Endpoint:  strings.TrimSpace(storeCfg.Endpoint),
			Bucket:    storeCfg.Bucket,
			AccessKey: storeCfg.AccessKey,
			SecretKey: storeCfg.SecretKey,
			UseSSL:    storeCfg.UseSSL,
			PathStyle: true,
		},
	}
	remoteID, err := client.EnableEventSubscription(ctx, req)
	if err != nil && port.IsNotLoggedIn(err) {
		// 插件进程重启会丢失设备登录会话：用绑定里的 driverParams 补登录后重试一次。
		if _, lerr := client.Login(ctx, b.ExternalID, port.DriverParams(b.ConfigJSON)); lerr == nil {
			remoteID, err = client.EnableEventSubscription(ctx, req)
		}
	}
	if err != nil {
		return nil, err
	}
	now := time.Now().Format(timeLayout)
	sub := &event.Subscription{
		DeviceID: deviceID, Protocol: device.ProtocolPlugin, Kind: kind,
		Enabled: true, RemoteID: remoteID, Status: event.SubStatusActive,
		CreateTime: now, UpdateTime: now,
	}
	if err := s.events.UpsertSubscription(sub); err != nil {
		return nil, err
	}
	return s.events.GetSubscription(deviceID, kind)
}

// ReconcileDevice 探活后对账插件事件订阅：
//   - sessionLost=true（插件重启丢会话、已补登录）：插件侧订阅随重启丢失，
//     把库里 enabled 的订阅置 pending（清 remote_id）后重新下发；
//   - sessionLost=false：只重试仍为 pending 的订阅。
//
// 下发失败保持 pending，下一轮探活继续重试（状态落库，平台重启后也能接上）。
func (s *Service) ReconcileDevice(ctx context.Context, deviceID int64, sessionLost bool) error {
	cur, err := s.events.GetSubscription(deviceID, event.SubEvent)
	if err != nil {
		return err
	}
	if cur == nil || !cur.Enabled {
		return nil
	}
	if sessionLost {
		cur.RemoteID = ""
		cur.Status = event.SubStatusPending
		cur.LastError = ""
		cur.UpdateTime = time.Now().Format(timeLayout)
		if err := s.events.UpsertSubscription(cur); err != nil {
			return err
		}
	} else if cur.Status != event.SubStatusPending {
		return nil
	}
	if _, err := s.SetSubscription(ctx, deviceID, event.SubEvent, true); err != nil {
		cur.Status = event.SubStatusPending
		cur.LastError = err.Error()
		cur.UpdateTime = time.Now().Format(timeLayout)
		_ = s.events.UpsertSubscription(cur)
		return err
	}
	return nil
}
