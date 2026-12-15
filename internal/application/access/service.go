// Package access 接入应用服务：实现 gbsip.Hooks（注册/心跳/目录/报警），
// 并提供设备同步与订阅开关的用例。application 只依赖 domain/* 与 gbsip。
package access

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/event"
	"zweb-server/internal/gbsip"
)

const timeLayout = "2006-01-02 15:04:05"

var (
	ErrDeviceNotFound = errors.New("设备不存在")
	ErrNotGBDevice    = errors.New("仅 GB28181 设备支持该操作")
	ErrBadSubKind     = errors.New("不支持的订阅类型")
	ErrDeviceOffline  = errors.New("设备未在线，无法操作")
	ErrSIPDisabled    = errors.New("GB28181 SIP 未启用")
	ErrONVIFDisabled  = errors.New("ONVIF 接入未启用")
	ErrPluginDisabled = errors.New("插件接入未启用")
)

// PluginSyncer 插件协议设备的通道同步能力（由插件接入模块实现并注入，可空）。
type PluginSyncer interface {
	SyncPluginDevice(ctx context.Context, deviceID int64) error
}

// PluginSubscriber 插件协议设备的订阅开关能力（事件订阅，由插件接入模块注入，可空）。
type PluginSubscriber interface {
	SetSubscription(ctx context.Context, deviceID int64, kind string, enabled bool) (*event.Subscription, error)
}

// Sender 是 gbsip.Manager 的能力子集（便于测试替换）。
type Sender interface {
	SendCatalogQuery(deviceID string) error
	SendDeviceInfoQuery(deviceID string) error
	Subscribe(deviceID, kind string, cycleSec, intervalSec int) error
	Unsubscribe(deviceID, kind string) error
	SendPTZ(deviceID, channelID, direction string, h, v, z int) error
	SendPresetCmd(deviceID, channelID string, cmdCode, presetNo int) error
	ListPresets(deviceID, channelID string) ([]gbsip.Preset, error)
	// 2022 云台扩展：PTZ 精准状态查询 + 巡航（轨迹查询/点增删/速度/停留/启停）。
	QueryPTZPosition(deviceID, channelID string) (gbsip.PTZPosition, error)
	QueryCruiseTracks(deviceID, channelID string) ([]gbsip.CruiseTrack, error)
	QueryCruiseTrack(deviceID, channelID string, number int) (gbsip.CruiseTrack, error)
	CruiseAddPoint(deviceID, channelID string, track, preset int) error
	CruiseDeletePoint(deviceID, channelID string, track, preset int) error
	CruiseSetSpeed(deviceID, channelID string, track, speed int) error
	CruiseSetDwell(deviceID, channelID string, track, seconds int) error
	CruiseStart(deviceID, channelID string, track int) error
	CruiseStop(deviceID, channelID string) error
}

// ONVIF ONVIF 接入能力子集（application/onvif.Service 经 main 适配注入）。
type ONVIF interface {
	// SyncDevice 主动连接 + profile 落通道。
	SyncDevice(ctx context.Context, deviceID int64) error
	// SetEventSubscription 开启/关闭事件订阅。
	SetEventSubscription(ctx context.Context, deviceID int64, kind string, enabled bool) (*event.Subscription, error)
}

// CatalogAutomount 目录上报自动挂载（catalog.Service 经 main 适配注入）。
type CatalogAutomount interface {
	// AutoMountEnabled 自动挂载开关（读国标 SIP 配置）。
	AutoMountEnabled() (bool, error)
	// EnsureMountChannel 按上报区划码补齐区划树并把通道挂到该节点（幂等）。
	EnsureMountChannel(civilCode string, channelID int64) error
}

// Service 接入服务。
type Service struct {
	devices   device.Repository
	channels  channel.Repository
	events    event.Repository
	sip       Sender
	onvif     ONVIF
	plugin    PluginSyncer
	pluginSub PluginSubscriber
	automount CatalogAutomount
	now       func() time.Time
}

