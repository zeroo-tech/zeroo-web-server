// Package control 客户端云台/预置位编排：按接入协议（driver 注册表）分发到 GB28181 / ONVIF。
//
// 云台与预置位仅供桌面客户端在用户显式操作时调用（双击起播不触发）。
// GB 复用 access.Service 现有的 SIP 控制方法；ONVIF 复用 onvif.Service 的会话能力，
// 二者经 main 组装为接口注入，application 层不直接依赖其它 application 包。
// 各协议的归一化操作实现在 gb.go / onvif.go（实现 driver 接口）；新增协议实现该接口并注册即可。
package control

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/gbsip"
)

var (
	ErrChannelNotFound   = errors.New("通道不存在")
	ErrDeviceNotFound    = errors.New("设备不存在")
	ErrNoGBChannelID     = errors.New("通道缺少国标编号，无法云台控制")
	ErrNoProfile         = errors.New("通道缺少媒体 profile，请先同步设备")
	ErrBadDirection      = errors.New("不支持的云台方向")
	ErrProtocol          = errors.New("该接入方式暂不支持云台/预置位")
	ErrPTZVector         = errors.New("该接入方式不支持绝对/相对定位")
	ErrCruiseUnsupported = errors.New("该接入方式不支持巡航")
)

// Preset 归一化预置位。
type Preset struct {
	ID   string
	Name string
}

// PTZStatus 云台状态（单位/坐标空间由协议决定，客户端原样展示或换算）。
type PTZStatus struct {
	Pan          float64
	Tilt         float64
	Zoom         float64
	PanTiltSpace string
	ZoomSpace    string
	MovePanTilt  string // ONVIF：IDLE / MOVING / UNKNOWN
	MoveZoom     string
	Error        string
	UTCTime      string
}

// PTZVector 绝对/相对位移（未给出的轴不动）。
type PTZVector struct {
	Pan  *float64
	Tilt *float64
	Zoom *float64
}

// CruisePoint 巡航点。
type CruisePoint struct {
	PresetID string
	StaySec  int
	Speed    int // 1~10，0=设备默认
}

// CruiseTrack 巡航轨迹（GB 组号 / ONVIF tour token）。
type CruiseTrack struct {
	ID     string
	Name   string
	State  string // ONVIF：Idle / Touring / Paused
	Points []CruisePoint
}

// GBOps GB28181 控制能力（access.Service 实现）。
type GBOps interface {
	PTZ(ctx context.Context, deviceID int64, channelGBID, direction string, h, v, z int) error
	PresetSet(ctx context.Context, deviceID int64, channelGBID string, presetNo int) error
	PresetGoto(ctx context.Context, deviceID int64, channelGBID string, presetNo int) error
	PresetRemove(ctx context.Context, deviceID int64, channelGBID string, presetNo int) error
	ListPresets(ctx context.Context, deviceID int64, channelGBID string) ([]gbsip.Preset, error)
	PTZPosition(ctx context.Context, deviceID int64, channelGBID string) (gbsip.PTZPosition, error)
	CruiseTracks(ctx context.Context, deviceID int64, channelGBID string) ([]gbsip.CruiseTrack, error)
	CruiseTrack(ctx context.Context, deviceID int64, channelGBID string, number int) (gbsip.CruiseTrack, error)
	CruiseAddPoint(ctx context.Context, deviceID int64, channelGBID string, track, preset int) error
	CruiseDeletePoint(ctx context.Context, deviceID int64, channelGBID string, track, preset int) error
	CruiseSetSpeed(ctx context.Context, deviceID int64, channelGBID string, track, speed int) error
	CruiseSetDwell(ctx context.Context, deviceID int64, channelGBID string, track, seconds int) error
	CruiseStart(ctx context.Context, deviceID int64, channelGBID string, track int) error
	CruiseStop(ctx context.Context, deviceID int64, channelGBID string) error
}

