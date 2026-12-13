// Package onvif ONVIF（主动接入）应用服务：设备鉴权、媒体 profile 发现落通道、
// 心跳探活、PullPoint 事件订阅写入 D 切片事件/报警。
//
// 协议细节经 Client 接口注入（infrastructure 用 3rdpart/onvif-go 实现），
// application 只依赖 domain/* 与 capability。
package onvif

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"zweb-server/internal/capability"
	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/event"
	"zweb-server/internal/domain/port"
)

const timeLayout = "2006-01-02 15:04:05"

// 周期参数（可在测试中替换）。
const (
	heartbeatInterval = 30 * time.Second  // 心跳探活周期
	probeRetry        = 15 * time.Second  // 连接失败后的重试间隔
	pullInterval      = 5 * time.Second   // PullMessages 拉取周期
	pullTimeout       = 5 * time.Second   // PullMessages 单次超时
	pullLimit         = 32                // 单次最多拉取条数
	subTermination    = 120 * time.Second // PullPoint 有效期
	subRenewEvery     = 60 * time.Second  // 续订间隔
	scanInterval      = 15 * time.Second  // 扫描启用设备的周期
	offlineWindow     = 90 * time.Second  // 心跳超时置离线窗口
)

var (
	ErrDeviceNotFound = errors.New("设备不存在")
	ErrNotONVIFDevice = errors.New("仅 ONVIF 设备支持该操作")
	ErrBadSubKind     = errors.New("仅支持 event 订阅")
	ErrConnect        = errors.New("连接设备失败")
)

// Info 设备信息（GetDeviceInformation）。
type Info struct {
	Manufacturer string
	Model        string
	Firmware     string
	SerialNumber string
}

// Profile 媒体 profile（GetProfiles）。
type Profile struct {
	Token            string // profile token（通道 external_key / 码流 selector）
	Name             string
	Codec            string // H264 / H265 / JPEG…
	Resolution       string // 如 1920x1080
	VideoSourceToken string // 视频源 token（事件归属通道用）
	HasPTZ           bool
}

// Preset ONVIF 预置位（PTZ service）。
type Preset struct {
	ID   string // preset token
	Name string
}

// PTZStatus PTZ 状态（GetStatus）。
type PTZStatus struct {
	Pan          float64
	Tilt         float64
	Zoom         float64
	PanTiltSpace string
	ZoomSpace    string
	MovePanTilt  string // IDLE / MOVING / UNKNOWN（设备支持时）
	MoveZoom     string
	Error        string
	UTCTime      string
}

// PTZVector 绝对/相对位置（未给出的轴不下发）。
type PTZVector struct {
	Pan  *float64
	Tilt *float64
	Zoom *float64
}

// PresetTour 预置位巡游。
type PresetTour struct {
	Token string
	Name  string
	State string
	Spots []PresetTourSpot
}

// PresetTourSpot 巡游点。
type PresetTourSpot struct {
	PresetToken string
	StaySec     int
	Speed       int // 1~10（平台档位，0=设备默认）
}

// Notification 一条 PullPoint 事件通知（已归一化）。
type Notification struct {
	Topic       string
	SourceToken string
	Time        time.Time
	Source      map[string]string
	Data        map[string]string
}

// Client 单台设备的 ONVIF 会话操作（infrastructure 实现）。
type Client interface {
	// DeviceInformation 读取设备信息；同时用于鉴权与心跳探活。
	DeviceInformation(ctx context.Context) (*Info, error)
	// Profiles 读取媒体 profile 列表。
	Profiles(ctx context.Context) ([]*Profile, error)
	// StreamURI 取指定 profile 的 RTSP 播放地址（预览/客户端播放器用）。
	StreamURI(ctx context.Context, profileToken string) (string, error)

	// MovePTZ 连续云台移动（速度归一化 -1~1；zoom 同理）。客户端云台用。
	MovePTZ(ctx context.Context, profileToken string, panX, panY, zoom float64) error
	// StopPTZ 停止云台。
	StopPTZ(ctx context.Context, profileToken string) error
	// GetPresets 预置位列表。
	GetPresets(ctx context.Context, profileToken string) ([]*Preset, error)
	// SetPreset 保存当前画面为预置位，返回 preset token。
	SetPreset(ctx context.Context, profileToken, name, presetToken string) (string, error)
	// GotoPreset 调用预置位。
	GotoPreset(ctx context.Context, profileToken, presetToken string) error
	// RemovePreset 删除预置位。
	RemovePreset(ctx context.Context, profileToken, presetToken string) error

	// CreatePullPoint 新建 PullPoint 订阅，返回订阅地址与到期时间。
	CreatePullPoint(ctx context.Context, termination time.Duration) (ref string, expire time.Time, err error)
	// PullMessages 拉取通知（阻塞至 timeout 或达到 limit）。
	PullMessages(ctx context.Context, ref string, timeout time.Duration, limit int) ([]Notification, error)
	// RenewSubscription 续订。
	RenewSubscription(ctx context.Context, ref string, termination time.Duration) (expire time.Time, err error)
	// Unsubscribe 取消订阅。
	Unsubscribe(ctx context.Context, ref string) error

	// SearchRecordings 检索设备侧录像（Profile G Recording Search）。
	// sourceToken 为空表示检索全部；返回归一化录像条目（时间已解析为 epoch 毫秒）。
	SearchRecordings(ctx context.Context, sourceToken string, fromMs, toMs int64) ([]port.DeviceRecording, error)
	// ReplayURI 取某录像的回放 RTSP 地址（Profile G Replay）。
	ReplayURI(ctx context.Context, recordingToken string) (string, error)

	// GetStatus 查询 PTZ 状态（位置/移动状态）。
	GetStatus(ctx context.Context, profileToken string) (*PTZStatus, error)
	// AbsoluteMove 绝对定位（position 中给出的轴生效；speed 归一化 0~1，0 表示设备默认）。
	AbsoluteMove(ctx context.Context, profileToken string, position PTZVector, speed float64) error
	// RelativeMove 相对定位（translation 中给出的轴生效）。
	RelativeMove(ctx context.Context, profileToken string, translation PTZVector, speed float64) error

	// GetPresetTours 预置位巡游列表。
	GetPresetTours(ctx context.Context, profileToken string) ([]PresetTour, error)
	// CreatePresetTour 新建空巡游，返回 token。
	CreatePresetTour(ctx context.Context, profileToken string) (string, error)
	// ModifyPresetTour 覆盖更新巡游（巡游点增删均提交完整巡游）。
	ModifyPresetTour(ctx context.Context, profileToken string, tour PresetTour) error
	// OperatePresetTour 启动/停止/暂停巡游（operation: Start / Stop / Pause）。
	OperatePresetTour(ctx context.Context, profileToken, tourToken, operation string) error
	// RemovePresetTour 删除巡游。
	RemovePresetTour(ctx context.Context, profileToken, tourToken string) error
}

