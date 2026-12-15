// Package preview 预览取流编排：GB28181 走「选媒体节点→开 RTP→SIP INVITE」；
// ONVIF 走「取 RTSP 地址→媒体节点拉流代理」。
//
// 稳定性设计（“稳如泰山”）：
//  1. 流生命周期用**引用计数**：网页观看者（viewer 租约）+ 录制（recording）。
//     预览关闭/录制关闭只释放自己的引用，不会互相“掐流”。
//  2. **看护器**每 5s 巡检：以 ZMS media/list 的真实码率与 GOP 增长判定存活与关键帧；
//     发现流丢失/断流/长期无 I 帧时自动重建（GB: 重新 INVITE；ONVIF: 重拉代理），
//     重试用指数退避，设备离线时暂停重试。同一流名重建，播放地址不变，前端可自愈。
//  3. 网页观看者需周期心跳（前端 20s），45s 无心跳自动释放，覆盖关页面/崩溃等异常。
//  4. Start 返回前**尽力等待首关键帧**（最长 10s），减少“转圈”等待；失败也返回地址由播放器兜底。
//  5. 媒体节点故障切换时，心跳响应会带回新地址，前端自动切播。
package preview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"zweb-server/internal/application/playurl"
	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	domainmedia "zweb-server/internal/domain/media"
	"zweb-server/internal/gbsip"
)

var (
	ErrChannelNotFound  = errors.New("通道不存在")
	ErrNotGBChannel     = errors.New("仅 GB28181 通道支持预览")
	ErrSIPDisabled      = errors.New("GB28181 SIP 未启用")
	ErrONVIFDisabled    = errors.New("ONVIF 接入未启用")
	ErrPluginDisabled   = errors.New("插件接入未启用")
	ErrUnsupportedLive  = errors.New("该接入方式暂不支持预览")
	ErrNoProfile        = errors.New("通道缺少媒体 profile，请先同步设备")
	ErrNoMediaNode      = errors.New("无在线的媒体节点")
	ErrInternalCodeMiss = errors.New("设备或通道内码缺失")
)

const liveApp = "live"

// 看护参数。
const (
	viewerLease       = 45 * time.Second // 观看者心跳租约（前端 20s 一次）
	superviseInterval = 5 * time.Second  // 巡检周期
	streamGrace       = 20 * time.Second // 新建流宽限期（首关键帧慢也先不判死）
	dataStale         = 12 * time.Second // 无码率超时（判定断流）
	gopStale          = 30 * time.Second // 关键帧不新鲜超时（判定无 I 帧，播放必卡；放宽避免长 GOP 误判）
	readyWait         = 3 * time.Second  // Start 等待首关键帧的最长时间（快速返回，其余交给播放器/看护器）
	readyPoll         = 500 * time.Millisecond
	healMinDelay      = 5 * time.Second
	healMaxDelay      = 60 * time.Second
	deviceOfflineWait = 15 * time.Second // 设备离线时暂停重试的间隔
	callTimeout       = 8 * time.Second
	// nodeSwitchFails 同一会话在当前媒体节点上连续自愈失败达到该次数才换节点。
	nodeSwitchFails = 3
)

// MediaClient 媒体节点操作（ZMS WebAPI），由 infrastructure 实现。
type MediaClient interface {
	OpenRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string, tcpMode int) (int, error)
	CloseRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string) error
	CloseStream(ctx context.Context, ip string, httpPort int, secret, app, stream string) error
	// StreamStats 返回 app 下各流运行态（码率/GOP/帧率），看护器判存活与关键帧。
	StreamStats(ctx context.Context, ip string, httpPort int, secret, app string) (map[string]domainmedia.StreamStat, error)
	// AddStreamProxy 让媒体节点以 RTSP 拉流方式代理源流（ONVIF 预览），返回代理 key。
	AddStreamProxy(ctx context.Context, ip string, httpPort int, secret, app, stream, sourceURL string) (string, error)
	// DelStreamProxy 按代理 key 删除拉流代理。
	DelStreamProxy(ctx context.Context, ip string, httpPort int, secret, key string) error
}

// Inviter SIP 预览能力（gbsip.Manager 实现）。
type Inviter interface {
	InvitePlay(deviceID, channelGBID, sdpBody, ssrc, stream, streamMode string) error
	CloseInvite(stream string) error
	Domain() string
}

// PluginStreamer 插件取流 IPC（切片 H，由 plugaccess 装配注入；核心不含插件时为空）。
// 传输方式由插件返回：rtp_push 表示插件已向给定 ZMS RTP 口推流；rtsp_url 表示
// 插件给出 RTSP 地址，由 preview 侧经 ZMS 拉流代理接管。
type PluginStreamer interface {
	// Start 请求插件起流。instanceID 定位插件实例（经 agent 反代），返回实际 transport（rtp_push / rtsp_url）。
	Start(ctx context.Context, instanceID string, deviceID int64, externalID, channelKey, stream, role string, push *PluginPush) (*PluginStream, error)
	// Stop 停止插件取流（该通道的所有码流句柄）。
	Stop(ctx context.Context, instanceID string, deviceID int64, externalID, channelKey, stream string) error
}

// PluginPush 传给插件的 ZMS 收流参数。
type PluginPush struct {
	SDPIP   string
	RTPPort int
	Mode    string
}

// PluginStream 插件返回的流源。
type PluginStream struct {
	Transport string // rtp_push / rtsp_url
	RTSPURL   string
}

// ONVIFStreamer ONVIF 取流地址（application/onvif.Service 经 main 适配注入）。
type ONVIFStreamer interface {
	StreamURI(ctx context.Context, deviceID int64, profileToken string) (string, error)
}

// StreamResult 预览结果：流标识 + 各协议播放地址。
type StreamResult struct {
	Stream string            `json:"stream"`
	URLs   map[string]string `json:"urls"`
}