// ONVIFOps ONVIF 控制能力（onvif.Service 经 main 适配）。
type ONVIFOps interface {
	MovePTZ(ctx context.Context, deviceID int64, profileToken string, panX, panY, zoom float64) error
	StopPTZ(ctx context.Context, deviceID int64, profileToken string) error
	ListPresets(ctx context.Context, deviceID int64, profileToken string) ([]Preset, error)
	SetPreset(ctx context.Context, deviceID int64, profileToken string, presetNo int, name string) (*Preset, error)
	GotoPreset(ctx context.Context, deviceID int64, profileToken, presetID string) error
	RemovePreset(ctx context.Context, deviceID int64, profileToken, presetID string) error
	// 云台扩展：状态 / 绝对-相对定位 / 预置位巡游。
	PTZStatus(ctx context.Context, deviceID int64, profileToken string) (*PTZStatus, error)
	MoveAbsolute(ctx context.Context, deviceID int64, profileToken string, pos PTZVector, speed int) error
	MoveRelative(ctx context.Context, deviceID int64, profileToken string, vec PTZVector, speed int) error
	ListPresetTours(ctx context.Context, deviceID int64, profileToken string) ([]CruiseTrack, error)
	CreatePresetTour(ctx context.Context, deviceID int64, profileToken, name string) (string, error)
	SavePresetTour(ctx context.Context, deviceID int64, profileToken string, track CruiseTrack) error
	OperatePresetTour(ctx context.Context, deviceID int64, profileToken, trackID, operation string) error
	DeletePresetTour(ctx context.Context, deviceID int64, profileToken, trackID string) error
}

// PluginOps 插件协议控制能力（cmd/server 经插件 IPC 适配注入；不注入时返回不支持）。
type PluginOps interface {
	PTZ(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, direction string, speed int) error
	ListPresets(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey string) ([]Preset, error)
	SetPreset(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey string, presetNo int, name string) (*Preset, error)
	GotoPreset(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, presetID string) error
	RemovePreset(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, presetID string) error
}

// Service 云台/预置位应用服务。
type Service struct {
	channels channel.Repository
	devices  device.Repository
	gb       GBOps
	onvif    ONVIFOps
	plugin   PluginOps
	drivers  map[string]driver
}

func NewService(channels channel.Repository, devices device.Repository, gb GBOps, onvif ONVIFOps) *Service {
	s := &Service{channels: channels, devices: devices, gb: gb, onvif: onvif}
	s.drivers = map[string]driver{
		device.ProtocolGB28181: gbDriver{s: s},
		device.ProtocolONVIF:   onvifDriver{s: s},
		device.ProtocolPlugin:  pluginDriver{s: s},
	}
	return s
}

// SetPluginOps 注入插件协议控制能力（仅 plugaccess 编译时由 main 注入）。
func (s *Service) SetPluginOps(ops PluginOps) {
	s.plugin = ops
}

// dispatch 按绑定协议取驱动；无对应驱动时返回 missing（不同方法的不支持错误不同）。
func (s *Service) dispatch(b *device.Binding, missing error) (driver, error) {
	if d, ok := s.drivers[b.Protocol]; ok && d != nil {
		return d, nil
	}
	return nil, missing
}

// PTZ 云台控制。speed/zoom 取值 1~10（客户端 UI 速度档位）。
func (s *Service) PTZ(ctx context.Context, channelID int64, direction string, speed, zoom int) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	dir := strings.ToLower(strings.TrimSpace(direction))
	if !validDirection(dir) {
		return ErrBadDirection
	}
	if speed < 1 {
		speed = 5
	}
	if zoom < 1 {
		zoom = 5
	}
	speed = clamp(speed, 1, 10)
	zoom = clamp(zoom, 1, 10)
	d, err := s.dispatch(b, ErrProtocol)
	if err != nil {
		return err
	}
	return d.PTZ(ctx, ch, dir, speed, zoom)
}

// ListPresets 预置位列表。
func (s *Service) ListPresets(ctx context.Context, channelID int64) ([]Preset, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	d, err := s.dispatch(b, ErrProtocol)
	if err != nil {
		return nil, err
	}
	return d.ListPresets(ctx, ch)
}

// SetPreset 保存当前画面为预置位。
func (s *Service) SetPreset(ctx context.Context, channelID int64, presetNo int, name string) (*Preset, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	if presetNo <= 0 {
		presetNo = nextPresetNo(ctx, s, channelID)
	}
	d, err := s.dispatch(b, ErrProtocol)
	if err != nil {
		return nil, err
	}
	return d.SetPreset(ctx, ch, presetNo, name)
}

