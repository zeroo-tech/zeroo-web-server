package manscdp

import (
	"encoding/xml"
	"strconv"
	"strings"
)

// This file parses the query responses that carry nested structures
// (ConfigDownload, and the 2022 query family). encoding/xml is used instead of
// the tag scanner because these payloads nest lists inside items.

type basicParamXML struct {
	Result     string `xml:"Result"`
	BasicParam struct {
		Name               string `xml:"Name"`
		Expiration         string `xml:"Expiration"`
		HeartBeatInterval  string `xml:"HeartBeatInterval"`
		HeartBeatCount     string `xml:"HeartBeatCount"`
		PositionCapability string `xml:"PositionCapability"`
		Longitude          string `xml:"Longitude"`
		Latitude           string `xml:"Latitude"`
	} `xml:"BasicParam"`
}

func parseBasicParam(body []byte) *BasicParam {
	var doc basicParamXML
	if err := xml.Unmarshal(body, &doc); err != nil {
		return &BasicParam{Result: ExtractTag(body, "Result")}
	}
	return &BasicParam{
		Result:             valueOr(doc.Result, ExtractTag(body, "Result")),
		Name:               doc.BasicParam.Name,
		Expiration:         doc.BasicParam.Expiration,
		HeartBeatInterval:  doc.BasicParam.HeartBeatInterval,
		HeartBeatCount:     doc.BasicParam.HeartBeatCount,
		PositionCapability: doc.BasicParam.PositionCapability,
		Longitude:          doc.BasicParam.Longitude,
		Latitude:           doc.BasicParam.Latitude,
	}
}

type homePositionXML struct {
	Result       string `xml:"Result"`
	HomePosition struct {
		Enabled     int `xml:"Enabled"`
		ResetTime   int `xml:"ResetTime"`
		PresetIndex int `xml:"PresetIndex"`
	} `xml:"HomePosition"`
}

func parseHomePosition(body []byte) *HomePosition {
	var doc homePositionXML
	_ = xml.Unmarshal(body, &doc)
	hp := &HomePosition{
		Result:      valueOr(doc.Result, ExtractTag(body, "Result")),
		Enabled:     doc.HomePosition.Enabled,
		ResetTime:   doc.HomePosition.ResetTime,
		PresetIndex: doc.HomePosition.PresetIndex,
	}
	if hp.Enabled == 0 {
		hp.Enabled = intTag(body, "Enabled")
	}
	if hp.ResetTime == 0 {
		hp.ResetTime = intTag(body, "ResetTime")
	}
	if hp.PresetIndex == 0 {
		hp.PresetIndex = intTag(body, "PresetIndex")
	}
	return hp
}

// cruisePointXML 巡航点：兼容规范 CruisePoint/PresetIndex 与厂商 Item/PresetID 写法。
type cruisePointXML struct {
	PointID     int    `xml:"PointID"`
	PresetIndex int    `xml:"PresetIndex"`
	PresetID    int    `xml:"PresetID"`
	Name        string `xml:"Name"`
	StayTime    int    `xml:"StayTime"`
	Speed       int    `xml:"Speed"`
}

func (p cruisePointXML) toCruisePoint() CruisePoint {
	preset := p.PresetIndex
	if preset == 0 {
		preset = p.PresetID
	}
	return CruisePoint{
		PointID: p.PointID, PresetID: preset, Name: p.Name, StayTime: p.StayTime, Speed: p.Speed,
	}
}

// cruiseTrackXML 巡航轨迹：兼容规范 CruiseTrack 与厂商 Item 写法。
type cruiseTrackXML struct {
	Number  int              `xml:"Number"`
	Name    string           `xml:"Name"`
	Points  []cruisePointXML `xml:"CruisePointList>CruisePoint"`
	PointsX []cruisePointXML `xml:"CruisePointList>Item"`
}

func (t cruiseTrackXML) allPoints() []cruisePointXML {
	return append(append([]cruisePointXML{}, t.Points...), t.PointsX...)
}

type cruiseTrackListXML struct {
	Result string `xml:"Result"`
	SumNum int    `xml:"SumNum"`
	// Num 是 CruiseTrackList 的属性；<Num> 元素形式兼容旧实现。
	Num  int `xml:"Num"`
	List struct {
		Num     int              `xml:"Num,attr"`
		Tracks  []cruiseTrackXML `xml:"CruiseTrack"`
		TracksX []cruiseTrackXML `xml:"Item"`
	} `xml:"CruiseTrackList"`
}

