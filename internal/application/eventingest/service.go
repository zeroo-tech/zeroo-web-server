//go:build plugaccess

// Package eventingest 插件事件入库：解析 zws.event.v1 信封，按设备/通道内码落地
// zws_event（source=plugin）并投影 alarm_eligible 事件到 zws_alarm。切片 H。
package eventingest

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"sync"
	"time"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/event"
	"zweb-server/internal/domain/port"
)

const timeLayout = "2006-01-02 15:04:05"

// eventTypeCacheTTL 事件类型字典进程内缓存时长：事件入库是热路径，
// 每条事件原本要查两次字典（归一 + 投影）；字典变更频率低，60s 刷新足够。
const eventTypeCacheTTL = 60 * time.Second

// Service 事件入库服务。
type Service struct {
	devices  device.Repository
	channels channel.Repository
	events   event.Repository
	store    port.ObjectStore

	typeMu  sync.Mutex
	types   map[string]*event.Type // code → 类型（全量字典缓存）
	typesAt time.Time
}

func NewService(devices device.Repository, channels channel.Repository, events event.Repository, store port.ObjectStore) *Service {
	return &Service{devices: devices, channels: channels, events: events, store: store}
}

// envelope 插件上报的 zws.event.v1 事件信封。
type envelope struct {
	Schema              string          `json:"schema"`
	EventID             string          `json:"eventId"`
	DeviceInternalCode  string          `json:"deviceInternalCode"`
	DeviceUid           string          `json:"deviceUid"`
	ChannelID           string          `json:"channelId"`
	ChannelInternalCode string          `json:"channelInternalCode"`
	EventType           string          `json:"eventType"`
	Severity            string          `json:"severity"`
	OccurredAt          int64           `json:"occurredAt"`
	ReceivedAt          int64           `json:"receivedAt"`
	Image               *envelopeImage  `json:"image"`
	BBox                json.RawMessage `json:"bbox"`
	Raw                 json.RawMessage `json:"raw"`
}

type envelopeImage struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

// HandleMessage 处理一条事件消息（MQTT 回调）。
func (s *Service) HandleMessage(topic string, payload []byte) {
	var env envelope
	if err := json.Unmarshal(payload, &env); err != nil {
		log.Printf("[eventingest] 解析事件失败 topic=%s: %v", topic, err)
		return
	}
	if strings.TrimSpace(env.EventID) == "" || strings.TrimSpace(env.DeviceInternalCode) == "" || strings.TrimSpace(env.EventType) == "" {
		log.Printf("[eventingest] 丢弃非法事件（缺 eventId/deviceInternalCode/eventType） topic=%s", topic)
		return
	}
	dev, err := s.devices.GetDeviceByInternalCode(env.DeviceInternalCode)
	if err != nil {
		log.Printf("[eventingest] 查设备失败 code=%s: %v", env.DeviceInternalCode, err)
		return
	}
	if dev == nil {
		log.Printf("[eventingest] 未知设备 code=%s，丢弃事件 %s", env.DeviceInternalCode, env.EventID)
		return
	}

	now := time.Now().UnixMilli()
	occurred := env.OccurredAt
	if occurred == 0 {
		occurred = now
	}
	received := env.ReceivedAt
	if received == 0 {
		received = now
	}
	// 类型以字典为 SSOT：未注册码统一落 other（原始码在 raw_json 里可查）；
	// 级别取字典定义，插件上报值仅作字典缺失时的兜底。
	eventType := strings.TrimSpace(env.EventType)
	severity := strings.TrimSpace(env.Severity)
	et := s.eventType(eventType)
	if et != nil {
		if strings.TrimSpace(et.Severity) != "" {
			severity = et.Severity
		}
	} else {
		eventType = event.TypeOther
	}
	if severity == "" {
		severity = event.SeverityWarning
	}

	var channelID *int64
	channelInternal := strings.TrimSpace(env.ChannelInternalCode)
	if ch := s.resolveChannel(dev.ID, env.ChannelID, channelInternal); ch != nil {
		channelID = &ch.ID
		if channelInternal == "" {
			channelInternal = ch.InternalCode
		}
	}

	rawJSON := ""
	if len(env.Raw) > 0 {
		rawJSON = string(env.Raw)
	}
	bboxJSON := ""
	if len(env.BBox) > 0 {
		bboxJSON = string(env.BBox)
	}

	e := &event.Event{
		EventID:             env.EventID,
		DeviceID:            dev.ID,
		ChannelID:           channelID,
		EventType:           eventType,
		Severity:            severity,
		Status:              event.EventNew,
		OccurredAt:          occurred,
		ReceivedAt:          received,
		DeviceInternalCode:  dev.InternalCode,
		ChannelInternalCode: channelInternal,
		BBoxJSON:            bboxJSON,
		ImageURL:            s.imageURL(env.Image),
		RawJSON:             rawJSON,
		Source:              event.SourcePlugin,
		CreateTime:          time.Now().Format(timeLayout),
	}
	if err := s.events.SaveEvent(e); err != nil {
		log.Printf("[eventingest] 写事件失败 %s: %v", env.EventID, err)
		return
	}
	s.projectAlarm(e, dev, channelID, channelInternal)
}

// projectAlarm 若事件类型 alarm_eligible 则投影一条报警。
func (s *Service) projectAlarm(e *event.Event, dev *device.Device, channelID *int64, channelInternal string) {
	t := s.eventType(e.EventType)
	if t == nil || !t.AlarmEligible {
		return
	}
	a := &event.Alarm{
		EventID:             e.EventID,
		DeviceID:            dev.ID,
		ChannelID:           channelID,
		AlarmCode:           e.EventType,
		Severity:            e.Severity,
		AlarmTime:           e.OccurredAt,
		DeviceInternalCode:  dev.InternalCode,
		ChannelInternalCode: channelInternal,
		BBoxJSON:            e.BBoxJSON,
		Status:              event.AlarmUnhandled,
		CreateTime:          time.Now().Format(timeLayout),
	}
	if err := s.events.SaveAlarm(a); err != nil {
		log.Printf("[eventingest] 写报警失败 %s: %v", e.EventID, err)
	}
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

// resolveChannel 先按通道内码，再按协议侧标识（external_key）匹配通道。
func (s *Service) resolveChannel(deviceID int64, externalKey, internalCode string) *channel.Channel {
	if strings.TrimSpace(internalCode) != "" {
		if ch, err := s.channels.GetChannelByInternalCode(internalCode); err == nil && ch != nil {
			return ch
		}
	}
	if strings.TrimSpace(externalKey) != "" {
		if ch, err := s.channels.GetChannelByExternalKey(deviceID, externalKey); err == nil && ch != nil {
			return ch
		}
	}
	return nil
}

// imageURL 事件图片直链：优先上报 url，否则按对象存储 key 生成。
func (s *Service) imageURL(img *envelopeImage) string {
	if img == nil {
		return ""
	}
	if strings.TrimSpace(img.URL) != "" {
		return strings.TrimSpace(img.URL)
	}
	if s.store != nil && s.store.Enabled() && strings.TrimSpace(img.Key) != "" {
		if u, err := s.store.PresignGet(context.Background(), img.Key, 24*time.Hour); err == nil && u != "" {
			return u
		}
		return s.store.PublicURL(img.Key)
	}
	return ""
}