// SessionInfo 活动媒体会话（排障用：谁在看哪路、落在哪个节点、播放地址、健康状态）。
type SessionInfo struct {
	Stream          string            `json:"stream"`
	App             string            `json:"app"`
	DeviceID        int64             `json:"deviceId"`
	DeviceName      string            `json:"deviceName"`
	ChannelID       int64             `json:"channelId"`
	ChannelName     string            `json:"channelName"`
	MediaServerID   int64             `json:"mediaServerId"`
	MediaServerName string            `json:"mediaServerName"`
	NodeIP          string            `json:"nodeIp"`
	HTTPPort        int               `json:"httpPort"`
	State           string            `json:"state"`
	Viewers         int               `json:"viewers"`
	Recording       bool              `json:"recording"`
	Healthy         bool              `json:"healthy"`
	HealFails       int               `json:"healFails"`
	CreatedAt       int64             `json:"createdAt"`
	LastAliveAt     int64             `json:"lastAliveAt"`
	URLs            map[string]string `json:"urls"`
}

type session struct {
	node     domainmedia.Node
	app      string
	stream   string
	protocol string

	// 协议还原参数（自愈重建用）
	proxyKey     string // ONVIF / 插件 rtsp_url 回退时的拉流代理 key
	gbDeviceID   string // GB 设备国标码
	gbChannelID  string // GB 通道国标码
	profileToken string // ONVIF 码流 profile token
	pluginExtID  string // 插件侧 device_uid
	pluginChKey  string // 插件侧通道号（external_key）
	pluginRole   string // 插件码流选择（main/sub）
	pluginInstID string // 插件实例 ID（定位 agent 反代基址）

	deviceID  int64
	channelID int64

	// 引用与租约
	viewers      int
	lastViewerAt int64 // 最近一次观看者心跳(ms)
	recording    bool

	// 健康与自愈（均在 s.mu 下读写）
	createdAt     int64
	lastAliveAt   int64
	lastSeenAt    int64 // 最近一次在 ZMS 列表中看到（容忍偶发漏报）
	lastDataAt    int64
	lastGop       int64 // 仅日志展示（环缓存占用，会饱和）
	lastProgBytes int64 // 最近一次 totalBytes（单调入流量）
	lastProgAt    int64 // totalBytes 最近变化时间（判"流有进展"）
	healthy       bool
	healFails     int
	nextHealAt    int64
	healing       bool
}

func (sess *session) hasRefs() bool { return sess.viewers > 0 || sess.recording }

// Service 预览应用服务。
type Service struct {
	channels channel.Repository
	devices  device.Repository
	nodes    domainmedia.Repository
	inviter  Inviter
	media    MediaClient
	onvif    ONVIFStreamer
	plugin   PluginStreamer

	seq      atomic.Int64
	createMu sync.Mutex // 串行化“新建会话”，避免并发双击建出两路
	mu       sync.Mutex
	sessions map[string]*session
	// streamLocks 按流名串行化“远程起流/回收/自愈”，避免快速 关→开 时旧的异步回收
	// 把刚建好的新流（同名 RTP/代理）拆掉。锁本身按流名惰性创建，互不阻塞。
	streamLocks map[string]*sync.Mutex
}

func NewService(channels channel.Repository, devices device.Repository, nodes domainmedia.Repository, inviter Inviter, media MediaClient, onvif ONVIFStreamer) *Service {
	return &Service{
		channels: channels, devices: devices, nodes: nodes, inviter: inviter, media: media, onvif: onvif,
		sessions:    make(map[string]*session),
		streamLocks: make(map[string]*sync.Mutex),
	}
}

// SetPluginStreamer 注入插件取流 IPC（plugaccess 编入时由 cmd/server 调用）。
func (s *Service) SetPluginStreamer(p PluginStreamer) { s.plugin = p }

// streamLock 取（或惰性创建）某路流的串行锁，用于把同名流的远程起流/回收/自愈互斥。
func (s *Service) streamLock(stream string) *sync.Mutex {
	s.mu.Lock()
	l := s.streamLocks[stream]
	if l == nil {
		l = &sync.Mutex{}
		s.streamLocks[stream] = l
	}
	s.mu.Unlock()
	return l
}

// Start 开始预览某通道（观看者引用），按协议取流：GB 走 SIP INVITE，ONVIF 走媒体节点 RTSP 拉流代理。
// role 仅 ONVIF 有多个码流时生效（main/sub/third），空表示主码流。
func (s *Service) Start(ctx context.Context, channelID int64, role string) (*StreamResult, error) {
	ch, dev, binding, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	stream := liveStreamRole(dev, ch, role)
	if stream == "" {
		return nil, ErrInternalCodeMiss
	}

	s.mu.Lock()
	if sess, ok := s.sessions[stream]; ok {
		sess.viewers++
		sess.lastViewerAt = time.Now().UnixMilli()
		urls := playURLs(sess.node, sess.app, sess.stream)
		needHeal := !sess.healthy && sess.nextHealAt == 0
		s.mu.Unlock()
		if needHeal {
			s.triggerHeal(stream)
		}
		return &StreamResult{Stream: stream, URLs: urls}, nil
	}
	s.mu.Unlock()

	// 新建：串行化，避免并发重复建流。
	s.createMu.Lock()
	defer s.createMu.Unlock()
	s.mu.Lock()
	if sess, ok := s.sessions[stream]; ok {
		sess.viewers++
		sess.lastViewerAt = time.Now().UnixMilli()
		urls := playURLs(sess.node, sess.app, sess.stream)
		s.mu.Unlock()
		return &StreamResult{Stream: stream, URLs: urls}, nil
	}
	s.mu.Unlock()

	// 起流与“发布到 sessions”必须与回收互斥：否则旧的异步回收可能在建流后被 publish 前
	// 抢到锁，把刚建好的流拆掉（快速关→开 的核心竞态）。
	l := s.streamLock(stream)
	l.Lock()
	defer l.Unlock()
	s.mu.Lock()
	if sess, ok := s.sessions[stream]; ok { // 等锁期间可能已被同流其它请求建好
		sess.viewers++
		sess.lastViewerAt = time.Now().UnixMilli()
		urls := playURLs(sess.node, sess.app, sess.stream)
		s.mu.Unlock()
		return &StreamResult{Stream: stream, URLs: urls}, nil
	}
	s.mu.Unlock()

	sess, err := s.create(ctx, dev, binding, ch, role, stream)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	sess.viewers = 1
	sess.lastViewerAt = now
	s.mu.Lock()
	s.sessions[stream] = sess
	s.mu.Unlock()

	// 尽力等待首关键帧，减少网页“转圈”；超时也返回地址由播放器兜底。
	s.waitReady(ctx, sess)
	return &StreamResult{Stream: stream, URLs: playURLs(sess.node, sess.app, stream)}, nil
}

