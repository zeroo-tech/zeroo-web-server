// Package control 客户端云台/预置位编排：按接入协议分发到 GB28181 / ONVIF。
//
// 云台与预置位仅供桌面客户端在用户显式操作时调用（双击起播不触发）。
// GB 复用 access.Service 现有的 SIP 控制方法；ONVIF 复用 onvif.Service 的会话能力，
// 二者经 main 组装为接口注入，application 层不直接依赖其它 application 包。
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

// Service 云台/预置位应用服务。
type Service struct {
	channels channel.Repository
	devices  device.Repository
	gb       GBOps
	onvif    ONVIFOps
}

func NewService(channels channel.Repository, devices device.Repository, gb GBOps, onvif ONVIFOps) *Service {
	return &Service{channels: channels, devices: devices, gb: gb, onvif: onvif}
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

	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return err
		}
		if s.gb == nil {
			return ErrProtocol
		}
		// 国标速度 0~255，变倍 0~16；沿用旧平台映射档位。
		h := speed * 25
		v := speed * 25
		z := zoom * 16 / 10
		return s.gb.PTZ(ctx, ch.DeviceID, gbID, dir, h, v, z)
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return err
		}
		if dir == "stop" {
			return s.onvif.StopPTZ(ctx, ch.DeviceID, token)
		}
		x, y, z := ptzVelocity(dir, float64(speed)/10.0, float64(zoom)/10.0)
		return s.onvif.MovePTZ(ctx, ch.DeviceID, token, x, y, z)
	default:
		return ErrProtocol
	}
}

// ListPresets 预置位列表。
func (s *Service) ListPresets(ctx context.Context, channelID int64) ([]Preset, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return nil, err
		}
		if s.gb == nil {
			return nil, ErrProtocol
		}
		list, err := s.gb.ListPresets(ctx, ch.DeviceID, gbID)
		if err != nil {
			return nil, err
		}
		out := make([]Preset, 0, len(list))
		for _, p := range list {
			out = append(out, Preset{ID: p.ID, Name: p.Name})
		}
		return out, nil
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return nil, ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return nil, err
		}
		return s.onvif.ListPresets(ctx, ch.DeviceID, token)
	default:
		return nil, ErrProtocol
	}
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
	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return nil, err
		}
		if s.gb == nil {
			return nil, ErrProtocol
		}
		if err := s.gb.PresetSet(ctx, ch.DeviceID, gbID, presetNo); err != nil {
			return nil, err
		}
		return &Preset{ID: strconv.Itoa(presetNo), Name: name}, nil
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return nil, ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return nil, err
		}
		return s.onvif.SetPreset(ctx, ch.DeviceID, token, presetNo, name)
	default:
		return nil, ErrProtocol
	}
}

// GotoPreset 调用预置位。
func (s *Service) GotoPreset(ctx context.Context, channelID int64, presetID string) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		no, err := strconv.Atoi(strings.TrimSpace(presetID))
		if err != nil {
			return errors.New("预置位编号非法")
		}
		if s.gb == nil {
			return ErrProtocol
		}
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return err
		}
		return s.gb.PresetGoto(ctx, ch.DeviceID, gbID, no)
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return err
		}
		return s.onvif.GotoPreset(ctx, ch.DeviceID, token, presetID)
	default:
		return ErrProtocol
	}
}

// RemovePreset 删除预置位。
func (s *Service) RemovePreset(ctx context.Context, channelID int64, presetID string) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		no, err := strconv.Atoi(strings.TrimSpace(presetID))
		if err != nil {
			return errors.New("预置位编号非法")
		}
		if s.gb == nil {
			return ErrProtocol
		}
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return err
		}
		return s.gb.PresetRemove(ctx, ch.DeviceID, gbID, no)
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return err
		}
		return s.onvif.RemovePreset(ctx, ch.DeviceID, token, presetID)
	default:
		return ErrProtocol
	}
}

// ===== 云台扩展：状态 / 绝对-相对定位 / 巡航 =====

// PTZStatus 查询云台状态。
func (s *Service) PTZStatus(ctx context.Context, channelID int64) (*PTZStatus, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return nil, err
		}
		if s.gb == nil {
			return nil, ErrProtocol
		}
		pos, err := s.gb.PTZPosition(ctx, ch.DeviceID, gbID)
		if err != nil {
			return nil, err
		}
		return &PTZStatus{Pan: pos.Pan, Tilt: pos.Tilt, Zoom: pos.Zoom}, nil
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return nil, ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return nil, err
		}
		return s.onvif.PTZStatus(ctx, ch.DeviceID, token)
	default:
		return nil, ErrProtocol
	}
}