// GotoPreset 调用预置位。
func (s *Service) GotoPreset(ctx context.Context, channelID int64, presetID string) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrProtocol)
	if err != nil {
		return err
	}
	return d.GotoPreset(ctx, ch, presetID)
}

// RemovePreset 删除预置位。
func (s *Service) RemovePreset(ctx context.Context, channelID int64, presetID string) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrProtocol)
	if err != nil {
		return err
	}
	return d.RemovePreset(ctx, ch, presetID)
}

// ===== 云台扩展：状态 / 绝对-相对定位 / 巡航 =====

// PTZStatus 查询云台状态。
func (s *Service) PTZStatus(ctx context.Context, channelID int64) (*PTZStatus, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	d, err := s.dispatch(b, ErrProtocol)
	if err != nil {
		return nil, err
	}
	return d.PTZStatus(ctx, ch)
}

// MoveAbsolute 绝对定位（GB 协议无此指令）。
func (s *Service) MoveAbsolute(ctx context.Context, channelID int64, pos PTZVector, speed int) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrPTZVector)
	if err != nil {
		return err
	}
	return d.MoveAbsolute(ctx, ch, pos, speed)
}

// MoveRelative 相对定位（GB 协议无此指令）。
func (s *Service) MoveRelative(ctx context.Context, channelID int64, vec PTZVector, speed int) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrPTZVector)
	if err != nil {
		return err
	}
	return d.MoveRelative(ctx, ch, vec, speed)
}

// ListCruiseTracks 巡航轨迹列表；GB 列表不含点时逐条查询补齐。
func (s *Service) ListCruiseTracks(ctx context.Context, channelID int64) ([]CruiseTrack, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	d, err := s.dispatch(b, ErrCruiseUnsupported)
	if err != nil {
		return nil, err
	}
	return d.ListCruiseTracks(ctx, ch)
}

// CreateCruiseTrack 新建巡航轨迹（GB 组号预置，不支持新建）。
func (s *Service) CreateCruiseTrack(ctx context.Context, channelID int64, name string) (*CruiseTrack, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	d, err := s.dispatch(b, ErrCruiseUnsupported)
	if err != nil {
		return nil, err
	}
	return d.CreateCruiseTrack(ctx, ch, name)
}

// RemoveCruiseTrack 删除巡航轨迹（GB 不支持删除组）。
func (s *Service) RemoveCruiseTrack(ctx context.Context, channelID int64, trackID string) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrCruiseUnsupported)
	if err != nil {
		return err
	}
	return d.RemoveCruiseTrack(ctx, ch, trackID)
}

// AddCruisePoint 加入巡航点。
func (s *Service) AddCruisePoint(ctx context.Context, channelID int64, trackID string, point CruisePoint) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrCruiseUnsupported)
	if err != nil {
		return err
	}
	return d.AddCruisePoint(ctx, ch, trackID, point)
}

// DeleteCruisePoint 删除巡航点。
func (s *Service) DeleteCruisePoint(ctx context.Context, channelID int64, trackID, presetID string) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrCruiseUnsupported)
	if err != nil {
		return err
	}
	return d.DeleteCruisePoint(ctx, ch, trackID, presetID)
}

// StartCruise 开始巡航；speed/dwellSec 非 0 时先更新（GB 组级，ONVIF 点级）。
func (s *Service) StartCruise(ctx context.Context, channelID int64, trackID string, speed, dwellSec int) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrCruiseUnsupported)
	if err != nil {
		return err
	}
	return d.StartCruise(ctx, ch, trackID, speed, dwellSec)
}

// StopCruise 停止巡航。
func (s *Service) StopCruise(ctx context.Context, channelID int64) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	d, err := s.dispatch(b, ErrCruiseUnsupported)
	if err != nil {
		return err
	}
	return d.StopCruise(ctx, ch)
}

// gbCruiseTrack GB 轨迹 → 归一化结构。
func gbCruiseTrack(t gbsip.CruiseTrack) CruiseTrack {
	out := CruiseTrack{ID: strconv.Itoa(t.Number), Name: t.Name}
	for _, p := range t.Points {
		out.Points = append(out.Points, CruisePoint{
			PresetID: strconv.Itoa(p.PresetID), StaySec: p.StaySec, Speed: p.Speed,
		})
	}
	return out
}

