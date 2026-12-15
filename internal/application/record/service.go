// Package record 录制与云端录像应用服务（E 切片）。
// 设备维度连续录制：对设备全部视频通道，先把 GB 流常驻推入 ZMS（复用预览链路），
// 再让 ZCS 从 ZMS 拉 RTSP 连续落 PS。看护器按 ZCS record/list 对齐任务、回写录像状态。
// application 只依赖 domain/* + 注入的接口（infra 实现）。
package record

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"zweb-server/internal/application/playurl"
	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	domainmedia "zweb-server/internal/domain/media"
	"zweb-server/internal/domain/port"
	domainrecord "zweb-server/internal/domain/record"
)

// 对账补录窗口：回看最近 6 小时，按 1 小时切片查询 ZCS record/query，
// 兜底 webhook 丢失（平台宕机/升级期间封口的片段）。切片可避免单次查询被
// ZCS 的 256 条上限截断。
const (
	backfillLookbackMs = 6 * 3600 * 1000
	backfillSliceMs    = 3600 * 1000
)

// staleRecordingMs 「录制中」片段的最大静默时长：ZCS 活跃段每约 3s 上报一次滚动 end，
// 超过该时长仍未擦新，说明该段已封口但封口回调丢失（或录制被掐断），需对账收敛。
// 取 60s 远大于上报周期，避免误伤真正在录的活跃段（误判也会在下一帧上报时自动复原）。
const staleRecordingMs = 60 * 1000

var (
	ErrDeviceNotFound = errors.New("设备不存在")
	ErrNoStorageNode  = errors.New("无在线的存储节点")
	// ErrDeviceStoragePlayback 设备本地存储回放分发失败（未实现该协议或不支持）。
	ErrDeviceStoragePlayback = errors.New("该设备使用本地存储，暂不支持设备录像回放")
)

// DevicePlayback 设备侧（NVR 本地存储）录像查询/回放能力（application/playback.Service 实现，
// 由 cmd/server 注入；未注入时设备来源回放返回 ErrDeviceStoragePlayback）。
type DevicePlayback interface {
	ListRecords(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, fromMs, toMs int64) ([]port.RecordedSegment, error)
	StartPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, startMs, endMs int64) (*port.PlaybackStream, error)
	StopPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding) error
}

// SegmentProvider 一种存储来源的录像查询/回放提供方（按设备 storage_kind 分发）。
// cloud=平台云端录像（ZCS）；device=设备本地存储（NVR：GB28181 / ONVIF Profile G 已实现，SDK 插件 P2）。
// 客户端不感知来源：只按通道+时间/片段标识请求，由 record.Service 反查设备来源后分发。
type SegmentProvider interface {
	Source() string
	List(ctx context.Context, ch *channel.Channel, dev *device.Device, fromMs, toMs int64) (*CloudRecordResult, error)
	// Start 打开片段回放。endMs>0 时截止到该绝对时刻（按片段边界收裁），0 表示播到片段末尾。
	Start(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID, startMs, endMs int64) (*PlaybackResult, error)
	Stop(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID int64) error
}

// cloudProvider 云端存储提供方：复用连续录制（ZCS）+ zws_cloud_record 回放逻辑。
type cloudProvider struct{ s *Service }

func (cloudProvider) Source() string { return device.StorageCloud }

func (p cloudProvider) List(ctx context.Context, ch *channel.Channel, dev *device.Device, fromMs, toMs int64) (*CloudRecordResult, error) {
	return p.s.listCloud(ctx, ch, dev, fromMs, toMs)
}

func (p cloudProvider) Start(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID, startMs, endMs int64) (*PlaybackResult, error) {
	return p.s.startCloud(ctx, ch, dev, segmentID, startMs, endMs)
}

func (p cloudProvider) Stop(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID int64) error {
	return p.s.stopCloud(ctx, ch, dev, segmentID)
}

// deviceProvider 设备本地存储提供方（NVR 硬盘等）：经 DevicePlayback（application/playback）
// 按接入协议分发到 GB28181 / ONVIF(Profile G) / SDK 插件驱动。
type deviceProvider struct {
	devices device.Repository
	pb      DevicePlayback
}

func (deviceProvider) Source() string { return device.StorageDevice }

