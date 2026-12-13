// Package gbsip 是 GB28181 SIP 平台侧的适配层：封装 3rdpart/gb28181-go，
// 向上（application）暴露与第三方库无关的 Hooks 与操作接口。
// application 层只依赖本包与 domain/*，不直接依赖 3rdpart（CLAUDE.md §4）。
package gbsip

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"log"

	"github.com/zero-pipe/gb28181-go/manscdp"
	"github.com/zero-pipe/gb28181-go/server"
)

// Config SIP 平台身份与监听配置。
type Config struct {
	ID                 string // 本平台 20 位国标编号
	Domain             string // 国标域
	Password           string // 设备默认注册密码
	IP                 string // 对外可达 IP（空/127.0.0.1 自动探测）
	Port               int    // SIP 端口（UDP+TCP）
	RequirePreRegister bool
	DefaultExpires     int
	MinExpires         int
}

// CatalogItem 目录条目（设备/通道）。
type CatalogItem struct {
	GBCode          string
	Name            string
	Manufacturer    string
	Model           string
	Owner           string
	CivilCode       string
	BusinessGroupID string
	Parental        int
	ParentID        string
	Status          string
	Longitude       float64
	Latitude        float64
	PTZType         int
	Event           string // ON/OFF/ADD/DEL/UPDATE/VLOST/DEFECT
}

// DeviceInfo 设备信息。
type DeviceInfo struct {
	Name         string
	Manufacturer string
	Model        string
	Firmware     string
}

// AlarmEvent 报警通知。
type AlarmEvent struct {
	DeviceID    string
	ChannelID   string
	AlarmType   int
	Priority    string
	Method      string
	AlarmTime   string
	Description string
	Longitude   float64
	Latitude    float64
	EventType   string
	Raw         string
}

// MobilePosition 移动位置通知。
type MobilePosition struct {
	Longitude float64
	Latitude  float64
	Speed     float64
	Direction float64
	Altitude  float64
	Time      string
}

// Hooks 由 application 实现的业务回调。
type Hooks interface {
	ResolvePassword(deviceID string) (password string, known bool, err error)
	OnRegister(deviceID, ip string, port int, transport string, expires int, callID string) error
	OnUnregister(deviceID string) error
	DeviceKnown(deviceID string) bool
	OnKeepalive(deviceID, ip string, port int) error
	OnCatalog(deviceID string, items []CatalogItem, incremental bool) error
	OnDeviceInfo(deviceID string, info DeviceInfo) error
	OnAlarm(ev AlarmEvent) error
	OnMobilePosition(deviceID, channelID string, pos MobilePosition) error
}

type peerInfo struct {
	IP        string
	Port      int
	Password  string
	Transport string
}

// Manager GB28181 SIP 服务器管理器。
type Manager struct {
	srv   *server.Server
	cfg   Config
	hooks Hooks

	mu          sync.RWMutex
	peers       map[string]peerInfo
	mediaStatus func(deviceID, channelID, notifyType string) // 可选：媒体状态通知（回放结束 121）
}

// New 创建管理器（尚未监听，需 SetHooks 后 Start）。
func New(cfg Config) (*Manager, error) {
	if strings.TrimSpace(cfg.ID) == "" || cfg.Port <= 0 {
		return nil, errors.New("SIP 配置不完整：缺少平台编号或端口")
	}
	m := &Manager{cfg: cfg, peers: make(map[string]peerInfo)}
	srv, err := server.New(server.Config{
		ID:                 cfg.ID,
		Domain:             cfg.Domain,
		Password:           cfg.Password,
		IP:                 cfg.IP,
		Port:               cfg.Port,
		RequirePreRegister: cfg.RequirePreRegister,
		DefaultExpires:     cfg.DefaultExpires,
		MinExpires:         cfg.MinExpires,
		Logger:             log.Default(),
	}, server.Handlers{
		Auth:      authAdapter{m},
		Register:  registerAdapter{m},
		Message:   messageAdapter{m},
		Telemetry: telemetryAdapter{},
		Transport: transportAdapter{m},
	})
	if err != nil {
		return nil, err
	}
	m.srv = srv
	return m, nil
}

// SetHooks 注册业务回调（Start 前调用）。
func (m *Manager) SetHooks(h Hooks) { m.hooks = h }

// SetMediaStatusHandler 注入媒体状态通知处理（MediaStatus NotifyType=121 表示回放/下载文件发送结束）。
func (m *Manager) SetMediaStatusHandler(f func(deviceID, channelID, notifyType string)) {
	m.mediaStatus = f
}

// Config 返回创建时的配置。
func (m *Manager) Config() Config { return m.cfg }

// Start 启动 SIP 监听（UDP+TCP）。ctx 取消即停止。
func (m *Manager) Start(ctx context.Context) error { return m.srv.Start(ctx) }

// LocalIP 返回用于 Contact/Via 的本机 IP。
func (m *Manager) LocalIP() string { return m.srv.LocalIP() }

// --- 适配器：第三方库 Handler → Manager ---

type authAdapter struct{ m *Manager }