// findCruiseTrack 按 ID 找轨迹。
func findCruiseTrack(list []CruiseTrack, id string) (CruiseTrack, bool) {
	for _, t := range list {
		if t.ID == id {
			return t, true
		}
	}
	return CruiseTrack{}, false
}

// ===== 内部 =====

func (s *Service) resolve(channelID int64) (*channel.Channel, *device.Binding, error) {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil {
		return nil, nil, err
	}
	if ch == nil {
		return nil, nil, ErrChannelNotFound
	}
	if d, err := s.devices.GetDevice(ch.DeviceID); err != nil {
		return nil, nil, err
	} else if d == nil {
		return nil, nil, ErrDeviceNotFound
	}
	b, err := s.devices.GetBindingByDevice(ch.DeviceID)
	if err != nil {
		return nil, nil, err
	}
	if b == nil {
		return nil, nil, ErrProtocol
	}
	return ch, b, nil
}

// gbChannelID GB 通道国标编号（优先 gb_code，其次协议侧 external_key）。
func (s *Service) gbChannelID(ch *channel.Channel) (string, error) {
	id := strings.TrimSpace(ch.GBCode)
	if id == "" {
		id = strings.TrimSpace(ch.ExternalKey)
	}
	if id == "" {
		return "", ErrNoGBChannelID
	}
	return id, nil
}

// profileToken ONVIF 主码流 profileToken（缺省主码流，其次任一码流）。
func (s *Service) profileToken(channelID int64) (string, error) {
	profiles, err := s.channels.ListProfiles(channelID)
	if err != nil {
		return "", err
	}
	var fallback string
	for _, p := range profiles {
		if p == nil {
			continue
		}
		if p.Role == channel.RoleMain || p.IsDefault {
			if tok := selectorToken(p.Selector); tok != "" {
				return tok, nil
			}
		}
		if fallback == "" {
			fallback = selectorToken(p.Selector)
		}
	}
	if fallback == "" {
		return "", ErrNoProfile
	}
	return fallback, nil
}

// selectorToken 从码流 selector（JSON {"profileToken":...}）取 token。
func selectorToken(selector string) string {
	s := strings.TrimSpace(selector)
	if s == "" || s[0] != '{' {
		return s // 兼容直接存 token 的情况
	}
	const key = `"profileToken"`
	i := strings.Index(s, key)
	if i < 0 {
		return ""
	}
	rest := s[i+len(key):]
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return ""
	}
	rest = strings.TrimSpace(rest[colon+1:])
	rest = strings.TrimPrefix(rest, "\"")
	end := strings.Index(rest, "\"")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// ptzVelocity 方向 + 速度档位 → ONVIF 归一化速度（panX/panY/zoom，范围 -1~1）。
func ptzVelocity(direction string, speed, zoom float64) (x, y, z float64) {
	switch direction {
	case "up":
		y = speed
	case "down":
		y = -speed
	case "left":
		x = -speed
	case "right":
		x = speed
	case "upleft":
		x, y = -speed, speed
	case "upright":
		x, y = speed, speed
	case "downleft":
		x, y = -speed, -speed
	case "downright":
		x, y = speed, -speed
	case "zoomin":
		z = zoom
	case "zoomout":
		z = -zoom
	}
	return x, y, z
}

func validDirection(dir string) bool {
	switch dir {
	case "up", "down", "left", "right", "upleft", "upright", "downleft", "downright", "zoomin", "zoomout", "stop":
		return true
	}
	return false
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// nextPresetNo 备用：未指定编号时取「现有最大+1」。失败则从 1 开始。
func nextPresetNo(ctx context.Context, s *Service, channelID int64) int {
	list, err := s.ListPresets(ctx, channelID)
	if err != nil {
		return 1
	}
	max := 0
	for _, p := range list {
		if n, e := strconv.Atoi(p.ID); e == nil && n > max {
			max = n
		}
	}
	if max >= 255 {
		return 1
	}
	return max + 1
}
