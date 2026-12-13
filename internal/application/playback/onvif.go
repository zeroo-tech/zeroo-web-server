package playback

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	domainmedia "zweb-server/internal/domain/media"
	"zweb-server/internal/domain/port"
)

const replayReadyTimeout = 8 * time.Second // 回放代理出流等待上限

// onvifDriver ONVIF Profile G 设备侧录像查询/回放驱动。
// 流程：Recording Search 找录像条目（RecordingToken）→ Replay.GetReplayUri 取
// 设备回放 RTSP 地址 → ZMS 拉流代理（live/<设备内码>_<通道内码>_playback）。
// 起播位置通过代理参数 replay=1&range_from/range_to 交给媒体节点按 ONVIF
// Replay 规范在 RTSP SETUP/PLAY 中定位（Require: onvif-replay + clock Range）。
type onvifDriver struct {
	s  *Service
	pb ONVIFPlaybacker
}

func (d onvifDriver) Protocol() string { return device.ProtocolONVIF }

// QueryRecords 检索设备侧录像；ONVIF 只给录像条目的整体可用时段，
// 这里按查询窗口裁剪成一条片段返回（时间轴上的空洞由设备回放流本身跳过）。
func (d onvifDriver) QueryRecords(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, q port.RecordQuery) ([]port.RecordedSegment, error) {
	if dev == nil || ch == nil {
		return nil, errors.New("设备或通道不存在")
	}
	if q.EndMs <= q.StartMs {
		return nil, errors.New("查询时间段无效")
	}
	recs, err := d.pb.SearchRecordings(ctx, dev.ID, onvifSourceToken(ch), q.StartMs, q.EndMs)
	if err != nil {
		return nil, err
	}
	out := make([]port.RecordedSegment, 0, len(recs))
	for _, r := range recs {
		start, end := r.StartMs, r.EndMs
		if start < q.StartMs {
			start = q.StartMs
		}
		if end > q.EndMs {
			end = q.EndMs
		}
		if end <= start {
			continue
		}
		out = append(out, port.RecordedSegment{
			StartMs: start, EndMs: end, DurationMs: end - start,
		})
	}
	return out, nil
}

// StartPlayback 起播：检索录像条目 → GetReplayUri → ZMS 拉流代理 → 等待出流。
func (d onvifDriver) StartPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, req port.PlaybackRequest) (*port.PlaybackStream, error) {
	if dev == nil || ch == nil {
		return nil, errors.New("设备或通道不存在")
	}
	if req.StartMs <= 0 || req.EndMs <= req.StartMs {
		return nil, errors.New("回放时间段无效")
	}
	if d.s.zms == nil {
		return nil, errors.New("媒体客户端未配置")
	}
	node, err := d.s.pickNode()
	if err != nil {
		return nil, err
	}
	stream := playbackStream(dev, ch)
	if stream == "" {
		return nil, errors.New("设备或通道内码缺失")
	}

	recs, err := d.pb.SearchRecordings(ctx, dev.ID, onvifSourceToken(ch), req.StartMs, req.EndMs)
	if err != nil {
		return nil, err
	}
	rec := pickRecording(recs, req.StartMs)
	if rec == nil {
		return nil, errors.New("该时间段无设备录像")
	}
	uri, err := d.pb.ReplayURI(ctx, dev.ID, rec.Token)
	if err != nil {
		return nil, fmt.Errorf("获取回放地址失败: %w", err)
	}

	// 同一通道只保留一路回放：先回收旧会话与残留代理，避免同名流冲突。
	d.s.mu.Lock()
	stale := d.s.sessions[stream]
	delete(d.s.sessions, stream)
	d.s.mu.Unlock()
	if stale != nil {
		d.s.closeSession(context.Background(), stale)
	} else {
		_ = d.s.zms.CloseStream(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
	}

	key, err := d.s.zms.AddReplayProxy(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream, uri, req.StartMs, req.EndMs)
	if err != nil {
		return nil, fmt.Errorf("创建回放拉流代理失败: %w", err)
	}
	if err := d.s.waitStream(ctx, *node, stream, replayReadyTimeout); err != nil {
		// 代理已建但未出流：删掉代理再报错，避免留下僵尸拉流。
		_ = d.s.zms.DelStreamProxy(ctx, node.IP, node.HTTPPort, node.Secret, key)
		return nil, err
	}

	sess := &session{
		deviceID: dev.ID, channelID: ch.ID, protocol: device.ProtocolONVIF,
		stream: stream, proxyKey: key, node: *node,
	}
	d.s.mu.Lock()
	d.s.sessions[stream] = sess
	d.s.mu.Unlock()
	return &port.PlaybackStream{URLs: playURLs(*node, liveApp, stream), SessionID: stream}, nil
}

// StopPlayback 停止设备侧回放（幂等）。
func (d onvifDriver) StopPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding) error {
	stream := playbackStream(dev, ch)
	if stream == "" {
		return nil
	}
	d.s.mu.Lock()
	sess := d.s.sessions[stream]
	delete(d.s.sessions, stream)
	d.s.mu.Unlock()
	if sess != nil {
		d.s.closeSession(ctx, sess)
		return nil
	}
	// 无会话记录（进程重启等）：尽力回收同名流。
	if d.s.zms != nil {
		if node, err := d.s.pickNode(); err == nil {
			_ = d.s.zms.CloseStream(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
		}
	}
	return nil
}

// onvifSourceToken 通道对应的 ONVIF 视频源 token（同步时以 videoSourceToken 作通道外部键）。
func onvifSourceToken(ch *channel.Channel) string {
	if ch == nil {
		return ""
	}
	return strings.TrimSpace(ch.ExternalKey)
}

// pickRecording 选起始时间所在的录像条目；落在空洞时选其后最近的一条。
func pickRecording(recs []port.DeviceRecording, startMs int64) *port.DeviceRecording {
	if len(recs) == 0 {
		return nil
	}
	var after *port.DeviceRecording
	for i := range recs {
		r := &recs[i]
		if startMs >= r.StartMs && startMs < r.EndMs {
			return r
		}
		if r.StartMs >= startMs && (after == nil || r.StartMs < after.StartMs) {
			after = r
		}
	}
	if after != nil {
		return after
	}
	return &recs[len(recs)-1]
}

// waitStream 等待拉流代理在媒体节点上出流（首次出帧/有码率），超时返回错误。
func (s *Service) waitStream(ctx context.Context, node domainmedia.MediaServer, stream string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if s.zms == nil {
			return errors.New("媒体客户端未配置")
		}
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		stats, err := s.zms.StreamStats(cctx, node.IP, node.HTTPPort, node.Secret, liveApp)
		cancel()
		if err == nil {
			if st, ok := stats[stream]; ok && st.BytesSpeed > 0 {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return errors.New("回放流启动超时")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