func (a authAdapter) ResolvePassword(deviceID string) (string, bool, error) {
	if a.m.hooks == nil {
		return "", false, errors.New("sip hooks 未初始化")
	}
	return a.m.hooks.ResolvePassword(deviceID)
}

type registerAdapter struct{ m *Manager }

func (a registerAdapter) OnRegister(ctx context.Context, ev server.RegisterEvent) error {
	if a.m.hooks == nil {
		return nil
	}
	pw, _, _ := a.m.hooks.ResolvePassword(ev.DeviceID)
	a.m.mu.Lock()
	a.m.peers[ev.DeviceID] = peerInfo{IP: ev.IP, Port: ev.Port, Password: pw, Transport: ev.Transport}
	a.m.mu.Unlock()
	return a.m.hooks.OnRegister(ev.DeviceID, ev.IP, ev.Port, ev.Transport, ev.Expires, ev.CallID)
}

func (a registerAdapter) OnUnregister(ctx context.Context, deviceID string) error {
	a.m.mu.Lock()
	delete(a.m.peers, deviceID)
	a.m.mu.Unlock()
	if a.m.hooks == nil {
		return nil
	}
	return a.m.hooks.OnUnregister(deviceID)
}

type messageAdapter struct{ m *Manager }

func (a messageAdapter) DeviceKnown(deviceID string) bool {
	return a.m.hooks != nil && a.m.hooks.DeviceKnown(deviceID)
}

func (a messageAdapter) OnKeepalive(ctx context.Context, deviceID, ip string, port int) error {
	a.m.mu.Lock()
	p := a.m.peers[deviceID]
	if ip != "" {
		p.IP = ip
	}
	if port > 0 {
		p.Port = port
	}
	a.m.peers[deviceID] = p
	a.m.mu.Unlock()
	if a.m.hooks == nil {
		return nil
	}
	return a.m.hooks.OnKeepalive(deviceID, ip, port)
}

func (a messageAdapter) OnCatalog(ctx context.Context, deviceID string, items []manscdp.CatalogItem, incremental bool) error {
	if a.m.hooks == nil {
		return nil
	}
	out := make([]CatalogItem, 0, len(items))
	for _, it := range items {
		out = append(out, CatalogItem{
			GBCode:          it.DeviceID,
			Name:            it.Name,
			Manufacturer:    it.Manufacturer,
			Model:           it.Model,
			Owner:           it.Owner,
			CivilCode:       it.CivilCode,
			BusinessGroupID: it.BusinessGroupID,
			Parental:        it.Parental,
			ParentID:        it.ParentID,
			Status:          it.Status,
			Longitude:       it.Longitude,
			Latitude:        it.Latitude,
			PTZType:         it.PTZType,
			Event:           firstNonEmpty(it.Event, it.OperateType),
		})
	}
	return a.m.hooks.OnCatalog(deviceID, out, incremental)
}

func (a messageAdapter) OnDeviceInfo(ctx context.Context, deviceID, name, manufacturer, model, firmware string) error {
	if a.m.hooks == nil {
		return nil
	}
	return a.m.hooks.OnDeviceInfo(deviceID, DeviceInfo{Name: name, Manufacturer: manufacturer, Model: model, Firmware: firmware})
}

func (a messageAdapter) OnDeviceStatus(ctx context.Context, deviceID string, status *manscdp.DeviceStatus) error {
	return nil
}

func (a messageAdapter) OnMediaStatus(ctx context.Context, deviceID string, status *manscdp.MediaStatusNotify) error {
	if a.m.mediaStatus != nil && status != nil {
		a.m.mediaStatus(deviceID, "", status.NotifyType)
	}
	return nil
}

func (a messageAdapter) OnDeviceControlResult(ctx context.Context, deviceID, sn, result string) error {
	return nil
}

func (a messageAdapter) OnAlarm(ctx context.Context, deviceID, channelID string, alarm *manscdp.AlarmNotify) error {
	if a.m.hooks == nil || alarm == nil {
		return nil
	}
	return a.m.hooks.OnAlarm(AlarmEvent{
		DeviceID:    deviceID,
		ChannelID:   channelID,
		AlarmType:   alarm.AlarmType,
		Priority:    alarm.AlarmPriority,
		Method:      alarm.AlarmMethod,
		AlarmTime:   alarm.AlarmTime,
		Description: alarm.AlarmDescription,
		Longitude:   alarm.Longitude,
		Latitude:    alarm.Latitude,
		EventType:   alarm.EventType,
	})
}

func (a messageAdapter) OnMobilePosition(ctx context.Context, deviceID, channelID string, pos *manscdp.MobilePositionNotify) error {
	if a.m.hooks == nil || pos == nil {
		return nil
	}
	return a.m.hooks.OnMobilePosition(deviceID, channelID, MobilePosition{
		Longitude: pos.Longitude,
		Latitude:  pos.Latitude,
		Speed:     pos.Speed,
		Direction: pos.Direction,
		Altitude:  pos.Altitude,
		Time:      pos.Time,
	})
}

