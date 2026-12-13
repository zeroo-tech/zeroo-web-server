// Package storageclient 存储节点（ZCS）WebAPI 客户端。实现 application/record.StorageClient。
// 控制面统一 GET /index/api/zcs_server/* 带 secret；返回 {code,msg,data}，code==0 成功。
package storageclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	domainrecord "zweb-server/internal/domain/record"
)

// ZCSClient 调用 ZCS 的 `/index/api/zcs_server/*` 控制平面。
type ZCSClient struct {
	http *http.Client
}

func NewZCSClient() *ZCSClient {
	return &ZCSClient{http: &http.Client{Timeout: 8 * time.Second}}
}

type zcsResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func (c *ZCSClient) call(ctx context.Context, ip string, httpPort int, secret, path string, q url.Values) (*zcsResp, error) {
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
	var r zcsResp
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("ZCS 响应解析失败: %s", string(body))
	}
	if r.Code != 0 {
		return &r, fmt.Errorf("ZCS 错误[%d]: %s", r.Code, r.Msg)
	}
	return &r, nil
}

// RecordStart 启动某通道连续录制；pullURL 为空时 ZCS 从配置的 pull_host /live/<channel> 拉流。
// 本平台录制契约为 PS，这里固定 format=1，避免 ZCS 侧 default_format 被改成 MP4/fMP4 后
// 打破“槽位回放 + 按 slot 删除”的平台假设。
func (c *ZCSClient) RecordStart(ctx context.Context, ip string, httpPort int, secret, channel, pullURL string) error {
	q := url.Values{}
	q.Set("channel", channel)
	q.Set("format", strconv.Itoa(domainrecord.FormatPS))
	if pullURL != "" {
		q.Set("url", pullURL)
	}
	_, err := c.call(ctx, ip, httpPort, secret, "zcs_server/record/start", q)
	return err
}

// RecordStop 停止某通道录制。
func (c *ZCSClient) RecordStop(ctx context.Context, ip string, httpPort int, secret, channel string) error {
	q := url.Values{}
	q.Set("channel", channel)
	_, err := c.call(ctx, ip, httpPort, secret, "zcs_server/record/stop", q)
	return err
}

// ZCSTask ZCS 当前录制任务（record/list 项）。
type ZCSTask struct {
	Channel   string
	Recording bool
	Online    bool
	StartedMs int64
}

// RecordList 列出 ZCS 当前所有录制任务。
func (c *ZCSClient) RecordList(ctx context.Context, ip string, httpPort int, secret string) ([]ZCSTask, error) {
	r, err := c.call(ctx, ip, httpPort, secret, "zcs_server/record/list", url.Values{})
	if err != nil {
		return nil, err
	}
	var data struct {
		Items []struct {
			Channel   string `json:"channel"`
			Recording int    `json:"recording"`
			Online    int    `json:"online"`
			StartedMs int64  `json:"startedMs"`
		} `json:"items"`
	}
	if len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, &data); err != nil {
			return nil, err
		}
	}
	out := make([]ZCSTask, 0, len(data.Items))
	for _, it := range data.Items {
		out = append(out, ZCSTask{Channel: it.Channel, Recording: it.Recording != 0, Online: it.Online != 0, StartedMs: it.StartedMs})
	}
	return out, nil
}

// RecordDelete 删除若干录像槽（按槽号，逗号分隔）。返回 ZCS 实际删除的槽数。
// ZCS 只对“已封口且无读者”的槽生效；正在播放/未封口的槽不会被删（deleted 计数不含它）。
func (c *ZCSClient) RecordDelete(ctx context.Context, ip string, httpPort int, secret string, slots []uint32) (int, error) {
	if len(slots) == 0 {
		return 0, fmt.Errorf("无待删除槽位")
	}
	parts := make([]string, 0, len(slots))
	for _, s := range slots {
		parts = append(parts, strconv.FormatUint(uint64(s), 10))
	}
	q := url.Values{}
	q.Set("slots", strings.Join(parts, ","))
	r, err := c.call(ctx, ip, httpPort, secret, "zcs_server/record/delete", q)
	if err != nil {
		return 0, err
	}
	var data struct {
		Deleted int `json:"deleted"`
	}
	if len(r.Data) > 0 {
		_ = json.Unmarshal(r.Data, &data)
	}
	return data.Deleted, nil
}

