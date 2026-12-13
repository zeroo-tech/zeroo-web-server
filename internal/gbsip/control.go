package gbsip

import (
	"errors"
	"time"

	"github.com/zero-pipe/gb28181-go/manscdp"
)

// 国标 2022 云台扩展：PTZ 精准状态查询 + 巡航（轨迹查询/设置）。
// 巡航控制沿用 PTZ 前端控制命令（GB/T 28181-2022 附录 A.3.5）：
// 84H 加入巡航点 / 85H 删除巡航点 / 86H 设置巡航速度 / 87H 设置停留时间 / 88H 开始巡航，
// 停止巡航使用 PTZ 停止指令。

const queryTimeout = 5 * time.Second

// PTZPosition PTZ 精准状态（水平/垂直角度、变焦倍数）。
type PTZPosition struct {
	Pan  float64
	Tilt float64
	Zoom float64
}

// CruisePoint 巡航点。
type CruisePoint struct {
	PresetID int
	StaySec  int
	Speed    int
}

// CruiseTrack 巡航轨迹。
type CruiseTrack struct {
	Number int
	Name   string
	Points []CruisePoint
}

// QueryPTZPosition 查询 PTZ 精准状态（2022，A.2.4.13）。
func (m *Manager) QueryPTZPosition(deviceID, channelID string) (PTZPosition, error) {
	p, err := m.peer(deviceID)
	if err != nil {
		return PTZPosition{}, err
	}
	sn, ch := m.srv.QueryPTZPosition(p, channelID)
	msg, err := m.srv.Queries().Wait(sn, ch, queryTimeout)
	if err != nil {
		return PTZPosition{}, err
	}
	if msg == nil || msg.PTZPosition == nil {
		return PTZPosition{}, errors.New("设备未返回 PTZ 状态")
	}
	pos := msg.PTZPosition
	return PTZPosition{Pan: float64(pos.Pan), Tilt: float64(pos.Tilt), Zoom: float64(pos.Zoom)}, nil
}

// QueryCruiseTracks 查询巡航轨迹列表（2022，A.2.4.11）。
func (m *Manager) QueryCruiseTracks(deviceID, channelID string) ([]CruiseTrack, error) {
	p, err := m.peer(deviceID)
	if err != nil {
		return nil, err
	}
	sn, ch := m.srv.QueryCruiseTrackList(p, channelID)
	msg, err := m.srv.Queries().Wait(sn, ch, queryTimeout)
	if err != nil {
		return nil, err
	}
	if msg == nil || msg.CruiseTrackList == nil {
		return nil, errors.New("设备未返回巡航轨迹列表")
	}
	out := make([]CruiseTrack, 0, len(msg.CruiseTrackList.Tracks))
	for _, t := range msg.CruiseTrackList.Tracks {
		out = append(out, convertCruiseTrack(t.Number, t.Name, t.Points))
	}
	return out, nil
}

// QueryCruiseTrack 查询单条巡航轨迹（含巡航点）（2022，A.2.4.12）。
func (m *Manager) QueryCruiseTrack(deviceID, channelID string, number int) (CruiseTrack, error) {
	p, err := m.peer(deviceID)
	if err != nil {
		return CruiseTrack{}, err
	}
	sn, ch := m.srv.QueryCruiseTrack(p, channelID, number)
	msg, err := m.srv.Queries().Wait(sn, ch, queryTimeout)
	if err != nil {
		return CruiseTrack{}, err
	}
	if msg == nil || msg.CruiseTrack == nil {
		return CruiseTrack{}, errors.New("设备未返回巡航轨迹")
	}
	return convertCruiseTrack(msg.CruiseTrack.Number, msg.CruiseTrack.Name, msg.CruiseTrack.Points), nil
}

func convertCruiseTrack(number int, name string, points []manscdp.CruisePoint) CruiseTrack {
	t := CruiseTrack{Number: number, Name: name}
	for _, p := range points {
		t.Points = append(t.Points, CruisePoint{PresetID: p.PresetID, StaySec: p.StayTime, Speed: p.Speed})
	}
	return t
}

// CruiseAddPoint 加入巡航点（84H）：track 组号、preset 预置位号。
func (m *Manager) CruiseAddPoint(deviceID, channelID string, track, preset int) error {
	return m.cruiseCmd(deviceID, channelID, 0x84, track, preset)
}

// CruiseDeletePoint 删除巡航点（85H）；preset=0 表示删除该组全部点。
func (m *Manager) CruiseDeletePoint(deviceID, channelID string, track, preset int) error {
	return m.cruiseCmd(deviceID, channelID, 0x85, track, preset)
}

// CruiseSetSpeed 设置巡航速度（86H，1~255）。
func (m *Manager) CruiseSetSpeed(deviceID, channelID string, track, speed int) error {
	return m.cruiseCmd(deviceID, channelID, 0x86, track, speed)
}

// CruiseSetDwell 设置巡航停留时间（87H，秒）。
func (m *Manager) CruiseSetDwell(deviceID, channelID string, track, seconds int) error {
	return m.cruiseCmd(deviceID, channelID, 0x87, track, seconds)
}

// CruiseStart 开始巡航（88H）。
func (m *Manager) CruiseStart(deviceID, channelID string, track int) error {
	return m.cruiseCmd(deviceID, channelID, 0x88, track, 0)
}

// CruiseStop 停止巡航（PTZ 停止指令）。
func (m *Manager) CruiseStop(deviceID, channelID string) error {
	return m.SendPTZ(deviceID, channelID, "stop", 0, 0, 0)
}

func (m *Manager) cruiseCmd(deviceID, channelID string, code, p1, p2 int) error {
	p, err := m.peer(deviceID)
	if err != nil {
		return err
	}
	return m.srv.SendFrontEndCmd(p, channelID, code, p1, p2, 0)
}
