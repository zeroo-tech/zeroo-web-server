//go:build plugaccess

package port

import (
	"context"
	"encoding/json"
	"strings"
)

// IPCDeviceInfo 插件登录返回的设备信息。
type IPCDeviceInfo struct {
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
	Firmware     string `json:"firmware"`
	SerialNumber string `json:"serialNumber"`
}

// IPCChannel 插件侧的通道信息。
type IPCChannel struct {
	ChannelID string `json:"channelId"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	PTZType   int    `json:"ptzType"`
	HasAudio  bool   `json:"hasAudio"`
}

// IPCPushParams 平台为插件分配的 ZMS RTP 收流参数（transport=rtp_push 时下发）。
type IPCPushParams struct {
	SDPIP   string `json:"sdp_ip"`
	RTPPort int    `json:"rtp_port"`
	Mode    string `json:"mode"` // UDP / TCP
}

// IPCStreamSource 插件返回的流源；transport=rtp_push 时表示插件已向 RTP 口推流，
// transport=rtsp_url 时插件给出 RTSP 地址，由 ZMS 拉流代理接管。
type IPCStreamSource struct {
	Transport string `json:"transport"` // rtp_push | rtsp_url
	RTSPURL   string `json:"rtspUrl"`
}

// IPCRecord 插件返回的一条设备录像片段（时间为 epoch 毫秒）。
type IPCRecord struct {
	Name      string `json:"name"`
	StartMs   int64  `json:"startMs"`
	EndMs     int64  `json:"endMs"`
	SizeBytes int64  `json:"sizeBytes"`
}

// IPCPreset 插件侧的预置位。
type IPCPreset struct {
	ID    string `json:"id"`
	Index int    `json:"index"`
	Name  string `json:"name"`
}

// IPCDownloadTask 插件侧录像下载任务状态。
type IPCDownloadTask struct {
	JobID    string `json:"jobId"`
	State    string `json:"state"` // running | done | failed | stopped
	Progress int    `json:"progress"`
	FilePath string `json:"filePath"`
	Size     int64  `json:"size"`
	Error    string `json:"error"`
}

// IPCClient 与单个插件实例通信的端口（JSON-over-HTTP，经 agent 反代）。
type IPCClient interface {
	Login(ctx context.Context, deviceUID string, params map[string]any) (*IPCDeviceInfo, error)
	Logout(ctx context.Context, deviceUID string) error
	ListChannels(ctx context.Context, deviceUID string) ([]IPCChannel, error)
	// StartLive 请求插件起流：push 非空时插件推 RTP/PS 到 ZMS；否则插件返回 RTSP URL。
	// stream 为码流选择（main/sub），与 ZMS 流名无关。
	StartLive(ctx context.Context, deviceUID, channelID, stream string, push *IPCPushParams) (*IPCStreamSource, error)
	// StopLive 停止插件取流（该通道的所有码流句柄）。
	StopLive(ctx context.Context, deviceUID, channelID, stream string) error
	// EnableEventSubscription 开启事件订阅：下发事件通道与 MQTT/对象存储凭据给插件，
	// 由插件自行发布事件；返回插件侧订阅标识。术语统一为「事件订阅」（非布防）。
	EnableEventSubscription(ctx context.Context, req EventSubscriptionRequest) (string, error)
	DisableEventSubscription(ctx context.Context, deviceUID, subscriptionID string) error

	// RecordQuery 设备侧录像检索（时间用 epoch 毫秒）。
	RecordQuery(ctx context.Context, deviceUID, channelID, stream string, startMs, endMs int64) ([]IPCRecord, error)
	// StartPlayback 起播设备侧回放：push 非空时插件推 RTP/PS 到 ZMS；否则插件返回 RTSP URL。
	StartPlayback(ctx context.Context, deviceUID, channelID, stream string, startMs, endMs int64, push *IPCPushParams) (*IPCStreamSource, error)
	// StopPlayback 停止该通道当前回放（幂等）。
	StopPlayback(ctx context.Context, deviceUID, channelID, stream string) error
	// PlaybackControl 回放控制：pause / resume / speed（value 为倍速）/ seek（value 为绝对时间 epoch 毫秒）。
	PlaybackControl(ctx context.Context, deviceUID, channelID, stream, command string, value int) error
	// DownloadPlayback 发起录像下载任务（插件侧后台下载到本地文件）。
	DownloadPlayback(ctx context.Context, deviceUID, channelID, stream string, startMs, endMs int64, fileName string) (*IPCDownloadTask, error)
	// DownloadStatus 查询下载任务进度。
	DownloadStatus(ctx context.Context, deviceUID, jobID string) (*IPCDownloadTask, error)
	// StopDownload 停止下载任务。
	StopDownload(ctx context.Context, deviceUID, jobID string) error

	// PTZ 云台控制；direction=stop 时停止当前动作。speed 取 1~7。
	PTZ(ctx context.Context, deviceUID, channelID, direction string, speed int) error
	// ListPresets 预置位列表。
	ListPresets(ctx context.Context, deviceUID, channelID string) ([]IPCPreset, error)
	// SavePreset 保存/覆盖预置位（index 从 1 开始）。
	SavePreset(ctx context.Context, deviceUID, channelID string, index int, name string) error
	// GotoPreset 调用预置位。
	GotoPreset(ctx context.Context, deviceUID, channelID string, index int) error
	// DeletePreset 删除预置位。
	DeletePreset(ctx context.Context, deviceUID, channelID string, index int) error
}

// EventSubscriptionChannel 事件订阅涉及的通道。
type EventSubscriptionChannel struct {
	ChannelID    string `json:"channel_id"`
	InternalCode string `json:"internal_code"`
}

// EventSubscriptionMQTT 下发给插件的 MQTT 连接信息。
type EventSubscriptionMQTT struct {
	Broker      string `json:"broker"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	TopicPrefix string `json:"topic_prefix"`
	QoS         int    `json:"qos"`
}

