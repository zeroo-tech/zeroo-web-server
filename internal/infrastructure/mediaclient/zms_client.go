// Package mediaclient 流媒体（ZMF /index/api/*）WebAPI 客户端。实现 application/preview.MediaClient 与
// application/record.StreamClient（云端回放起停）。
package mediaclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	domainmedia "zweb-server/internal/domain/media"
)

// ZMSClient 调用 ZMF 流媒体接口的 `/index/api/*` 控制平面。
type ZMSClient struct {
	http *http.Client
}

func NewZMSClient() *ZMSClient {
	return &ZMSClient{http: &http.Client{Timeout: 8 * time.Second}}
}

type zmsResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func (c *ZMSClient) call(ctx context.Context, ip string, httpPort int, secret, path string, q url.Values) (*zmsResp, error) {
	if secret != "" {
		q.Set("secret", secret)
	}
	u := fmt.Sprintf("http://%s:%d/index/api/%s?%s", ip, httpPort, path, q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var r zmsResp
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("ZMS 响应解析失败: %s", string(body))
	}
	if r.Code != 0 {
		return &r, fmt.Errorf("ZMS 错误[%d]: %s", r.Code, r.Msg)
	}
	return &r, nil
}

// SetPlaySecret 向 ZMS 下发播放验签密钥（current + 轮换宽限的 prev）。
// ZMS 端点：/index/api/auth/secret?current=&prev=（受 api secret 保护）。
func (c *ZMSClient) SetPlaySecret(ctx context.Context, ip string, httpPort int, secret, current, prev string) error {
	q := url.Values{}
	q.Set("current", current)
	if prev != "" {
		q.Set("prev", prev)
	}
	_, err := c.call(ctx, ip, httpPort, secret, "auth/secret", q)
	return err
}

func (c *ZMSClient) OpenRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string, tcpMode int) (int, error) {
	q := url.Values{}
	q.Set("app", app)
	q.Set("stream", stream)
	q.Set("port", "0")
	q.Set("tcp_mode", strconv.Itoa(tcpMode))
	r, err := c.call(ctx, ip, httpPort, secret, "rtp/open", q)
	if err != nil {
		return 0, err
	}
	var data struct {
		Port int `json:"port"`
	}
	if err := json.Unmarshal(r.Data, &data); err != nil || data.Port == 0 {
		return 0, fmt.Errorf("ZMS 未返回收流端口")
	}
	return data.Port, nil
}

func (c *ZMSClient) CloseRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string) error {
	q := url.Values{}
	q.Set("app", app)
	q.Set("stream", stream)
	_, err := c.call(ctx, ip, httpPort, secret, "rtp/close", q)
	return err
}

func (c *ZMSClient) CloseStream(ctx context.Context, ip string, httpPort int, secret, app, stream string) error {
	q := url.Values{}
	q.Set("app", app)
	q.Set("stream", stream)
	_, err := c.call(ctx, ip, httpPort, secret, "media/close", q)
	return err
}

// AddStreamProxy 让 ZMS 以 RTSP 拉流方式代理一路源流（ONVIF 预览用），返回代理 key（删除时用）。
// ZMS 接口：GET /index/api/proxy/add；rtp_type=0 表示 TCP 拉流；auto_close=1 无人观看自动关流。
func (c *ZMSClient) AddStreamProxy(ctx context.Context, ip string, httpPort int, secret, app, stream, sourceURL string) (string, error) {
	return c.addProxy(ctx, ip, httpPort, secret, app, stream, sourceURL, nil)
}

// AddReplayProxy 让 ZMS 代理设备侧回放 RTSP（ONVIF Replay），并按 ONVIF 规范携带起播区间。
//
// 附加参数（媒体节点扩展）：
//   - replay=1：RTSP SETUP/PLAY 需带 Require: onvif-replay；
//   - range_from/range_to：UTC 绝对时间（Range: clock=<from>-<to>，仅 PLAY 用 from）；
//   - rate_control=no：不使用设备端速率控制。
//
// 当前 ZMS 版本会忽略这些附加参数（按直播流从录像起点拉起）；参数是对媒体节点的
// 向前兼容契约，ZMS 支持后无需再改本端。
func (c *ZMSClient) AddReplayProxy(ctx context.Context, ip string, httpPort int, secret, app, stream, sourceURL string, fromMs, toMs int64) (string, error) {
	extra := url.Values{}
	extra.Set("replay", "1")
	extra.Set("range_from", utcClock(fromMs))
	extra.Set("range_to", utcClock(toMs))
	extra.Set("rate_control", "no")
	return c.addProxy(ctx, ip, httpPort, secret, app, stream, sourceURL, extra)
}

