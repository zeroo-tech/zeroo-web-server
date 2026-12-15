//go:build plugaccess

// Package ipcplugin 插件 IPC 客户端：JSON-over-HTTP，经 agent 反向代理访问插件实例
// （endpoint = <agent.endpoint>/plugins/<plugin_id>）。切片 H。
package ipcplugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"zweb-server/internal/domain/port"
)

// Factory 按插件 endpoint 创建客户端。出站鉴权优先用 agent 独占口令
// （每次调用按所属 agent 传入），agent 尚无独占口令时回退全局接入口令。
type Factory struct {
	token string
	http  *http.Client
}

func NewFactory(token string) *Factory {
	return &Factory{token: token, http: &http.Client{Timeout: 15 * time.Second}}
}

func (f *Factory) For(endpoint, agentToken string) port.IPCClient {
	token := strings.TrimSpace(agentToken)
	if token == "" {
		token = f.token
	}
	return &client{base: strings.TrimRight(strings.TrimSpace(endpoint), "/"), token: token, http: f.http}
}

type client struct {
	base  string
	token string
	http  *http.Client
}

func (c *client) Login(ctx context.Context, deviceUID string, params map[string]any) (*port.IPCDeviceInfo, error) {
	var out port.IPCDeviceInfo
	if err := c.post(ctx, "/v1/login", map[string]any{"device_uid": deviceUID, "params": params}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *client) Logout(ctx context.Context, deviceUID string) error {
	return c.post(ctx, "/v1/logout", map[string]any{"device_uid": deviceUID}, nil)
}

func (c *client) ListChannels(ctx context.Context, deviceUID string) ([]port.IPCChannel, error) {
	var out struct {
		Channels []port.IPCChannel `json:"channels"`
	}
	if err := c.post(ctx, "/v1/channels", map[string]any{"device_uid": deviceUID}, &out); err != nil {
		return nil, err
	}
	return out.Channels, nil
}

// StartLive 请求插件起流：push 非空时下发 rtp:{sdp_ip,rtp_port,mode}，
// 插件推送 RTP/PS；否则插件回退返回 RTSP URL 由 ZMS 拉流。
func (c *client) StartLive(ctx context.Context, deviceUID, channelID, stream string, push *port.IPCPushParams) (*port.IPCStreamSource, error) {
	body := map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"stream":     stream,
	}
	if push != nil {
		body["rtp"] = push
	}
	var out port.IPCStreamSource
	if err := c.post(ctx, "/v1/live/start", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// StopLive 通知插件停止取流；插件按设备+通道停掉该通道所有码流句柄。
func (c *client) StopLive(ctx context.Context, deviceUID, channelID, stream string) error {
	return c.post(ctx, "/v1/live/stop", map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"stream":     stream,
	}, nil)
}

func (c *client) EnableEventSubscription(ctx context.Context, req port.EventSubscriptionRequest) (string, error) {
	var out struct {
		SubscriptionID string `json:"subscription_id"`
	}
	if err := c.post(ctx, "/v1/event-subscription/enable", req, &out); err != nil {
		return "", err
	}
	return out.SubscriptionID, nil
}

func (c *client) DisableEventSubscription(ctx context.Context, deviceUID, subscriptionID string) error {
	return c.post(ctx, "/v1/event-subscription/disable", map[string]any{
		"device_uid":      deviceUID,
		"subscription_id": subscriptionID,
	}, nil)
}

// RecordQuery 设备侧录像检索。插件契约时间用 Unix 秒，平台统一用毫秒，此处互转。
func (c *client) RecordQuery(ctx context.Context, deviceUID, channelID, stream string, startMs, endMs int64) ([]port.IPCRecord, error) {
	var out struct {
		Records []struct {
			Name      string `json:"name"`
			StartTime int64  `json:"startTime"`
			EndTime   int64  `json:"endTime"`
			Size      int64  `json:"size"`
		} `json:"records"`
	}
	body := map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"stream":     stream,
		"start_time": startMs / 1000,
		"end_time":   endMs / 1000,
	}
	if err := c.post(ctx, "/v1/record/query", body, &out); err != nil {
		return nil, err
	}
	recs := make([]port.IPCRecord, 0, len(out.Records))
	for _, r := range out.Records {
		recs = append(recs, port.IPCRecord{
			Name:      r.Name,
			StartMs:   r.StartTime * 1000,
			EndMs:     r.EndTime * 1000,
			SizeBytes: r.Size,
		})
	}
	return recs, nil
}