func NewService(devices device.Repository, channels channel.Repository, events event.Repository, sip Sender, onvifConn ONVIF) *Service {
	return &Service{devices: devices, channels: channels, events: events, sip: sip, onvif: onvifConn, now: time.Now}
}

// SetCatalogAutomount 注入目录自动挂载能力（可空）。
func (s *Service) SetCatalogAutomount(m CatalogAutomount) { s.automount = m }

// SetPluginSyncer 注入插件协议设备通道同步能力（切片 H，可空）。
func (s *Service) SetPluginSyncer(p PluginSyncer) { s.plugin = p }

// SetPluginSubscriber 注入插件协议设备事件订阅能力（切片 H，可空）。
func (s *Service) SetPluginSubscriber(p PluginSubscriber) { s.pluginSub = p }

// ===== gbsip.Hooks 实现 =====

func (s *Service) ResolvePassword(deviceID string) (string, bool, error) {
	b, err := s.devices.GetBindingByExternal(device.ProtocolGB28181, deviceID)
	if err != nil {
		return "", false, err
	}
	if b == nil {
		return "", false, nil
	}
	return passwordFromConfig(b.ConfigJSON), true, nil
}

func (s *Service) DeviceKnown(deviceID string) bool {
	b, err := s.devices.GetBindingByExternal(device.ProtocolGB28181, deviceID)
	return err == nil && b != nil
}

func (s *Service) OnRegister(deviceID, ip string, port int, transport string, expires int, callID string) error {
	d, err := s.devices.GetDeviceByGBCode(deviceID)
	if err != nil || d == nil {
		return err
	}
	now := s.now()
	_ = s.devices.SetOnline(d.ID, true, device.StatusOn)
	_ = s.devices.SetBindingState(d.ID, fmt.Sprintf("%s:%d", ip, port), device.StatusOn, now.UnixMilli())
	s.autoSubscribe(d)
	// 注册成功后异步拉一次目录，通道自动落库（真机接入首屏即有通道）。
	go s.autoSyncCatalog(d)
	// 厂商/型号缺失时异步补一次设备信息。
	go s.autoQueryDeviceInfo(d)
	return nil
}

func (s *Service) OnUnregister(deviceID string) error {
	d, err := s.devices.GetDeviceByGBCode(deviceID)
	if err != nil || d == nil {
		return err
	}
	_ = s.devices.SetOnline(d.ID, false, device.StatusOff)
	_ = s.devices.SetBindingState(d.ID, "", device.StatusOff, s.now().UnixMilli())
	return nil
}

func (s *Service) OnKeepalive(deviceID, ip string, port int) error {
	d, err := s.devices.GetDeviceByGBCode(deviceID)
	if err != nil || d == nil {
		return err
	}
	wasOffline := !d.Online
	_ = s.devices.SetOnline(d.ID, true, device.StatusOn)
	_ = s.devices.TouchLastSeen(d.ID, s.now().UnixMilli())
	// 离线恢复时补订阅 + 补目录，避免长时间离线后通道列表为空。
	if wasOffline {
		s.autoSubscribe(d)
		go s.autoSyncCatalog(d)
	}
	return nil
}