func (p deviceProvider) List(ctx context.Context, ch *channel.Channel, dev *device.Device, fromMs, toMs int64) (*CloudRecordResult, error) {
	if p.pb == nil {
		return nil, ErrDeviceStoragePlayback
	}
	b, err := p.devices.GetBindingByDevice(dev.ID)
	if err != nil {
		return nil, err
	}
	segs, err := p.pb.ListRecords(ctx, ch, dev, b, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	out := make([]CloudSegment, 0, len(segs))
	for _, s := range segs {
		// 设备片段不落平台库：以片段结束时间（epoch 毫秒，正数）作不透明标识，
		// 客户端原样回传、起播时反解结束时间。按通道已先分发存储来源，不会与云端自增 id 混淆。
		out = append(out, CloudSegment{
			ID: s.EndMs, StartMs: s.StartMs, EndMs: s.EndMs,
			DurationMs: s.DurationMs, SizeBytes: s.SizeBytes,
		})
	}
	return &CloudRecordResult{ChannelID: ch.ID, ChannelKey: liveStream(dev, ch), Segments: out}, nil
}

func (p deviceProvider) Start(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID, startMs, endMs int64) (*PlaybackResult, error) {
	if p.pb == nil {
		return nil, ErrDeviceStoragePlayback
	}
	// 设备片段以结束时间作不透明标识；窗口截止只能收缩、不能超出片段。
	segEnd := segmentID
	if endMs <= 0 || endMs > segEnd {
		endMs = segEnd
	}
	if endMs <= startMs {
		return nil, errors.New("录像片段标识无效")
	}
	b, err := p.devices.GetBindingByDevice(dev.ID)
	if err != nil {
		return nil, err
	}
	st, err := p.pb.StartPlayback(ctx, ch, dev, b, startMs, endMs)
	if err != nil {
		return nil, err
	}
	url := st.URLs["rtsp"]
	if url == "" {
		for _, u := range st.URLs {
			url = u
			break
		}
	}
	if url == "" {
		return nil, errors.New("回放地址为空")
	}
	return &PlaybackResult{URL: url, StartMs: startMs, DurationMs: endMs - startMs, FlvURL: st.URLs["flv"]}, nil
}

// Stop 停止设备侧回放（幂等）。
func (p deviceProvider) Stop(ctx context.Context, ch *channel.Channel, dev *device.Device, _ int64) error {
	if p.pb == nil {
		return nil
	}
	b, err := p.devices.GetBindingByDevice(dev.ID)
	if err != nil {
		return err
	}
	return p.pb.StopPlayback(ctx, ch, dev, b)
}

// LiveStreamer 预览取流编排（preview.Service 适配）。返回 ZMS RTSP 地址供 ZCS 拉流录制。
type LiveStreamer interface {
	EnsureLive(ctx context.Context, channelID int64) (rtspURL string, err error)
	StopLive(ctx context.Context, channelID int64) error
	// AliveStreams 返回 ZMS 上当前有数据的流名集合（判断源流是否真实存活）。
	AliveStreams(ctx context.Context) (map[string]bool, error)
	// HasSession 本进程是否已跟踪该通道会话（重启后需重建以恢复媒体会话与单一受控流）。
	HasSession(channelID int64) bool
}

// StorageTask ZCS 当前录制任务。
type StorageTask struct {
	Channel   string
	Recording bool
	Online    bool
}

// StorageClient 存储节点录制控制面（infrastructure/storageclient 适配）。
// 只负责录制任务与片段查询/删除；云端回放源开关属于流媒体控制面（StreamClient）。
type StorageClient interface {
	RecordStart(ctx context.Context, ip string, httpPort int, secret, channel, pullURL string) error
	RecordStop(ctx context.Context, ip string, httpPort int, secret, channel string) error
	RecordList(ctx context.Context, ip string, httpPort int, secret string) ([]StorageTask, error)
	// RecordDelete 删除录像槽，返回实际删除槽数（正在播放/未封口的槽不删）。
	RecordDelete(ctx context.Context, ip string, httpPort int, secret string, slots []uint32) (int, error)
	// RecordDeleteObjects 按对象 id 删除录像对象，返回实际删除数（不受槽位回收复用影响）。
	RecordDeleteObjects(ctx context.Context, ip string, httpPort int, secret string, objects []int64) (int, error)
	// RecordQuery 查询某通道 [fromMs, toMs] 内已封口段（对账补录 / 解析对象 id 用）。
	RecordQuery(ctx context.Context, ip string, httpPort int, secret, channel string, fromMs, toMs int64) ([]StorageSegment, error)
}

// StreamClient 流媒体控制面（infrastructure/mediaclient 适配）：云端回放 VOD 源开关。
// 与直播共用同一套流媒体接口（/index/api/*）；回放能力按节点 type 判断（storage/all 才有）。
type StreamClient interface {
	// PlaybackStart 打开回放 VOD 源，返回 app/stream（HTTP-FLV 出流前必须先打开）。
	// objectID>0 时按对象定位，否则回退按槽号。
	PlaybackStart(ctx context.Context, ip string, httpPort int, secret, channel string, slot uint32, objectID int64, startMs int64) (app, stream string, err error)
	// PlaybackStop 关闭回放 VOD 源，释放该 app/stream 占用的源（不关闭会泄漏源）。
	PlaybackStop(ctx context.Context, ip string, httpPort int, secret, app, stream string) error
}

// StorageSegment ZCS record/query 返回的已封口段（PS 用 slot，MP4/fMP4 用 object/locator）。
type StorageSegment struct {
	Channel   string
	SlotID    int64
	ObjectID  int64
	Format    int
	Locator   string
	StartMs   int64
	EndMs     int64
	SizeBytes int64
}

// RecordObjectEvent ZMF 封口回调载荷（on_record_object）。
//
// 统一发 on_record_object（PS/MP4/fMP4 同一事件），字段为
// channel/format/locator/...；本平台只做 PS，format 缺省(0)按 PS 处理，
// 槽位号从 locator（"slot:<id>"）解析。节点标识：新字段 serverId + ip，
// 旧字段 mediaServerId 兼容。
type RecordObjectEvent struct {
	Channel    string `json:"channel"`
	Format     int    `json:"format"`
	Locator    string `json:"locator"`
	StartTime  int64  `json:"startTime"`
	EndTime    int64  `json:"endTime"`
	DurationMs int64  `json:"durationMs"`
	FileSize   int64  `json:"fileSize"`
	Status     int    `json:"status"`
	// ServerID 统一节点实例标识（新 ZMF）；MediaServerID 旧字段兼容。
	ServerID      string `json:"serverId"`
	MediaServerID string `json:"mediaServerId"`

	// 旧 on_record_ps 兼容字段（新 ZCS 不再发送）。
	Slot     int64  `json:"slot"`
	FilePath string `json:"filePath"`
	IP       string `json:"ip"`
}

// DeviceRecordView 设备录制列表项（按设备维度）。
type DeviceRecordView struct {
	DeviceID       int64  `json:"deviceId"`
	DeviceName     string `json:"deviceName"`
	GBCode         string `json:"gbCode"`
	Online         bool   `json:"online"`
	ChannelCount   int    `json:"channelCount"`
	RecordingCount int    `json:"recordingCount"`
	Added          bool   `json:"added"`
	Mode           int    `json:"mode"`  // 0 连续 / 1 按时段
	State          string `json:"state"` // not_added | recording | stopped
}

// ChannelRecordView 设备下通道录像状态（展开用）。
type ChannelRecordView struct {
	ChannelID   int64  `json:"channelId"`
	ChannelName string `json:"channelName"`
	ChannelKey  string `json:"channelKey"`
	Online      bool   `json:"online"`
	ActiveState int    `json:"activeState"` // 计划应录 0/1
	RecState    int    `json:"recState"`    // 实际 0/1/2
}

// CloudSegment 云端录像片段（回放用）。
type CloudSegment struct {
	ID         int64  `json:"id"`
	SlotID     int64  `json:"slotId"`
	Format     int    `json:"format"`    // FormatPS/FormatMP4/FormatFMP4；设备侧片段为 0
	Status     int    `json:"status"`    // CloudStatusRecording/Normal/Fragment
	PeriodKey  string `json:"periodKey"` // 归属日 YYYY-MM-DD（本地时区）
	StartMs    int64  `json:"startMs"`
	EndMs      int64  `json:"endMs"`
	DurationMs int64  `json:"durationMs"`
	SizeBytes  int64  `json:"sizeBytes"`
}

// CloudRecordResult 云端录像查询结果（含回放基址）。
type CloudRecordResult struct {
	ChannelID  int64          `json:"channelId"`
	ChannelKey string         `json:"channelKey"`
	PlayBase   string         `json:"playBase"` // 例 http://ip:port/playback/<key>，前端拼 _<slot>.flv?start=&end=
	Segments   []CloudSegment `json:"segments"`
}

// Service 录制应用服务。
type Service struct {
	plans    domainrecord.Repository
	devices  device.Repository
	channels channel.Repository
	nodes    domainmedia.Repository
	live     LiveStreamer
	store    StorageClient
	stream   StreamClient

	mu         sync.Mutex // 串行化 enable/disable/reconcile，避免重复下发
	backfillMu sync.Mutex // 串行化对账补录，避免多轮并发叠加

	playMu       sync.Mutex                // 保护 playSessions
	playSessions map[int64]playbackSession // 片段id(segmentId) -> 已打开的回放源（供 stop 精确关闭）

	providers map[string]SegmentProvider // storage_kind -> 提供方
	nodeFails map[string]int             // 计划通道 key -> 当前存储节点连续失败次数（换节点判定）

	now func() time.Time // 便于测试注入；默认 time.Now
}

// playbackSession 记录某片段当前已打开的回放 VOD 源。按 segmentId 索引而非通道，
// 使切段时“停旧段、起新段”两个并发请求互不误伤（若按通道索引，stop 可能关掉刚起的新源）。
type playbackSession struct {
	channelID int64
	nodeID    string
	app       string
	stream    string
}

func NewService(plans domainrecord.Repository, devices device.Repository, channels channel.Repository, nodes domainmedia.Repository, live LiveStreamer, store StorageClient, stream StreamClient, pb DevicePlayback) *Service {
	s := &Service{plans: plans, devices: devices, channels: channels, nodes: nodes, live: live, store: store, stream: stream,
		playSessions: make(map[int64]playbackSession), nodeFails: make(map[string]int), now: time.Now}
	s.providers = map[string]SegmentProvider{
		device.StorageCloud:  cloudProvider{s: s},
		device.StorageDevice: deviceProvider{devices: devices, pb: pb},
	}
	return s
}

// providerFor 按设备存储来源选择回放提供方；未知/空按云端（历史设备默认行为）。
func (s *Service) providerFor(dev *device.Device) SegmentProvider {
	if dev != nil {
		if p, ok := s.providers[dev.StorageKind]; ok {
			return p
		}
	}
	return s.providers[device.StorageCloud]
}

// loadChannelDevice 载入通道及其设备（回放分发前统一校验归属）。
func (s *Service) loadChannelDevice(channelID int64) (*channel.Channel, *device.Device, error) {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil {
		return nil, nil, err
	}
	if ch == nil {
		return nil, nil, errors.New("通道不存在")
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil {
		return nil, nil, err
	}
	if dev == nil {
		return nil, nil, ErrDeviceNotFound
	}
	return ch, dev, nil
}

// ListDevices 设备录制总览。
func (s *Service) ListDevices(_ context.Context) ([]*DeviceRecordView, error) {
	summaries, _, err := s.devices.ListDevices(1, 10000, "", "", "", "")
	if err != nil {
		return nil, err
	}
	plans, err := s.plans.ListPlans()
	if err != nil {
		return nil, err
	}
	planByDev := make(map[int64]bool, len(plans))
	modeByDev := make(map[int64]int, len(plans))
	for _, p := range plans {
		planByDev[p.DeviceID] = p.Enabled
		modeByDev[p.DeviceID] = p.Mode
	}
	chans, err := s.plans.ListAllPlanChannels()
	if err != nil {
		return nil, err
	}
	recByDev := make(map[int64]int)
	for _, c := range chans {
		if c.RecState == domainrecord.RecStateRecording {
			recByDev[c.DeviceID]++
		}
	}

	out := make([]*DeviceRecordView, 0, len(summaries))
	for _, sm := range summaries {
		if sm.Device == nil {
			continue
		}
		added := planByDev[sm.Device.ID]
		rec := recByDev[sm.Device.ID]
		state := "not_added"
		if added {
			if rec > 0 {
				state = "recording"
			} else {
				state = "stopped"
			}
		}
		out = append(out, &DeviceRecordView{
			DeviceID: sm.Device.ID, DeviceName: sm.Device.Name, GBCode: sm.Device.GBCode,
			Online: sm.Device.Online, ChannelCount: sm.ChannelCount,
			RecordingCount: rec, Added: added, Mode: modeByDev[sm.Device.ID], State: state,
		})
	}
	return out, nil
}

// DeviceChannels 某设备的通道录像状态（展开行用）。
// 已开启录制：以录制计划通道为准（含流标识与录像状态）；
// 未开启：回退为该设备的视频通道（录像状态=未录制，流标识与开启后一致），
// 与页面契约「展开行列出该设备各视频通道」一致——任何协议（GB/ONVIF）同步出通道即可见。
func (s *Service) DeviceChannels(_ context.Context, deviceID int64) ([]*ChannelRecordView, error) {
	plan, err := s.plans.GetPlanByDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return s.deviceVideoChannels(deviceID)
	}
	chs, err := s.plans.ListPlanChannels(plan.ID)
	if err != nil {
		return nil, err
	}
	out := make([]*ChannelRecordView, 0, len(chs))
	for _, c := range chs {
		name := ""
		online := false
		if ch, e := s.channels.GetChannel(c.ChannelID); e == nil && ch != nil {
			name, online = ch.Name, ch.Online
		}
		out = append(out, &ChannelRecordView{
			ChannelID: c.ChannelID, ChannelName: name, ChannelKey: c.ChannelKey,
			Online: online, ActiveState: c.ActiveState, RecState: c.RecState,
		})
	}
	return out, nil
}

// deviceVideoChannels 未开启录制时展开行展示设备全部视频通道（录像状态=未录制）。
func (s *Service) deviceVideoChannels(deviceID int64) ([]*ChannelRecordView, error) {
	dev, err := s.devices.GetDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if dev == nil {
		return nil, ErrDeviceNotFound
	}
	chs, _, err := s.channels.ListChannels(deviceID, 1, 10000, "")
	if err != nil {
		return nil, err
	}
	out := make([]*ChannelRecordView, 0, len(chs))
	for _, ch := range chs {
		if ch.Kind != channel.KindVideoSensor {
			continue
		}
		out = append(out, &ChannelRecordView{
			ChannelID: ch.ID, ChannelName: ch.Name, ChannelKey: liveStream(dev, ch),
			Online: ch.Online, RecState: domainrecord.RecStateIdle,
		})
	}
	return out, nil
}

// Enable 开启某设备的连续录制（对其全部视频通道）。
func (s *Service) Enable(ctx context.Context, deviceID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	dev, err := s.devices.GetDevice(deviceID)
	if err != nil || dev == nil {
		return ErrDeviceNotFound
	}
	if _, err := s.pickStorageNode(); err != nil {
		return err
	}
	chans, _, err := s.channels.ListChannels(deviceID, 1, 10000, "")
	if err != nil {
		return err
	}
	// 既有计划（保留时段/时区/保留/格式配置）与既有计划通道的存储节点（保持节点亲和）。
	prev, _ := s.plans.GetPlanByDevice(dev.ID)
	prevNodeByKey := map[string]string{}
	if prev != nil {
		if pchs, err := s.plans.ListPlanChannels(prev.ID); err == nil {
			for _, pc := range pchs {
				prevNodeByKey[pc.ChannelKey] = pc.StorageNodeID
			}
		}
	}

	planChs := make([]*domainrecord.PlanChannel, 0, len(chans))
	var firstErr error
	for _, ch := range chans {
		if ch.Kind != channel.KindVideoSensor {
			continue
		}
		key := liveStream(dev, ch)
		if key == "" {
			continue
		}
		node, nerr := s.storageNodeForChannel(key, prevNodeByKey[key])
		if nerr != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("通道 %s 无可用存储节点: %w", ch.Name, nerr)
			}
			planChs = append(planChs, &domainrecord.PlanChannel{
				DeviceID: dev.ID, ChannelID: ch.ID, ChannelInternal: ch.InternalCode, ChannelKey: key,
				RecState: domainrecord.RecStateError,
			})
			continue
		}
		state := domainrecord.RecStateRecording
		rtsp, e := s.live.EnsureLive(ctx, ch.ID)
		if e != nil {
			state = domainrecord.RecStateError
			if firstErr == nil {
				firstErr = fmt.Errorf("通道 %s 取流失败: %w", ch.Name, e)
			}
		} else if e := s.store.RecordStart(ctx, node.IP, node.HTTPPort, node.Secret, key, rtsp); e != nil {
			state = domainrecord.RecStateError
			if firstErr == nil {
				firstErr = fmt.Errorf("通道 %s 启动录制失败: %w", ch.Name, e)
			}
		}
		if state == domainrecord.RecStateRecording {
			s.resetNodeFailure(key)
		}
		planChs = append(planChs, &domainrecord.PlanChannel{
			DeviceID: dev.ID, ChannelID: ch.ID, ChannelInternal: ch.InternalCode, ChannelKey: key,
			StorageNodeID: node.NodeID, RecState: state,
		})
	}

	plan, err := s.plans.UpsertPlan(&domainrecord.Plan{
		DeviceID: dev.ID, DeviceInternal: dev.InternalCode, DeviceGBCode: dev.GBCode,
		Mode: prevMode(prev), TimeZone: prevTimeZone(prev),
		RetentionDays: prevRetention(prev), RecordFormat: prevFormat(prev), Enabled: true,
	})
	if err != nil {
		return err
	}
	if err := s.plans.ReplacePlanChannels(plan.ID, planChs); err != nil {
		return err
	}
	// 设备加入云端录制后，存储来源统一切换为云端（NVR 不再走设备本地录像属性）。
	// 停止录制不回切（历史云端片段需继续可回放），详见 docs「存储来源与回放路由」。
	if dev.StorageKind != device.StorageCloud {
		if err := s.devices.SetStorageKind(dev.ID, device.StorageCloud); err != nil {
			return err
		}
	}
	return firstErr
}

