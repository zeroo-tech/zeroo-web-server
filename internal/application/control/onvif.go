package control

import (
	"context"
	"errors"

	"zweb-server/internal/domain/channel"
)

// ===== ONVIF 控制驱动实现 =====

func (d onvifDriver) PTZ(ctx context.Context, ch *channel.Channel, direction string, speed, zoom int) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	if direction == "stop" {
		return d.s.onvif.StopPTZ(ctx, ch.DeviceID, token)
	}
	x, y, z := ptzVelocity(direction, float64(speed)/10.0, float64(zoom)/10.0)
	return d.s.onvif.MovePTZ(ctx, ch.DeviceID, token, x, y, z)
}

func (d onvifDriver) ListPresets(ctx context.Context, ch *channel.Channel) ([]Preset, error) {
	if d.s.onvif == nil {
		return nil, ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return nil, err
	}
	return d.s.onvif.ListPresets(ctx, ch.DeviceID, token)
}

func (d onvifDriver) SetPreset(ctx context.Context, ch *channel.Channel, presetNo int, name string) (*Preset, error) {
	if d.s.onvif == nil {
		return nil, ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return nil, err
	}
	return d.s.onvif.SetPreset(ctx, ch.DeviceID, token, presetNo, name)
}

func (d onvifDriver) GotoPreset(ctx context.Context, ch *channel.Channel, presetID string) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	return d.s.onvif.GotoPreset(ctx, ch.DeviceID, token, presetID)
}

func (d onvifDriver) RemovePreset(ctx context.Context, ch *channel.Channel, presetID string) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	return d.s.onvif.RemovePreset(ctx, ch.DeviceID, token, presetID)
}

func (d onvifDriver) PTZStatus(ctx context.Context, ch *channel.Channel) (*PTZStatus, error) {
	if d.s.onvif == nil {
		return nil, ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return nil, err
	}
	return d.s.onvif.PTZStatus(ctx, ch.DeviceID, token)
}

func (d onvifDriver) MoveAbsolute(ctx context.Context, ch *channel.Channel, pos PTZVector, speed int) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	return d.s.onvif.MoveAbsolute(ctx, ch.DeviceID, token, pos, speed)
}

func (d onvifDriver) MoveRelative(ctx context.Context, ch *channel.Channel, vec PTZVector, speed int) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	return d.s.onvif.MoveRelative(ctx, ch.DeviceID, token, vec, speed)
}

func (d onvifDriver) ListCruiseTracks(ctx context.Context, ch *channel.Channel) ([]CruiseTrack, error) {
	if d.s.onvif == nil {
		return nil, ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return nil, err
	}
	return d.s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
}

func (d onvifDriver) CreateCruiseTrack(ctx context.Context, ch *channel.Channel, name string) (*CruiseTrack, error) {
	if d.s.onvif == nil {
		return nil, ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return nil, err
	}
	id, err := d.s.onvif.CreatePresetTour(ctx, ch.DeviceID, token, name)
	if err != nil {
		return nil, err
	}
	return &CruiseTrack{ID: id, Name: name}, nil
}

func (d onvifDriver) RemoveCruiseTrack(ctx context.Context, ch *channel.Channel, trackID string) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	return d.s.onvif.DeletePresetTour(ctx, ch.DeviceID, token, trackID)
}

func (d onvifDriver) AddCruisePoint(ctx context.Context, ch *channel.Channel, trackID string, point CruisePoint) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	tours, err := d.s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
	if err != nil {
		return err
	}
	tour, ok := findCruiseTrack(tours, trackID)
	if !ok {
		return errors.New("巡航轨迹不存在")
	}
	tour.Points = append(tour.Points, point)
	return d.s.onvif.SavePresetTour(ctx, ch.DeviceID, token, tour)
}

func (d onvifDriver) DeleteCruisePoint(ctx context.Context, ch *channel.Channel, trackID, presetID string) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	tours, err := d.s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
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
	return d.s.onvif.SavePresetTour(ctx, ch.DeviceID, token, tour)
}

func (d onvifDriver) StartCruise(ctx context.Context, ch *channel.Channel, trackID string, speed, dwellSec int) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	if speed > 0 || dwellSec > 0 {
		tours, err := d.s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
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
		if err := d.s.onvif.SavePresetTour(ctx, ch.DeviceID, token, tour); err != nil {
			return err
		}
	}
	return d.s.onvif.OperatePresetTour(ctx, ch.DeviceID, token, trackID, "Start")
}

func (d onvifDriver) StopCruise(ctx context.Context, ch *channel.Channel) error {
	if d.s.onvif == nil {
		return ErrProtocol
	}
	token, err := d.s.profileToken(ch.ID)
	if err != nil {
		return err
	}
	tours, err := d.s.onvif.ListPresetTours(ctx, ch.DeviceID, token)
	if err != nil {
		return err
	}
	for _, t := range tours {
		if t.State == "Touring" || t.State == "Paused" {
			if err := d.s.onvif.OperatePresetTour(ctx, ch.DeviceID, token, t.ID, "Stop"); err != nil {
				return err
			}
		}
	}
	return nil
}