func (s *Service) OnCatalog(deviceID string, items []gbsip.CatalogItem, incremental bool) error {
	d, err := s.devices.GetDeviceByGBCode(deviceID)
	if err != nil || d == nil {
		return err
	}
	now := s.now()
	autoMount := false
	if s.automount != nil {
		if on, err := s.automount.AutoMountEnabled(); err == nil {
			autoMount = on
		}
	}
	// 协议矩阵读取失败时不写能力（保留上次结果），不让目录同步因能力失败。
	ops, _ := s.channels.ListProtocolOperations(device.ProtocolGB28181)
	keep := make([]string, 0, len(items))
	for i, it := range items {
		if it.GBCode == "" {
			continue
		}
		if strings.EqualFold(it.Event, "DEL") {
			if ch, err := s.channels.GetChannelByExternalKey(d.ID, it.GBCode); err == nil && ch != nil {
				_ = s.channels.DeleteChannel(ch.ID)
			}
			continue
		}
		keep = append(keep, it.GBCode)
		existing, _ := s.channels.GetChannelByExternalKey(d.ID, it.GBCode)
		internal := ""
		if existing != nil {
			internal = existing.InternalCode
		}
		if internal == "" {
			internal = "C" + strings.ToUpper(strconv.FormatInt(now.UnixNano()+int64(i), 36))
		}
		online := strings.EqualFold(it.Status, "ON")
		// 名称：已存在且非空则保留（避免全量同步冲掉用户改名）；首次按目录名为准。
		name := firstNonEmpty(it.Name, it.GBCode)
		if existing != nil && strings.TrimSpace(existing.Name) != "" {
			name = existing.Name
		}
		ch := &channel.Channel{
			DeviceID:     d.ID,
			InternalCode: internal,
			GBCode:       it.GBCode,
			ExternalKey:  it.GBCode,
			Kind:         channel.KindVideoSensor,
			Name:         name,
			Online:       online,
			Status:       statusOf(online),
			CreateTime:   now.Format(timeLayout),
			UpdateTime:   now.Format(timeLayout),
		}
		saved, err := s.channels.UpsertChannel(ch)
		if err != nil {
			continue
		}
		ext := &channel.Ext{
			Enabled:         true,
			PTZType:         it.PTZType,
			CivilCode:       strings.TrimSpace(it.CivilCode),
			GBParentID:      strings.TrimSpace(it.ParentID),
			GBBusinessGroup: strings.TrimSpace(it.BusinessGroupID),
		}
		if it.Longitude != 0 {
			lon := it.Longitude
			ext.Longitude = &lon
		}
		if it.Latitude != 0 {
			lat := it.Latitude
			ext.Latitude = &lat
		}
		_ = s.channels.UpsertExt(saved.ID, ext)
		if len(ops) > 0 {
			_ = s.channels.ReplaceCapabilities(saved.ID, channel.DeriveCapabilities(
				ops, it.PTZType, d.StorageKind == device.StorageDevice, device.ProtocolGB28181))
		}
		if autoMount && ext.CivilCode != "" && s.automount != nil {
			_ = s.automount.EnsureMountChannel(ext.CivilCode, saved.ID)
		}
	}
	if !incremental {
		_ = s.channels.DeleteChannelsNotIn(d.ID, keep)
	}
	return nil
}

func (s *Service) OnDeviceInfo(deviceID string, info gbsip.DeviceInfo) error {
	d, err := s.devices.GetDeviceByGBCode(deviceID)
	if err != nil || d == nil {
		return err
	}
	if info.Name != "" {
		d.Name = info.Name
	}
	// 厂商/型号：页面手填优先，仅在本地为空时用设备上报值补齐。
	if strings.TrimSpace(d.Manufacturer) == "" && info.Manufacturer != "" {
		d.Manufacturer = info.Manufacturer
	}
	if strings.TrimSpace(d.Model) == "" && info.Model != "" {
		d.Model = info.Model
	}
	if info.Firmware != "" {
		d.Firmware = info.Firmware
	}
	d.UpdateTime = s.now().Format(timeLayout)
	return s.devices.UpdateDevice(d)
}