// MoveAbsolute 绝对定位（GB 协议无此指令）。
func (s *Service) MoveAbsolute(ctx context.Context, channelID int64, pos PTZVector, speed int) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	if b.Protocol != device.ProtocolONVIF {
		return ErrPTZVector
	}
	if s.onvif == nil {
		return ErrProtocol
	}
	token, err := s.profileToken(channelID)
	if err != nil {
		return err
	}
	return s.onvif.MoveAbsolute(ctx, ch.DeviceID, token, pos, speed)
}

// MoveRelative 相对定位（GB 协议无此指令）。
func (s *Service) MoveRelative(ctx context.Context, channelID int64, vec PTZVector, speed int) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	if b.Protocol != device.ProtocolONVIF {
		return ErrPTZVector
	}
	if s.onvif == nil {
		return ErrProtocol
	}
	token, err := s.profileToken(channelID)
	if err != nil {
		return err
	}
	return s.onvif.MoveRelative(ctx, ch.DeviceID, token, vec, speed)
}

// ListCruiseTracks 巡航轨迹列表；GB 列表不含点时逐条查询补齐。
func (s *Service) ListCruiseTracks(ctx context.Context, channelID int64) ([]CruiseTrack, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return nil, err
		}
		if s.gb == nil {
			return nil, ErrProtocol
		}
		list, err := s.gb.CruiseTracks(ctx, ch.DeviceID, gbID)
		if err != nil {
			return nil, err
		}
		out := make([]CruiseTrack, 0, len(list))
		for _, t := range list {
			if len(t.Points) == 0 {
				if detail, derr := s.gb.CruiseTrack(ctx, ch.DeviceID, gbID, t.Number); derr == nil {
					t = detail
				}
			}
			out = append(out, gbCruiseTrack(t))
		}
		return out, nil
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return nil, ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return nil, err
		}
		return s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
	default:
		return nil, ErrCruiseUnsupported
	}
}

// CreateCruiseTrack 新建巡航轨迹（GB 组号预置，不支持新建）。
func (s *Service) CreateCruiseTrack(ctx context.Context, channelID int64, name string) (*CruiseTrack, error) {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	if b.Protocol != device.ProtocolONVIF {
		return nil, ErrCruiseUnsupported
	}
	if s.onvif == nil {
		return nil, ErrProtocol
	}
	token, err := s.profileToken(channelID)
	if err != nil {
		return nil, err
	}
	id, err := s.onvif.CreatePresetTour(ctx, ch.DeviceID, token, name)
	if err != nil {
		return nil, err
	}
	return &CruiseTrack{ID: id, Name: name}, nil
}

// RemoveCruiseTrack 删除巡航轨迹（GB 不支持删除组）。
func (s *Service) RemoveCruiseTrack(ctx context.Context, channelID int64, trackID string) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	if b.Protocol != device.ProtocolONVIF {
		return ErrCruiseUnsupported
	}
	if s.onvif == nil {
		return ErrProtocol
	}
	token, err := s.profileToken(channelID)
	if err != nil {
		return err
	}
	return s.onvif.DeletePresetTour(ctx, ch.DeviceID, token, trackID)
}

// AddCruisePoint 加入巡航点。
func (s *Service) AddCruisePoint(ctx context.Context, channelID int64, trackID string, point CruisePoint) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return err
		}
		track, err := strconv.Atoi(strings.TrimSpace(trackID))
		if err != nil {
			return errors.New("巡航组号非法")
		}
		preset, err := strconv.Atoi(strings.TrimSpace(point.PresetID))
		if err != nil || preset <= 0 {
			return errors.New("预置位编号非法")
		}
		if s.gb == nil {
			return ErrProtocol
		}
		if err := s.gb.CruiseAddPoint(ctx, ch.DeviceID, gbID, track, preset); err != nil {
			return err
		}
		if point.Speed > 0 {
			if err := s.gb.CruiseSetSpeed(ctx, ch.DeviceID, gbID, track, point.Speed); err != nil {
				return err
			}
		}
		if point.StaySec > 0 {
			if err := s.gb.CruiseSetDwell(ctx, ch.DeviceID, gbID, track, point.StaySec); err != nil {
				return err
			}
		}
		return nil
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return err
		}
		tours, err := s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
		if err != nil {
			return err
		}
		tour, ok := findCruiseTrack(tours, trackID)
		if !ok {
			return errors.New("巡航轨迹不存在")
		}
		tour.Points = append(tour.Points, point)
		return s.onvif.SavePresetTour(ctx, ch.DeviceID, token, tour)
	default:
		return ErrCruiseUnsupported
	}
}

