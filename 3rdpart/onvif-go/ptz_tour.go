package onvif

import (
	"context"
	"encoding/xml"
	"fmt"
	"math"
	"strings"
	"time"
)

// ONVIF PTZ Preset Tour（预置位巡游）：GetPresetTours / GetPresetTour /
// CreatePresetTour / ModifyPresetTour / OperatePresetTour / RemovePresetTour。
// 规范：ver20 PTZ Service（5.8 节）、ver10 schema tt:PresetTour。

// PresetTour 一条预置位巡游。
type PresetTour struct {
	Token     string
	Name      string
	State     string // Idle / Touring / Paused
	AutoStart bool
	Direction string // Forward / Backward
	Spots     []PresetTourSpot
}

// PresetTourSpot 巡游点：停靠某个预置位，可指定停留时间与移动速度。
type PresetTourSpot struct {
	PresetToken string
	StayTime    time.Duration
	Speed       *PTZSpeed
}

type presetTourXML struct {
	Token  string  `xml:"token,attr,omitempty"`
	Name   *string `xml:"tt:Name,omitempty"`
	Status struct {
		State string `xml:"tt:State"`
	} `xml:"tt:Status"`
	AutoStart         bool `xml:"tt:AutoStart"`
	StartingCondition struct {
		Direction string `xml:"tt:Direction,omitempty"`
	} `xml:"tt:StartingCondition"`
	Spots []presetTourSpotXML `xml:"tt:TourSpot,omitempty"`
}

type presetTourSpotXML struct {
	PresetDetail struct {
		PresetToken string `xml:"tt:PresetToken"`
	} `xml:"tt:PresetDetail"`
	Speed    *ptzSpeedXML `xml:"tt:Speed,omitempty"`
	StayTime string       `xml:"tt:StayTime,omitempty"`
}

// presetTourRespXML 响应体（本地名匹配，忽略命名空间前缀）。
type presetTourRespXML struct {
	Token  string `xml:"token,attr"`
	Name   string `xml:"Name"`
	Status struct {
		State string `xml:"State"`
	} `xml:"Status"`
	AutoStart         bool `xml:"AutoStart"`
	StartingCondition struct {
		Direction string `xml:"Direction"`
	} `xml:"StartingCondition"`
	Spots []struct {
		PresetDetail struct {
			PresetToken string `xml:"PresetToken"`
		} `xml:"PresetDetail"`
		Speed *struct {
			PanTilt *struct {
				X     float64 `xml:"x,attr"`
				Y     float64 `xml:"y,attr"`
				Space string  `xml:"space,attr"`
			} `xml:"PanTilt"`
			Zoom *struct {
				X     float64 `xml:"x,attr"`
				Space string  `xml:"space,attr"`
			} `xml:"Zoom"`
		} `xml:"Speed"`
		StayTime string `xml:"StayTime"`
	} `xml:"TourSpot"`
}

func (t *PresetTour) toXML() presetTourXML {
	doc := presetTourXML{Token: t.Token, AutoStart: t.AutoStart}
	if t.Name != "" {
		name := t.Name
		doc.Name = &name
	}
	doc.Status.State = t.State
	if doc.Status.State == "" {
		doc.Status.State = "Idle"
	}
	doc.StartingCondition.Direction = t.Direction
	for _, s := range t.Spots {
		spot := presetTourSpotXML{}
		spot.PresetDetail.PresetToken = s.PresetToken
		spot.Speed = convertToPTZSpeedXML(s.Speed)
		if s.StayTime > 0 {
			spot.StayTime = formatXSDuration(s.StayTime)
		}
		doc.Spots = append(doc.Spots, spot)
	}
	return doc
}

func presetTourFromXML(r presetTourRespXML) PresetTour {
	t := PresetTour{
		Token: r.Token, AutoStart: r.AutoStart,
		State: r.Status.State, Direction: r.StartingCondition.Direction,
		Name: r.Name,
	}
	for _, s := range r.Spots {
		spot := PresetTourSpot{PresetToken: s.PresetDetail.PresetToken}
		if d, ok := parseXSDuration(s.StayTime); ok {
			spot.StayTime = d
		}
		if s.Speed != nil {
			spot.Speed = &PTZSpeed{}
			if s.Speed.PanTilt != nil {
				spot.Speed.PanTilt = &Vector2D{X: s.Speed.PanTilt.X, Y: s.Speed.PanTilt.Y, Space: s.Speed.PanTilt.Space}
			}
			if s.Speed.Zoom != nil {
				spot.Speed.Zoom = &Vector1D{X: s.Speed.Zoom.X, Space: s.Speed.Zoom.Space}
			}
		}
		t.Spots = append(t.Spots, spot)
	}
	return t
}