func (s *Service) OnAlarm(ev gbsip.AlarmEvent) error {
	d, err := s.devices.GetDeviceByGBCode(ev.DeviceID)
	if err != nil || d == nil {
		return err
	}
	var ch *channel.Channel
	var chID *int64
	if ev.ChannelID != "" {
		if c, err := s.channels.GetChannelByExternalKey(d.ID, ev.ChannelID); err == nil && c != nil {
			ch = c
			chID = &c.ID
		}
	}
	now := s.now()
	occurred := parseGBTime(ev.AlarmTime, now.UnixMilli())
	etype := mapAlarmType(ev.AlarmType)
	severity := mapPriority(ev.Priority)
	chCode := ""
	if ch != nil {
		chCode = ch.InternalCode
	}
	e := &event.Event{
		DeviceID: d.ID, ChannelID: chID, EventType: etype, Severity: severity,
		Status: event.EventNew, OccurredAt: occurred, ReceivedAt: now.UnixMilli(),
		DeviceInternalCode: d.InternalCode, ChannelInternalCode: chCode,
		Source: event.SourceGB28181, CreateTime: now.Format(timeLayout),
	}
	id, dup, err := s.events.SaveEvent(e)
	if err != nil {
		return err
	}
	if dup {
		return nil // 同一报警重发：已入库并投影过
	}
	alarm := &event.Alarm{
		EventRef: id, DeviceID: d.ID, ChannelID: chID, AlarmCode: etype, Severity: severity,
		AlarmTime: occurred, DeviceInternalCode: d.InternalCode, ChannelInternalCode: chCode,
		Status: event.AlarmUnhandled, CreateTime: now.Format(timeLayout),
	}
	if ev.Longitude != 0 {
		lon := ev.Longitude
		alarm.Longitude = &lon
	}
	if ev.Latitude != 0 {
		lat := ev.Latitude
		alarm.Latitude = &lat
	}
	return s.events.SaveAlarm(alarm)
}

func (s *Service) OnMobilePosition(deviceID, channelID string, pos gbsip.MobilePosition) error {
	d, err := s.devices.GetDeviceByGBCode(deviceID)
	if err != nil || d == nil || channelID == "" {
		return err
	}
	ch, err := s.channels.GetChannelByExternalKey(d.ID, channelID)
	if err != nil || ch == nil {
		return err
	}
	ext, _ := s.channels.GetExt(ch.ID)
	if ext == nil {
		ext = &channel.Ext{Enabled: true}
	}
	if pos.Longitude != 0 {
		lon := pos.Longitude
		ext.Longitude = &lon
	}
	if pos.Latitude != 0 {
		lat := pos.Latitude
		ext.Latitude = &lat
	}
	return s.channels.UpsertExt(ch.ID, ext)
}

// ===== 业务用例（HTTP） =====

// Sync 触发一次同步：GB 目录查询 / ONVIF 主动连接发现 profile。
func (s *Service) Sync(ctx context.Context, deviceID int64) error {
	b, err := s.deviceBinding(deviceID)
	if err != nil {
		return err
	}
	if b.Protocol == device.ProtocolONVIF {
		if s.onvif == nil {
			return ErrONVIFDisabled
		}
		return s.onvif.SyncDevice(ctx, deviceID)
	}
	if b.Protocol == device.ProtocolPlugin {
		if s.plugin == nil {
			return ErrPluginDisabled
		}
		return s.plugin.SyncPluginDevice(ctx, deviceID)
	}
	if s.sip == nil {
		return ErrSIPDisabled
	}
	// IPC/门口机（设备号第 11-13 位 131/132）通常不回目录，按设备号兜底建默认通道。
	if d, err := s.devices.GetDevice(deviceID); err == nil && d != nil {
		s.ensureIPCChannel(d)
	}
	return s.sip.SendCatalogQuery(b.ExternalID)
}

// ListSubscriptions 某设备订阅状态。
func (s *Service) ListSubscriptions(ctx context.Context, deviceID int64) ([]*event.Subscription, error) {
	return s.events.ListSubscriptions(deviceID)
}