// StartPlayback 起播设备侧回放：push 非空时下发 rtp 参数让插件推 RTP/PS；
// 否则插件返回 RTSP URL 由 ZMS 拉流。
func (c *client) StartPlayback(ctx context.Context, deviceUID, channelID, stream string, startMs, endMs int64, push *port.IPCPushParams) (*port.IPCStreamSource, error) {
	body := map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"stream":     stream,
		"start_time": startMs / 1000,
		"end_time":   endMs / 1000,
	}
	if push != nil {
		body["rtp"] = push
	}
	var out port.IPCStreamSource
	if err := c.post(ctx, "/v1/playback/start", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *client) StopPlayback(ctx context.Context, deviceUID, channelID, stream string) error {
	return c.post(ctx, "/v1/playback/stop", map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"stream":     stream,
	}, nil)
}

func (c *client) PlaybackControl(ctx context.Context, deviceUID, channelID, stream, command string, value int) error {
	return c.post(ctx, "/v1/playback/control", map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"stream":     stream,
		"command":    command,
		"value":      value,
	}, nil)
}

func (c *client) DownloadPlayback(ctx context.Context, deviceUID, channelID, stream string, startMs, endMs int64, fileName string) (*port.IPCDownloadTask, error) {
	body := map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"stream":     stream,
		"start_time": startMs / 1000,
		"end_time":   endMs / 1000,
		"file_name":  fileName,
	}
	var out port.IPCDownloadTask
	if err := c.post(ctx, "/v1/playback/download/start", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *client) DownloadStatus(ctx context.Context, deviceUID, jobID string) (*port.IPCDownloadTask, error) {
	var out port.IPCDownloadTask
	if err := c.post(ctx, "/v1/playback/download/status", map[string]any{
		"device_uid": deviceUID,
		"job_id":     jobID,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *client) StopDownload(ctx context.Context, deviceUID, jobID string) error {
	return c.post(ctx, "/v1/playback/download/stop", map[string]any{
		"device_uid": deviceUID,
		"job_id":     jobID,
	}, nil)
}

// PTZ 云台控制：插件沿用 live 接口的 direction + h/v/z 速度口径。
func (c *client) PTZ(ctx context.Context, deviceUID, channelID, direction string, speed int) error {
	if speed <= 0 {
		speed = 4
	}
	return c.post(ctx, "/v1/ptz", map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"direction":  direction,
		"h":          speed,
		"v":          speed,
		"z":          speed,
		"stop":       strings.EqualFold(strings.TrimSpace(direction), "stop"),
	}, nil)
}

func (c *client) ListPresets(ctx context.Context, deviceUID, channelID string) ([]port.IPCPreset, error) {
	var out struct {
		Presets []port.IPCPreset `json:"presets"`
	}
	if err := c.post(ctx, "/v1/preset/list", map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
	}, &out); err != nil {
		return nil, err
	}
	return out.Presets, nil
}

func (c *client) SavePreset(ctx context.Context, deviceUID, channelID string, index int, name string) error {
	return c.post(ctx, "/v1/preset/set", map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"index":      index,
		"name":       name,
	}, nil)
}

func (c *client) GotoPreset(ctx context.Context, deviceUID, channelID string, index int) error {
	return c.post(ctx, "/v1/preset/goto", map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"index":      index,
	}, nil)
}

func (c *client) DeletePreset(ctx context.Context, deviceUID, channelID string, index int) error {
	return c.post(ctx, "/v1/preset/delete", map[string]any{
		"device_uid": deviceUID,
		"channel_id": channelID,
		"index":      index,
	}, nil)
}

// post 发送 JSON 请求并解包 {code,message,data} 信封。
func (c *client) post(ctx context.Context, path string, body any, out any) error {
	if c.base == "" {
		return fmt.Errorf("插件 endpoint 为空")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("X-Plugin-Token", c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("插件 http %d: %s", resp.StatusCode, strings.TrimSpace(string(rawResp)))
	}
	var env struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rawResp, &env); err != nil {
		return err
	}
	if env.Code != "" && env.Code != "OK" {
		return fmt.Errorf("插件错误 %s: %s", env.Code, env.Message)
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}