func (a messageAdapter) OnPTZPosition(ctx context.Context, deviceID, channelID string, pos *manscdp.PTZPosition) error {
	return nil
}

func (a messageAdapter) OnSnapShotFinished(ctx context.Context, deviceID string, ev *manscdp.SnapShotFinished) error {
	return nil
}

type telemetryAdapter struct{}

func (telemetryAdapter) OnRegister(deviceID string, ts time.Time)  {}
func (telemetryAdapter) OnKeepalive(deviceID string, ts time.Time) {}

type transportAdapter struct{ m *Manager }

func (a transportAdapter) OnTransportClosed(ctx context.Context, deviceID string) error {
	a.m.mu.Lock()
	delete(a.m.peers, deviceID)
	a.m.mu.Unlock()
	if a.m.hooks == nil {
		return nil
	}
	return a.m.hooks.OnUnregister(deviceID)
}

// --- 对外操作 ---

func (m *Manager) peer(deviceID string) (server.Peer, error) {
	m.mu.RLock()
	p, ok := m.peers[deviceID]
	m.mu.RUnlock()
	if !ok || p.IP == "" || p.Port <= 0 {
		return server.Peer{}, fmt.Errorf("设备 %s 未注册或地址未知", deviceID)
	}
	return server.Peer{DeviceID: deviceID, IP: p.IP, Port: p.Port, Password: p.Password, Transport: p.Transport}, nil
}

// SendCatalogQuery 向设备发起目录查询。
func (m *Manager) SendCatalogQuery(deviceID string) error {
	p, err := m.peer(deviceID)
	if err != nil {
		return err
	}
	return m.srv.SendCatalogQuery(p)
}

// SendDeviceInfoQuery 向设备查询设备信息（厂商/型号/固件等）。
func (m *Manager) SendDeviceInfoQuery(deviceID string) error {
	p, err := m.peer(deviceID)
	if err != nil {
		return err
	}
	return m.srv.SendDeviceInfoQuery(p)
}

// 订阅种类。
const (
	KindCatalog        = "catalog"
	KindAlarm          = "alarm"
	KindMobilePosition = "mobile_position"
	KindEvent          = "event" // onvif
)

// Subscribe 发起订阅。kind: catalog/mobile_position/alarm。
func (m *Manager) Subscribe(deviceID, kind string, cycleSec, intervalSec int) error {
	p, err := m.peer(deviceID)
	if err != nil {
		return err
	}
	eventType, body, err := m.subscribeBody(p.DeviceID, kind, intervalSec)
	if err != nil {
		return err
	}
	if cycleSec <= 0 {
		cycleSec = 60
	}
	return m.srv.SendSubscribe(p, eventType, body, cycleSec)
}

// Unsubscribe 取消订阅（Expires=0）。
func (m *Manager) Unsubscribe(deviceID, kind string) error {
	p, err := m.peer(deviceID)
	if err != nil {
		return err
	}
	eventType, body, err := m.subscribeBody(p.DeviceID, kind, 0)
	if err != nil {
		return err
	}
	return m.srv.SendSubscribeCancel(p, eventType, body)
}

func (m *Manager) subscribeBody(deviceID, kind string, interval int) (string, string, error) {
	sn := m.srv.NextSN()
	switch kind {
	case KindCatalog:
		return "Catalog", manscdp.BuildSubscribeCatalog(deviceID, sn), nil
	case KindAlarm:
		return "Alarm", manscdp.BuildSubscribeAlarm(deviceID, sn), nil
	case KindMobilePosition:
		return "MobilePosition", manscdp.BuildSubscribeMobilePosition(deviceID, sn, interval), nil
	default:
		return "", "", fmt.Errorf("不支持的订阅类型: %s", kind)
	}
}

// SendPTZ 云台方向控制（客户端播放器使用）。
func (m *Manager) SendPTZ(deviceID, channelID, direction string, h, v, z int) error {
	p, err := m.peer(deviceID)
	if err != nil {
		return err
	}
	return m.srv.SendPTZ(p, channelID, direction, h, v, z)
}

// SendPresetCmd 预置位命令：cmdCode 0x81 set / 0x82 goto / 0x83 remove。
func (m *Manager) SendPresetCmd(deviceID, channelID string, cmdCode, presetNo int) error {
	p, err := m.peer(deviceID)
	if err != nil {
		return err
	}
	return m.srv.SendFrontEndCmd(p, channelID, cmdCode, presetNo, 0, 0)
}

// Preset 预置位。
type Preset struct {
	ID   string
	Name string
}

// ListPresets 查询预置位。
func (m *Manager) ListPresets(deviceID, channelID string) ([]Preset, error) {
	p, err := m.peer(deviceID)
	if err != nil {
		return nil, err
	}
	sn, ch := m.srv.SendPresetQuery(p, channelID)
	items, err := m.srv.Presets().Wait(sn, ch, 5*time.Second)
	if err != nil {
		return nil, err
	}
	out := make([]Preset, 0, len(items))
	for _, it := range items {
		out = append(out, Preset{ID: it.PresetID, Name: it.PresetName})
	}
	return out, nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