// Factory 按接入地址与凭据创建会话（初始化服务端点）。
type Factory interface {
	Open(ctx context.Context, endpoint, username, password string) (Client, error)
}

// SyncResult 同步结果（HTTP 回显用）。
type SyncResult struct {
	DeviceID int64  `json:"deviceId"`
	Channels int    `json:"channels"`
	Online   bool   `json:"online"`
	Message  string `json:"message,omitempty"`
}

// Service ONVIF 接入服务。
type Service struct {
	devices  device.Repository
	channels channel.Repository
	events   event.Repository
	factory  Factory
	now      func() time.Time
	logf     func(format string, args ...any)

	mu      sync.Mutex
	workers map[int64]*worker
	seq     uint64
}

type worker struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func NewService(devices device.Repository, channels channel.Repository, events event.Repository, factory Factory) *Service {
	return &Service{
		devices: devices, channels: channels, events: events, factory: factory,
		now: time.Now, logf: func(string, ...any) {}, workers: make(map[int64]*worker),
	}
}

// SetLogger 注入日志函数（main 里接 log.Printf）。
func (s *Service) SetLogger(f func(format string, args ...any)) {
	if f != nil {
		s.logf = f
	}
}

// Sync 主动连接设备：鉴权 + 设备信息 + profile 落通道/码流/能力，并置在线。
func (s *Service) Sync(ctx context.Context, deviceID int64) (*SyncResult, error) {
	d, b, err := s.resolve(deviceID)
	if err != nil {
		return nil, err
	}
	client, err := s.open(ctx, b)
	if err != nil {
		s.markOffline(deviceID)
		return nil, fmt.Errorf("%w: %v", ErrConnect, err)
	}
	n, err := s.syncWithClient(ctx, d, b, client)
	if err != nil {
		return nil, err
	}
	s.ensureWorker(deviceID)
	return &SyncResult{DeviceID: deviceID, Channels: n, Online: true}, nil
}

// StreamURI 取某设备指定 profile 的 RTSP 地址（供预览经媒体节点拉流代理）。
// 设备若要求 RTSP 鉴权，会把接入凭据嵌入地址（仅供媒体节点内部拉流，不对外暴露）。
func (s *Service) StreamURI(ctx context.Context, deviceID int64, profileToken string) (string, error) {
	if strings.TrimSpace(profileToken) == "" {
		return "", errors.New("缺少 profile token")
	}
	_, b, err := s.resolve(deviceID)
	if err != nil {
		return "", err
	}
	client, err := s.open(ctx, b)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrConnect, err)
	}
	uri, err := client.StreamURI(ctx, profileToken)
	if err != nil {
		return "", err
	}
	return withCredentials(b, uri), nil
}

// SearchRecordings 检索设备侧录像（Profile G），返回与查询窗口相交的录像条目。
// sourceToken 为通道视频源 token；为空则检索全部后由调用方按通道匹配。
func (s *Service) SearchRecordings(ctx context.Context, deviceID int64, sourceToken string, fromMs, toMs int64) ([]port.DeviceRecording, error) {
	if fromMs <= 0 || toMs <= fromMs {
		return nil, errors.New("查询时间段无效")
	}
	_, b, err := s.resolve(deviceID)
	if err != nil {
		return nil, err
	}
	client, err := s.open(ctx, b)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConnect, err)
	}
	recs, err := client.SearchRecordings(ctx, sourceToken, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	out := make([]port.DeviceRecording, 0, len(recs))
	for _, r := range recs {
		start, end := r.StartMs, r.EndMs
		if start < fromMs {
			start = fromMs
		}
		if end > toMs {
			end = toMs
		}
		if end <= start {
			continue
		}
		r.StartMs, r.EndMs = start, end
		out = append(out, r)
	}
	return out, nil
}

