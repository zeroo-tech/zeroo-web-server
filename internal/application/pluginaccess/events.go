//go:build plugaccess

package pluginaccess

import (
	"context"
	"encoding/json"
	"log"
	"strings"

	"zweb-server/internal/application/eventingest"
	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/event"
)

// EventHandler 插件 MQTT 事件入口：解析 zws.event.v1 信封，解析设备/通道后
// 交给统一事件入库（eventingest.Service）完成字典归一与报警投影。
type EventHandler struct {
	devices  device.Repository
	channels channel.Repository
	ingest   *eventingest.Service
}

func NewEventHandler(devices device.Repository, channels channel.Repository, ingest *eventingest.Service) *EventHandler {
	return &EventHandler{devices: devices, channels: channels, ingest: ingest}
}

// envelope 插件上报的 zws.event.v1 事件信封。
type envelope struct {
	Schema              string          `json:"schema"`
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

// HandleMessage 处理一条插件事件消息（MQTT 回调）。
func (h *EventHandler) HandleMessage(topic string, payload []byte) {
	var env envelope
	if err := json.Unmarshal(payload, &env); err != nil {
		log.Printf("[eventingest] 解析事件失败 topic=%s: %v", topic, err)
		return
	}
	if strings.TrimSpace(env.DeviceInternalCode) == "" || strings.TrimSpace(env.EventType) == "" {
		log.Printf("[eventingest] 丢弃非法事件（缺 deviceInternalCode/eventType） topic=%s", topic)
		return
	}
	dev, err := h.devices.GetDeviceByInternalCode(env.DeviceInternalCode)
	if err != nil {
		log.Printf("[eventingest] 查设备失败 code=%s: %v", env.DeviceInternalCode, err)
		return
	}
	if dev == nil {
		log.Printf("[eventingest] 未知设备 code=%s，丢弃事件 topic=%s", env.DeviceInternalCode, topic)
		return
	}

	var channelID *int64
	channelInternal := strings.TrimSpace(env.ChannelInternalCode)
	if ch := h.resolveChannel(dev.ID, env.ChannelID, channelInternal); ch != nil {
		channelID = &ch.ID
		if channelInternal == "" {
			channelInternal = ch.InternalCode
		}
	}

	in := event.IngestInput{
		DeviceID:            dev.ID,
		ChannelID:           channelID,
		DeviceInternalCode:  dev.InternalCode,
		ChannelInternalCode: channelInternal,
		EventType:           strings.TrimSpace(env.EventType),
		Severity:            strings.TrimSpace(env.Severity),
		OccurredAt:          env.OccurredAt,
		ReceivedAt:          env.ReceivedAt,
		ImageURL:            eventImageValue(env.Image),
		Source:              event.SourcePlugin,
	}
	if len(env.Raw) > 0 {
		in.RawJSON = string(env.Raw)
	}
	if len(env.BBox) > 0 {
		in.BBoxJSON = string(env.BBox)
	}
	if _, _, err := h.ingest.Ingest(context.Background(), in); err != nil {
		log.Printf("[eventingest] 写事件失败 device=%s type=%s: %v", env.DeviceInternalCode, in.EventType, err)
	}
}

// resolveChannel 先按通道内码，再按协议侧标识（external_key）匹配通道。
func (h *EventHandler) resolveChannel(deviceID int64, externalKey, internalCode string) *channel.Channel {
	if strings.TrimSpace(internalCode) != "" {
		if ch, err := h.channels.GetChannelByInternalCode(internalCode); err == nil && ch != nil {
			return ch
		}
	}
	if strings.TrimSpace(externalKey) != "" {
		if ch, err := h.channels.GetChannelByExternalKey(deviceID, externalKey); err == nil && ch != nil {
			return ch
		}
	}
	return nil
}

// eventImageValue 事件图片只存对象 key（稳定值），查询时再生成访问地址；
// 没有 key 时才兜底用上报的原样 url。
func eventImageValue(img *envelopeImage) string {
	if img == nil {
		return ""
	}
	if k := strings.TrimSpace(img.Key); k != "" {
		return k
	}
	return strings.TrimSpace(img.URL)
}
