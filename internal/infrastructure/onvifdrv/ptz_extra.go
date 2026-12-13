package onvifdrv

import (
	"context"
	"math"
	"time"

	onviflib "zweb-server/3rdpart/onvif-go"
	onvifapp "zweb-server/internal/application/onvif"
)

// 云台扩展：PTZ 状态 / 绝对-相对定位 / 预置位巡游（Profile 无关的 PTZ service）。

func (c *client) GetStatus(ctx context.Context, profileToken string) (*onvifapp.PTZStatus, error) {
	st, err := c.c.GetStatus(ctx, profileToken)
	if err != nil {
		return nil, err
	}
	out := &onvifapp.PTZStatus{Error: st.Error}
	if st.Position != nil {
		if st.Position.PanTilt != nil {
			out.Pan, out.Tilt = st.Position.PanTilt.X, st.Position.PanTilt.Y
			out.PanTiltSpace = st.Position.PanTilt.Space
		}
		if st.Position.Zoom != nil {
			out.Zoom = st.Position.Zoom.X
			out.ZoomSpace = st.Position.Zoom.Space
		}
	}
	if st.MoveStatus != nil {
		out.MovePanTilt, out.MoveZoom = st.MoveStatus.PanTilt, st.MoveStatus.Zoom
	}
	if !st.UTCTime.IsZero() {
		out.UTCTime = st.UTCTime.Format(time.RFC3339)
	}
	return out, nil
}

func (c *client) AbsoluteMove(ctx context.Context, profileToken string, position onvifapp.PTZVector, speed float64) error {
	return c.c.AbsoluteMove(ctx, profileToken, toLibVector(position), speedVector(speed))
}

func (c *client) RelativeMove(ctx context.Context, profileToken string, translation onvifapp.PTZVector, speed float64) error {
	return c.c.RelativeMove(ctx, profileToken, toLibVector(translation), speedVector(speed))
}

func (c *client) GetPresetTours(ctx context.Context, profileToken string) ([]onvifapp.PresetTour, error) {
	tours, err := c.c.GetPresetTours(ctx, profileToken)
	if err != nil {
		return nil, err
	}
	out := make([]onvifapp.PresetTour, 0, len(tours))
	for _, t := range tours {
		if t == nil {
			continue
		}
		out = append(out, toAppTour(*t))
	}
	return out, nil
}

func (c *client) CreatePresetTour(ctx context.Context, profileToken string) (string, error) {
	return c.c.CreatePresetTour(ctx, profileToken)
}

func (c *client) ModifyPresetTour(ctx context.Context, profileToken string, tour onvifapp.PresetTour) error {
	return c.c.ModifyPresetTour(ctx, profileToken, toLibTour(tour))
}

func (c *client) OperatePresetTour(ctx context.Context, profileToken, tourToken, operation string) error {
	return c.c.OperatePresetTour(ctx, profileToken, tourToken, operation)
}

func (c *client) RemovePresetTour(ctx context.Context, profileToken, tourToken string) error {
	return c.c.RemovePresetTour(ctx, profileToken, tourToken)
}

// toLibVector 只下发请求中给出的轴（nil 表示该轴保持不动）。
func toLibVector(v onvifapp.PTZVector) *onviflib.PTZVector {
	out := &onviflib.PTZVector{}
	if v.Pan != nil || v.Tilt != nil {
		var x, y float64
		if v.Pan != nil {
			x = *v.Pan
		}
		if v.Tilt != nil {
			y = *v.Tilt
		}
		out.PanTilt = &onviflib.Vector2D{X: x, Y: y}
	}
	if v.Zoom != nil {
		out.Zoom = &onviflib.Vector1D{X: *v.Zoom}
	}
	return out
}

// speedVector 归一化速度 0~1 → PTZSpeed；0 表示不指定（设备默认）。
func speedVector(ratio float64) *onviflib.PTZSpeed {
	if ratio <= 0 {
		return nil
	}
	if ratio > 1 {
		ratio = 1
	}
	return &onviflib.PTZSpeed{
		PanTilt: &onviflib.Vector2D{X: ratio, Y: ratio},
		Zoom:    &onviflib.Vector1D{X: ratio},
	}
}

func toAppTour(t onviflib.PresetTour) onvifapp.PresetTour {
	out := onvifapp.PresetTour{Token: t.Token, Name: t.Name, State: t.State}
	for _, s := range t.Spots {
		spot := onvifapp.PresetTourSpot{PresetToken: s.PresetToken}
		spot.StaySec = int(math.Round(s.StayTime.Seconds()))
		if s.Speed != nil {
			var ratio float64
			if s.Speed.PanTilt != nil {
				ratio = math.Max(math.Abs(s.Speed.PanTilt.X), math.Abs(s.Speed.PanTilt.Y))
			}
			if ratio == 0 && s.Speed.Zoom != nil {
				ratio = math.Abs(s.Speed.Zoom.X)
			}
			spot.Speed = int(math.Round(ratio * 10))
			if spot.Speed > 10 {
				spot.Speed = 10
			}
		}
		out.Spots = append(out.Spots, spot)
	}
	return out
}

func toLibTour(t onvifapp.PresetTour) *onviflib.PresetTour {
	out := &onviflib.PresetTour{Token: t.Token, Name: t.Name, Direction: "Forward"}
	for _, s := range t.Spots {
		spot := onviflib.PresetTourSpot{
			PresetToken: s.PresetToken,
			StayTime:    time.Duration(s.StaySec) * time.Second,
		}
		if s.Speed > 0 {
			ratio := float64(s.Speed) / 10
			if ratio > 1 {
				ratio = 1
			}
			spot.Speed = &onviflib.PTZSpeed{
				PanTilt: &onviflib.Vector2D{X: ratio, Y: ratio},
				Zoom:    &onviflib.Vector1D{X: ratio},
			}
		}
		out.Spots = append(out.Spots, spot)
	}
	return out
}
