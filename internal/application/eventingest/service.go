// Package eventingest 统一事件入库：各协议（GB28181 / ONVIF / 插件 MQTT）只把上报
// 归一成 event.IngestInput，由本服务统一做「事件类型字典归一 → 投影报警 → 事件与报警
// 同事务落库」。事件类型与严重级别、是否投影报警均以 zws_event_type 字典为 SSOT。
package eventingest

import (
	"context"
	"strings"
	"sync"
	"time"

	"zweb-server/internal/domain/event"
)

const timeLayout = "2006-01-02 15:04:05"

// eventTypeCacheTTL 事件类型字典进程内缓存时长：事件入库是热路径，
// 每条事件原本要查两次字典（归一 + 投影）；字典变更频率低，60s 刷新足够。
const eventTypeCacheTTL = 60 * time.Second

// Service 事件入库服务。
type Service struct {
	events event.Repository

	typeMu  sync.Mutex
	types   map[string]*event.Type // code → 类型（全量字典缓存）
	typesAt time.Time
}

func NewService(events event.Repository) *Service {
	return &Service{events: events}
}

// Ingest 统一入库：字典归一时间类型与级别（未注册码归一为 other），
// alarm_eligible 的事件同时投影一条报警；事件与报警在同一事务写入，
// 重复事件（自然键去重，如 MQTT QoS1 重投、GB 报警重发）直接返回 duplicated=true。
func (s *Service) Ingest(ctx context.Context, in event.IngestInput) (int64, bool, error) {
	now := time.Now()
	occurred := in.OccurredAt
	if occurred == 0 {
		occurred = now.UnixMilli()
	}
	received := in.ReceivedAt
	if received == 0 {
		received = now.UnixMilli()
	}
	// 类型以字典为 SSOT：未注册码统一落 other（原始码在 raw_json 里可查）；
	// 级别取字典定义，上报值仅作字典缺失时的兜底。
	eventType := strings.TrimSpace(in.EventType)
	severity := strings.TrimSpace(in.Severity)
	t := s.eventType(eventType)
	if t != nil {
		if strings.TrimSpace(t.Severity) != "" {
			severity = t.Severity
		}
	} else {
		eventType = event.TypeOther
	}
	if severity == "" {
		severity = event.SeverityWarning
	}

	createTime := now.Format(timeLayout)
	e := &event.Event{
		DeviceID:            in.DeviceID,
		ChannelID:           in.ChannelID,
		EventType:           eventType,
		Severity:            severity,
		Status:              event.EventNew,
		OccurredAt:          occurred,
		ReceivedAt:          received,
		DeviceInternalCode:  in.DeviceInternalCode,
		ChannelInternalCode: in.ChannelInternalCode,
		BBoxJSON:            in.BBoxJSON,
		ImageURL:            in.ImageURL,
		RawJSON:             in.RawJSON,
		Source:              in.Source,
		CreateTime:          createTime,
	}
	var alarm *event.Alarm
	if t != nil && t.AlarmEligible {
		alarm = &event.Alarm{
			DeviceID:            in.DeviceID,
			ChannelID:           in.ChannelID,
			AlarmCode:           eventType,
			Severity:            severity,
			AlarmTime:           occurred,
			DeviceInternalCode:  in.DeviceInternalCode,
			ChannelInternalCode: in.ChannelInternalCode,
			Longitude:           in.Longitude,
			Latitude:            in.Latitude,
			BBoxJSON:            in.BBoxJSON,
			Status:              event.AlarmUnhandled,
			CreateTime:          createTime,
		}
	}
	return s.events.SaveEventWithAlarm(e, alarm)
}

// eventType 取事件类型（进程内缓存，TTL 见 eventTypeCacheTTL）；
// 未注册或读取失败返回 nil，调用方按「未注册码」处理。
func (s *Service) eventType(code string) *event.Type {
	s.typeMu.Lock()
	if s.types != nil && time.Since(s.typesAt) <= eventTypeCacheTTL {
		t := s.types[code]
		s.typeMu.Unlock()
		return t
	}
	s.typeMu.Unlock()

	list, err := s.events.ListEventTypes()
	if err != nil {
		// 字典读取失败：退回单条查询（不缓存，避免把空字典固化一整个 TTL）。
		t, _ := s.events.GetEventType(code)
		return t
	}
	m := make(map[string]*event.Type, len(list))
	for _, t := range list {
		if t != nil {
			m[t.Code] = t
		}
	}
	s.typeMu.Lock()
	s.types, s.typesAt = m, time.Now()
	t := m[code]
	s.typeMu.Unlock()
	return t
}