// ReplayURI 取某录像的回放 RTSP 地址（设备要求鉴权时嵌入接入凭据，仅供媒体节点内部拉流）。
func (s *Service) ReplayURI(ctx context.Context, deviceID int64, recordingToken string) (string, error) {
	if strings.TrimSpace(recordingToken) == "" {
		return "", errors.New("缺少录像标识")
	}
	_, b, err := s.resolve(deviceID)
	if err != nil {
		return "", err
	}
	client, err := s.open(ctx, b)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrConnect, err)
	}
	uri, err := client.ReplayURI(ctx, recordingToken)
	if err != nil {
		return "", err
	}
	return withCredentials(b, uri), nil
}

// withCredentials 把绑定里的账号密码嵌入 RTSP 地址（设备不支持匿名访问时）。
func withCredentials(b *device.Binding, uri string) string {
	user, pass := bindingCredentials(b)
	if user == "" {
		return uri
	}
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}
	u.User = url.UserPassword(user, pass)
	return u.String()
}

// withPTZClient 打开设备会话并执行 PTZ/预置位操作（统一错误包装）。
func (s *Service) withPTZClient(ctx context.Context, deviceID int64, fn func(Client) error) error {
	if deviceID <= 0 {
		return errors.New("无效设备")
	}
	_, b, err := s.resolve(deviceID)
	if err != nil {
		return err
	}
	client, err := s.open(ctx, b)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrConnect, err)
	}
	return fn(client)
}

// MovePTZ 连续云台移动（客户端云台用；panX/panY/zoom 归一化 -1~1）。
func (s *Service) MovePTZ(ctx context.Context, deviceID int64, profileToken string, panX, panY, zoom float64) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.MovePTZ(ctx, profileToken, panX, panY, zoom)
	})
}

// StopPTZ 停止云台。
func (s *Service) StopPTZ(ctx context.Context, deviceID int64, profileToken string) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.StopPTZ(ctx, profileToken)
	})
}

// ListPresets 预置位列表。
func (s *Service) ListPresets(ctx context.Context, deviceID int64, profileToken string) ([]Preset, error) {
	if strings.TrimSpace(profileToken) == "" {
		return nil, errors.New("缺少 profile token")
	}
	var out []Preset
	err := s.withPTZClient(ctx, deviceID, func(c Client) error {
		list, err := c.GetPresets(ctx, profileToken)
		if err != nil {
			return err
		}
		out = make([]Preset, 0, len(list))
		for _, p := range list {
			if p != nil {
				out = append(out, *p)
			}
		}
		return nil
	})
	return out, err
}

// SetPreset 保存当前画面为预置位，返回 token。
func (s *Service) SetPreset(ctx context.Context, deviceID int64, profileToken, name, presetToken string) (string, error) {
	if strings.TrimSpace(profileToken) == "" {
		return "", errors.New("缺少 profile token")
	}
	var token string
	err := s.withPTZClient(ctx, deviceID, func(c Client) error {
		t, err := c.SetPreset(ctx, profileToken, name, presetToken)
		if err != nil {
			return err
		}
		token = t
		return nil
	})
	return token, err
}

// GotoPreset 调用预置位。
func (s *Service) GotoPreset(ctx context.Context, deviceID int64, profileToken, presetToken string) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.GotoPreset(ctx, profileToken, presetToken)
	})
}

// RemovePreset 删除预置位。
func (s *Service) RemovePreset(ctx context.Context, deviceID int64, profileToken, presetToken string) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.RemovePreset(ctx, profileToken, presetToken)
	})
}

// PTZStatus 查询云台状态（位置 + 移动状态）。
func (s *Service) PTZStatus(ctx context.Context, deviceID int64, profileToken string) (PTZStatus, error) {
	if strings.TrimSpace(profileToken) == "" {
		return PTZStatus{}, errors.New("缺少 profile token")
	}
	var out PTZStatus
	err := s.withPTZClient(ctx, deviceID, func(c Client) error {
		st, err := c.GetStatus(ctx, profileToken)
		if err != nil {
			return err
		}
		out = *st
		return nil
	})
	return out, err
}

// MoveAbsolute 绝对定位（speed 为平台档位 1~10，0 表示设备默认）。
func (s *Service) MoveAbsolute(ctx context.Context, deviceID int64, profileToken string, pos PTZVector, speed int) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.AbsoluteMove(ctx, profileToken, pos, speedRatio(speed))
	})
}

// MoveRelative 相对定位（speed 为平台档位 1~10，0 表示设备默认）。
func (s *Service) MoveRelative(ctx context.Context, deviceID int64, profileToken string, vec PTZVector, speed int) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.RelativeMove(ctx, profileToken, vec, speedRatio(speed))
	})
}

// ListPresetTours 预置位巡游列表。
func (s *Service) ListPresetTours(ctx context.Context, deviceID int64, profileToken string) ([]PresetTour, error) {
	if strings.TrimSpace(profileToken) == "" {
		return nil, errors.New("缺少 profile token")
	}
	var out []PresetTour
	err := s.withPTZClient(ctx, deviceID, func(c Client) error {
		list, err := c.GetPresetTours(ctx, profileToken)
		if err != nil {
			return err
		}
		out = list
		return nil
	})
	return out, err
}

