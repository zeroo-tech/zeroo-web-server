package control

import (
	"context"

	"zweb-server/internal/domain/channel"
)

// driver 一种接入协议的云台/预置位/巡航操作（归一化入参与出参）。
// Service 只做通道解析、参数归一化与按 binding.protocol 分发；
// 新增协议实现 driver 并在 NewService 注册即可，不再逐个改业务方法。
type driver interface {
	PTZ(ctx context.Context, ch *channel.Channel, direction string, speed, zoom int) error
	ListPresets(ctx context.Context, ch *channel.Channel) ([]Preset, error)
	SetPreset(ctx context.Context, ch *channel.Channel, presetNo int, name string) (*Preset, error)
	GotoPreset(ctx context.Context, ch *channel.Channel, presetID string) error
	RemovePreset(ctx context.Context, ch *channel.Channel, presetID string) error
	PTZStatus(ctx context.Context, ch *channel.Channel) (*PTZStatus, error)
	MoveAbsolute(ctx context.Context, ch *channel.Channel, pos PTZVector, speed int) error
	MoveRelative(ctx context.Context, ch *channel.Channel, vec PTZVector, speed int) error
	ListCruiseTracks(ctx context.Context, ch *channel.Channel) ([]CruiseTrack, error)
	CreateCruiseTrack(ctx context.Context, ch *channel.Channel, name string) (*CruiseTrack, error)
	RemoveCruiseTrack(ctx context.Context, ch *channel.Channel, trackID string) error
	AddCruisePoint(ctx context.Context, ch *channel.Channel, trackID string, point CruisePoint) error
	DeleteCruisePoint(ctx context.Context, ch *channel.Channel, trackID, presetID string) error
	StartCruise(ctx context.Context, ch *channel.Channel, trackID string, speed, dwellSec int) error
	StopCruise(ctx context.Context, ch *channel.Channel) error
}

// gbDriver GB28181 控制驱动（经 access.Service 的 SIP 控制方法，GBOps）。
type gbDriver struct{ s *Service }

// onvifDriver ONVIF 控制驱动（经 onvif.Service，ONVIFOps）。
type onvifDriver struct{ s *Service }