func (c *ZMSClient) addProxy(ctx context.Context, ip string, httpPort int, secret, app, stream, sourceURL string, extra url.Values) (string, error) {
	q := url.Values{}
	q.Set("vhost", "__defaultVhost__")
	q.Set("app", app)
	q.Set("stream", stream)
	q.Set("url", sourceURL)
	q.Set("rtp_type", "0")
	q.Set("enable_hls", "0")
	q.Set("enable_mp4", "0")
	q.Set("enable_audio", "1")
	q.Set("add_mute_audio", "0")
	q.Set("auto_close", "1")
	for k, vs := range extra {
		for _, v := range vs {
			q.Set(k, v)
		}
	}
	r, err := c.call(ctx, ip, httpPort, secret, "proxy/add", q)
	if err != nil {
		return "", err
	}
	var data struct {
		Key string `json:"key"`
	}
	if len(r.Data) > 0 {
		_ = json.Unmarshal(r.Data, &data)
	}
	return data.Key, nil
}

// utcClock epoch 毫秒 → ONVIF Range clock 使用的 UTC 时间（20251203T101500.000Z）。
func utcClock(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("20060102T150405.000Z")
}

// DelStreamProxy 按代理 key 删除 RTSP 拉流代理。
func (c *ZMSClient) DelStreamProxy(ctx context.Context, ip string, httpPort int, secret, key string) error {
	q := url.Values{}
	q.Set("key", key)
	_, err := c.call(ctx, ip, httpPort, secret, "proxy/del", q)
	return err
}

// StreamStats 返回某 app 下各流的运行态（码率/GOP/帧率等），看护器据此判存活与关键帧。
func (c *ZMSClient) StreamStats(ctx context.Context, ip string, httpPort int, secret, app string) (map[string]domainmedia.StreamStat, error) {
	q := url.Values{}
	if app != "" {
		q.Set("app", app)
	}
	r, err := c.call(ctx, ip, httpPort, secret, "media/list", q)
	if err != nil {
		return nil, err
	}
	var items []domainmedia.StreamStat
	if len(r.Data) > 0 {
		_ = json.Unmarshal(r.Data, &items)
	}
	out := make(map[string]domainmedia.StreamStat, len(items))
	for _, it := range items {
		out[it.Stream] = it
	}
	return out, nil
}

// PlaybackStart 打开云端回放 VOD 源（同一 stream 幂等），返回可用的 app/stream。
// 属于流媒体控制面（/index/api/playback/start），与直播共用同一节点接口；只有
// storage/all 节点具备回放能力（media-alone 会返回不支持错误）。
// objectID>0 时按对象定位，否则回退按槽号；startMs 为段内相对起播毫秒。
func (c *ZMSClient) PlaybackStart(ctx context.Context, ip string, httpPort int, secret, channel string, slot uint32, objectID int64, startMs int64) (app, stream string, err error) {
	q := url.Values{}
	if channel != "" {
		q.Set("channel", channel)
	}
	if objectID > 0 {
		q.Set("object", strconv.FormatInt(objectID, 10))
	} else {
		q.Set("slot", strconv.FormatUint(uint64(slot), 10))
	}
	q.Set("app", "playback")
	q.Set("start", strconv.FormatInt(startMs, 10))
	r, err := c.call(ctx, ip, httpPort, secret, "playback/start", q)
	if err != nil {
		return "", "", err
	}
	var data struct {
		App    string `json:"app"`
		Stream string `json:"stream"`
		Format int    `json:"format"`
		Hls    string `json:"hls"`
	}
	if len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, &data); err != nil {
			return "", "", err
		}
	}
	if data.Format == 3 && data.Hls != "" {
		// fMP4 走 HLS，不经 HTTP-FLV；本平台只录 PS，正常不会到这里。
		return "", "", fmt.Errorf("该录像为 fMP4，仅支持 HLS 回放")
	}
	if data.App == "" || data.Stream == "" {
		return "", "", fmt.Errorf("回放源未就绪（节点未返回 app/stream）")
	}
	return data.App, data.Stream, nil
}

// PlaybackStop 关闭云端回放 VOD 源，释放该 app/stream 占用的源（不关闭会泄漏源）。
func (c *ZMSClient) PlaybackStop(ctx context.Context, ip string, httpPort int, secret, app, stream string) error {
	q := url.Values{}
	q.Set("app", app)
	q.Set("stream", stream)
	_, err := c.call(ctx, ip, httpPort, secret, "playback/stop", q)
	return err
}