// Disable 停止某设备的连续录制。
func (s *Service) Disable(ctx context.Context, deviceID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	plan, err := s.plans.GetPlanByDevice(deviceID)
	if err != nil {
		return err
	}
	if plan == nil {
		return nil
	}
	chs, err := s.plans.ListPlanChannels(plan.ID)
	if err != nil {
		return err
	}
	for _, c := range chs {
		// 按计划通道记录的存储节点停止录制（分布式部署下各通道可能落在不同节点）。
		if node, nerr := s.storageNodeByID(c.StorageNodeID); nerr == nil && node != nil {
			_ = s.store.RecordStop(ctx, node.IP, node.HTTPPort, node.Secret, c.ChannelKey)
		}
		_ = s.live.StopLive(ctx, c.ChannelID)
		_ = s.plans.SetChannelRecState(c.ChannelKey, domainrecord.RecStateIdle)
		s.resetNodeFailure(c.ChannelKey)
	}
	return s.plans.SetPlanEnabled(deviceID, false)
}

// CleanDeviceRecordings 设备删除前的录像清理（由设备服务经装配层回调）：
// 停止该设备各通道的 ZCS 录制任务并释放预览引用 → 删除云端录像片段（物理尽力而为）→ 清空计划/时段/通道记录。
func (s *Service) CleanDeviceRecordings(ctx context.Context, deviceID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	plan, err := s.plans.GetPlanByDevice(deviceID)
	if err != nil {
		return err
	}
	if plan != nil {
		chs, err := s.plans.ListPlanChannels(plan.ID)
		if err != nil {
			return err
		}
		for _, c := range chs {
			if c.ChannelKey != "" {
				if node, err := s.storageNodeByID(c.StorageNodeID); err == nil {
					_ = s.store.RecordStop(ctx, node.IP, node.HTTPPort, node.Secret, c.ChannelKey)
				}
			}
			if c.ChannelID > 0 {
				_ = s.live.StopLive(ctx, c.ChannelID)
			}
		}
	}
	if _, err := s.PurgeCloud(ctx, deviceID, 0); err != nil {
		return err
	}
	return s.plans.DeletePlanByDevice(deviceID)
}

// PlanConfig 录像计划配置视图（页面读写）。
type PlanConfig struct {
	DeviceID      int64           `json:"deviceId"`
	Mode          int             `json:"mode"`
	TimeZone      string          `json:"timeZone"`
	RetentionDays int             `json:"retentionDays"`
	RecordFormat  int             `json:"recordFormat"`
	Enabled       bool            `json:"enabled"`
	Schedules     []*ScheduleView `json:"schedules"`
}

// ScheduleView 时段规则视图。DaysOfWeek 为 CSV（0=周日..6=周六，空=每天）。
type ScheduleView struct {
	DaysOfWeek string `json:"daysOfWeek"`
	StartMin   int    `json:"startMin"`
	EndMin     int    `json:"endMin"`
}