// ViewerHeartbeat 网页观看者心跳：续租；返回当前播放地址（媒体节点切换时前端可自动切播）。
func (s *Service) ViewerHeartbeat(channelID int64, role string) (*StreamResult, error) {
	ch, dev, _, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	stream := liveStreamRole(dev, ch, role)
	s.mu.Lock()
	sess, ok := s.sessions[stream]
	if !ok {
		s.mu.Unlock()
		return nil, ErrChannelNotFound
	}
	sess.lastViewerAt = time.Now().UnixMilli()
	if sess.viewers == 0 {
		sess.viewers = 1
	}
	urls := playURLs(sess.node, sess.app, sess.stream)
	needHeal := !sess.healthy && sess.nextHealAt == 0
	s.mu.Unlock()
	if needHeal {
		s.triggerHeal(stream)
	}
	return &StreamResult{Stream: stream, URLs: urls}, nil
}

// Stop 停止预览（释放观看者引用）：仍有录制引用时保流不关；无引用才真正回收。
func (s *Service) Stop(ctx context.Context, channelID int64, role string) error {
	ch, dev, binding, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	stream := liveStreamRole(dev, ch, role)
	if stream == "" {
		return ErrInternalCodeMiss
	}
	if s.release(stream) {
		return nil
	}
	// 会话不在内存（如服务重启）：尽量用在线节点回收一次，清理可能的残留流。
	// 但若此刻同名流已被新一次 start 建好（快速关→开），不能把新流拆掉。
	proto := binding.Protocol
	if n, e := s.pickNode(); e == nil {
		l := s.streamLock(stream)
		l.Lock()
		s.mu.Lock()
		_, exists := s.sessions[stream]
		s.mu.Unlock()
		if !exists {
			if proto == device.ProtocolPlugin && s.plugin != nil {
				_ = s.plugin.Stop(ctx, binding.PluginInstanceID, dev.ID, binding.ExternalID, ch.ExternalKey, stream)
			}
			_ = s.closeRemote(ctx, *n, proto, stream, "")
		}
		l.Unlock()
	}
	return nil
}

// EnsureRecording 录制取流（录制引用）：确保流存在并尽量健康，返回 ZMS RTSP 地址。
// 不等待首关键帧（由看护器异步自愈），避免录制巡检被长时间阻塞。
func (s *Service) EnsureRecording(ctx context.Context, channelID int64) (string, error) {
	ch, dev, binding, err := s.resolve(channelID)
	if err != nil {
		return "", err
	}
	stream := liveStream(dev, ch)
	if stream == "" {
		return "", ErrInternalCodeMiss
	}
	s.mu.Lock()
	if sess, ok := s.sessions[stream]; ok {
		sess.recording = true
		rtsp := playURLs(sess.node, sess.app, sess.stream)["rtsp"]
		needHeal := !sess.healthy && sess.nextHealAt == 0
		s.mu.Unlock()
		if needHeal {
			s.triggerHeal(stream)
		}
		return rtsp, nil
	}
	s.mu.Unlock()

	s.createMu.Lock()
	defer s.createMu.Unlock()
	s.mu.Lock()
	if sess, ok := s.sessions[stream]; ok {
		sess.recording = true
		rtsp := playURLs(sess.node, sess.app, sess.stream)["rtsp"]
		s.mu.Unlock()
		return rtsp, nil
	}
	s.mu.Unlock()

	l := s.streamLock(stream)
	l.Lock()
	defer l.Unlock()
	s.mu.Lock()
	if sess, ok := s.sessions[stream]; ok { // 等锁期间可能已被建好
		sess.recording = true
		rtsp := playURLs(sess.node, sess.app, sess.stream)["rtsp"]
		s.mu.Unlock()
		return rtsp, nil
	}
	s.mu.Unlock()

	sess, err := s.create(ctx, dev, binding, ch, "", stream)
	if err != nil {
		return "", err
	}
	sess.recording = true
	s.mu.Lock()
	s.sessions[stream] = sess
	s.mu.Unlock()
	return playURLs(sess.node, sess.app, stream)["rtsp"], nil
}

// ReleaseRecording 释放录制引用（仍有人观看时保流不关）。
func (s *Service) ReleaseRecording(ctx context.Context, channelID int64) error {
	ch, dev, _, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	stream := liveStream(dev, ch)
	s.release(stream)
	return nil
}

// release 释放一个观看者引用；返回是否仍需保流（true=还保留会话）。
func (s *Service) release(stream string) bool {
	s.mu.Lock()
	sess, ok := s.sessions[stream]
	if !ok {
		s.mu.Unlock()
		return true
	}
	if sess.viewers > 0 {
		sess.viewers--
	}
	if sess.hasRefs() {
		s.mu.Unlock()
		return true
	}
	delete(s.sessions, stream)
	s.mu.Unlock()
	go s.closeSession(sess)
	return false
}