// GetPresetTours 列出媒体 profile 下所有预置位巡游。
func (c *Client) GetPresetTours(ctx context.Context, profileToken string) ([]*PresetTour, error) {
	endpoint := c.ptzEndpoint
	if endpoint == "" {
		return nil, ErrServiceNotSupported
	}
	type reqXML struct {
		XMLName      xml.Name `xml:"tptz:GetPresetTours"`
		Xmlns        string   `xml:"xmlns:tptz,attr"`
		ProfileToken string   `xml:"tptz:ProfileToken"`
	}
	type respXML struct {
		XMLName xml.Name            `xml:"GetPresetToursResponse"`
		Tours   []presetTourRespXML `xml:"PresetTour"`
	}
	req := reqXML{Xmlns: ptzNamespace, ProfileToken: profileToken}
	var resp respXML
	if err := c.soapCall(ctx, endpoint, req, &resp); err != nil {
		return nil, fmt.Errorf("GetPresetTours failed: %w", err)
	}
	out := make([]*PresetTour, 0, len(resp.Tours))
	for i := range resp.Tours {
		t := presetTourFromXML(resp.Tours[i])
		out = append(out, &t)
	}
	return out, nil
}

// GetPresetTour 读取一条预置位巡游。
func (c *Client) GetPresetTour(ctx context.Context, profileToken, tourToken string) (*PresetTour, error) {
	endpoint := c.ptzEndpoint
	if endpoint == "" {
		return nil, ErrServiceNotSupported
	}
	type reqXML struct {
		XMLName      xml.Name `xml:"tptz:GetPresetTour"`
		Xmlns        string   `xml:"xmlns:tptz,attr"`
		ProfileToken string   `xml:"tptz:ProfileToken"`
		Token        string   `xml:"tptz:PresetTourToken"`
	}
	type respXML struct {
		XMLName xml.Name          `xml:"GetPresetTourResponse"`
		Tour    presetTourRespXML `xml:"PresetTour"`
	}
	req := reqXML{Xmlns: ptzNamespace, ProfileToken: profileToken, Token: tourToken}
	var resp respXML
	if err := c.soapCall(ctx, endpoint, req, &resp); err != nil {
		return nil, fmt.Errorf("GetPresetTour failed: %w", err)
	}
	t := presetTourFromXML(resp.Tour)
	return &t, nil
}

// CreatePresetTour 新建空巡游，返回设备分配的 token。
func (c *Client) CreatePresetTour(ctx context.Context, profileToken string) (string, error) {
	endpoint := c.ptzEndpoint
	if endpoint == "" {
		return "", ErrServiceNotSupported
	}
	type reqXML struct {
		XMLName      xml.Name `xml:"tptz:CreatePresetTour"`
		Xmlns        string   `xml:"xmlns:tptz,attr"`
		ProfileToken string   `xml:"tptz:ProfileToken"`
	}
	type respXML struct {
		XMLName xml.Name `xml:"CreatePresetTourResponse"`
		Token   string   `xml:"PresetTourToken"`
	}
	req := reqXML{Xmlns: ptzNamespace, ProfileToken: profileToken}
	var resp respXML
	if err := c.soapCall(ctx, endpoint, req, &resp); err != nil {
		return "", fmt.Errorf("CreatePresetTour failed: %w", err)
	}
	if strings.TrimSpace(resp.Token) == "" {
		return "", fmt.Errorf("CreatePresetTour returned empty token")
	}
	return resp.Token, nil
}