// SetSubscription 开启/关闭订阅：GB 按 kind 走 MANSCDP；ONVIF 仅支持 event。
func (s *Service) SetSubscription(ctx context.Context, deviceID int64, kind string, enabled bool) (*event.Subscription, error) {
	b, err := s.deviceBinding(deviceID)
	if err != nil {
		return nil, err
	}
	if b.Protocol == device.ProtocolONVIF {
		if s.onvif == nil {
			return nil, ErrONVIFDisabled
		}
		return s.onvif.SetEventSubscription(ctx, deviceID, kind, enabled)
	}
	if b.Protocol == device.ProtocolPlugin {
		if s.pluginSub == nil {
			return nil, ErrPluginDisabled
		}
		return s.pluginSub.SetSubscription(ctx, deviceID, kind, enabled)
	}
	if !validSubKind(kind) {
		return nil, ErrBadSubKind
	}
	if s.sip == nil {
		return nil, ErrSIPDisabled
	}
	now := s.now()
	sub := &event.Subscription{
		DeviceID: deviceID, Protocol: device.ProtocolGB28181, Kind: kind,
		Enabled: enabled, CycleSec: 60, IntervalSec: 0,
		Status: event.SubStatusEnded, CreateTime: now.Format(timeLayout), UpdateTime: now.Format(timeLayout),
	}
	if kind == event.SubMobilePosition {
		sub.IntervalSec = 5
	}
	if enabled {
		if err := s.sip.Subscribe(b.ExternalID, kind, sub.CycleSec, sub.IntervalSec); err != nil {
			sub.Status = event.SubStatusError
			sub.LastError = err.Error()
			_ = s.events.UpsertSubscription(sub)
			return sub, err
		}
		sub.Status = event.SubStatusActive
		sub.ExpireAt = now.Add(time.Duration(sub.CycleSec) * time.Second).UnixMilli()
	} else {
		_ = s.sip.Unsubscribe(b.ExternalID, kind)
	}
	if err := s.events.UpsertSubscription(sub); err != nil {
		return nil, err
	}
	return s.events.GetSubscription(deviceID, kind)
}

// PTZ 云台控制（客户端播放器使用）。
func (s *Service) PTZ(ctx context.Context, deviceID int64, channelID, direction string, h, v, z int) error {
	b, err := s.gbBinding(deviceID)
	if err != nil {
		return err
	}
	if s.sip == nil {
		return ErrSIPDisabled
	}
	return s.sip.SendPTZ(b.ExternalID, channelID, direction, h, v, z)
}

// PresetSet/Goto/Remove 预置位（客户端播放器使用）。
func (s *Service) PresetSet(ctx context.Context, deviceID int64, channelID string, presetNo int) error {
	return s.presetCmd(deviceID, channelID, 0x81, presetNo)
}
func (s *Service) PresetGoto(ctx context.Context, deviceID int64, channelID string, presetNo int) error {
	return s.presetCmd(deviceID, channelID, 0x82, presetNo)
}
func (s *Service) PresetRemove(ctx context.Context, deviceID int64, channelID string, presetNo int) error {
	return s.presetCmd(deviceID, channelID, 0x83, presetNo)
}

// ListPresets 预置位列表。
func (s *Service) ListPresets(ctx context.Context, deviceID int64, channelID string) ([]gbsip.Preset, error) {
	b, err := s.gbBinding(deviceID)
	if err != nil {
		return nil, err
	}
	if s.sip == nil {
		return nil, ErrSIPDisabled
	}
	return s.sip.ListPresets(b.ExternalID, channelID)
}

func (s *Service) presetCmd(deviceID int64, channelID string, code, presetNo int) error {
	b, err := s.gbBinding(deviceID)
	if err != nil {
		return err
	}
	if s.sip == nil {
		return ErrSIPDisabled
	}
	return s.sip.SendPresetCmd(b.ExternalID, channelID, code, presetNo)
}

// PTZPosition 查询 PTZ 精准状态（2022，客户端只读使用）。
func (s *Service) PTZPosition(ctx context.Context, deviceID int64, channelID string) (gbsip.PTZPosition, error) {
	b, err := s.gbBinding(deviceID)
	if err != nil {
		return gbsip.PTZPosition{}, err
	}
	if s.sip == nil {
		return gbsip.PTZPosition{}, ErrSIPDisabled
	}
	return s.sip.QueryPTZPosition(b.ExternalID, channelID)
}

// CruiseTracks 查询巡航轨迹列表。
func (s *Service) CruiseTracks(ctx context.Context, deviceID int64, channelID string) ([]gbsip.CruiseTrack, error) {
	b, err := s.gbBinding(deviceID)
	if err != nil {
		return nil, err
	}
	if s.sip == nil {
		return nil, ErrSIPDisabled
	}
	return s.sip.QueryCruiseTracks(b.ExternalID, channelID)
}