// Supervise 预览看护器：周期巡检所有会话，自动清理无引用会话并自愈断流。
func (s *Service) Supervise(ctx context.Context) {
	ticker := time.NewTicker(superviseInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.inspect(ctx)
		}
	}
}

// inspect 单轮巡检。
func (s *Service) inspect(ctx context.Context) {
	s.mu.Lock()
	if len(s.sessions) == 0 {
		s.mu.Unlock()
		return
	}
	snaps := make([]*session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		snaps = append(snaps, sess)
	}
	s.mu.Unlock()

	// 汇总所有在线媒体节点的流运行态（多节点：按会话所属节点取各自统计）。
	statsByNode := make(map[int64]map[string]domainmedia.StreamStat)
	nodes, nerr := s.nodes.ListNodes(domainmedia.NodeTypeMedia)
	if nerr != nil {
		log.Printf("[preview] 巡检查询媒体节点列表失败（跳过本轮判定）: %v", nerr)
		return
	}
	for _, node := range nodes {
		if node == nil || !node.Online || node.HTTPPort <= 0 {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, callTimeout)
		st, err := s.media.StreamStats(cctx, node.IP, node.HTTPPort, node.Secret, liveApp)
		cancel()
		if err != nil {
			log.Printf("[preview] 巡检查询 ZMS 失败（跳过该节点）: node=%s err=%v", node.IP, err)
			continue
		}
		statsByNode[node.ID] = st
	}
	if len(statsByNode) == 0 {
		return
	}

	now := time.Now().UnixMilli()
	toClose := make([]*session, 0)
	for _, sess := range snaps {
		s.mu.Lock()
		if s.sessions[sess.stream] != sess {
			s.mu.Unlock()
			continue
		}
		// 观看者租约过期（关页面/崩溃未发 stop）。
		if sess.viewers > 0 && now-sess.lastViewerAt > viewerLease.Milliseconds() {
			log.Printf("[preview] 观看者租约过期，释放 viewer：stream=%s viewers=%d", sess.stream, sess.viewers)
			sess.viewers = 0
		}
		if !sess.hasRefs() {
			delete(s.sessions, sess.stream)
			s.mu.Unlock()
			toClose = append(toClose, sess)
			continue
		}

		st, ok := statsByNode[sess.node.ID][sess.stream]
		if ok {
			sess.lastSeenAt = now
			if st.GopCount > sess.lastGop {
				sess.lastGop = st.GopCount // 仅用于日志：环缓存占用会饱和，不代表关键帧新鲜度
			}
			// 用单调入流量 totalBytes 判断"源在出流"：GopCount 是 GOP 环缓存当前个数
			// （受 gop_target_gops 限制，满即恒定），拿它判新鲜度会在 ~gopStale 后必然误判，
			// 触发无谓的自愈重建，反过来打断上游（GB 重新 INVITE）并让录制出现断帧/时间戳跳变。
			if st.TotalBytes != sess.lastProgBytes {
				sess.lastProgBytes = st.TotalBytes
				sess.lastProgAt = now
			}
			if st.BytesSpeed > 0 {
				sess.lastDataAt = now
			}
		}
		startupOK := now-sess.createdAt < streamGrace.Milliseconds()
		dataOK := sess.lastDataAt > 0 && now-sess.lastDataAt <= dataStale.Milliseconds()
		progressOK := sess.lastProgAt > 0 && now-sess.lastProgAt <= gopStale.Milliseconds()
		// ZMS media/list 偶发漏报（如换 GOP 的瞬间）：短时间内消失不算断流。
		absentTolerable := !ok && sess.lastSeenAt > 0 && now-sess.lastSeenAt <= dataStale.Milliseconds()
		healthy := startupOK || (ok && dataOK && progressOK) || absentTolerable
		prevHealthy := sess.healthy
		sess.healthy = healthy
		if healthy {
			sess.lastAliveAt = now
			sess.healFails = 0
			sess.nextHealAt = 0
			if !prevHealthy && sess.lastGop > 0 {
				log.Printf("[preview] 流恢复：stream=%s gop=%d", sess.stream, sess.lastGop)
			}
			s.mu.Unlock()
			continue
		}
		// 不健康：按退避重试重建（设备离线则暂停）。
		if now < sess.nextHealAt || sess.healing {
			s.mu.Unlock()
			continue
		}
		dev, derr := s.devices.GetDevice(sess.deviceID)
		offline := derr == nil && dev != nil && !dev.Online
		if offline {
			sess.nextHealAt = now + deviceOfflineWait.Milliseconds()
			s.mu.Unlock()
			continue
		}
		sess.healing = true
		sess.nextHealAt = now + backoff(sess.healFails).Milliseconds()
		s.mu.Unlock()
		log.Printf("[preview] 流异常，自愈重建：stream=%s proto=%s dataOK=%v progressOK=%v fails=%d",
			sess.stream, sess.protocol, dataOK, progressOK, sess.healFails)
		go s.heal(sess)
	}

	for _, sess := range toClose {
		s.closeSession(sess)
	}
}

// triggerHeal 立即安排一次自愈（不做退避，供 Start/心跳发现不健康时触发）。
func (s *Service) triggerHeal(stream string) {
	s.mu.Lock()
	sess, ok := s.sessions[stream]
	if !ok || sess.healing {
		s.mu.Unlock()
		return
	}
	sess.healing = true
	s.mu.Unlock()
	log.Printf("[preview] 命中不健康会话，立即自愈：stream=%s", stream)
	go s.heal(sess)
}