// GetPlanConfig 读取某设备的录像计划配置（含时段）；无计划时返回默认连续配置。
func (s *Service) GetPlanConfig(_ context.Context, deviceID int64) (*PlanConfig, error) {
	plan, err := s.plans.GetPlanByDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return &PlanConfig{DeviceID: deviceID, Mode: domainrecord.ModeContinuous, TimeZone: "Asia/Shanghai", RecordFormat: domainrecord.FormatPS}, nil
	}
	scheds, err := s.plans.ListSchedules(plan.ID)
	if err != nil {
		return nil, err
	}
	out := &PlanConfig{
		DeviceID: plan.DeviceID, Mode: plan.Mode, TimeZone: plan.TimeZone,
		RetentionDays: plan.RetentionDays, RecordFormat: plan.RecordFormat, Enabled: plan.Enabled,
	}
	for _, sc := range scheds {
		out.Schedules = append(out.Schedules, &ScheduleView{DaysOfWeek: sc.DaysOfWeek, StartMin: sc.StartMin, EndMin: sc.EndMin})
	}
	return out, nil
}

// SavePlanConfig 保存某设备的录像计划配置（时段做并集归一再落库）。不改变 enabled 开关，开关走 Enable/Disable。
func (s *Service) SavePlanConfig(ctx context.Context, cfg *PlanConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg == nil || cfg.DeviceID <= 0 {
		return errors.New("设备 ID 非法")
	}
	dev, err := s.devices.GetDevice(cfg.DeviceID)
	if err != nil || dev == nil {
		return ErrDeviceNotFound
	}
	prev, _ := s.plans.GetPlanByDevice(cfg.DeviceID)
	enabled := prevModeEnabled(prev)
	mode := cfg.Mode
	if mode != domainrecord.ModeScheduled {
		mode = domainrecord.ModeContinuous
	}
	tz := cfg.TimeZone
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	format := cfg.RecordFormat
	if format == 0 {
		format = prevFormat(prev)
	}
	plan, err := s.plans.UpsertPlan(&domainrecord.Plan{
		DeviceID: dev.ID, DeviceInternal: dev.InternalCode, DeviceGBCode: dev.GBCode,
		Mode: mode, TimeZone: tz, RetentionDays: cfg.RetentionDays, RecordFormat: format, Enabled: enabled,
	})
	if err != nil {
		return err
	}
	// 归一化时段（disabled 不参与；多规则并集合并）后全量替换。
	var raw []*domainrecord.Schedule
	for _, sc := range cfg.Schedules {
		raw = append(raw, &domainrecord.Schedule{DaysOfWeek: sc.DaysOfWeek, StartMin: sc.StartMin, EndMin: sc.EndMin, Enabled: true})
	}
	normalized := normalizeSchedules(plan.ID, raw)
	return s.plans.ReplaceSchedules(plan.ID, normalized)
}

func prevModeEnabled(p *domainrecord.Plan) bool {
	if p == nil {
		return false
	}
	return p.Enabled
}

func (s *Service) Reconcile(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()

	plans, err := s.plans.ListPlans()
	if err != nil {
		return
	}
	// 源流存活集合：ZMS 不可达则不处理，避免误判导致反复重启取流。
	alive, err := s.live.AliveStreams(ctx)
	if err != nil {
		return
	}
	// 每个存储节点的在录任务：按需拉取一次、循环内复用（分布式部署下列表要按节点各取各的）。
	runningByNode := make(map[string]map[string]bool)
	runningFor := func(node *domainmedia.Node) (map[string]bool, bool) {
		if m, ok := runningByNode[node.NodeID]; ok {
			return m, true
		}
		tasks, err := s.store.RecordList(ctx, node.IP, node.HTTPPort, node.Secret)
		if err != nil {
			return nil, false // ZCS 不可达：不误判
		}
		m := make(map[string]bool, len(tasks))
		for _, t := range tasks {
			if t.Recording {
				m[t.Channel] = true
			}
		}
		runningByNode[node.NodeID] = m
		return m, true
	}

	for _, p := range plans {
		if !p.Enabled {
			continue
		}
		chs, err := s.plans.ListPlanChannels(p.ID)
		if err != nil {
			continue
		}
		// 时段判定基准：按计划时区取当前本地时间，判断该计划此刻是否应录（连续模式恒 true）。
		scheds, _ := s.plans.ListSchedules(p.ID)
		shouldRecord := scheduleShouldRecordAt(p, scheds, s.now())
		for _, c := range chs {
			// 写回"计划应录"状态，供页面区分"计划该录 vs 实际在录"。
			s.setActiveState(c.ChannelKey, c.ActiveState, boolToInt(shouldRecord))
			// 不在时段内：若正在录则停止（边沿：从未录到不录）。
			if !shouldRecord {
				if node, err := s.storageNodeByID(c.StorageNodeID); err == nil && node != nil {
					if running, ok := runningFor(node); ok && running[c.ChannelKey] {
						_ = s.store.RecordStop(ctx, node.IP, node.HTTPPort, node.Secret, c.ChannelKey)
					}
				}
				s.setState(c.ChannelKey, c.RecState, domainrecord.RecStateIdle)
				continue
			}
			// 通道录制归属节点：按计划通道记录的存储节点路由（保持亲和）；
			// 节点离线/失效或在该节点连续失败到阈值才迁到另一节点并落库。
			node := s.channelRecordNode(c)
			if node == nil {
				s.setState(c.ChannelKey, c.RecState, domainrecord.RecStateError)
				continue
			}
			running, ok := runningFor(node)
			if !ok {
				// 该节点 ZCS 不可达：本轮不动；连续失败到阈值同样换节点。
				s.failoverChannelNode(c, node)
				continue
			}
			// 1) 源流不存活，或本进程未跟踪该会话（重启后）：交给预览看护器/EnsureLive 重建，
			//    不再 Stop→Start 主动“掐流”（会连带打断正在观看的预览，且与看护器互相抢流）。
			if !alive[c.ChannelKey] || !s.live.HasSession(c.ChannelID) {
				if _, e := s.live.EnsureLive(ctx, c.ChannelID); e != nil {
					s.setState(c.ChannelKey, c.RecState, domainrecord.RecStateError)
					continue
				}
			}
			// 2) ZCS 无该任务：下发起录。
			if !running[c.ChannelKey] {
				rtsp, e := s.live.EnsureLive(ctx, c.ChannelID)
				if e != nil || s.store.RecordStart(ctx, node.IP, node.HTTPPort, node.Secret, c.ChannelKey, rtsp) != nil {
					s.setState(c.ChannelKey, c.RecState, domainrecord.RecStateError)
					s.failoverChannelNode(c, node)
					continue
				}
			}
			// 3) 流存活且任务在：正常录制。
			s.resetNodeFailure(c.ChannelKey)
			s.setState(c.ChannelKey, c.RecState, domainrecord.RecStateRecording)
		}
	}
}

// channelRecordNode 返回计划通道本次录制的存储节点：
//   - 已记录节点且在线可用 → 原节点（亲和）；
//   - 未记录节点（旧数据）→ 立即选节点并落库；
//   - 已记录节点离线/不可用 → 连续失败到阈值才迁到另一节点并落库，未到阈值返回 nil（本轮跳过）。
func (s *Service) channelRecordNode(c *domainrecord.PlanChannel) *domainmedia.Node {
	if c.StorageNodeID == "" {
		n, err := s.pickStorageNodeFor(c.ChannelKey, "")
		if err != nil {
			return nil
		}
		if err := s.plans.SetPlanChannelStorageNode(c.ChannelKey, n.NodeID); err == nil {
			c.StorageNodeID = n.NodeID
		}
		return n
	}
	if n, err := s.nodes.GetNodeByNodeID(c.StorageNodeID); err == nil && n != nil && n.Online && n.SupportsStorage() && n.HTTPPort > 0 {
		return n
	}
	return s.switchChannelNode(c)
}

// switchChannelNode 当前节点连续失败到阈值后迁到另一可用存储节点并落库（可用时不换）。
func (s *Service) switchChannelNode(c *domainrecord.PlanChannel) *domainmedia.Node {
	if s.noteNodeFailure(c.ChannelKey) < nodeFailThreshold {
		return nil
	}
	alt, err := s.pickStorageNodeFor(c.ChannelKey, c.StorageNodeID)
	if err != nil || alt.NodeID == c.StorageNodeID {
		return nil
	}
	if err := s.plans.SetPlanChannelStorageNode(c.ChannelKey, alt.NodeID); err != nil {
		return nil
	}
	log.Printf("[record] 录制节点切换：channel=%s %s → %s", c.ChannelKey, c.StorageNodeID, alt.NodeID)
	c.StorageNodeID = alt.NodeID
	s.resetNodeFailure(c.ChannelKey)
	return alt
}

// failoverChannelNode 节点可达但录制启动/查询失败：记一次失败，达阈值则换节点（下一轮生效）。
func (s *Service) failoverChannelNode(c *domainrecord.PlanChannel, node *domainmedia.Node) {
	if s.noteNodeFailure(c.ChannelKey) < nodeFailThreshold {
		return
	}
	if alt, err := s.pickStorageNodeFor(c.ChannelKey, node.NodeID); err == nil && alt.NodeID != node.NodeID {
		if err := s.plans.SetPlanChannelStorageNode(c.ChannelKey, alt.NodeID); err == nil {
			log.Printf("[record] 录制节点切换：channel=%s %s → %s", c.ChannelKey, node.NodeID, alt.NodeID)
			c.StorageNodeID = alt.NodeID
		}
	}
	s.resetNodeFailure(c.ChannelKey)
}

