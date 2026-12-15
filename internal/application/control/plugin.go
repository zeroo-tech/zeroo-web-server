package control

import (
	"context"
	"errors"
	"strings"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
)

// ===== SDK 插件控制驱动实现 =====

// pluginDriver 插件协议云台/预置位驱动；实际调用经 PluginOps（cmd/server 注入）。
// 仅支持方向云台与预置位增删调用；定位/巡航等插件未提供的能力返回明确不支持。
type pluginDriver struct{ s *Service }

func (d pluginDriver) ids(ch *channel.Channel) (instID, deviceUID, channelKey string, err error) {
	if d.s.plugin == nil {
		return "", "", "", ErrProtocol
	}
	b, berr := d.s.devices.GetBindingByDevice(ch.DeviceID)
	if berr != nil {
		return "", "", "", berr
	}
	if b == nil || b.Protocol != device.ProtocolPlugin {
		return "", "", "", ErrProtocol
	}
	deviceUID = strings.TrimSpace(b.ExternalID)
	channelKey = strings.TrimSpace(ch.ExternalKey)
	if deviceUID == "" || channelKey == "" {
		return "", "", "", errors.New("通道缺少插件标识，请先同步设备")
	}
	return strings.TrimSpace(b.PluginInstanceID), deviceUID, channelKey, nil
}

func (d pluginDriver) PTZ(ctx context.Context, ch *channel.Channel, direction string, speed, zoom int) error {
	instID, deviceUID, channelKey, err := d.ids(ch)
	if err != nil {
		return err
	}
	if direction == "zoomin" || direction == "zoomout" {
		speed = zoom
	}
	return d.s.plugin.PTZ(ctx, instID, ch.DeviceID, deviceUID, channelKey, direction, speed)
}

func (d pluginDriver) ListPresets(ctx context.Context, ch *channel.Channel) ([]Preset, error) {
	instID, deviceUID, channelKey, err := d.ids(ch)
	if err != nil {
		return nil, err
	}
	return d.s.plugin.ListPresets(ctx, instID, ch.DeviceID, deviceUID, channelKey)
}

func (d pluginDriver) SetPreset(ctx context.Context, ch *channel.Channel, presetNo int, name string) (*Preset, error) {
	instID, deviceUID, channelKey, err := d.ids(ch)
	if err != nil {
		return nil, err
	}
	return d.s.plugin.SetPreset(ctx, instID, ch.DeviceID, deviceUID, channelKey, presetNo, name)
}

func (d pluginDriver) GotoPreset(ctx context.Context, ch *channel.Channel, presetID string) error {
	instID, deviceUID, channelKey, err := d.ids(ch)
	if err != nil {
		return err
	}
	return d.s.plugin.GotoPreset(ctx, instID, ch.DeviceID, deviceUID, channelKey, presetID)
}

func (d pluginDriver) RemovePreset(ctx context.Context, ch *channel.Channel, presetID string) error {
	instID, deviceUID, channelKey, err := d.ids(ch)
	if err != nil {
		return err
	}
	return d.s.plugin.RemovePreset(ctx, instID, ch.DeviceID, deviceUID, channelKey, presetID)
}

func (d pluginDriver) PTZStatus(ctx context.Context, ch *channel.Channel) (*PTZStatus, error) {
	return nil, ErrProtocol
}

func (d pluginDriver) MoveAbsolute(ctx context.Context, ch *channel.Channel, pos PTZVector, speed int) error {
	return ErrPTZVector
}

func (d pluginDriver) MoveRelative(ctx context.Context, ch *channel.Channel, vec PTZVector, speed int) error {
	return ErrPTZVector
}

func (d pluginDriver) ListCruiseTracks(ctx context.Context, ch *channel.Channel) ([]CruiseTrack, error) {
	return nil, ErrCruiseUnsupported
}

func (d pluginDriver) CreateCruiseTrack(ctx context.Context, ch *channel.Channel, name string) (*CruiseTrack, error) {
	return nil, ErrCruiseUnsupported
}

func (d pluginDriver) RemoveCruiseTrack(ctx context.Context, ch *channel.Channel, trackID string) error {
	return ErrCruiseUnsupported
}

func (d pluginDriver) AddCruisePoint(ctx context.Context, ch *channel.Channel, trackID string, point CruisePoint) error {
	return ErrCruiseUnsupported
}

func (d pluginDriver) DeleteCruisePoint(ctx context.Context, ch *channel.Channel, trackID, presetID string) error {
	return ErrCruiseUnsupported
}

func (d pluginDriver) StartCruise(ctx context.Context, ch *channel.Channel, trackID string, speed, dwellSec int) error {
	return ErrCruiseUnsupported
}

func (d pluginDriver) StopCruise(ctx context.Context, ch *channel.Channel) error {
	return ErrCruiseUnsupported
}