// maybeSwitchNode 自愈时决定是否换媒体节点：当前节点离线/不可用，或同一会话连续自愈
// 失败达到 nodeSwitchFails 次。换节点后清空旧节点残留，并把 sess.node 指向新节点；
// 心跳/起播返回的地址随 sess.node 变化，前端据心跳响应自动切播。
// 只在会话内保持亲和：正常时（未达阈值且节点在线）不换。
func (s *Service) maybeSwitchNode(sess *session, fails int) bool {
	needSwitch := fails >= nodeSwitchFails
	if !needSwitch {
		if n, err := s.nodes.GetNode(sess.node.ID); err != nil || n == nil || !n.Online || !n.SupportsLive() || n.HTTPPort <= 0 {
			needSwitch = true
		}
	}
	if !needSwitch {
		return false
	}
	alt, err := s.pickNodeFor(sess.stream, sess.node.ID)
	if err != nil || alt == nil || alt.ID == sess.node.ID {
		return false
	}
	s.mu.Lock()
	old := sess.node
	oldProxy := sess.proxyKey
	sess.node = *alt
	sess.proxyKey = ""
	sess.healFails = 0
	sess.healthy = false
	sess.lastSeenAt = 0
	sess.lastProgBytes = 0
	sess.lastProgAt = 0
	sess.lastDataAt = 0
	sess.createdAt = time.Now().UnixMilli()
	s.mu.Unlock()
	log.Printf("[preview] 媒体节点切换：stream=%s %s(%s) → %s(%s)", sess.stream, old.Name, old.IP, alt.Name, alt.IP)
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if sess.protocol == device.ProtocolPlugin && s.plugin != nil {
		_ = s.plugin.Stop(ctx, sess.pluginInstID, sess.deviceID, sess.pluginExtID, sess.pluginChKey, sess.stream)
	}
	_ = s.closeRemote(ctx, old, sess.protocol, sess.stream, oldProxy)
	return true
}

// heal 重建一路流（保持流名不变，播放地址不变）。
func (s *Service) heal(sess *session) {
	s.mu.Lock()
	fails := sess.healFails
	s.mu.Unlock()

	// 与回收互斥：等锁期间该会话若已被回收（关→开 快速切换），不再重建，直接退出。
	l := s.streamLock(sess.stream)
	l.Lock()
	defer l.Unlock()
	s.mu.Lock()
	stillMine := s.sessions[sess.stream] == sess
	s.mu.Unlock()
	if !stillMine {
		return
	}

	var err error
	switched := s.maybeSwitchNode(sess, fails)
	if switched {
		fails = 0
	}
	switch sess.protocol {
	case device.ProtocolGB28181:
		err = s.healGB(sess)
	case device.ProtocolONVIF:
		err = s.healONVIF(sess)
	case device.ProtocolPlugin:
		err = s.healPlugin(sess)
	default:
		err = ErrUnsupportedLive
	}

	s.mu.Lock()
	sess.healing = false
	if err != nil {
		sess.healFails = fails + 1
		sess.nextHealAt = time.Now().Add(backoff(sess.healFails)).UnixMilli()
	} else {
		sess.healFails = 0
		sess.createdAt = time.Now().UnixMilli() // 重建后给一个宽限期
	}
	s.mu.Unlock()
	if err != nil {
		log.Printf("[preview] 自愈失败：stream=%s err=%v（第 %d 次，%s 后重试）", sess.stream, err, fails+1, backoff(fails+1))
	}
}

func (s *Service) healGB(sess *session) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	_ = s.inviter.CloseInvite(sess.stream)
	_ = s.media.CloseRTP(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.app, sess.stream)
	_ = s.media.CloseStream(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.app, sess.stream)

	port, err := s.media.OpenRTP(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.app, sess.stream, 0)
	if err != nil {
		return fmt.Errorf("重开收流失败: %w", err)
	}
	ssrc := gbsip.PlaySSRC(s.inviter.Domain(), int(s.seq.Add(1)))
	sdp := gbsip.BuildPlaySDP(sess.gbDeviceID, sess.node.IP, port, ssrc, "UDP")
	if err := s.inviter.InvitePlay(sess.gbDeviceID, sess.gbChannelID, sdp, ssrc, sess.stream, "UDP"); err != nil {
		return fmt.Errorf("重新 INVITE 失败: %w", err)
	}
	return nil
}

