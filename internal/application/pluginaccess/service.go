//go:build plugaccess

// Package pluginaccess 插件协议设备接入编排：经插件 IPC 登录/取通道，落到统一资产表
// （zws_device / zws_access_binding / zws_channel / zws_channel_ext）。切片 H。
package pluginaccess

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/plugin"
	"zweb-server/internal/domain/port"
)

var (
	ErrPluginOffline = errors.New("插件未在线或不可用")
	ErrDeviceExists  = errors.New("该插件设备已接入")
	ErrNameRequired  = errors.New("请输入设备名称")
)

const timeLayout = "2006-01-02 15:04:05"

// Service 插件设备接入服务（实现 port.DeviceProvisioner）。
type Service struct {
	plugins  plugin.Repository
	devices  device.Repository
	channels channel.Repository
	factory  port.IPCClientFactory
	// onRelogin 探活后对账回调（sessionLost=true 表示刚补登录、会话恢复）：
	// 补下发已启用的事件订阅等。回调按库里的订阅状态判断是否需下发，失败留待下轮探活。
	onRelogin func(ctx context.Context, deviceID int64, sessionLost bool) error

	// rearming 防止同一设备的补订阅回调并发重入（上一轮还没跑完则跳过本轮）。
	rearmMu  sync.Mutex
	rearming map[int64]bool
}

// probeTimeout 单台设备一次探活的超时（ListChannels 是轻量请求）。
const probeTimeout = 8 * time.Second

func NewService(plugins plugin.Repository, devices device.Repository, channels channel.Repository, factory port.IPCClientFactory) *Service {
	return &Service{
		plugins: plugins, devices: devices, channels: channels, factory: factory,
		rearming: map[int64]bool{},
	}
}

// client 按插件所属 agent 的独占口令创建 IPC 客户端（出站与入站同一凭据口径）。
func (s *Service) client(pl *plugin.Plugin) port.IPCClient {
	return s.factory.For(pl.Endpoint, plugin.AgentAccessToken(s.plugins, pl.AgentID))
}

// CreatePluginDevice 经插件登录 + 取通道，创建设备/绑定/通道（幂等：绑定已存在则拒绝）。
func (s *Service) CreatePluginDevice(ctx context.Context, in port.PluginCreateInput) (*device.Detail, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrNameRequired
	}
	pl, err := s.onlinePlugin(in.PluginID)
	if err != nil {
		return nil, err
	}
	deviceUID := strings.TrimSpace(in.DeviceUID)
	if deviceUID == "" {
		return nil, errors.New("插件设备标识(deviceUid)不能为空")
	}
	if exist, err := s.devices.GetBindingByExternal(device.ProtocolPlugin, deviceUID); err != nil {
		return nil, err
	} else if exist != nil {
		return nil, ErrDeviceExists
	}

	client := s.client(pl)
	info, err := client.Login(ctx, deviceUID, in.Params)
	if err != nil {
		return nil, err
	}
	channels, err := client.ListChannels(ctx, deviceUID)
	if err != nil {
		return nil, err
	}

	now := time.Now().Format(timeLayout)
	// 存储来源默认：NVR 自带本地存储 → device；其余（IPC 等）→ cloud。
	storageKind := strings.TrimSpace(in.StorageKind)
	if storageKind == "" {
		if strings.EqualFold(strings.TrimSpace(in.DeviceType), device.TypeNVR) {
			storageKind = device.StorageDevice
		} else {
			storageKind = device.StorageCloud
		}
	}
	d := &device.Device{
		Name:         name,
		Manufacturer: firstNonEmpty(in.Manufacturer, info.Manufacturer),
		Model:        info.Model,
		Firmware:     info.Firmware,
		SerialNumber: info.SerialNumber,
		DeviceType:   strings.TrimSpace(in.DeviceType),
		StorageKind:  storageKind,
		Online:       true,
		Enabled:      true,
		Status:       device.StatusOn,
		CreateTime:   now,
		UpdateTime:   now,
	}
	code, err := s.genDeviceCode()
	if err != nil {
		return nil, err
	}
	d.InternalCode = code
	if err := s.devices.CreateDevice(d); err != nil {
		return nil, err
	}

	cfg, _ := json.Marshal(map[string]any{
		"pluginId":     pl.PluginID,
		"deviceUid":    deviceUID,
		"driverParams": in.Params,
	})
	b := &device.Binding{
		DeviceID:         d.ID,
		Protocol:         device.ProtocolPlugin,
		Mode:             device.ModeActive,
		ExternalID:       deviceUID,
		Endpoint:         pl.Endpoint,
		PluginInstanceID: plugin.ClipInstanceID(pl.InstanceID),
		ConfigJSON:       string(cfg),
		Status:           device.StatusOn,
		LastSeen:         time.Now().UnixMilli(),
	}
	if err := s.devices.UpsertBinding(b); err != nil {
		return nil, err
	}

	if err := s.syncChannels(d, channels, pl.Capabilities); err != nil {
		return nil, err
	}
	return &device.Detail{Device: d, Binding: b}, nil
}