// CreatePresetTour 新建空巡游，返回设备 token。
func (s *Service) CreatePresetTour(ctx context.Context, deviceID int64, profileToken string) (string, error) {
	if strings.TrimSpace(profileToken) == "" {
		return "", errors.New("缺少 profile token")
	}
	var token string
	err := s.withPTZClient(ctx, deviceID, func(c Client) error {
		t, err := c.CreatePresetTour(ctx, profileToken)
		if err != nil {
			return err
		}
		token = t
		return nil
	})
	return token, err
}

// SavePresetTour 覆盖更新巡游。
func (s *Service) SavePresetTour(ctx context.Context, deviceID int64, profileToken string, tour PresetTour) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.ModifyPresetTour(ctx, profileToken, tour)
	})
}

// OperatePresetTour 启动/停止/暂停巡游。
func (s *Service) OperatePresetTour(ctx context.Context, deviceID int64, profileToken, tourToken, operation string) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.OperatePresetTour(ctx, profileToken, tourToken, operation)
	})
}

// DeletePresetTour 删除巡游。
func (s *Service) DeletePresetTour(ctx context.Context, deviceID int64, profileToken, tourToken string) error {
	if strings.TrimSpace(profileToken) == "" {
		return errors.New("缺少 profile token")
	}
	return s.withPTZClient(ctx, deviceID, func(c Client) error {
		return c.RemovePresetTour(ctx, profileToken, tourToken)
	})
}

// speedRatio 平台档位 1~10 → 归一化速度 0~1（0 表示不指定）。
func speedRatio(speed int) float64 {
	if speed <= 0 {
		return 0
	}
	if speed > 10 {
		speed = 10
	}
	return float64(speed) / 10
}

// Probe 单次探活（心跳）：成功置在线，失败置离线。
func (s *Service) Probe(ctx context.Context, deviceID int64) error {
	d, b, err := s.resolve(deviceID)
	if err != nil {
		return err
	}
	client, err := s.open(ctx, b)
	if err != nil {
		s.markOffline(d.ID)
		return fmt.Errorf("%w: %v", ErrConnect, err)
	}
	if _, err := client.DeviceInformation(ctx); err != nil {
		s.markOffline(d.ID)
		return fmt.Errorf("%w: %v", ErrConnect, err)
	}
	s.markOnline(d.ID)
	return nil
}

// SetEventSubscription 开启/关闭事件订阅（kind 固定 event）。
func (s *Service) SetEventSubscription(ctx context.Context, deviceID int64, kind string, enabled bool) (*event.Subscription, error) {
	if kind != event.SubEvent {
		return nil, ErrBadSubKind
	}
	if _, _, err := s.resolve(deviceID); err != nil {
		return nil, err
	}
	now := s.now()
	sub := &event.Subscription{
		DeviceID: deviceID, Protocol: device.ProtocolONVIF, Kind: event.SubEvent,
		Enabled: enabled, CycleSec: int(subTermination.Seconds()),
		Status: event.SubStatusEnded, CreateTime: now.Format(timeLayout), UpdateTime: now.Format(timeLayout),
	}
	if enabled {
		sub.Status = event.SubStatusActive
		sub.ExpireAt = now.Add(subTermination).UnixMilli()
		// 立即验证一次连接与订阅能力，失败不改勾选态（由前端依据 status/last_error 提示）。
		if err := s.probeEventSupport(ctx, deviceID); err != nil {
			sub.Status = event.SubStatusError
			sub.LastError = err.Error()
			_ = s.events.UpsertSubscription(sub)
			return sub, err
		}
		s.ensureWorker(deviceID)
	} else {
		s.stopWorker(deviceID)
	}
	if err := s.events.UpsertSubscription(sub); err != nil {
		return nil, err
	}
	return s.events.GetSubscription(deviceID, event.SubEvent)
}

// SweepOffline 心跳超时巡检（纯 DB 判定）。
func (s *Service) SweepOffline(window time.Duration) (int64, error) {
	if window <= 0 {
		window = offlineWindow
	}
	cutoff := s.now().Add(-window).UnixMilli()
	return s.devices.MarkStaleOffline(device.ProtocolONVIF, cutoff)
}

