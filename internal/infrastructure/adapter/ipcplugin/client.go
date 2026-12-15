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