// CruiseTrack 查询单条巡航轨迹（含巡航点）。
func (s *Service) CruiseTrack(ctx context.Context, deviceID int64, channelID string, number int) (gbsip.CruiseTrack, error) {
	b, err := s.gbBinding(deviceID)
	if err != nil {
		return gbsip.CruiseTrack{}, err
	}
	if s.sip == nil {
		return gbsip.CruiseTrack{}, ErrSIPDisabled
	}
	return s.sip.QueryCruiseTrack(b.ExternalID, channelID, number)
}

// CruiseAddPoint 加入巡航点。
func (s *Service) CruiseAddPoint(ctx context.Context, deviceID int64, channelID string, track, preset int) error {
	return s.cruiseCmd(deviceID, func(sip Sender, devID string) error {
		return sip.CruiseAddPoint(devID, channelID, track, preset)
	})
}

// CruiseDeletePoint 删除巡航点（preset=0 删除整组）。
func (s *Service) CruiseDeletePoint(ctx context.Context, deviceID int64, channelID string, track, preset int) error {
	return s.cruiseCmd(deviceID, func(sip Sender, devID string) error {
		return sip.CruiseDeletePoint(devID, channelID, track, preset)
	})
}

// CruiseSetSpeed 设置巡航速度。
func (s *Service) CruiseSetSpeed(ctx context.Context, deviceID int64, channelID string, track, speed int) error {
	return s.cruiseCmd(deviceID, func(sip Sender, devID string) error {
		return sip.CruiseSetSpeed(devID, channelID, track, speed)
	})
}

// CruiseSetDwell 设置巡航停留时间（秒）。
func (s *Service) CruiseSetDwell(ctx context.Context, deviceID int64, channelID string, track, seconds int) error {
	return s.cruiseCmd(deviceID, func(sip Sender, devID string) error {
		return sip.CruiseSetDwell(devID, channelID, track, seconds)
	})
}

// CruiseStart 开始巡航。
func (s *Service) CruiseStart(ctx context.Context, deviceID int64, channelID string, track int) error {
	return s.cruiseCmd(deviceID, func(sip Sender, devID string) error {
		return sip.CruiseStart(devID, channelID, track)
	})
}

// CruiseStop 停止巡航。
func (s *Service) CruiseStop(ctx context.Context, deviceID int64, channelID string) error {
	return s.cruiseCmd(deviceID, func(sip Sender, devID string) error {
		return sip.CruiseStop(devID, channelID)
	})
}

func (s *Service) cruiseCmd(deviceID int64, fn func(Sender, string) error) error {
	b, err := s.gbBinding(deviceID)
	if err != nil {
		return err
	}
	if s.sip == nil {
		return ErrSIPDisabled
	}
	return fn(s.sip, b.ExternalID)
}

// ===== 内部 =====

// deviceBinding 取设备接入绑定（不限定协议）。
func (s *Service) deviceBinding(deviceID int64) (*device.Binding, error) {
	d, err := s.devices.GetDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrDeviceNotFound
	}
	b, err := s.devices.GetBindingByDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, ErrDeviceNotFound
	}
	return b, nil
}

func (s *Service) gbBinding(deviceID int64) (*device.Binding, error) {
	d, err := s.devices.GetDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrDeviceNotFound
	}
	b, err := s.devices.GetBindingByDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if b == nil || b.Protocol != device.ProtocolGB28181 {
		return nil, ErrNotGBDevice
	}
	return b, nil
}

// SwitchOfflineWindow 默认离线判定窗口：心跳周期(默认 60s)×3。设备连续错过该窗口即置离线。
const SwitchOfflineWindow = 180 * time.Second