// ResolveBindingPlugin 取绑定关联的插件实例。历史数据 binding.plugin_instance_id
// 为空时，按 config_json.pluginId 在在线插件里反查并回填绑定，避免旧设备不可用。
func ResolveBindingPlugin(devices device.Repository, plugins plugin.Repository, b *device.Binding) (*plugin.Plugin, error) {
	if b == nil {
		return nil, nil
	}
	if b.PluginInstanceID != "" {
		return plugins.GetPluginByInstance(b.PluginInstanceID)
	}
	var cfg struct {
		PluginID string `json:"pluginId"`
	}
	if json.Unmarshal([]byte(b.ConfigJSON), &cfg) != nil || cfg.PluginID == "" {
		return nil, nil
	}
	list, err := plugins.ListPlugins("")
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		if p.PluginID != cfg.PluginID || !p.Online || p.Endpoint == "" {
			continue
		}
		b.PluginInstanceID = plugin.ClipInstanceID(p.InstanceID)
		if uerr := devices.UpsertBinding(b); uerr != nil {
			log.Printf("回填绑定 plugin_instance_id 失败(device=%d): %v", b.DeviceID, uerr)
		}
		return p, nil
	}
	return nil, nil
}

// SyncPluginDevice 重新登录插件并同步通道（设备「同步」按钮走此处）。
func (s *Service) SyncPluginDevice(ctx context.Context, deviceID int64) error {
	b, err := s.devices.GetBindingByDevice(deviceID)
	if err != nil {
		return err
	}
	if b == nil || b.Protocol != device.ProtocolPlugin {
		return ErrPluginOffline
	}
	pl, err := ResolveBindingPlugin(s.devices, s.plugins, b)
	if err != nil {
		return err
	}
	if pl == nil || !pl.Online || pl.Endpoint == "" {
		return ErrPluginOffline
	}
	dev, err := s.devices.GetDevice(deviceID)
	if err != nil || dev == nil {
		return ErrPluginOffline
	}
	client := s.client(pl)
	info, err := client.Login(ctx, b.ExternalID, port.DriverParams(b.ConfigJSON))
	if err != nil {
		return err
	}
	channels, err := client.ListChannels(ctx, b.ExternalID)
	if err != nil {
		return err
	}
	if info != nil {
		changed := false
		if v := firstNonEmpty(info.Manufacturer, ""); v != "" && dev.Manufacturer != v {
			dev.Manufacturer, changed = v, true
		}
		if v := firstNonEmpty(info.Model, ""); v != "" && dev.Model != v {
			dev.Model, changed = v, true
		}
		if v := firstNonEmpty(info.Firmware, ""); v != "" && dev.Firmware != v {
			dev.Firmware, changed = v, true
		}
		if v := firstNonEmpty(info.SerialNumber, ""); v != "" && dev.SerialNumber != v {
			dev.SerialNumber, changed = v, true
		}
		if changed {
			dev.UpdateTime = time.Now().Format(timeLayout)
			if uerr := s.devices.UpdateDevice(dev); uerr != nil {
				log.Printf("插件设备信息刷新失败(device=%d): %v", deviceID, uerr)
			}
		}
	}
	if err := s.syncChannels(dev, channels, pl.Capabilities); err != nil {
		return err
	}
	s.markOnline(deviceID, pl.Endpoint)
	return nil
}

// ReleasePluginDevice 设备删除前释放插件侧登录会话（插件不可达时忽略：会话本就
// 只活在插件进程内存里，随插件重启消失）。
func (s *Service) ReleasePluginDevice(ctx context.Context, deviceID int64) error {
	b, err := s.devices.GetBindingByDevice(deviceID)
	if err != nil || b == nil || b.Protocol != device.ProtocolPlugin {
		return err
	}
	pl, err := ResolveBindingPlugin(s.devices, s.plugins, b)
	if err != nil || pl == nil || !pl.Online || pl.Endpoint == "" {
		return nil
	}
	return s.client(pl).Logout(ctx, b.ExternalID)
}