// RecordDeleteObjects 按对象 id 删除若干录像对象（逗号分隔）。返回 ZCS 实际删除的对象数。
// 相比按槽号删除，对象 id 由 record/query 解析得到，不受槽位回收复用影响，删的是“这一段”本身。
// ZCS 只对“已封口且无读者”的对象生效；正在回放/尚未封口的对象不进 deleted 计数。
func (c *ZCSClient) RecordDeleteObjects(ctx context.Context, ip string, httpPort int, secret string, objects []int64) (int, error) {
	if len(objects) == 0 {
		return 0, fmt.Errorf("无待删除对象")
	}
	parts := make([]string, 0, len(objects))
	for _, o := range objects {
		parts = append(parts, strconv.FormatInt(o, 10))
	}
	q := url.Values{}
	q.Set("objects", strings.Join(parts, ","))
	r, err := c.call(ctx, ip, httpPort, secret, "zcs_server/record/delete", q)
	if err != nil {
		return 0, err
	}
	var data struct {
		Deleted int `json:"deleted"`
	}
	if len(r.Data) > 0 {
		_ = json.Unmarshal(r.Data, &data)
	}
	return data.Deleted, nil
}

// ZCSSegment ZCS record/query 返回的已封口段。
type ZCSSegment struct {
	Channel   string
	Slot      int64
	Object    int64
	Format    int
	Locator   string
	StartMs   int64
	EndMs     int64
	SizeBytes int64
}

// RecordQuery 查询某通道 [fromMs, toMs] 内命中的已封口段（对账补录用）。
// channel 为空表示查全部通道（本平台按通道逐个查，避免混入非计划通道）。
func (c *ZCSClient) RecordQuery(ctx context.Context, ip string, httpPort int, secret, channel string, fromMs, toMs int64) ([]ZCSSegment, error) {
	q := url.Values{}
	if channel != "" {
		q.Set("channel", channel)
	}
	q.Set("start", strconv.FormatInt(fromMs, 10))
	q.Set("end", strconv.FormatInt(toMs, 10))
	r, err := c.call(ctx, ip, httpPort, secret, "zcs_server/record/query", q)
	if err != nil {
		return nil, err
	}
	var data struct {
		Segments []struct {
			Channel string `json:"channel"`
			Slot    int64  `json:"slot"`
			Object  int64  `json:"object"`
			Format  int    `json:"format"`
			Locator string `json:"locator"`
			Start   int64  `json:"start"`
			End     int64  `json:"end"`
			Size    int64  `json:"size"`
		} `json:"segments"`
	}
	if len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, &data); err != nil {
			return nil, err
		}
	}
	out := make([]ZCSSegment, 0, len(data.Segments))
	for _, s := range data.Segments {
		out = append(out, ZCSSegment{
			Channel: s.Channel, Slot: s.Slot, Object: s.Object, Format: s.Format,
			Locator: s.Locator, StartMs: s.Start, EndMs: s.End, SizeBytes: s.Size,
		})
	}
	return out, nil
}

// PlaybackStart 打开 ZCS 回放 VOD 源（同一 stream 幂等），返回可用的 app/stream。
// 新 ZCS 下 HTTP-FLV 必须“源已打开”才能出流，直接 GET 会 404，故回放前必须先调用本接口。
// 优先按对象 id 定位（object>0 时）；否则回退按槽号。object 不受槽位复用影响，回放的是“这一段”。
// startMs 为段内相对起播毫秒。
func (c *ZCSClient) PlaybackStart(ctx context.Context, ip string, httpPort int, secret, channel string, slot uint32, objectID int64, startMs int64) (app, stream string, err error) {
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
	r, err := c.call(ctx, ip, httpPort, secret, "zcs_server/playback/start", q)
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
		return "", "", fmt.Errorf("ZCS 未返回回放流（源未就绪）")
	}
	return data.App, data.Stream, nil
}

// PlaybackStop 关闭 ZCS 回放 VOD 源，释放该 app/stream 占用的源（不关闭会泄漏源）。
func (c *ZCSClient) PlaybackStop(ctx context.Context, ip string, httpPort int, secret, app, stream string) error {
	q := url.Values{}
	q.Set("app", app)
	q.Set("stream", stream)
	_, err := c.call(ctx, ip, httpPort, secret, "zcs_server/playback/stop", q)
	return err
}