func (s *Service) healONVIF(sess *session) error {
	if s.onvif == nil {
		return ErrONVIFDisabled
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if sess.proxyKey != "" {
		_ = s.media.DelStreamProxy(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.proxyKey)
	}
	_ = s.media.CloseStream(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.app, sess.stream)

	rtsp, err := s.onvif.StreamURI(ctx, sess.deviceID, sess.profileToken)
	if err != nil {
		return fmt.Errorf("重新获取取流地址失败: %w", err)
	}
	key, err := s.media.AddStreamProxy(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.app, sess.stream, rtsp)
	if err != nil {
		// 代理已存在但仍在出流的场景：视为可用，不重复清理。
		if st, e2 := s.media.StreamStats(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, liveApp); e2 == nil {
			if v, ok := st[sess.stream]; ok && v.BytesSpeed > 0 {
				s.mu.Lock()
				sess.proxyKey = ""
				s.mu.Unlock()
				return nil
			}
		}
		return fmt.Errorf("重建拉流代理失败: %w", err)
	}
	s.mu.Lock()
	sess.proxyKey = key
	s.mu.Unlock()
	return nil
}

// healPlugin 重建插件流：先通知插件停旧流、删代理/关 RTP，再重新起流。
func (s *Service) healPlugin(sess *session) error {
	if s.plugin == nil {
		return ErrPluginDisabled
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	_ = s.plugin.Stop(ctx, sess.pluginInstID, sess.deviceID, sess.pluginExtID, sess.pluginChKey, sess.stream)
	if sess.proxyKey != "" {
		_ = s.media.DelStreamProxy(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.proxyKey)
	}
	_ = s.media.CloseRTP(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.app, sess.stream)
	_ = s.media.CloseStream(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, sess.app, sess.stream)

	return s.startPlugin(ctx, sess.node, sess.stream, sess.pluginInstID, sess.pluginExtID, sess.pluginChKey, sess.pluginRole, sess)
}

// create 按协议新建一路流（不含引用计数与等待）。
func (s *Service) create(ctx context.Context, dev *device.Device, binding *device.Binding, ch *channel.Channel, role, stream string) (*session, error) {
	node, err := s.pickNodeFor(stream, 0)
	if err != nil {
		return nil, err
	}
	sess := &session{
		node: *node, app: liveApp, stream: stream, protocol: binding.Protocol,
		deviceID: dev.ID, channelID: ch.ID, createdAt: time.Now().UnixMilli(),
	}
	switch binding.Protocol {
	case device.ProtocolGB28181:
		if s.inviter == nil {
			return nil, ErrSIPDisabled
		}
		sess.gbDeviceID = binding.ExternalID
		sess.gbChannelID = ch.GBCode
		if err := s.startGB(ctx, *node, binding, ch, liveApp, stream); err != nil {
			return nil, err
		}
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return nil, ErrONVIFDisabled
		}
		token, err := s.onvifProfileToken(ch.ID, role)
		if err != nil {
			return nil, err
		}
		sess.profileToken = token
		rtsp, err := s.onvif.StreamURI(ctx, dev.ID, token)
		if err != nil {
			return nil, fmt.Errorf("获取取流地址失败: %w", err)
		}
		key, err := s.media.AddStreamProxy(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream, rtsp)
		if err != nil {
			// 服务重启后残留代理仍在出流：直接复用（播放地址相同）。
			if st, e2 := s.media.StreamStats(ctx, node.IP, node.HTTPPort, node.Secret, liveApp); e2 == nil {
				if v, ok := st[stream]; ok && v.BytesSpeed > 0 {
					key = ""
				} else {
					return nil, fmt.Errorf("媒体节点拉流失败: %w", err)
				}
			} else {
				return nil, fmt.Errorf("媒体节点拉流失败: %w", err)
			}
		}
		sess.proxyKey = key
	case device.ProtocolPlugin:
		if s.plugin == nil {
			return nil, ErrPluginDisabled
		}
		sess.pluginExtID = binding.ExternalID
		sess.pluginChKey = ch.ExternalKey
		sess.pluginInstID = binding.PluginInstanceID
		// role=third 等插件不支持的码流按主码流处理（插件仅区分 main/sub）。
		sess.pluginRole = pluginRole(role)
		if err := s.startPlugin(ctx, *node, stream, sess.pluginInstID, sess.pluginExtID, sess.pluginChKey, sess.pluginRole, sess); err != nil {
			return nil, err
		}
	default:
		return nil, ErrUnsupportedLive
	}
	return sess, nil
}

// pluginRole 将通用 role 归一到插件约定的 main/sub（码流选择，非 ZMS 流名）。
func pluginRole(role string) string {
	if role == channel.RoleSub {
		return "sub"
	}
	return "main"
}

// startPlugin 起一路插件流：优先让插件 SDK 私有协议取流并推 RTP/PS 到 ZMS 收流口；
// 插件回退 rtsp_url 时由 ZMS 拉流代理接管。两种方式的播放地址相同。
func (s *Service) startPlugin(ctx context.Context, node domainmedia.Node, stream, instanceID, extID, channelKey, role string, sess *session) error {
	// 清理同名残留（上次未正常回收的 RTP 收流槽/流），避免插件推流到旧槽位。
	_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
	_ = s.media.CloseStream(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
	port, err := s.media.OpenRTP(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream, 0)
	if err != nil {
		return fmt.Errorf("开启插件收流口失败: %w", err)
	}
	// 插件推流目标用 hook_ip（ZMS 自报的可达地址，容器/NAT 场景与 IP 不同）。
	sdpIP := node.HookIP
	if strings.TrimSpace(sdpIP) == "" {
		sdpIP = node.IP
	}
	src, err := s.plugin.Start(ctx, instanceID, sess.deviceID, extID, channelKey, stream, role,
		&PluginPush{SDPIP: sdpIP, RTPPort: port, Mode: "UDP"})
	if err != nil {
		_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
		return fmt.Errorf("插件开始取流失败: %w", err)
	}
	if src != nil && src.Transport == "rtsp_url" {
		if strings.TrimSpace(src.RTSPURL) == "" {
			_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
			return errors.New("插件未返回可用的 RTSP 流源")
		}
		key, err := s.media.AddStreamProxy(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream, src.RTSPURL)
		if err != nil {
			_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
			return fmt.Errorf("插件 RTSP 拉流代理失败: %w", err)
		}
		sess.proxyKey = key
	}
	return nil
}

// startGB GB28181 取流：清理同名残留 → 开 RTP → SIP INVITE。
func (s *Service) startGB(ctx context.Context, node domainmedia.Node, binding *device.Binding, ch *channel.Channel, app, stream string) error {
	// 先清理同名残留（历史 BYE 未落地/设备仍往旧端口推流时，避免“僵尸流”占位导致无关键帧）。
	_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, app, stream)
	_ = s.media.CloseStream(ctx, node.IP, node.HTTPPort, node.Secret, app, stream)
	port, err := s.media.OpenRTP(ctx, node.IP, node.HTTPPort, node.Secret, app, stream, 0)
	if err != nil {
		return fmt.Errorf("开启收流失败: %w", err)
	}
	ssrc := gbsip.PlaySSRC(s.inviter.Domain(), int(s.seq.Add(1)))
	sdp := gbsip.BuildPlaySDP(binding.ExternalID, node.IP, port, ssrc, "UDP")
	if err := s.inviter.InvitePlay(binding.ExternalID, ch.GBCode, sdp, ssrc, stream, "UDP"); err != nil {
		_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, app, stream)
		return fmt.Errorf("发起预览失败: %w", err)
	}
	return nil
}