// EventSubscriptionObjectStore 下发给插件的对象存储信息（图片归档）。
type EventSubscriptionObjectStore struct {
	Endpoint  string `json:"endpoint"`
	Bucket    string `json:"bucket"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	UseSSL    bool   `json:"use_ssl"`
	PathStyle bool   `json:"path_style"`
}

// EventSubscriptionRequest 事件订阅开启请求。
type EventSubscriptionRequest struct {
	DeviceUID          string                        `json:"device_uid"`
	DeviceInternalCode string                        `json:"device_internal_code"`
	Channels           []EventSubscriptionChannel    `json:"channels"`
	EventTypes         []string                      `json:"event_types"`
	MQTT               *EventSubscriptionMQTT        `json:"mqtt"`
	ObjectStore        *EventSubscriptionObjectStore `json:"object_store"`
}

// IPCClientFactory 按插件实例 endpoint（= agent.endpoint + /plugins/<id>）创建客户端。
// agentToken 是该插件所属 agent 的独占口令（出站鉴权凭据）；为空时由实现回退全局接入口令。
type IPCClientFactory interface {
	For(endpoint, agentToken string) IPCClient
}

// DriverParams 从绑定 config_json 中取出插件登录参数（driverParams 字段）。
func DriverParams(cfgJSON string) map[string]any {
	var v struct {
		DriverParams map[string]any `json:"driverParams"`
	}
	if json.Unmarshal([]byte(cfgJSON), &v) == nil {
		return v.DriverParams
	}
	return nil
}

// IsNotLoggedIn 判断插件错误是否为「设备未登录」。
// 插件进程重启会丢失内存中的登录会话，这是补登录重试的唯一触发条件：
// 只在确定是会话丢失时补登录，避免设备真正离线时反复登录触发相机账号锁定。
func IsNotLoggedIn(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "device_unreachable") || strings.Contains(msg, "not logged in")
}