// EnsureLogin 确保插件侧已登录该设备：插件/agent 重启会丢失插件进程内存里的
// 登录会话（表现为 DEVICE_UNREACHABLE: device not logged in），此时用绑定里的
// driverParams 补一次登录，并同步刷新设备在线标记与心跳。
func (s *Service) EnsureLogin(ctx context.Context, deviceID int64) error {
	b, err := s.devices.GetBindingByDevice(deviceID)
	if err != nil {
		return err
	}
	if b == nil || b.Protocol != device.ProtocolPlugin {
		return ErrPluginOffline
	}
	pl, err := ResolveBindingPlugin(s.devices, s.plugins, b)
	if err != nil {
		return err
	}
	if pl == nil || !pl.Online || pl.Endpoint == "" {
		return ErrPluginOffline
	}
	if _, err := s.client(pl).Login(ctx, b.ExternalID, port.DriverParams(b.ConfigJSON)); err != nil {
		return err
	}
	s.markOnline(deviceID, pl.Endpoint)
	return nil
}

// markOnline 设备置在线并刷新心跳（binding.last_seen = 设备列表「最近心跳」）。
func (s *Service) markOnline(deviceID int64, endpoint string) {
	_ = s.devices.SetOnline(deviceID, true, device.StatusOn)
	_ = s.devices.SetBindingState(deviceID, endpoint, device.StatusOn, time.Now().UnixMilli())
}

// SetReloginHook 注入探活后对账回调（main 装配时挂事件订阅补下发）。
// 回调在每台在线插件设备探活成功后都会调用；sessionLost 标记本次是否刚补登录。
func (s *Service) SetReloginHook(fn func(ctx context.Context, deviceID int64, sessionLost bool) error) {
	s.onRelogin = fn
}

// ProbeAll 插件设备周期探活（心跳）：插件设备没有协议层心跳，不探活会导致
// 「设备已下线/插件已重启但平台仍显示在线」长期固化。
//   - 插件离线 → 设备置离线；
//   - ListChannels 可达 → 在线并刷新心跳；
//   - 返回「未登录」→ 说明插件重启丢了会话，补登录一次，成功即在线；
//   - 补登录成功且此前有已启用的事件订阅 → 经 onRelogin 重新下发（插件侧订阅也随重启丢失）。
func (s *Service) ProbeAll(ctx context.Context) error {
	list, err := s.devices.ListEnabledByProtocol(device.ProtocolPlugin)
	if err != nil {
		return err
	}
	for _, d := range list {
		s.probeDevice(ctx, d)
	}
	return nil
}

func (s *Service) probeDevice(parent context.Context, d *device.Device) {
	b, err := s.devices.GetBindingByDevice(d.ID)
	if err != nil || b == nil || b.Protocol != device.ProtocolPlugin {
		return
	}
	pl, err := ResolveBindingPlugin(s.devices, s.plugins, b)
	if err != nil {
		log.Printf("插件设备探活：解析插件失败 device=%d: %v", d.ID, err)
		return
	}
	online, sessionLost := false, false
	if pl != nil && pl.Online && pl.Endpoint != "" {
		probeCtx, cancel := context.WithTimeout(parent, probeTimeout)
		_, perr := s.client(pl).ListChannels(probeCtx, b.ExternalID)
		cancel()
		switch {
		case perr == nil:
			online = true
		case port.IsNotLoggedIn(perr):
			// 插件重启丢了内存里的登录会话：用绑定参数补登录一次即恢复。
			// 只对「未登录」补登录；设备真正离线等错误不补，避免反复登录触发相机账号锁定。
			loginCtx, lcancel := context.WithTimeout(parent, 3*probeTimeout)
			e := s.EnsureLogin(loginCtx, d.ID)
			lcancel()
			if e == nil {
				online, sessionLost = true, true
			} else {
				log.Printf("插件设备探活失败 device=%d name=%s: %v / 补登录: %v", d.ID, d.Name, perr, e)
			}
		default:
			log.Printf("插件设备探活失败 device=%d name=%s: %v", d.ID, d.Name, perr)
		}
	}
	if online != d.Online {
		status := device.StatusOff
		if online {
			status = device.StatusOn
		}
		_ = s.devices.SetOnline(d.ID, online, status)
		log.Printf("插件设备在线状态变更 device=%d name=%s online=%v", d.ID, d.Name, online)
	}
	if !online {
		return
	}
	_ = s.devices.TouchLastSeen(d.ID, time.Now().UnixMilli())
	if s.onRelogin != nil {
		s.reconcileRearm(d.ID, sessionLost)
	}
}

// reconcileRearm 探活后对账补订阅（异步、单飞）：会话恢复或库里有待补下发的订阅
// 时由回调重新下发；失败由库里 pending 状态留待下一轮探活重试。
func (s *Service) reconcileRearm(deviceID int64, sessionLost bool) {
	s.rearmMu.Lock()
	if s.rearming[deviceID] {
		s.rearmMu.Unlock()
		return
	}
	s.rearming[deviceID] = true
	s.rearmMu.Unlock()
	go func() {
		defer func() {
			s.rearmMu.Lock()
			delete(s.rearming, deviceID)
			s.rearmMu.Unlock()
		}()
		rctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.onRelogin(rctx, deviceID, sessionLost); err != nil {
			log.Printf("插件设备补订阅失败 device=%d（下轮探活重试）: %v", deviceID, err)
		}
	}()
}