func parseCruiseTrackList(body []byte) *CruiseTrackList {
	var doc cruiseTrackListXML
	_ = xml.Unmarshal(body, &doc)
	tracks := append([]cruiseTrackXML{}, doc.List.Tracks...)
	tracks = append(tracks, doc.List.TracksX...)
	out := &CruiseTrackList{Result: valueOr(doc.Result, ExtractTag(body, "Result")), Num: doc.SumNum}
	if out.Num == 0 {
		out.Num = doc.List.Num
	}
	if out.Num == 0 {
		out.Num = doc.Num
	}
	for _, t := range tracks {
		track := CruiseTrack{Number: t.Number, Name: t.Name}
		for _, p := range t.allPoints() {
			track.Points = append(track.Points, p.toCruisePoint())
		}
		out.Tracks = append(out.Tracks, track)
	}
	if out.Num == 0 {
		out.Num = len(out.Tracks)
	}
	return out
}

type cruiseTrackXMLResp struct {
	Result  string           `xml:"Result"`
	SumNum  int              `xml:"SumNum"`
	Number  int              `xml:"Number"`
	Name    string           `xml:"Name"`
	Points  []cruisePointXML `xml:"CruisePointList>CruisePoint"`
	PointsX []cruisePointXML `xml:"CruisePointList>Item"`
	Wrapped struct {
		Number  int              `xml:"Number"`
		Name    string           `xml:"Name"`
		Points  []cruisePointXML `xml:"CruisePointList>CruisePoint"`
		PointsX []cruisePointXML `xml:"CruisePointList>Item"`
	} `xml:"CruiseTrack"`
}

func parseCruiseTrack(body []byte) *CruiseTrack {
	var doc cruiseTrackXMLResp
	_ = xml.Unmarshal(body, &doc)
	track := &CruiseTrack{Number: doc.Number, Name: doc.Name}
	points := append(append([]cruisePointXML{}, doc.Points...), doc.PointsX...)
	// 规范/部分设备把轨迹包在 <CruiseTrack> 里。
	if doc.Number == 0 && doc.Name == "" && len(points) == 0 {
		track.Number, track.Name = doc.Wrapped.Number, doc.Wrapped.Name
		points = append(append([]cruisePointXML{}, doc.Wrapped.Points...), doc.Wrapped.PointsX...)
	}
	for _, p := range points {
		track.Points = append(track.Points, p.toCruisePoint())
	}
	return track
}

type ptzPositionXML struct {
	Result      string `xml:"Result"`
	PTZPosition struct {
		Pan  int `xml:"Pan"`
		Tilt int `xml:"Tilt"`
		Zoom int `xml:"Zoom"`
	} `xml:"PTZPosition"`
}

func parsePTZPosition(body []byte) *PTZPosition {
	var doc ptzPositionXML
	_ = xml.Unmarshal(body, &doc)
	pos := &PTZPosition{
		Result: valueOr(doc.Result, ExtractTag(body, "Result")),
		Pan:    doc.PTZPosition.Pan,
		Tilt:   doc.PTZPosition.Tilt,
		Zoom:   doc.PTZPosition.Zoom,
	}
	// 部分实现使用 PanValue/TiltValue/ZoomValue。
	if pos.Pan == 0 {
		pos.Pan = intTag(body, "PanValue")
	}
	if pos.Tilt == 0 {
		pos.Tilt = intTag(body, "TiltValue")
	}
	if pos.Zoom == 0 {
		pos.Zoom = intTag(body, "ZoomValue")
	}
	return pos
}

type sdCardStatusXML struct {
	Result       string `xml:"Result"`
	SDCardStatus struct {
		Status       string `xml:"Status"`
		Type         string `xml:"Type"`
		Capacity     int    `xml:"Capacity"`
		FreeCapacity int    `xml:"FreeCapacity"`
	} `xml:"SDCardStatus"`
}

func parseSDCardStatus(body []byte) *SDCardStatus {
	var doc sdCardStatusXML
	_ = xml.Unmarshal(body, &doc)
	out := &SDCardStatus{
		Result:     valueOr(doc.Result, ExtractTag(body, "Result")),
		Status:     doc.SDCardStatus.Status,
		Type:       doc.SDCardStatus.Type,
		CapacityMB: doc.SDCardStatus.Capacity,
		FreeMB:     doc.SDCardStatus.FreeCapacity,
	}
	if out.Status == "" {
		out.Status = ExtractTag(body, "Status")
	}
	return out
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func intTag(body []byte, tag string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(ExtractTag(body, tag)))
	return v
}