// SweepOffline 离线巡检：将 GB28181 下 last_seen 早于 window 的在线设备置离线，返回置离线台数。
// 纯 DB 判定（复用 binding.last_seen），无需 Redis。
func (s *Service) SweepOffline(window time.Duration) (int64, error) {
	if window <= 0 {
		window = SwitchOfflineWindow
	}
	cutoff := s.now().Add(-window).UnixMilli()
	return s.devices.MarkStaleOffline(device.ProtocolGB28181, cutoff)
}

// autoSyncCatalog 主动向设备发起一次目录查询（GB 目录同步落通道）。
func (s *Service) autoSyncCatalog(d *device.Device) {
	if s.sip == nil {
		return
	}
	b, err := s.devices.GetBindingByDevice(d.ID)
	if err != nil || b == nil || b.Protocol != device.ProtocolGB28181 {
		return
	}
	// IPC/门口机通常不回目录，注册后先按设备号兜底建默认通道，保证首屏即有通道。
	s.ensureIPCChannel(d)
	_ = s.sip.SendCatalogQuery(b.ExternalID)
}

// isIPCDeviceGB 判断国标设备号是否 IPC/门口机类型（第 11-13 位为 131/132）。
func isIPCDeviceGB(gbCode string) bool {
	if len(gbCode) < 13 {
		return false
	}
	switch gbCode[10:13] {
	case "131", "132":
		return true
	}
	return false
}

// defaultIPCChannelGBID 将 132 IPC 设备号映射为默认通道号（类型位 132→131，末四位 0001）。
// 132 设备常见以同号段 131 类型作通道号，INVITE 设备号会导致设备侧通道表 miss。
func defaultIPCChannelGBID(gbCode string) string {
	if len(gbCode) < 20 || gbCode[10:13] != "132" {
		return gbCode
	}
	b := []byte(gbCode)
	b[10], b[11], b[12] = '1', '3', '1'
	copy(b[len(b)-4:], []byte("0001"))
	return string(b)
}

// ensureIPCChannel 设备为 IPC/门口机且当前无通道时，按设备号推导一个默认通道落库。
// 设备真正回目录后，全量同步会以真实通道覆盖默认通道（见 OnCatalog 的 DeleteChannelsNotIn）。
func (s *Service) ensureIPCChannel(d *device.Device) {
	if s.channels == nil || d == nil || !isIPCDeviceGB(d.GBCode) {
		return
	}
	if n, err := s.channels.CountByDevice(d.ID); err != nil || n > 0 {
		return
	}
	now := s.now()
	chGB := defaultIPCChannelGBID(d.GBCode)
	internal := "C" + strings.ToUpper(strconv.FormatInt(now.UnixNano(), 36))
	name := firstNonEmpty(strings.TrimSpace(d.Name), "device") + "_channel_1"
	ch := &channel.Channel{
		DeviceID:     d.ID,
		InternalCode: internal,
		GBCode:       chGB,
		ExternalKey:  chGB,
		Kind:         channel.KindVideoSensor,
		Name:         name,
		Online:       true,
		Status:       channel.StatusOn,
		CreateTime:   now.Format(timeLayout),
		UpdateTime:   now.Format(timeLayout),
	}
	saved, err := s.channels.UpsertChannel(ch)
	if err != nil {
		return
	}
	_ = s.channels.UpsertExt(saved.ID, &channel.Ext{Enabled: true, PTZType: 3})
	if ops, err := s.channels.ListProtocolOperations(device.ProtocolGB28181); err == nil && len(ops) > 0 {
		_ = s.channels.ReplaceCapabilities(saved.ID, channel.DeriveCapabilities(
			ops, 3, d.StorageKind == device.StorageDevice, device.ProtocolGB28181))
	}
}

// autoQueryDeviceInfo 厂商或型号缺失时，向设备查询一次设备信息。
func (s *Service) autoQueryDeviceInfo(d *device.Device) {
	if s.sip == nil || d.GBCode == "" {
		return
	}
	if strings.TrimSpace(d.Manufacturer) != "" && strings.TrimSpace(d.Model) != "" {
		return
	}
	_ = s.sip.SendDeviceInfoQuery(d.GBCode)
}