// RunProbe 后台周期探活（ctx 结束即退出）。
func (s *Service) RunProbe(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.ProbeAll(ctx); err != nil {
				log.Printf("插件设备周期探活失败: %v", err)
			}
		}
	}
}

// syncChannels 幂等同步通道：保留既有内码与名称，新增缺失，清理已删除；
// 能力按协议矩阵 ∩ 插件 manifest 声明推演后整表覆盖。
func (s *Service) syncChannels(dev *device.Device, channels []port.IPCChannel, manifestCaps []string) error {
	deviceID, deviceName := dev.ID, dev.Name
	now := time.Now().Format(timeLayout)
	matrix, _ := s.channels.ListProtocolOperations(device.ProtocolPlugin)
	ops := intersectOps(matrix, manifestOps(manifestCaps))
	existing, _, err := s.channels.ListChannels(deviceID, 1, 1000, "")
	if err != nil {
		return err
	}
	codeByKey := map[string]string{}
	nameByKey := map[string]string{}
	for _, c := range existing {
		codeByKey[c.ExternalKey] = c.InternalCode
		nameByKey[c.ExternalKey] = c.Name
	}
	keys := make([]string, 0, len(channels))
	for _, ch := range channels {
		if strings.TrimSpace(ch.ChannelID) == "" {
			continue
		}
		keys = append(keys, ch.ChannelID)
		code := codeByKey[ch.ChannelID]
		if code == "" {
			if code, err = s.genChannelCode(); err != nil {
				return err
			}
		}
		// 默认名 <设备名称>_channel_<物理通道号>；插件未给出通道名时用默认名，
		// 用户改名在重同步时保留（旧插件臆造的「通道 N」视同未命名，按默认名收敛）。
		defName := deviceName + "_channel_" + ch.ChannelID
		name := firstNonEmpty(ch.Name, nameByKey[ch.ChannelID], defName)
		if isSynthesizedName(name) {
			name = defName
		}
		rec, err := s.channels.UpsertChannel(&channel.Channel{
			DeviceID:     deviceID,
			InternalCode: code,
			ExternalKey:  ch.ChannelID,
			Kind:         channel.KindVideoSensor,
			Name:         name,
			Online:       true,
			Status:       channel.StatusOn,
			CreateTime:   now,
			UpdateTime:   now,
		})
		if err != nil {
			return err
		}
		if err := s.channels.UpsertExt(rec.ID, &channel.Ext{PTZType: ch.PTZType, HasAudio: ch.HasAudio, Enabled: true}); err != nil {
			return err
		}
		if len(ops) > 0 {
			_ = s.channels.ReplaceCapabilities(rec.ID, channel.DeriveCapabilities(
				ops, ch.PTZType, dev.StorageKind == device.StorageDevice, device.ProtocolPlugin))
		}
	}
	return s.channels.DeleteChannelsNotIn(deviceID, keys)
}

// onlinePlugin 返回指定 pluginId 的在线插件实例。
func (s *Service) onlinePlugin(pluginID string) (*plugin.Plugin, error) {
	list, err := s.plugins.ListPlugins("")
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		if p.PluginID == pluginID && p.Online && p.Endpoint != "" {
			return p, nil
		}
	}
	return nil, ErrPluginOffline
}

func (s *Service) genDeviceCode() (string, error) {
	for i := 0; i < 5; i++ {
		code := "D" + strings.ToUpper(strconv.FormatInt(time.Now().UnixNano()+int64(i), 36))
		exist, err := s.devices.GetDeviceByInternalCode(code)
		if err != nil {
			return "", err
		}
		if exist == nil {
			return code, nil
		}
	}
	return "", errors.New("生成设备内码失败，请重试")
}

func (s *Service) genChannelCode() (string, error) {
	for i := 0; i < 5; i++ {
		code := "C" + strings.ToUpper(strconv.FormatInt(time.Now().UnixNano()+int64(i), 36))
		exist, err := s.channels.GetChannelByInternalCode(code)
		if err != nil {
			return "", err
		}
		if exist == nil {
			return code, nil
		}
	}
	return "", errors.New("生成通道内码失败，请重试")
}

// isSynthesizedName 判断是否为旧插件自动生成的「通道 N」占位名。
func isSynthesizedName(name string) bool {
	if !strings.HasPrefix(name, "通道 ") {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(name, "通道 "))
	if rest == "" {
		return false
	}
	_, err := strconv.Atoi(rest)
	return err == nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}