// Run 后台扫描启用中的 ONVIF 设备，逐台拉起「心跳 + 事件拉取」工作协程（ctx 结束即退出）。
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(scanInterval)
	defer ticker.Stop()
	for {
		s.scanOnce(ctx)
		select {
		case <-ctx.Done():
			s.stopAll()
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) scanOnce(ctx context.Context) {
	devices, err := s.devices.ListEnabledByProtocol(device.ProtocolONVIF)
	if err != nil {
		s.logf("ONVIF 扫描失败: %v", err)
		return
	}
	alive := make(map[int64]bool, len(devices))
	for _, d := range devices {
		alive[d.ID] = true
		s.ensureWorker(d.ID)
	}
	// 停掉已禁用/已删除设备的工作协程。
	s.mu.Lock()
	var stale []int64
	for id := range s.workers {
		if !alive[id] {
			stale = append(stale, id)
		}
	}
	s.mu.Unlock()
	for _, id := range stale {
		s.logf("ONVIF 设备 %d 已停用或移除，停止工作协程", id)
		s.stopWorker(id)
	}
}

// ===== 内部：连接与同步 =====

func (s *Service) resolve(deviceID int64) (*device.Device, *device.Binding, error) {
	d, err := s.devices.GetDevice(deviceID)
	if err != nil {
		return nil, nil, err
	}
	if d == nil {
		return nil, nil, ErrDeviceNotFound
	}
	b, err := s.devices.GetBindingByDevice(deviceID)
	if err != nil {
		return nil, nil, err
	}
	if b == nil || b.Protocol != device.ProtocolONVIF {
		return nil, nil, ErrNotONVIFDevice
	}
	return d, b, nil
}

func (s *Service) open(ctx context.Context, b *device.Binding) (Client, error) {
	if s.factory == nil {
		return nil, errors.New("ONVIF 客户端未初始化")
	}
	user, pass := bindingCredentials(b)
	endpoint := strings.TrimSpace(b.ExternalID)
	if endpoint == "" {
		endpoint = strings.TrimSpace(b.Endpoint)
	}
	if endpoint == "" {
		return nil, errors.New("接入地址为空")
	}
	return s.factory.Open(ctx, endpoint, user, pass)
}

// bindingCredentials 解析绑定里保存的账号密码。
func bindingCredentials(b *device.Binding) (string, string) {
	var conf struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if strings.TrimSpace(b.ConfigJSON) != "" {
		_ = json.Unmarshal([]byte(b.ConfigJSON), &conf)
	}
	return conf.Username, conf.Password
}

// syncWithClient 用已连接会话做一次完整同步（信息 + profile → 通道/码流/能力）。
// 归一化：一个物理视频源（videoSourceToken）= 一个通道；该源下的 profile 作为
// 该通道的码流（主/子/第三）落 zws_stream_profile，不再把每条码流当成独立通道。
func (s *Service) syncWithClient(ctx context.Context, d *device.Device, b *device.Binding, client Client) (int, error) {
	info, err := client.DeviceInformation(ctx)
	if err != nil {
		s.markOffline(d.ID)
		return 0, fmt.Errorf("%w: %v", ErrConnect, err)
	}
	profiles, err := client.Profiles(ctx)
	if err != nil {
		return 0, fmt.Errorf("读取媒体能力失败: %w", err)
	}

	s.applyInfo(d, info)
	now := s.now()
	groups := groupProfilesBySource(profiles)
	keep := make([]string, 0, len(groups))
	for gi, g := range groups {
		existing, _ := s.channels.GetChannelByExternalKey(d.ID, g.key)
		internal := ""
		if existing != nil {
			internal = existing.InternalCode
		}
		if internal == "" {
			internal = "C" + strings.ToUpper(fmt.Sprintf("%x", now.UnixNano()+int64(gi)))
		}
		// 默认名与国标一致：<设备名称>_channel_<物理通道号>；用户改名则保留。
		name := deviceChannelName(d.Name, gi+1)
		if existing != nil && strings.TrimSpace(existing.Name) != "" {
			name = existing.Name
		}
		ch := &channel.Channel{
			DeviceID: d.ID, InternalCode: internal, ExternalKey: g.key,
			Kind: channel.KindVideoSensor, Name: name, Online: true, Status: channel.StatusOn,
			CreateTime: now.Format(timeLayout), UpdateTime: now.Format(timeLayout),
		}
		saved, err := s.channels.UpsertChannel(ch)
		if err != nil {
			continue
		}
		keep = append(keep, g.key)

		// 通道扩展：该物理通道下任一码流支持云台即标 PTZ 类型（仅客户端播放器使用）。
		hasPTZ := false
		for _, p := range g.profiles {
			if p.HasPTZ {
				hasPTZ = true
				break
			}
		}
		ext := &channel.Ext{Enabled: true}
		if hasPTZ {
			ext.PTZType = 3 // 与国标球机一致
		}
		_ = s.channels.UpsertExt(saved.ID, ext)

		// 码流：同一通道下按主/子/第三落 stream_profile。
		roles := assignStreamRoles(g.profiles)
		for pi, p := range g.profiles {
			role := roles[pi]
			if role == "" {
				continue // 超过三种码流的 profile 暂不落库
			}
			selector, _ := json.Marshal(map[string]string{
				"profileToken":     p.Token,
				"videoSourceToken": p.VideoSourceToken,
			})
			_ = s.channels.UpsertProfile(&channel.Profile{
				ChannelID: saved.ID, Role: role, Name: p.Name,
				Selector: string(selector), Codec: p.Codec, Resolution: p.Resolution,
				IsDefault: role == channel.RoleMain,
			})
		}
		_ = s.channels.ReplaceCapabilities(saved.ID, buildCapabilities(hasPTZ))
	}

	if len(keep) > 0 {
		_ = s.channels.DeleteChannelsNotIn(d.ID, keep)
	}
	s.markOnline(d.ID)
	return len(keep), nil
}

// profileGroup 同一物理视频源下的 profile 集合。
type profileGroup struct {
	key      string // 通道 external_key：videoSourceToken；设备未上报时用 source_N
	profiles []*Profile
}

// groupProfilesBySource 按 videoSourceToken 分组（保持设备上报顺序）。
func groupProfilesBySource(profiles []*Profile) []*profileGroup {
	var groups []*profileGroup
	index := make(map[string]*profileGroup)
	for _, p := range profiles {
		if strings.TrimSpace(p.Token) == "" {
			continue
		}
		key := strings.TrimSpace(p.VideoSourceToken)
		if key == "" {
			key = fmt.Sprintf("source_%d", len(groups)+1)
		}
		g, ok := index[key]
		if !ok {
			g = &profileGroup{key: key}
			index[key] = g
			groups = append(groups, g)
		}
		g.profiles = append(g.profiles, p)
	}
	return groups
}

// assignStreamRoles 为同一通道的 profile 分配主/子/第三码流角色（按名称优先，其次顺序），
// 角色唯一；超过 3 条码流的返回空角色（不落库）。
func assignStreamRoles(profiles []*Profile) []string {
	order := []string{channel.RoleMain, channel.RoleSub, channel.RoleThird}
	used := make(map[string]bool, len(order))
	roles := make([]string, len(profiles))
	next := 0
	for i, p := range profiles {
		role := roleByName(p.Name)
		if role == "" || used[role] {
			for next < len(order) && used[order[next]] {
				next++
			}
			if next >= len(order) {
				continue
			}
			role = order[next]
		}
		used[role] = true
		roles[i] = role
	}
	return roles
}

// roleByName 按 profile 名称猜码流角色（mainStream / subStream / thirdStream、主/子/第三码流等）。
func roleByName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(n, "third") || strings.Contains(n, "3rd") || strings.Contains(n, "第三"):
		return channel.RoleThird
	case strings.Contains(n, "sub") || strings.Contains(n, "次要") || strings.Contains(n, "子码流"):
		return channel.RoleSub
	case strings.Contains(n, "main") || strings.Contains(n, "主码流"):
		return channel.RoleMain
	}
	return ""
}