// SettleStaleRecordings 收敛滞留的「录制中」片段：ZCS 活跃段每约 3s 上报滚动 end，
// 若某段 end 长期不再擦新，多半是封口回调（status=2）丢失——设备断电/断流时极易发生，
// 表现为列表里出现多个「录制中」段。以 ZCS record/query 为权威把这类段落定为正常/残片。
// 不限计划是否启用（设备停录/离线后遗留的滞留行同样要收敛），由看护器周期调用。
func (s *Service) SettleStaleRecordings(ctx context.Context) {
	rows, err := s.plans.ListStaleRecordingRecords(s.now().UnixMilli() - staleRecordingMs)
	if err != nil || len(rows) == 0 {
		return
	}
	// 按（存储节点 + 通道）分组：同一节点同一通道一次 record/query 覆盖其全部滞留段。
	groups := make(map[string][]*domainrecord.CloudRecord)
	for _, r := range rows {
		if r.ChannelKey == "" {
			continue
		}
		k := r.StorageNodeID + "\x00" + r.ChannelKey
		groups[k] = append(groups[k], r)
	}
	nowMs := s.now().UnixMilli()
	for _, rs := range groups {
		node, err := s.storageNodeByID(rs[0].StorageNodeID)
		if err != nil {
			continue // 节点不可用：本组跳过
		}
		key := rs[0].ChannelKey
		fromMs := rs[0].StartMs
		for _, r := range rs {
			if r.StartMs < fromMs {
				fromMs = r.StartMs
			}
		}
		segs, err := s.store.RecordQuery(ctx, node.IP, node.HTTPPort, node.Secret, key, fromMs, nowMs)
		if err != nil {
			continue // ZCS 不可达：本通道本轮跳过，不误判
		}
		for _, u := range planSettle(rs, segs) {
			_ = s.plans.SettleCloudRecord(u.id, u.endMs, u.durationMs, u.sizeBytes, u.status)
		}
	}
}

// settleUpdate 一条「录制中」片段的收敛结果。
type settleUpdate struct {
	id         int64
	endMs      int64
	durationMs int64
	sizeBytes  int64
	status     int
}

// planSettle 依据 ZCS record/query 的权威段计算滞留「录制中」片段如何收敛：
//   - 同一 (locator, start_ms) 的段仍存在 → end 已停止滚动即已封口，回填最终时长/大小并置正常；
//   - 查不到同起始段 → 槽位已被复用或数据已不存在，原段不可回放，标记残片（保留原值）。
func planSettle(rows []*domainrecord.CloudRecord, segs []StorageSegment) []settleUpdate {
	byLocator := make(map[string]StorageSegment, len(segs))
	for _, seg := range segs {
		byLocator[seg.Locator] = seg // locator PS 为 slot:<id>，一个槽位只对应一段
	}
	out := make([]settleUpdate, 0, len(rows))
	for _, r := range rows {
		seg, ok := byLocator[r.Locator]
		if ok && seg.StartMs == r.StartMs {
			out = append(out, settleUpdate{
				id: r.ID, endMs: seg.EndMs, durationMs: seg.EndMs - seg.StartMs,
				sizeBytes: seg.SizeBytes, status: domainrecord.CloudStatusNormal,
			})
			continue
		}
		out = append(out, settleUpdate{
			id: r.ID, endMs: r.EndMs, durationMs: r.DurationMs,
			sizeBytes: r.SizeBytes, status: domainrecord.CloudStatusFragment,
		})
	}
	return out
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// setActiveState 仅在"计划应录"状态变化时写库。
func (s *Service) setActiveState(channelKey string, cur, want int) {
	if cur == want {
		return
	}
	_ = s.plans.SetChannelActiveState(channelKey, want)
}

// setState 仅在状态变化时写库，减少无谓更新。
func (s *Service) setState(channelKey string, cur, want int) {
	if cur == want {
		return
	}
	_ = s.plans.SetChannelRecState(channelKey, want)
}

// ListCloud 云端录像片段查询（web「云端录像」页用，固定查平台 ZCS 云端录像，
// 不按 storage_kind 分发；设备本地存储的录像不在该页管理）。
func (s *Service) ListCloud(ctx context.Context, channelID, fromMs, toMs int64) (*CloudRecordResult, error) {
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return nil, err
	}
	return s.listCloud(ctx, ch, dev, fromMs, toMs)
}

// ListPlayback 客户端回放片段查询：按设备存储来源分发（cloud → ZCS；device → 设备接入协议）。
func (s *Service) ListPlayback(ctx context.Context, channelID, fromMs, toMs int64) (*CloudRecordResult, error) {
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return nil, err
	}
	return s.providerFor(dev).List(ctx, ch, dev, fromMs, toMs)
}