// RenewSubscriptions 续订临近到期的订阅（后台定时调用）。
// 在线设备重发 SUBSCRIBE 并顺延 expire_at；离线设备标记暂停、顺延以免空转，
// 设备重新注册时由 autoSubscribe 恢复。
func (s *Service) RenewSubscriptions(lead time.Duration) error {
	if s.sip == nil {
		return nil
	}
	if lead <= 0 {
		lead = 15 * time.Second
	}
	now := s.now()
	due, err := s.events.ListRenewDue(now.UnixMilli(), lead.Milliseconds())
	if err != nil {
		return err
	}
	for _, sub := range due {
		d, err := s.devices.GetDevice(sub.DeviceID)
		if err != nil || d == nil {
			continue
		}
		b, err := s.devices.GetBindingByDevice(sub.DeviceID)
		if err != nil || b == nil || b.Protocol != device.ProtocolGB28181 {
			continue
		}
		cycle := sub.CycleSec
		if cycle <= 0 {
			cycle = 60
		}
		switch {
		case !d.Online:
			sub.Status = event.SubStatusError
			sub.LastError = "设备离线，暂停续订"
		default:
			if err := s.sip.Subscribe(b.ExternalID, sub.Kind, cycle, sub.IntervalSec); err != nil {
				sub.Status = event.SubStatusError
				sub.LastError = err.Error()
			} else {
				sub.Status = event.SubStatusActive
				sub.LastError = ""
			}
		}
		sub.ExpireAt = now.Add(time.Duration(cycle) * time.Second).UnixMilli()
		sub.UpdateTime = now.Format(timeLayout)
		_ = s.events.UpsertSubscription(sub)
	}
	return nil
}

func (s *Service) autoSubscribe(d *device.Device) {
	if s.sip == nil {
		return
	}
	subs, err := s.events.ListSubscriptions(d.ID)
	if err != nil {
		return
	}
	b, err := s.devices.GetBindingByDevice(d.ID)
	if err != nil || b == nil {
		return
	}
	for _, sub := range subs {
		if !sub.Enabled {
			continue
		}
		if err := s.sip.Subscribe(b.ExternalID, sub.Kind, sub.CycleSec, sub.IntervalSec); err != nil {
			sub.Status = event.SubStatusError
			sub.LastError = err.Error()
		} else {
			sub.Status = event.SubStatusActive
			sub.ExpireAt = s.now().Add(time.Duration(sub.CycleSec) * time.Second).UnixMilli()
		}
		sub.UpdateTime = s.now().Format(timeLayout)
		_ = s.events.UpsertSubscription(sub)
	}
}

func validSubKind(kind string) bool {
	switch kind {
	case event.SubCatalog, event.SubAlarm, event.SubMobilePosition, event.SubEvent:
		return true
	}
	return false
}

func passwordFromConfig(cfgJSON string) string {
	if strings.TrimSpace(cfgJSON) == "" {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(cfgJSON), &m); err != nil {
		return ""
	}
	if v, ok := m["password"].(string); ok {
		return v
	}
	return ""
}

func parseGBTime(v string, fallback int64) int64 {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback
	}
	layouts := []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", time.RFC3339}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, v, time.Local); err == nil {
			return t.UnixMilli()
		}
	}
	return fallback
}

func mapAlarmType(t int) string {
	switch t {
	case 1:
		return event.TypeMotion
	case 5:
		return event.TypeVideoLoss
	case 6:
		return event.TypeTamper
	default:
		return event.TypeGenericAlarm
	}
}

func mapPriority(p string) string {
	switch strings.TrimSpace(p) {
	case "1":
		return event.SeverityCritical
	case "2":
		return event.SeverityMajor
	case "3":
		return event.SeverityWarning
	case "4":
		return event.SeverityInfo
	default:
		return event.SeverityMajor
	}
}

func statusOf(online bool) string {
	if online {
		return channel.StatusOn
	}
	return channel.StatusOff
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