// deviceChannelName 默认通道名：<设备名称>_channel_<序号>（与国标兜底通道命名一致）。
func deviceChannelName(deviceName string, no int) string {
	base := strings.TrimSpace(deviceName)
	if base == "" {
		base = "device"
	}
	return fmt.Sprintf("%s_channel_%d", base, no)
}

func (s *Service) applyInfo(d *device.Device, info *Info) {
	changed := false
	// 厂商/型号/序列号：页面手填优先，仅在本地为空时用设备上报值补齐。
	if strings.TrimSpace(d.Manufacturer) == "" && info.Manufacturer != "" {
		d.Manufacturer, changed = info.Manufacturer, true
	}
	if strings.TrimSpace(d.Model) == "" && info.Model != "" {
		d.Model, changed = info.Model, true
	}
	if strings.TrimSpace(d.SerialNumber) == "" && info.SerialNumber != "" {
		d.SerialNumber, changed = info.SerialNumber, true
	}
	if info.Firmware != "" && d.Firmware != info.Firmware {
		d.Firmware, changed = info.Firmware, true
	}
	if changed {
		d.UpdateTime = s.now().Format(timeLayout)
		_ = s.devices.UpdateDevice(d)
	}
}

// buildCapabilities 协议层能力自报（三态均真才可用；云台/预置位仅客户端播放器用）。
func buildCapabilities(hasPTZ bool) []*channel.Capability {
	caps := []*channel.Capability{
		{Operation: capability.OpPlay, Supported: true, Configured: true, Available: true, Source: device.ProtocolONVIF},
		{Operation: capability.OpEvent, Supported: true, Configured: true, Available: true, Source: device.ProtocolONVIF},
	}
	if hasPTZ {
		caps = append(caps,
			&channel.Capability{Operation: capability.OpPTZ, Supported: true, Configured: true, Available: true, Source: device.ProtocolONVIF},
			&channel.Capability{Operation: capability.OpPreset, Supported: true, Configured: true, Available: true, Source: device.ProtocolONVIF},
		)
	}
	return caps
}

// probeEventSupport 尝试建立一次 PullPoint 以验证订阅可用，随即释放。
func (s *Service) probeEventSupport(ctx context.Context, deviceID int64) error {
	_, b, err := s.resolve(deviceID)
	if err != nil {
		return err
	}
	client, err := s.open(ctx, b)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrConnect, err)
	}
	ref, _, err := client.CreatePullPoint(ctx, subTermination)
	if err != nil {
		return fmt.Errorf("建立事件订阅失败: %w", err)
	}
	_ = client.Unsubscribe(context.Background(), ref)
	return nil
}

// ===== 内部：在线状态与订阅状态 =====

func (s *Service) markOnline(deviceID int64) {
	now := s.now()
	_ = s.devices.SetOnline(deviceID, true, device.StatusOn)
	_ = s.devices.SetBindingState(deviceID, "", device.StatusOn, now.UnixMilli())
}

func (s *Service) markOffline(deviceID int64) {
	_ = s.devices.SetOnline(deviceID, false, device.StatusOff)
	_ = s.devices.SetBindingState(deviceID, "", device.StatusOff, s.now().UnixMilli())
}

