// Package playurl 是播放地址拼装的唯一出口：直播 / 设备侧回放 / 云端回放三类地址
// 都在这里生成，并对需要验签的流追加防盗链签名（token/exp）。
//
// 签名的生效范围：ZMS 拉流的直播与设备侧回放（密钥经 media 节点下发到 ZMS）。
// ZCS 云端回放没有验签实现（closed/storage 源码无鉴权），因此云端地址不追加 token/exp，
// 由平台网络边界保护；这一点在 CloudPlaybackURLs / CloudPlayBase 的注释里写明。
//
// 时间单位约定：平台 API 一律毫秒；URL 参数里 RTSP 的 start= 用毫秒（ZCS 约定），
// FLV 的 start=/end= 用秒（ZMS/ZCS FLV 路由约定），换算只在具备必要信息的调用方完成。
package playurl

import (
	"fmt"
	"strconv"
	"strings"
)

// defaultRTSPPort RTSP 端口缺省值（媒体节点注册会带真实端口，此值仅兜底）。
const defaultRTSPPort = 8554

// Node 播放服务端地址（ZMS 直播/设备回放与 ZCS 云端回放共用）。
type Node struct {
	IP       string
	HTTPPort int
	RTSPPort int
}

func (n Node) httpBase() string { return "http://" + n.IP + ":" + strconv.Itoa(n.HTTPPort) }

func (n Node) rtspBase() string {
	port := n.RTSPPort
	if port <= 0 {
		port = defaultRTSPPort
	}
	return "rtsp://" + n.IP + ":" + strconv.Itoa(port)
}

// LiveURLs 直播地址（ZMS）：flv / ws-flv / hls / rtsp / whep，按防盗链签名。
func LiveURLs(n Node, app, stream string) map[string]string {
	httpBase := n.httpBase()
	return map[string]string{
		"flv":  Append(fmt.Sprintf("%s/%s/%s.flv", httpBase, app, stream), app, stream),
		"ws":   Append(fmt.Sprintf("ws://%s:%d/%s/%s.flv", n.IP, n.HTTPPort, app, stream), app, stream),
		"hls":  Append(fmt.Sprintf("%s/%s/%s.m3u8", httpBase, app, stream), app, stream),
		"rtsp": Append(fmt.Sprintf("%s/%s/%s", n.rtspBase(), app, stream), app, stream),
		"whep": Append(fmt.Sprintf("%s/index/api/whep?app=%s&stream=%s", httpBase, app, stream), app, stream),
	}
}

// StreamPlaybackURLs 设备侧回放地址（设备录像经 ZMS 转出，签名同直播）：rtsp / flv / hls。
func StreamPlaybackURLs(n Node, app, stream string) map[string]string {
	httpBase := n.httpBase()
	return map[string]string{
		"rtsp": Append(fmt.Sprintf("%s/%s/%s", n.rtspBase(), app, stream), app, stream),
		"flv":  Append(fmt.Sprintf("%s/%s/%s.flv", httpBase, app, stream), app, stream),
		"hls":  Append(fmt.Sprintf("%s/%s/%s.m3u8", httpBase, app, stream), app, stream),
	}
}

// CloudPlaybackURLs 云端回放地址（ZCS VOD 源，不签名，见包注释）。
// offsetMs 为片段内起播偏移，remainMs 为剩余时长：RTSP 的 start 用毫秒，FLV 的 start/end 用秒。
func CloudPlaybackURLs(n Node, app, stream string, offsetMs, remainMs int64) (rtsp, flv string) {
	rtsp = fmt.Sprintf("%s/%s/%s?start=%d", n.rtspBase(), app, stream, offsetMs)
	flv = fmt.Sprintf("%s/%s/%s.flv?start=%d&end=%d",
		n.httpBase(), app, stream, offsetMs/1000, (offsetMs+remainMs)/1000)
	return rtsp, flv
}

// CloudPlayBase 云端片段播放入口基址（不签名）：前端按 `_<slot>.flv?start=&end=` 自行拼接。
func CloudPlayBase(n Node, channelKey string) string {
	return fmt.Sprintf("%s/playback/%s", n.httpBase(), channelKey)
}

// Signer 由基础设施层的密钥管理器实现。
type Signer interface {
	// Enabled 是否启用签名。
	Enabled() bool
	// SignToken 返回 app/stream 的签名 token 与过期时间（Unix 秒）。
	SignToken(app, stream string) (token string, exp int64, ok bool)
}

var current Signer

// Configure 注册全局签名器（启动时调用一次）。传 nil 表示禁用。
func Configure(s Signer) { current = s }

// Enabled 当前是否启用签名。
func Enabled() bool { return current != nil && current.Enabled() }

// Append 给 rawURL 追加 token/exp 查询参数；未启用或无法签名时原样返回。
// 已有查询串（如 rtsp 的 ?start= 或 flv 的 ?start=&end=）时用 & 追加。
func Append(rawURL, app, stream string) string {
	if rawURL == "" || current == nil || !current.Enabled() {
		return rawURL
	}
	tok, exp, ok := current.SignToken(app, stream)
	if !ok || tok == "" {
		return rawURL
	}
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return rawURL + sep + "token=" + tok + "&exp=" + strconv.FormatInt(exp, 10)
}