// DeleteCruisePoint 删除巡航点。
func (s *Service) DeleteCruisePoint(ctx context.Context, channelID int64, trackID, presetID string) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return err
		}
		track, err := strconv.Atoi(strings.TrimSpace(trackID))
		if err != nil {
			return errors.New("巡航组号非法")
		}
		preset, err := strconv.Atoi(strings.TrimSpace(presetID))
		if err != nil || preset <= 0 {
			return errors.New("预置位编号非法")
		}
		if s.gb == nil {
			return ErrProtocol
		}
		return s.gb.CruiseDeletePoint(ctx, ch.DeviceID, gbID, track, preset)
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return err
		}
		tours, err := s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
		if err != nil {
			return err
		}
		tour, ok := findCruiseTrack(tours, trackID)
		if !ok {
			return errors.New("巡航轨迹不存在")
		}
		kept := tour.Points[:0]
		for _, p := range tour.Points {
			if p.PresetID != presetID {
				kept = append(kept, p)
			}
		}
		tour.Points = kept
		return s.onvif.SavePresetTour(ctx, ch.DeviceID, token, tour)
	default:
		return ErrCruiseUnsupported
	}
}

// StartCruise 开始巡航；speed/dwellSec 非 0 时先更新（GB 组级，ONVIF 点级）。
func (s *Service) StartCruise(ctx context.Context, channelID int64, trackID string, speed, dwellSec int) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return err
		}
		track, err := strconv.Atoi(strings.TrimSpace(trackID))
		if err != nil {
			return errors.New("巡航组号非法")
		}
		if s.gb == nil {
			return ErrProtocol
		}
		if speed > 0 {
			if err := s.gb.CruiseSetSpeed(ctx, ch.DeviceID, gbID, track, speed); err != nil {
				return err
			}
		}
		if dwellSec > 0 {
			if err := s.gb.CruiseSetDwell(ctx, ch.DeviceID, gbID, track, dwellSec); err != nil {
				return err
			}
		}
		return s.gb.CruiseStart(ctx, ch.DeviceID, gbID, track)
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return err
		}
		if speed > 0 || dwellSec > 0 {
			tours, err := s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
			if err != nil {
				return err
			}
			tour, ok := findCruiseTrack(tours, trackID)
			if !ok {
				return errors.New("巡航轨迹不存在")
			}
			for i := range tour.Points {
				if speed > 0 {
					tour.Points[i].Speed = speed
				}
				if dwellSec > 0 {
					tour.Points[i].StaySec = dwellSec
				}
			}
			if err := s.onvif.SavePresetTour(ctx, ch.DeviceID, token, tour); err != nil {
				return err
			}
		}
		return s.onvif.OperatePresetTour(ctx, ch.DeviceID, token, trackID, "Start")
	default:
		return ErrCruiseUnsupported
	}
}

// StopCruise 停止巡航。
func (s *Service) StopCruise(ctx context.Context, channelID int64) error {
	ch, b, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	switch b.Protocol {
	case device.ProtocolGB28181:
		gbID, err := s.gbChannelID(ch)
		if err != nil {
			return err
		}
		if s.gb == nil {
			return ErrProtocol
		}
		return s.gb.CruiseStop(ctx, ch.DeviceID, gbID)
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return ErrProtocol
		}
		token, err := s.profileToken(channelID)
		if err != nil {
			return err
		}
		tours, err := s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
		if err != nil {
			return err
		}
		for _, t := range tours {
			if t.State == "Touring" || t.State == "Paused" {
				if err := s.onvif.OperatePresetTour(ctx, ch.DeviceID, token, t.ID, "Stop"); err != nil {
					return err
				}
			}
		}
		return nil
	default:
		return ErrCruiseUnsupported
	}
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