// waitReady 尽力等待首关键帧（GOP 出现即认为可播），最多 readyWait。
func (s *Service) waitReady(ctx context.Context, sess *session) {
	deadline := time.Now().Add(readyWait)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return
		}
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		stats, err := s.media.StreamStats(cctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, liveApp)
		cancel()
		if err == nil {
			if st, ok := stats[sess.stream]; ok && (st.TotalBytes > 0 || st.BytesSpeed > 0) {
				s.mu.Lock()
				nowMs := time.Now().UnixMilli()
				sess.lastGop = st.GopCount
				sess.lastProgBytes = st.TotalBytes
				sess.lastProgAt = nowMs
				sess.lastDataAt = nowMs
				sess.lastAliveAt = nowMs
				sess.healthy = true
				s.mu.Unlock()
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(readyPoll):
		}
	}
}

// closeSession 真正回收一路流（GB: BYE+关 RTP；ONVIF: 删代理；随后关流）。
func (s *Service) closeSession(sess *session) {
	// 与起流/自愈互斥（同名流）。等锁期间若同名流已被新会话接管（快速 关→开），
	// 绝不能拆：新会话的 startGB/AddStreamProxy 已清理过残留，本次回收直接跳过。
	l := s.streamLock(sess.stream)
	l.Lock()
	defer l.Unlock()
	s.mu.Lock()
	cur, exists := s.sessions[sess.stream]
	s.mu.Unlock()
	if exists && cur != sess {
		log.Printf("[preview] 跳过回收：stream=%s 已被新会话接管", sess.stream)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if sess.protocol == device.ProtocolPlugin && s.plugin != nil {
		_ = s.plugin.Stop(ctx, sess.pluginInstID, sess.deviceID, sess.pluginExtID, sess.pluginChKey, sess.stream)
	}
	s.closeRemote(ctx, sess.node, sess.protocol, sess.stream, sess.proxyKey)
	log.Printf("[preview] 回收会话：stream=%s proto=%s", sess.stream, sess.protocol)
}

func (s *Service) closeRemote(ctx context.Context, node domainmedia.Node, proto, stream, proxyKey string) error {
	switch proto {
	case device.ProtocolGB28181:
		if s.inviter != nil {
			_ = s.inviter.CloseInvite(stream)
		}
		_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
	case device.ProtocolONVIF:
		if proxyKey != "" {
			_ = s.media.DelStreamProxy(ctx, node.IP, node.HTTPPort, node.Secret, proxyKey)
		}
	}
	if proto == device.ProtocolPlugin {
		// 插件 rtsp_url 回退时删拉流代理；rtp_push 时关 RTP 收流口（两种都幂等）。
		if proxyKey != "" {
			_ = s.media.DelStreamProxy(ctx, node.IP, node.HTTPPort, node.Secret, proxyKey)
		}
		_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
	}
	return s.media.CloseStream(ctx, node.IP, node.HTTPPort, node.Secret, liveApp, stream)
}

func backoff(fails int) time.Duration {
	d := healMinDelay
	for i := 0; i < fails && d < healMaxDelay; i++ {
		d *= 2
	}
	if d > healMaxDelay {
		d = healMaxDelay
	}
	return d
}

// onvifProfileToken 取通道指定码流的 profile token（role 为空按主码流；找不到再回落主码流/默认码流）。
func (s *Service) onvifProfileToken(channelID int64, role string) (string, error) {
	profiles, err := s.channels.ListProfiles(channelID)
	if err != nil {
		return "", err
	}
	want := role
	if want == "" {
		want = channel.RoleMain
	}
	var mainToken, defaultToken, firstToken string
	for _, p := range profiles {
		var sel struct {
			ProfileToken string `json:"profileToken"`
		}
		if json.Unmarshal([]byte(p.Selector), &sel) != nil || sel.ProfileToken == "" {
			continue
		}
		if firstToken == "" {
			firstToken = sel.ProfileToken
		}
		if p.Role == want {
			return sel.ProfileToken, nil
		}
		if p.Role == channel.RoleMain && mainToken == "" {
			mainToken = sel.ProfileToken
		}
		if p.IsDefault && defaultToken == "" {
			defaultToken = sel.ProfileToken
		}
	}
	switch {
	case mainToken != "":
		return mainToken, nil
	case defaultToken != "":
		return defaultToken, nil
	case firstToken != "":
		return firstToken, nil
	}
	return "", ErrNoProfile
}

// ListSessions 当前活动媒体会话（排障用）。先取快照再补名称，避免持锁查库。
func (s *Service) ListSessions() []SessionInfo {
	s.mu.Lock()
	snaps := make([]session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		snaps = append(snaps, *sess)
	}
	s.mu.Unlock()

	out := make([]SessionInfo, 0, len(snaps))
	for _, sess := range snaps {
		state := "live"
		if !sess.healthy {
			state = "recovering"
		}
		info := SessionInfo{
			Stream: sess.stream, App: sess.app,
			DeviceID: sess.deviceID, ChannelID: sess.channelID,
			MediaServerID: sess.node.ID, MediaServerName: sess.node.Name,
			NodeIP: sess.node.IP, HTTPPort: sess.node.HTTPPort,
			State: state, Viewers: sess.viewers, Recording: sess.recording,
			Healthy: sess.healthy, HealFails: sess.healFails,
			CreatedAt: sess.createdAt, LastAliveAt: sess.lastAliveAt,
			URLs: playURLs(sess.node, sess.app, sess.stream),
		}
		if d, err := s.devices.GetDevice(sess.deviceID); err == nil && d != nil {
			info.DeviceName = d.Name
		}
		if c, err := s.channels.GetChannel(sess.channelID); err == nil && c != nil {
			info.ChannelName = c.Name
		}
		out = append(out, info)
	}
	return out
}

func (s *Service) resolve(channelID int64) (*channel.Channel, *device.Device, *device.Binding, error) {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil || ch == nil {
		return nil, nil, nil, ErrChannelNotFound
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil || dev == nil {
		return nil, nil, nil, ErrChannelNotFound
	}
	b, err := s.devices.GetBindingByDevice(dev.ID)
	if err != nil || b == nil {
		return nil, nil, nil, ErrUnsupportedLive
	}
	return ch, dev, b, nil
}

// HasSession 本进程是否已跟踪某通道的媒体会话（录制看护器判断是否需要重建）。
func (s *Service) HasSession(channelID int64) bool {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil || ch == nil {
		return false
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil || dev == nil {
		return false
	}
	stream := liveStream(dev, ch)
	if stream == "" {
		return false
	}
	s.mu.Lock()
	_, ok := s.sessions[stream]
	s.mu.Unlock()
	return ok
}

// AliveStreams 返回当前在 ZMS 上有数据的 live 流名集合（录制看护器判断源流存活用）。
// 多节点：汇总全部在线媒体节点的统计（流可能落在任意节点）。
func (s *Service) AliveStreams(ctx context.Context) (map[string]bool, error) {
	nodes, err := s.nodes.ListNodes(domainmedia.NodeTypeMedia)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool)
	okNodes := 0
	for _, node := range nodes {
		if node == nil || !node.Online || node.HTTPPort <= 0 {
			continue
		}
		stats, err := s.media.StreamStats(ctx, node.IP, node.HTTPPort, node.Secret, liveApp)
		if err != nil {
			log.Printf("[preview] 查询媒体节点流列表失败 node=%s: %v", node.IP, err)
			continue
		}
		okNodes++
		for name, st := range stats {
			if st.BytesSpeed > 0 {
				out[name] = true
			}
		}
	}
	if okNodes == 0 {
		return nil, ErrNoMediaNode
	}
	return out, nil
}

// pickNode 选一台在线媒体节点（用于不绑定流的回收/兜底场景）。
func (s *Service) pickNode() (*domainmedia.Node, error) {
	return s.pickNodeFor("", 0)
}

// pickNodeFor 选在线流媒体节点（最小连接数 + 亲和）：
//   - 以节点负载（心跳上报流数与本进程活动会话数取大者）最小者优先；
//   - 并列时按 (stream, 节点 id) 哈希打散，同一路流稳定落在同一节点；
//   - 节点必须在线、具备流媒体能力（media/all）且 HTTP 端口有效；excludeID>0 时尽量避开（自愈换节点用）。
func (s *Service) pickNodeFor(stream string, excludeID int64) (*domainmedia.Node, error) {
	nodes, err := s.nodes.ListNodes(domainmedia.NodeTypeMedia)
	if err != nil {
		return nil, err
	}
	sessions := make(map[int64]int, len(nodes))
	s.mu.Lock()
	for _, sess := range s.sessions {
		sessions[sess.node.ID]++
	}
	s.mu.Unlock()
	cand := make([]*domainmedia.Node, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.Online && n.SupportsLive() && n.HTTPPort > 0 {
			cand = append(cand, n)
		}
	}
	if excludeID > 0 && len(cand) > 1 {
		rest := make([]*domainmedia.Node, 0, len(cand))
		for _, n := range cand {
			if n.ID != excludeID {
				rest = append(rest, n)
			}
		}
		if len(rest) > 0 {
			cand = rest
		}
	}
	if len(cand) == 0 {
		return nil, ErrNoMediaNode
	}
	sort.SliceStable(cand, func(i, j int) bool {
		if li, lj := nodeLoad(cand[i], sessions[cand[i].ID]), nodeLoad(cand[j], sessions[cand[j].ID]); li != lj {
			return li < lj
		}
		return nodeHash(stream, cand[i].ID) < nodeHash(stream, cand[j].ID)
	})
	return cand[0], nil
}

// nodeLoad 节点连接负载：心跳上报的当前流数与本进程会话数取大者，
// 兼顾多控制面实例（心跳流数为全量）与单实例刚起播尚未心跳的短暂空窗。
func nodeLoad(n *domainmedia.Node, localSessions int) int {
	if n != nil && n.Streams > localSessions {
		return n.Streams
	}
	return localSessions
}

func nodeHash(stream string, nodeID int64) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(stream))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(strconv.FormatInt(nodeID, 10)))
	return h.Sum64()
}

// liveStream 统一流标识：<设备内码>_<通道内码>（与存储 channel_key 一致）。
func liveStream(dev *device.Device, ch *channel.Channel) string {
	d := strings.TrimSpace(dev.InternalCode)
	c := strings.TrimSpace(ch.InternalCode)
	if d == "" || c == "" {
		return ""
	}
	return d + "_" + c
}

// liveStreamRole 流标识按码流区分：主码流沿用 <设备内码>_<通道内码>（与录制/存储 channel_key 一致），
// 非主码流追加角色后缀，避免同一通道不同码流复用同一会话/地址。
func liveStreamRole(dev *device.Device, ch *channel.Channel, role string) string {
	base := liveStream(dev, ch)
	if base == "" || role == "" || role == channel.RoleMain {
		return base
	}
	return base + "_" + role
}

// playURLs 直播地址由 playurl 统一生成（ZMS：flv/ws/hls/rtsp/whep）。
func playURLs(node domainmedia.Node, app, stream string) map[string]string {
	return playurl.LiveURLs(playurl.Node{IP: node.IP, HTTPPort: node.HTTPPort, RTSPPort: node.RTSPPort}, app, stream)
}