// listCloud 云端录像片段查询（ZCS + zws_cloud_record）。
func (s *Service) listCloud(ctx context.Context, ch *channel.Channel, dev *device.Device, fromMs, toMs int64) (*CloudRecordResult, error) {
	key := liveStream(dev, ch)
	recs, err := s.plans.ListCloudRecords(ch.ID, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	segs := make([]CloudSegment, 0, len(recs))
	for _, r := range recs {
		segs = append(segs, CloudSegment{
			ID: r.ID, SlotID: r.SlotID, Format: r.Format, Status: r.Status, PeriodKey: r.PeriodKey,
			StartMs: r.StartMs, EndMs: r.EndMs,
			DurationMs: r.DurationMs, SizeBytes: r.SizeBytes,
		})
	}
	playBase := ""
	if node, e := s.pickStorageNode(); e == nil {
		// 基址供前端自行拼 `_<slot>.flv?start=&end=`（当前 Web 端未接线播放）。
		// 云端回放由 ZCS 直接出流，ZCS 无验签实现，故不带 token/exp（见 playurl 包注释）。
		playBase = playurl.CloudPlayBase(
			playurl.Node{IP: node.IP, HTTPPort: node.HTTPPort, RTSPPort: node.RTSPPort}, key)
	}
	return &CloudRecordResult{ChannelID: ch.ID, ChannelKey: key, PlayBase: playBase, Segments: segs}, nil
}

// PlaybackResult 云端回放起播结果：RTSP 地址 + 起播点/剩余时长。
type PlaybackResult struct {
	URL        string `json:"url"`
	StartMs    int64  `json:"startMs"`
	DurationMs int64  `json:"durationMs"`
	// FlvURL web 端（HTTP-FLV）直链，仅管理端事件/报警回放使用，不下发客户端。
	FlvURL string `json:"-"`
}

// WebClipResult 管理端按时间点回放结果（事件/报警「回放」按钮）。
type WebClipResult struct {
	Supported  bool   `json:"supported"`
	URL        string `json:"url,omitempty"`
	StartMs    int64  `json:"startMs,omitempty"`
	EndMs      int64  `json:"endMs,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	// Truncated 回放窗口被片段边界收裁（事件临近片段首/尾，未满前10s+后10s）。
	Truncated bool   `json:"truncated,omitempty"`
	Source    string `json:"source,omitempty"` // cloud / device
	Reason    string `json:"reason,omitempty"` // 不可回放原因（无录像/设备离线等）
}

// 事件/报警回放窗口：事件时刻前 10s 起播，后 10s 截止（§5 事件/报警回放口径）。
const (
	clipPreRollMs  = 10 * 1000
	clipPostRollMs = 10 * 1000
	// clipPendingHintMs 事件后这段时间内片段仍未封存，按「仍在写入」提示。
	clipPendingHintMs = 2 * 3600 * 1000
)

// PlaybackAt 按通道 + 时间点生成 web 可播的 HTTP-FLV 回放地址（事件/报警回放用）。
// 云端存储：找覆盖该时刻的云端片段并打开 ZCS 回放源；设备本地存储：设备侧检索片段后起播。
// 回放窗口 = [事件时刻-10s, 事件时刻+10s]，受片段边界收裁并以 Truncated 标记。
// 无录像/设备不支持时返回 Supported=false + Reason，调用方原样展示原因，不当作错误。
func (s *Service) PlaybackAt(ctx context.Context, channelID, atMs int64) (*WebClipResult, error) {
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return nil, err
	}
	if atMs <= 0 {
		return nil, errors.New("事件时间无效")
	}
	winStart, winEnd := atMs-clipPreRollMs, atMs+clipPostRollMs
	// 查询窗口比回放窗口多回看 10 分钟：用于识别“事件后片段刚封口 / 仍在写入”的相邻段。
	fromMs := winStart
	if back := atMs - 10*60*1000; back < fromMs {
		fromMs = back
	}
	provider := s.providerFor(dev)
	res, err := provider.List(ctx, ch, dev, fromMs, winEnd)
	if err != nil {
		return &WebClipResult{Source: provider.Source(), Reason: err.Error()}, nil
	}
	var seg *CloudSegment
	var lastEnd int64
	for i := range res.Segments {
		if res.Segments[i].EndMs > lastEnd {
			lastEnd = res.Segments[i].EndMs
		}
		if seg == nil && res.Segments[i].StartMs <= atMs && atMs <= res.Segments[i].EndMs {
			seg = &res.Segments[i]
		}
	}
	if seg == nil {
		// 事件时刻没有已封存片段覆盖：若最近一段刚结束不久，多半仍在写入（未封口）。
		if lastEnd > 0 && lastEnd < atMs && atMs-lastEnd <= clipPendingHintMs {
			return &WebClipResult{Source: provider.Source(), Reason: "事件时刻的录像仍在写入或尚未封存，请数分钟后重试"}, nil
		}
		return &WebClipResult{Source: provider.Source(), Reason: "该时段无录像"}, nil
	}
	startMs, endMs, truncated := clipWindowInSegment(seg, atMs)
	out, err := provider.Start(ctx, ch, dev, seg.ID, startMs, endMs)
	if err != nil {
		return &WebClipResult{Source: provider.Source(), Reason: err.Error()}, nil
	}
	url := out.FlvURL
	if url == "" {
		return &WebClipResult{Source: provider.Source(), Reason: "该存储来源暂不支持网页回放"}, nil
	}
	return &WebClipResult{
		Supported: true, URL: url,
		StartMs: out.StartMs, EndMs: out.StartMs + out.DurationMs, DurationMs: out.DurationMs,
		Truncated: truncated, Source: provider.Source(),
	}, nil
}

// clipWindowInSegment 计算事件时刻 atMs 的回放窗口 [at-10s, at+10s]，
// 并收裁到覆盖该时刻的片段 [seg.StartMs, seg.EndMs]；truncated 表示窗口被片段边界截断。
// 极端情况下（片段比窗口还短），保证窗口至少 1 秒。
func clipWindowInSegment(seg *CloudSegment, atMs int64) (startMs, endMs int64, truncated bool) {
	startMs, endMs = atMs-clipPreRollMs, atMs+clipPostRollMs
	if startMs < seg.StartMs {
		startMs = seg.StartMs
		truncated = true
	}
	if endMs > seg.EndMs {
		endMs = seg.EndMs
		truncated = true
	}
	if endMs <= startMs {
		endMs = seg.EndMs
		if endMs <= startMs {
			endMs = startMs + 1000
		}
	}
	return startMs, endMs, truncated
}

// Playback 按录像片段 + 绝对起播时间生成回放地址（客户端 API 用，校验通道归属）。
// startMs 允许落在片段内任意位置；越界自动收敛到片段边界（播放到片段末尾）。
// 按设备存储来源分发：云端（ZCS）或设备本地（NVR；GB28181 / ONVIF 已实现）。客户端只回传不透明的 segmentId。
func (s *Service) Playback(ctx context.Context, channelID, segmentID, startMs int64) (*PlaybackResult, error) {
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return nil, err
	}
	return s.providerFor(dev).Start(ctx, ch, dev, segmentID, startMs, 0)
}

// startCloud 云端片段回放（zws_cloud_record + ZCS VOD 源）。
func (s *Service) startCloud(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID, startMs, endMs int64) (*PlaybackResult, error) {
	rec, err := s.plans.GetCloudRecord(segmentID)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.ChannelID != ch.ID {
		return nil, errors.New("录像片段不存在")
	}
	return s.playbackForRecord(ctx, rec, startMs, endMs)
}

// playbackForRecord 生成可播的 RTSP 地址：先让 ZCS 打开该槽位的回放 VOD 源
// （新 ZCS 下不先打开会 404），再用 ZCS 返回的 app/stream 拼 RTSP 地址。
// 回放只走 RTSP（仅 CS 桌面客户端使用）。
func (s *Service) playbackForRecord(ctx context.Context, rec *domainrecord.CloudRecord, startMs, endMs int64) (*PlaybackResult, error) {
	if rec.SlotID <= 0 {
		return nil, errors.New("该录像片段无槽位号，暂不支持回放")
	}
	ch, err := s.channels.GetChannel(rec.ChannelID)
	if err != nil || ch == nil {
		return nil, errors.New("通道不存在")
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil || dev == nil {
		return nil, ErrDeviceNotFound
	}
	key := liveStream(dev, ch)
	if key == "" {
		return nil, errors.New("设备或通道内码缺失")
	}
	node, err := s.storageNodeByID(rec.StorageNodeID)
	if err != nil {
		return nil, err
	}
	duration := rec.DurationMs
	if duration <= 0 {
		duration = rec.EndMs - rec.StartMs
	}
	offset := startMs - rec.StartMs
	if offset < 0 {
		offset = 0
	}
	if duration > 0 && offset >= duration {
		offset = duration - 1
	}
	if offset < 0 {
		offset = 0
	}
	remain := duration - offset
	if endMs > 0 {
		// 窗口截止：endMs 为绝对时刻，折算到片段内偏移并收裁到片段边界。
		if end := endMs - rec.StartMs; end > 0 && end < duration {
			remain = end - offset
		}
	}
	if remain <= 0 {
		remain = duration
	}
	// 以对象身份为准：按“通道+段时间”向 ZCS 实时解析该段当前的对象 id，
	// 避免槽位复用后按旧槽号回放到错误的数据。
	objID, found, err := s.resolveSegmentObject(ctx, node, rec)
	if err != nil {
		return nil, fmt.Errorf("查询存储片段失败: %w", err)
	}
	if !found {
		return nil, errors.New("录像片段已失效（可能已被覆盖或删除）")
	}
	if s.stream == nil {
		return nil, errors.New("流媒体客户端未配置")
	}
	app, stream, err := s.stream.PlaybackStart(ctx, node.IP, node.HTTPPort, node.Secret, key,
		uint32(rec.SlotID), objID, offset)
	if err != nil {
		return nil, fmt.Errorf("打开回放源失败: %w", err)
	}
	// 记录本次打开的回放源（按 segmentId 索引），供 PlaybackStop 精确关闭。
	// 同时关闭该通道其它片段残留的旧源：切段时客户端 stop/start 并发，靠服务端兜底，
	// 避免旧源泄漏或多关新源。
	var stale []playbackSession
	s.playMu.Lock()
	for sid, old := range s.playSessions {
		if old.channelID == rec.ChannelID && sid != rec.ID {
			stale = append(stale, old)
			delete(s.playSessions, sid)
		}
	}
	s.playSessions[rec.ID] = playbackSession{channelID: rec.ChannelID, nodeID: node.NodeID, app: app, stream: stream}
	s.playMu.Unlock()
	for _, old := range stale {
		_ = s.stream.PlaybackStop(ctx, node.IP, node.HTTPPort, node.Secret, old.app, old.stream)
	}
	// 回放只走 RTSP（仅 CS 桌面客户端使用）；web 回放经 FlvURL（HTTP-FLV，管理端事件回放用）。
	// 地址由 playurl 统一生成：RTSP start 用毫秒、FLV start/end 用秒（ZCS 约定）。
	url, flv := playurl.CloudPlaybackURLs(
		playurl.Node{IP: node.IP, HTTPPort: node.HTTPPort, RTSPPort: node.RTSPPort},
		app, stream, offset, remain)
	return &PlaybackResult{URL: url, StartMs: rec.StartMs + offset, DurationMs: remain, FlvURL: flv}, nil
}

// StopPlayback 关闭某片段回放打开的回放源（释放 ZCS 侧资源）。
// 按设备存储来源分发；channelID<=0（旧客户端不带通道）时退回云端按片段关闭。
func (s *Service) StopPlayback(ctx context.Context, channelID, segmentID int64) error {
	if channelID <= 0 {
		return s.stopCloud(ctx, nil, nil, segmentID)
	}
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return err
	}
	return s.providerFor(dev).Stop(ctx, ch, dev, segmentID)
}

// stopCloud 关闭 ZCS 回放 VOD 源。
// segmentID>0 时只关闭该片段对应的源（切段时不会误关新源）；segmentID<=0 时
// 关闭该通道当前任意进行中的回放源（兼容旧客户端不带 segmentId 的 stop）。
func (s *Service) stopCloud(ctx context.Context, ch *channel.Channel, _ *device.Device, segmentID int64) error {
	var channelID int64
	if ch != nil {
		channelID = ch.ID
	}
	s.playMu.Lock()
	var sess playbackSession
	ok := false
	if segmentID > 0 {
		if s2, exists := s.playSessions[segmentID]; exists && (channelID <= 0 || s2.channelID == channelID) {
			sess, ok = s2, true
			delete(s.playSessions, segmentID)
		}
	} else {
		for sid, s2 := range s.playSessions {
			if s2.channelID == channelID {
				sess, ok = s2, true
				delete(s.playSessions, sid)
				break
			}
		}
	}
	s.playMu.Unlock()
	if !ok {
		return nil
	}
	node, err := s.storageNodeByID(sess.nodeID)
	if err != nil {
		return err
	}
	return s.stream.PlaybackStop(ctx, node.IP, node.HTTPPort, node.Secret, sess.app, sess.stream)
}

// resolveSegmentObject 用 ZCS record/query 以“通道 + 段时间”解析该片段当前对应的对象 id。
// 槽号会回收复用、删库会重置，因此对象身份不缓存，而在操作时向权威源（ZCS 盘上数据）实时解析：
//   - found=true：该段仍以同一 start_ms 存在，objID 可信（可能为 0，需回退按槽号）；
//   - found=false：该段已被覆盖/删除（物理数据不存在），调用方应视为“已失效”。
//
// 槽位复用后同一槽号对应的新段起始毫秒必然不同，故按 start_ms 精确匹配不会误配到新段。
func (s *Service) resolveSegmentObject(ctx context.Context, node *domainmedia.Node, rec *domainrecord.CloudRecord) (objID int64, found bool, err error) {
	if rec.ChannelKey == "" {
		return 0, false, errors.New("片段缺少通道标识")
	}
	segs, err := s.store.RecordQuery(ctx, node.IP, node.HTTPPort, node.Secret, rec.ChannelKey, rec.StartMs, rec.EndMs)
	if err != nil {
		return 0, false, err
	}
	for _, seg := range segs {
		if seg.StartMs != rec.StartMs {
			continue
		}
		if rec.SlotID > 0 && seg.SlotID != rec.SlotID {
			continue
		}
		return seg.ObjectID, true, nil
	}
	return 0, false, nil
}

// DeleteCloud 删除云端录像片段（不可恢复）：以对象身份删除 ZCS 存储，成功后才删数据库记录。
// 先用 record/query 解析该段当前对象 id：存在则按对象删除（正在回放/未封口时失败保留并提示稍后重试）；
// 不存在（已被覆盖/删除，例如数据目录重置、槽位回收）则视为已删除，直接清理记录。
func (s *Service) DeleteCloud(ctx context.Context, segmentID int64) error {
	rec, err := s.plans.GetCloudRecord(segmentID)
	if err != nil {
		return err
	}
	if rec == nil {
		return errors.New("录像片段不存在")
	}
	node, err := s.storageNodeByID(rec.StorageNodeID)
	if err != nil {
		return err
	}
	objID, found, err := s.resolveSegmentObject(ctx, node, rec)
	if err != nil {
		return fmt.Errorf("查询存储片段失败: %w", err)
	}
	if found {
		deleted, err := s.deleteObjectOrSlot(ctx, node, rec, objID)
		if err != nil {
			return fmt.Errorf("删除存储片段失败: %w", err)
		}
		if deleted < 1 {
			return errors.New("删除失败：片段可能正在播放或尚未封口，请稍后重试")
		}
	}
	// found=false：物理数据已不存在，清理平台记录即完成删除。
	if err := s.plans.DeleteCloudRecord(segmentID); err != nil {
		return fmt.Errorf("存储已删除，但记录清理失败: %w", err)
	}
	return nil
}

// PurgeCloud 全量删除云端录像：清空某通道（或某设备全部通道）的录像片段记录。
// 物理删除尽力而为：按片段所属存储节点分组，用 record/query 解析对象 id 后按对象删除
// （多节点/多盘下槽位号不跨节点唯一，不能按槽号盲删）；ZCS 不可达时只清平台记录。
func (s *Service) PurgeCloud(ctx context.Context, deviceID, channelID int64) (int64, error) {
	var chIDs []int64
	if channelID > 0 {
		chIDs = []int64{channelID}
	} else if deviceID > 0 {
		chs, _, err := s.channels.ListChannels(deviceID, 1, 100000, "")
		if err != nil {
			return 0, err
		}
		for _, ch := range chs {
			chIDs = append(chIDs, ch.ID)
		}
	} else {
		return 0, errors.New("需指定设备或通道")
	}
	var total int64
	for _, cid := range chIDs {
		recs, err := s.plans.ListCloudRecords(cid, 0, 0)
		if err != nil {
			return total, err
		}
		if len(recs) == 0 {
			continue
		}
		// 按片段所属节点分组：每个节点的对象 id 独立解析、独立删除。
		byNode := make(map[string][]*domainrecord.CloudRecord, 1)
		for _, rec := range recs {
			byNode[rec.StorageNodeID] = append(byNode[rec.StorageNodeID], rec)
		}
		for nodeID, list := range byNode {
			node, err := s.storageNodeByID(nodeID)
			if err != nil {
				continue // 节点不在线/不存在：物理删除跳过，记录照清
			}
			objs := make([]int64, 0, len(list))
			for _, rec := range list {
				if objID, found, e := s.resolveSegmentObject(ctx, node, rec); e == nil && found && objID > 0 {
					objs = append(objs, objID)
				}
			}
			for i := 0; i < len(objs); i += purgeDeleteBatch {
				end := i + purgeDeleteBatch
				if end > len(objs) {
					end = len(objs)
				}
				_, _ = s.store.RecordDeleteObjects(ctx, node.IP, node.HTTPPort, node.Secret, objs[i:end])
			}
		}
		if err := s.plans.DeleteCloudRecordsByChannel(cid); err != nil {
			return total, err
		}
		total += int64(len(recs))
	}
	return total, nil
}

// purgeDeleteBatch 单次 record/delete?objects= 的批量上限。
const purgeDeleteBatch = 200

// deleteObjectOrSlot 优先按对象 id 删除；对象 id 缺失时回退按槽号删除。
func (s *Service) deleteObjectOrSlot(ctx context.Context, node *domainmedia.Node, rec *domainrecord.CloudRecord, objID int64) (int, error) {
	if objID > 0 {
		return s.store.RecordDeleteObjects(ctx, node.IP, node.HTTPPort, node.Secret, []int64{objID})
	}
	if rec.SlotID <= 0 {
		return 0, errors.New("片段缺少槽位号")
	}
	return s.store.RecordDelete(ctx, node.IP, node.HTTPPort, node.Secret, []uint32{uint32(rec.SlotID)})
}

// recordObjectServerID 取封口回调里的统一 serverId；旧字段 mediaServerId 兼容。
func recordObjectServerID(p *RecordObjectEvent) string {
	if s := strings.TrimSpace(p.ServerID); s != "" {
		return s
	}
	return strings.TrimSpace(p.MediaServerID)
}

// IngestRecordObject 处理 ZCS on_record_object 封口回调：解析 channel_key 回填 device/channel id 后入库。
// 片段格式无关（PS/MP4/fMP4 均可登记）；PS 从 locator（"slot:<id>"）解析槽位号，非 PS 以 locator 为身份。
func (s *Service) IngestRecordObject(p *RecordObjectEvent) error {
	key := strings.TrimSpace(p.Channel)
	if key == "" {
		return errors.New("缺少 channel")
	}
	format := p.Format
	if format == 0 {
		format = domainrecord.FormatPS
	}
	locator := strings.TrimSpace(p.Locator)
	slot := p.Slot
	if slot <= 0 {
		slot = parseSlotLocator(locator)
	}
	// PS 且给了槽位但 locator 缺失：合成 "slot:<id>" 作为身份。
	if locator == "" && format == domainrecord.FormatPS && slot > 0 {
		locator = "slot:" + strconv.FormatInt(slot, 10)
	}
	if locator == "" {
		return fmt.Errorf("缺少存储定位（format=%d, locator=%q）", format, p.Locator)
	}
	devInt, chInt := splitChannelKey(key)
	var deviceID, channelID int64
	if dev, err := s.devices.GetDeviceByInternalCode(devInt); err == nil && dev != nil {
		deviceID = dev.ID
	}
	if ch, err := s.channels.GetChannelByInternalCode(chInt); err == nil && ch != nil {
		channelID = ch.ID
	}
	status := p.Status
	if status < domainrecord.CloudStatusRecording || status > domainrecord.CloudStatusFragment {
		status = domainrecord.CloudStatusNormal
	}
	duration := p.DurationMs
	if duration <= 0 {
		duration = p.EndTime - p.StartTime
	}
	return s.plans.UpsertCloudRecord(&domainrecord.CloudRecord{
		DeviceID: deviceID, ChannelID: channelID,
		DeviceInternal: devInt, ChannelInternal: chInt, ChannelKey: key,
		Format: format, Locator: locator, SlotID: slot,
		PeriodKey: periodKeyOf(p.StartTime, s.planTimeZone(deviceID)),
		StartMs:   p.StartTime, EndMs: p.EndTime,
		DurationMs: duration, SizeBytes: p.FileSize,
		StorageNodeID: s.resolveRecordObjectNodeID(p), Status: status,
	})
}

// resolveRecordObjectNodeID 解析封口回调所属存储节点的 node_id：
// 优先按 <ip>_<serverId> 精确匹配已注册节点；回调未带 ip 或 ip 与注册值不一致时，
// 退而按 serverId 在存储节点里匹配（同机多实例场景下仍能落到正确节点）。
func (s *Service) resolveRecordObjectNodeID(p *RecordObjectEvent) string {
	ip := strings.TrimSpace(p.IP)
	sid := recordObjectServerID(p)
	candidate := domainmedia.NodeID(ip, sid)
	if n, err := s.nodes.GetNodeByNodeID(candidate); err == nil && n != nil && n.SupportsStorage() {
		return n.NodeID
	}
	if sid != "" {
		if nodes, err := s.nodes.ListNodes(domainmedia.NodeTypeStorage); err == nil {
			for _, n := range nodes {
				if n != nil && n.ServerID == sid {
					return n.NodeID
				}
			}
		}
	}
	return candidate
}

// BackfillCloud 对账补录：以 ZCS record/query 为准，把漏收封口回调的已封口 PS 段补进 zws_cloud_record。
// 只插入缺失片段（按 (channel_key, slot_id) 判重），**不覆盖** webhook 已登记的记录
// （status/时长/大小原样保留，避免把"残片"洗成"正常"）；ZCS 不可达时跳过，不阻断看护器。
func (s *Service) BackfillCloud(ctx context.Context) {
	s.backfillMu.Lock()
	defer s.backfillMu.Unlock()

	plans, err := s.plans.ListPlans()
	if err != nil {
		return
	}
	now := time.Now().UnixMilli()
	from := now - backfillLookbackMs
	for _, p := range plans {
		if !p.Enabled {
			continue
		}
		chs, err := s.plans.ListPlanChannels(p.ID)
		if err != nil {
			continue
		}
		for _, c := range chs {
			// 对账打向该通道录制所属节点（多节点部署下各通道分散在不同 ZCS 上）。
			node, err := s.storageNodeByID(c.StorageNodeID)
			if err != nil {
				continue // 所属节点不可用：本通道本轮跳过
			}
			devInt, chInt := splitChannelKey(c.ChannelKey)
			for t := from; t < now; t += backfillSliceMs {
				end := t + backfillSliceMs
				if end > now {
					end = now
				}
				segs, err := s.store.RecordQuery(ctx, node.IP, node.HTTPPort, node.Secret, c.ChannelKey, t, end)
				if err != nil {
					break // ZCS 不可达：本通道本轮放弃
				}
				for _, seg := range segs {
					format := seg.Format
					if format == 0 {
						format = domainrecord.FormatPS
					}
					locator := strings.TrimSpace(seg.Locator)
					slot := seg.SlotID
					if slot <= 0 {
						slot = parseSlotLocator(locator)
					}
					if locator == "" && format == domainrecord.FormatPS && slot > 0 {
						locator = "slot:" + strconv.FormatInt(slot, 10)
					}
					if locator == "" {
						continue // 无稳定身份，跳过（避免不同段互相覆盖）
					}
					_ = s.plans.CreateCloudRecordIfAbsent(&domainrecord.CloudRecord{
						DeviceID: c.DeviceID, ChannelID: c.ChannelID,
						DeviceInternal: devInt, ChannelInternal: chInt, ChannelKey: c.ChannelKey,
						Format: format, Locator: locator, SlotID: slot,
						PeriodKey: periodKeyOf(seg.StartMs, p.TimeZone),
						StartMs:   seg.StartMs, EndMs: seg.EndMs,
						DurationMs: seg.EndMs - seg.StartMs, SizeBytes: seg.SizeBytes,
						StorageNodeID: node.NodeID, Status: domainrecord.CloudStatusNormal,
					})
				}
			}
		}
	}
}

// parseSlotLocator 从 ZCS locator（PS 为 "slot:<id>"）解析槽位号；非法返回 0。
func parseSlotLocator(locator string) int64 {
	const prefix = "slot:"
	locator = strings.TrimSpace(locator)
	if !strings.HasPrefix(locator, prefix) {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(locator[len(prefix):]), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// periodKeyOf 把段起始毫秒（UTC）按指定时区格式化为归属日 YYYY-MM-DD。
func periodKeyOf(startMs int64, tz string) string {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.Local
	}
	return time.UnixMilli(startMs).In(loc).Format("2006-01-02")
}

// planTimeZone 取设备录像计划配置的时区；无计划/未配置时回退默认。仅供回调登记时算归属日。
func (s *Service) planTimeZone(deviceID int64) string {
	const def = "Asia/Shanghai"
	if deviceID <= 0 {
		return def
	}
	if p, err := s.plans.GetPlanByDevice(deviceID); err == nil && p != nil && p.TimeZone != "" {
		return p.TimeZone
	}
	return def
}

// 复用既有计划配置（prev 可能为 nil）。
func prevMode(p *domainrecord.Plan) int {
	if p == nil {
		return domainrecord.ModeContinuous
	}
	return p.Mode
}

func prevTimeZone(p *domainrecord.Plan) string {
	if p == nil || p.TimeZone == "" {
		return "Asia/Shanghai"
	}
	return p.TimeZone
}

func prevRetention(p *domainrecord.Plan) int {
	if p == nil {
		return 0
	}
	return p.RetentionDays
}

func prevFormat(p *domainrecord.Plan) int {
	if p == nil || p.RecordFormat == 0 {
		return domainrecord.FormatPS
	}
	return p.RecordFormat
}

func (s *Service) pickStorageNode() (*domainmedia.Node, error) {
	return s.pickStorageNodeFor("", "")
}

// pickStorageNodeFor 按通道键选存储节点（容量/槽位打分 + 哈希亲和，见 nodepick.go）。
func (s *Service) pickStorageNodeFor(key, excludeNodeID string) (*domainmedia.Node, error) {
	nodes, err := s.nodes.ListNodes(domainmedia.NodeTypeStorage)
	if err != nil {
		return nil, err
	}
	n := pickStorageNodeFor(nodes, key, excludeNodeID)
	if n == nil {
		return nil, ErrNoStorageNode
	}
	return n, nil
}

// storageNodeForChannel 取计划通道的存储节点：既有节点在线可用则沿用（保持亲和），
// 否则按通道键重新打分选节点。
func (s *Service) storageNodeForChannel(key, preferredNodeID string) (*domainmedia.Node, error) {
	if preferredNodeID != "" {
		if n, err := s.nodes.GetNodeByNodeID(preferredNodeID); err == nil && n != nil && n.Online && n.SupportsStorage() && n.HTTPPort > 0 {
			return n, nil
		}
	}
	return s.pickStorageNodeFor(key, "")
}

// noteNodeFailure 记录计划通道在当前存储节点上的连续失败次数（调用方持 s.mu）。
func (s *Service) noteNodeFailure(key string) int {
	s.nodeFails[key]++
	return s.nodeFails[key]
}

// resetNodeFailure 清零连续失败计数（调用方持 s.mu）。
func (s *Service) resetNodeFailure(key string) { delete(s.nodeFails, key) }

// storageNodeByID 按节点标识取存储节点；缺失/查不到时回退首台在线节点（兼容旧数据）。
// 分布式部署下片段操作必须打到片段所属节点，不能统一用“第一台”。
func (s *Service) storageNodeByID(nodeID string) (*domainmedia.Node, error) {
	if nodeID = strings.TrimSpace(nodeID); nodeID != "" {
		if n, err := s.nodes.GetNodeByNodeID(nodeID); err == nil && n != nil && n.SupportsStorage() {
			return n, nil
		}
	}
	return s.pickStorageNode()
}

// liveStream 与预览一致的流标识：<设备内码>_<通道内码>（= ZCS channel）。
func liveStream(dev *device.Device, ch *channel.Channel) string {
	d := strings.TrimSpace(dev.InternalCode)
	c := strings.TrimSpace(ch.InternalCode)
	if d == "" || c == "" {
		return ""
	}
	return d + "_" + c
}

func splitChannelKey(key string) (devInt, chInt string) {
	if i := strings.Index(key, "_"); i >= 0 {
		return key[:i], key[i+1:]
	}
	return key, ""
}