// ModifyPresetTour 覆盖更新一条巡游（新增/删除巡游点都以此方式提交完整巡游）。
func (c *Client) ModifyPresetTour(ctx context.Context, profileToken string, tour *PresetTour) error {
	endpoint := c.ptzEndpoint
	if endpoint == "" {
		return ErrServiceNotSupported
	}
	if tour == nil {
		return fmt.Errorf("tour is nil")
	}
	type reqXML struct {
		XMLName      xml.Name      `xml:"tptz:ModifyPresetTour"`
		Xmlns        string        `xml:"xmlns:tptz,attr"`
		XmlnsTT      string        `xml:"xmlns:tt,attr"`
		ProfileToken string        `xml:"tptz:ProfileToken"`
		Tour         presetTourXML `xml:"tptz:PresetTour"`
	}
	req := reqXML{
		Xmlns: ptzNamespace, XmlnsTT: "http://www.onvif.org/ver10/schema",
		ProfileToken: profileToken, Tour: tour.toXML(),
	}
	if err := c.soapCall(ctx, endpoint, req, nil); err != nil {
		return fmt.Errorf("ModifyPresetTour failed: %w", err)
	}
	return nil
}

// OperatePresetTour 启动/停止/暂停巡游（operation: Start / Stop / Pause）。
func (c *Client) OperatePresetTour(ctx context.Context, profileToken, tourToken, operation string) error {
	endpoint := c.ptzEndpoint
	if endpoint == "" {
		return ErrServiceNotSupported
	}
	type reqXML struct {
		XMLName      xml.Name `xml:"tptz:OperatePresetTour"`
		Xmlns        string   `xml:"xmlns:tptz,attr"`
		ProfileToken string   `xml:"tptz:ProfileToken"`
		Token        string   `xml:"tptz:PresetTourToken"`
		Operation    string   `xml:"tptz:Operation"`
	}
	req := reqXML{Xmlns: ptzNamespace, ProfileToken: profileToken, Token: tourToken, Operation: operation}
	if err := c.soapCall(ctx, endpoint, req, nil); err != nil {
		return fmt.Errorf("OperatePresetTour failed: %w", err)
	}
	return nil
}

// RemovePresetTour 删除一条巡游。
func (c *Client) RemovePresetTour(ctx context.Context, profileToken, tourToken string) error {
	endpoint := c.ptzEndpoint
	if endpoint == "" {
		return ErrServiceNotSupported
	}
	type reqXML struct {
		XMLName      xml.Name `xml:"tptz:RemovePresetTour"`
		Xmlns        string   `xml:"xmlns:tptz,attr"`
		ProfileToken string   `xml:"tptz:ProfileToken"`
		Token        string   `xml:"tptz:PresetTourToken"`
	}
	req := reqXML{Xmlns: ptzNamespace, ProfileToken: profileToken, Token: tourToken}
	if err := c.soapCall(ctx, endpoint, req, nil); err != nil {
		return fmt.Errorf("RemovePresetTour failed: %w", err)
	}
	return nil
}

// formatXSDuration time.Duration → xs:duration（秒级）。
func formatXSDuration(d time.Duration) string {
	sec := int(math.Round(d.Seconds()))
	if sec <= 0 {
		return ""
	}
	return fmt.Sprintf("PT%dS", sec)
}

// parseXSDuration 解析 xs:duration 的常见秒/分/时形式（PT10S / PT1M30S / PT1H）。
func parseXSDuration(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if !strings.HasPrefix(s, "P") {
		if d, err := time.ParseDuration(s); err == nil {
			return d, true
		}
		return 0, false
	}
	rest := strings.TrimPrefix(s, "P")
	if i := strings.IndexAny(rest, "T"); i >= 0 {
		rest = rest[i+1:]
	}
	var total time.Duration
	num := ""
	matched := false
	for _, r := range rest {
		if r >= '0' && r <= '9' || r == '.' {
			num += string(r)
			continue
		}
		if num == "" {
			return 0, false
		}
		var v float64
		if _, err := fmt.Sscanf(num, "%f", &v); err != nil {
			return 0, false
		}
		num = ""
		switch r {
		case 'H':
			total += time.Duration(v * float64(time.Hour))
		case 'M':
			total += time.Duration(v * float64(time.Minute))
		case 'S':
			total += time.Duration(v * float64(time.Second))
		default:
			return 0, false
		}
		matched = true
	}
	return total, matched
}
