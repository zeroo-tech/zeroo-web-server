// Package port 定义跨层端口（由 application 依赖、infrastructure/协议适配实现）。
package port

import (
	"context"
	"errors"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
)

// ErrPlaybackUnsupported 该接入方式不支持设备侧录像查询/回放。
// 驱动显式不实现时返回此错误，服务层据此给准确提示（区别于参数/网络错误）。
var ErrPlaybackUnsupported = errors.New("该接入方式暂不支持设备录像回放")

// RecordQuery 设备侧录像检索条件（时间用 epoch 毫秒）。
type RecordQuery struct {
	StartMs int64
	EndMs   int64
	Stream  string // main/sub/third；空=主码流（部分协议不支持按码流检索，忽略即可）
}

// RecordedSegment 设备侧录像片段（归一化；仅服务端使用，对客户端不透明）。
type RecordedSegment struct {
	StartMs    int64
	EndMs      int64
	DurationMs int64
	SizeBytes  int64
}

// DeviceRecording 设备侧一条录像（协议无关）。
// ONVIF Profile G 只提供“录像条目（RecordingToken）+ 该条目可用时间范围”，
// 不像 GB 返回离散文件片段；应用层再按查询窗口裁剪成 RecordedSegment。
type DeviceRecording struct {
	Token    string // 录像标识（ONVIF RecordingToken；回放取 URI 用）
	SourceID string // 录像源标识（通道匹配用，通常等于视频源 token）
	StartMs  int64  // 录像可用起始时间（epoch 毫秒）
	EndMs    int64  // 录像可用结束时间（epoch 毫秒）
}

// PlaybackRequest 起播请求：从片段内 StartMs 起播到 EndMs（epoch 毫秒）。
type PlaybackRequest struct {
	StartMs int64
	EndMs   int64
	Stream  string
}

// PlaybackStream 起播结果：可直接播放的地址集合（rtsp/flv…）与会话标识。
type PlaybackStream struct {
	URLs      map[string]string
	SessionID string
}

// PlaybackDriver 设备侧录像查询/回放 SPI（一种接入协议一个实现）。
// GB28181 / ONVIF(Profile G) / SDK 插件各自实现；业务层只依赖本接口，
// 不感知协议细节（详见 docs/zws本体模型.md §2 扩展点）。
type PlaybackDriver interface {
	Protocol() string
	// QueryRecords 检索设备侧录像（如 NVR 硬盘）。设备未开录像时应返回空列表而非错误。
	QueryRecords(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, q RecordQuery) ([]RecordedSegment, error)
	// StartPlayback 从 req.StartMs 起播到 req.EndMs，返回可播放流。
	StartPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, req PlaybackRequest) (*PlaybackStream, error)
	// StopPlayback 停止该通道当前的设备侧回放会话（幂等）。
	StopPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding) error
}