// updateSubState 读取订阅行后局部改写状态字段（避免覆盖 enabled 等其它字段）。
func (s *Service) updateSubState(deviceID int64, mutate func(*event.Subscription)) {
	sub, err := s.events.GetSubscription(deviceID, event.SubEvent)
	if err != nil || sub == nil {
		return
	}
	mutate(sub)
	sub.UpdateTime = s.now().Format(timeLayout)
	_ = s.events.UpsertSubscription(sub)
}

func (s *Service) subscriptionEnabled(deviceID int64) bool {
	sub, err := s.events.GetSubscription(deviceID, event.SubEvent)
	return err == nil && sub != nil && sub.Enabled
}

// ===== 内部：工作协程 =====

func (s *Service) ensureWorker(deviceID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.workers[deviceID]; ok {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &worker{cancel: cancel, done: make(chan struct{})}
	s.workers[deviceID] = w
	go s.loop(ctx, deviceID, w)
}

func (s *Service) stopWorker(deviceID int64) {
	s.mu.Lock()
	w, ok := s.workers[deviceID]
	if ok {
		delete(s.workers, deviceID)
	}
	s.mu.Unlock()
	if !ok {
		return
	}
	w.cancel()
	select {
	case <-w.done:
	case <-time.After(3 * time.Second):
	}
}

func (s *Service) stopAll() {
	s.mu.Lock()
	ids := make([]int64, 0, len(s.workers))
	for id := range s.workers {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	for _, id := range ids {
		s.stopWorker(id)
	}
}

// loop 单设备工作协程：周期心跳探活；订阅开启时持续拉取事件并续订。
func (s *Service) loop(ctx context.Context, deviceID int64, w *worker) {
	defer close(w.done)
	var (
		client    Client
		subRef    string
		online    bool
		lastTry   time.Time
		lastProbe time.Time
		lastRenew time.Time
	)
	closeClient := func() {
		if client != nil && subRef != "" {
			_ = client.Unsubscribe(context.Background(), subRef)
		}
		client, subRef = nil, ""
	}
	defer closeClient()

	ticker := time.NewTicker(pullInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		d, err := s.devices.GetDevice(deviceID)
		if err != nil || d == nil || !d.Enabled {
			if online {
				s.markOffline(deviceID)
			}
			return
		}
		b, err := s.devices.GetBindingByDevice(deviceID)
		if err != nil || b == nil || b.Protocol != device.ProtocolONVIF {
			if online {
				s.markOffline(deviceID)
			}
			return
		}

		// 连接/心跳：失败后每 probeRetry 重试；成功后每 heartbeatInterval 探活一次。
		if client == nil {
			if time.Since(lastTry) < probeRetry {
				continue
			}
			lastTry = s.now()
			c, err := s.open(ctx, b)
			if err != nil {
				s.setOfflineOnce(&online, deviceID)
				continue
			}
			if _, err := c.DeviceInformation(ctx); err != nil {
				s.setOfflineOnce(&online, deviceID)
				continue
			}
			client = c
			s.setOnlineOnce(&online, deviceID)
			lastProbe = s.now()
			// 每次（重）连成功都做一次同步：刷新通道/码流的归一化形态与 profile 信息。
			if _, err := s.syncWithClient(ctx, d, b, client); err != nil {
				s.logf("ONVIF 设备 %d 通道同步失败: %v", deviceID, err)
			}
		} else if time.Since(lastProbe) >= heartbeatInterval {
			lastProbe = s.now()
			if _, err := client.DeviceInformation(ctx); err != nil {
				closeClient()
				s.setOfflineOnce(&online, deviceID)
				continue
			}
			s.setOnlineOnce(&online, deviceID)
		}

		if !s.subscriptionEnabled(deviceID) {
			if subRef != "" {
				closeClient()
			}
			continue
		}

		// 事件订阅：无订阅则新建；有则拉取 + 定期续订。
		if subRef == "" {
			ref, expire, err := client.CreatePullPoint(ctx, subTermination)
			if err != nil {
				s.updateSubState(deviceID, func(sub *event.Subscription) {
					sub.Status = event.SubStatusError
					sub.LastError = "建立事件订阅失败: " + err.Error()
				})
				continue
			}
			subRef, lastRenew = ref, s.now()
			s.updateSubState(deviceID, func(sub *event.Subscription) {
				sub.Status = event.SubStatusActive
				sub.LastError = ""
				sub.RemoteID = ref
				sub.ExpireAt = expire.UnixMilli()
			})
		}

		msgs, err := client.PullMessages(ctx, subRef, pullTimeout, pullLimit)
		if err != nil {
			// 订阅可能已过期/被设备回收：下次循环重建。
			_ = client.Unsubscribe(context.Background(), subRef)
			subRef = ""
			s.updateSubState(deviceID, func(sub *event.Subscription) {
				sub.Status = event.SubStatusError
				sub.LastError = "拉取事件失败: " + err.Error()
			})
			continue
		}
		if len(msgs) > 0 {
			s.handleNotifications(deviceID, d, msgs)
			s.updateSubState(deviceID, func(sub *event.Subscription) {
				sub.Status = event.SubStatusActive
				sub.LastError = ""
				sub.LastNotify = s.now().UnixMilli()
			})
		}
		if time.Since(lastRenew) >= subRenewEvery {
			expire, err := client.RenewSubscription(ctx, subRef, subTermination)
			if err == nil {
				lastRenew = s.now()
				s.updateSubState(deviceID, func(sub *event.Subscription) {
					sub.ExpireAt = expire.UnixMilli()
				})
			}
		}
	}
}

func (s *Service) setOnlineOnce(online *bool, deviceID int64) {
	if !*online {
		*online = true
	}
	s.markOnline(deviceID)
}

func (s *Service) setOfflineOnce(online *bool, deviceID int64) {
	if *online {
		*online = false
	}
	s.markOffline(deviceID)
}

// ===== 内部：事件落库 =====

func (s *Service) handleNotifications(deviceID int64, d *device.Device, msgs []Notification) {
	now := s.now()
	for _, m := range msgs {
		etype := mapTopicType(m.Topic)
		if etype == "" {
			continue // 设备状态类主题（开机时长/CPU 等）不入事件
		}
		if !isActiveState(m.Data) {
			continue // 状态结束（IsMotion=false 等）不产生新事件
		}
		occurred := m.Time
		if occurred.IsZero() || occurred.Before(time.Unix(0, 0)) {
			occurred = now
		}
		ch := s.resolveChannel(d.ID, m.SourceToken)
		var chID *int64
		var chCode string
		if ch != nil {
			chID = &ch.ID
			chCode = ch.InternalCode
		}
		s.mu.Lock()
		s.seq++
		seq := s.seq
		s.mu.Unlock()
		eventID := fmt.Sprintf("onvif-%d-%d-%d", d.ID, occurred.UnixMilli(), seq)
		raw, _ := json.Marshal(map[string]any{
			"topic": m.Topic, "source": m.Source, "data": m.Data,
			"time": occurred.Format(timeLayout),
		})
		e := &event.Event{
			EventID: eventID, DeviceID: d.ID, ChannelID: chID, EventType: etype,
			Severity: severityOf(etype), Status: event.EventNew,
			OccurredAt: occurred.UnixMilli(), ReceivedAt: now.UnixMilli(),
			DeviceInternalCode: d.InternalCode, ChannelInternalCode: chCode,
			RawJSON: string(raw), Source: event.SourceONVIF, CreateTime: now.Format(timeLayout),
		}
		if err := s.events.SaveEvent(e); err != nil {
			s.logf("ONVIF 事件落库失败(设备 %d): %v", d.ID, err)
			continue
		}
		if !alarmEligible(etype) {
			continue
		}
		_ = s.events.SaveAlarm(&event.Alarm{
			EventID: eventID, DeviceID: d.ID, ChannelID: chID, AlarmCode: etype,
			Severity: e.Severity, AlarmTime: e.OccurredAt,
			DeviceInternalCode: d.InternalCode, ChannelInternalCode: chCode,
			Status: event.AlarmUnhandled, CreateTime: now.Format(timeLayout),
		})
	}
}

// resolveChannel 事件源 → 通道：channel.external_key 即物理视频源 token，直接匹配；
// 匹配不到且设备只有一个通道时归到该通道。
func (s *Service) resolveChannel(deviceID int64, sourceToken string) *channel.Channel {
	if sourceToken != "" {
		if ch, err := s.channels.GetChannelByExternalKey(deviceID, sourceToken); err == nil && ch != nil {
			return ch
		}
	}
	channels, _, err := s.channels.ListChannels(deviceID, 1, 200, "")
	if err != nil || len(channels) == 0 {
		return nil
	}
	if len(channels) == 1 {
		return channels[0]
	}
	return nil
}

// mapTopicType ONVIF 主题 → 事件类型码（未登记主题返回空：忽略）。
func mapTopicType(topic string) string {
	t := strings.ToLower(topic)
	switch {
	case strings.Contains(t, "loiter"):
		return event.TypeLoitering
	case strings.Contains(t, "line") && strings.Contains(t, "cross"):
		return event.TypeLineCrossing
	case strings.Contains(t, "fielddetector") || strings.Contains(t, "intrusion"):
		return event.TypeIntrusion
	case strings.Contains(t, "motion"):
		return event.TypeMotion
	case strings.Contains(t, "tamper"):
		return event.TypeTamper
	case strings.Contains(t, "videoloss") || strings.Contains(t, "signalloss"):
		return event.TypeVideoLoss
	case strings.Contains(t, "audio"):
		return event.TypeAudioAbnormal
	}
	return ""
}

// isActiveState 通知是否表示「发生」状态（false/0 表示状态结束，跳过）。
func isActiveState(data map[string]string) bool {
	for _, key := range []string{"IsMotion", "State", "LogicalState", "IsInside", "Crossed", "Failed", "Active"} {
		v, ok := data[key]
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "active", "on":
			return true
		default:
			return false
		}
	}
	return false
}

func severityOf(etype string) string {
	switch etype {
	case event.TypeMotion, event.TypeAudioAbnormal:
		return event.SeverityWarning
	case event.TypeVideoLoss, event.TypeTamper, event.TypeLineCrossing, event.TypeIntrusion, event.TypeLoitering:
		return event.SeverityMajor
	}
	return event.SeverityWarning
}

func alarmEligible(etype string) bool {
	switch etype {
	case event.TypeMotion, event.TypeLineCrossing, event.TypeIntrusion, event.TypeLoitering,
		event.TypeVideoLoss, event.TypeTamper, event.TypeAudioAbnormal:
		return true
	}
	return false
}
