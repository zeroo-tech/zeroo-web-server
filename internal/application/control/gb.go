package control

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"zweb-server/internal/domain/channel"
)

// ===== GB28181 控制驱动实现 =====

func (d gbDriver) PTZ(ctx context.Context, ch *channel.Channel, direction string, speed, zoom int) error {
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return err
	}
	if d.s.gb == nil {
		return ErrProtocol
	}
	// 国标速度 0~255，变倍 0~16；沿用旧平台映射档位。
	h := speed * 25
	v := speed * 25
	z := zoom * 16 / 10
	return d.s.gb.PTZ(ctx, ch.DeviceID, gbID, direction, h, v, z)
}

func (d gbDriver) ListPresets(ctx context.Context, ch *channel.Channel) ([]Preset, error) {
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return nil, err
	}
	if d.s.gb == nil {
		return nil, ErrProtocol
	}
	list, err := d.s.gb.ListPresets(ctx, ch.DeviceID, gbID)
	if err != nil {
		return nil, err
	}
	out := make([]Preset, 0, len(list))
	for _, p := range list {
		out = append(out, Preset{ID: p.ID, Name: p.Name})
	}
	return out, nil
}

func (d gbDriver) SetPreset(ctx context.Context, ch *channel.Channel, presetNo int, name string) (*Preset, error) {
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return nil, err
	}
	if d.s.gb == nil {
		return nil, ErrProtocol
	}
	if err := d.s.gb.PresetSet(ctx, ch.DeviceID, gbID, presetNo); err != nil {
		return nil, err
	}
	return &Preset{ID: strconv.Itoa(presetNo), Name: name}, nil
}

func (d gbDriver) GotoPreset(ctx context.Context, ch *channel.Channel, presetID string) error {
	no, err := strconv.Atoi(strings.TrimSpace(presetID))
	if err != nil {
		return errors.New("预置位编号非法")
	}
	if d.s.gb == nil {
		return ErrProtocol
	}
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return err
	}
	return d.s.gb.PresetGoto(ctx, ch.DeviceID, gbID, no)
}

func (d gbDriver) RemovePreset(ctx context.Context, ch *channel.Channel, presetID string) error {
	no, err := strconv.Atoi(strings.TrimSpace(presetID))
	if err != nil {
		return errors.New("预置位编号非法")
	}
	if d.s.gb == nil {
		return ErrProtocol
	}
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return err
	}
	return d.s.gb.PresetRemove(ctx, ch.DeviceID, gbID, no)
}

func (d gbDriver) PTZStatus(ctx context.Context, ch *channel.Channel) (*PTZStatus, error) {
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return nil, err
	}
	if d.s.gb == nil {
		return nil, ErrProtocol
	}
	pos, err := d.s.gb.PTZPosition(ctx, ch.DeviceID, gbID)
	if err != nil {
		return nil, err
	}
	return &PTZStatus{Pan: pos.Pan, Tilt: pos.Tilt, Zoom: pos.Zoom}, nil
}

func (d gbDriver) MoveAbsolute(ctx context.Context, ch *channel.Channel, pos PTZVector, speed int) error {
	return ErrPTZVector
}

func (d gbDriver) MoveRelative(ctx context.Context, ch *channel.Channel, vec PTZVector, speed int) error {
	return ErrPTZVector
}

func (d gbDriver) ListCruiseTracks(ctx context.Context, ch *channel.Channel) ([]CruiseTrack, error) {
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return nil, err
	}
	if d.s.gb == nil {
		return nil, ErrProtocol
	}
	list, err := d.s.gb.CruiseTracks(ctx, ch.DeviceID, gbID)
	if err != nil {
		return nil, err
	}
	out := make([]CruiseTrack, 0, len(list))
	for _, t := range list {
		if len(t.Points) == 0 {
			if detail, derr := d.s.gb.CruiseTrack(ctx, ch.DeviceID, gbID, t.Number); derr == nil {
				t = detail
			}
		}
		out = append(out, gbCruiseTrack(t))
	}
	return out, nil
}

func (d gbDriver) CreateCruiseTrack(ctx context.Context, ch *channel.Channel, name string) (*CruiseTrack, error) {
	return nil, ErrCruiseUnsupported
}

func (d gbDriver) RemoveCruiseTrack(ctx context.Context, ch *channel.Channel, trackID string) error {
	return ErrCruiseUnsupported
}

func (d gbDriver) AddCruisePoint(ctx context.Context, ch *channel.Channel, trackID string, point CruisePoint) error {
	gbID, err := d.s.gbChannelID(ch)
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
	if d.s.gb == nil {
		return ErrProtocol
	}
	if err := d.s.gb.CruiseAddPoint(ctx, ch.DeviceID, gbID, track, preset); err != nil {
		return err
	}
	if point.Speed > 0 {
		if err := d.s.gb.CruiseSetSpeed(ctx, ch.DeviceID, gbID, track, point.Speed); err != nil {
			return err
		}
	}
	if point.StaySec > 0 {
		if err := d.s.gb.CruiseSetDwell(ctx, ch.DeviceID, gbID, track, point.StaySec); err != nil {
			return err
		}
	}
	return nil
}

func (d gbDriver) DeleteCruisePoint(ctx context.Context, ch *channel.Channel, trackID, presetID string) error {
	gbID, err := d.s.gbChannelID(ch)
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
	if d.s.gb == nil {
		return ErrProtocol
	}
	return d.s.gb.CruiseDeletePoint(ctx, ch.DeviceID, gbID, track, preset)
}

func (d gbDriver) StartCruise(ctx context.Context, ch *channel.Channel, trackID string, speed, dwellSec int) error {
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return err
	}
	track, err := strconv.Atoi(strings.TrimSpace(trackID))
	if err != nil {
		return errors.New("巡航组号非法")
	}
	if d.s.gb == nil {
		return ErrProtocol
	}
	if speed > 0 {
		if err := d.s.gb.CruiseSetSpeed(ctx, ch.DeviceID, gbID, track, speed); err != nil {
			return err
		}
	}
	if dwellSec > 0 {
		if err := d.s.gb.CruiseSetDwell(ctx, ch.DeviceID, gbID, track, dwellSec); err != nil {
			return err
		}
	}
	return d.s.gb.CruiseStart(ctx, ch.DeviceID, gbID, track)
}

func (d gbDriver) StopCruise(ctx context.Context, ch *channel.Channel) error {
	gbID, err := d.s.gbChannelID(ch)
	if err != nil {
		return err
	}
	if d.s.gb == nil {
		return ErrProtocol
	}
	return d.s.gb.CruiseStop(ctx, ch.DeviceID, gbID)
}
