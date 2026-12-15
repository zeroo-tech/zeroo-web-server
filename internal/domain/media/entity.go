// Package media 媒体与存储节点的领域模型（E 切片）：ZMS 媒体节点、ZCS 存储节点。
// 节点由服务 hook 自注册，页面只改名+查看状态；secret 敏感字段永不出参。
package media

import "strings"

// MediaServer 媒体节点（ZMS）。
type MediaServer struct {
	ID            int64  `json:"id"`
	MediaServerID string `json:"mediaServerId"`
	Name          string `json:"name"`
	IP            string `json:"ip"`
	HookIP        string `json:"hookIp"`
	Secret        string `json:"-"`
	HTTPPort      int    `json:"httpPort"`
	HTTPSSLPort   int    `json:"httpSslPort"`
	RTSPPort      int    `json:"rtspPort"`
	RTSPSSLPort   int    `json:"rtspSslPort"`
	RTMPPort      int    `json:"rtmpPort"`
	RTMPSSLPort   int    `json:"rtmpSslPort"`
	SRTPort       int    `json:"srtPort"`
	WebRTCPortMin int    `json:"webrtcPortMin"`
	WebRTCPortMax int    `json:"webrtcPortMax"`
	EnableRTSP    bool   `json:"enableRtsp"`
	EnableRTMP    bool   `json:"enableRtmp"`
	EnableHLS     bool   `json:"enableHls"`
	EnableSRT     bool   `json:"enableSrt"`
	EnableWebRTC  bool   `json:"enableWebrtc"`
	Version       string `json:"version"`
	Online        bool   `json:"online"`
	LastHB        int64  `json:"lastHb"`
	CreateTime    string `json:"createTime"`
	UpdateTime    string `json:"updateTime"`
}

// StorageNodeID 统一存储节点标识：`<ip>_<server_id>`。
// ZCS 的 server_id 缺省相同（zcs_server），靠对外 IP 区分不同节点的分布式部署；
// ip 为空时（老版本 hook 未上报）退回 server_id 本身。
func StorageNodeID(ip, serverID string) string {
	ip = strings.TrimSpace(ip)
	sid := strings.TrimSpace(serverID)
	if ip == "" {
		return sid
	}
	if sid == "" {
		sid = "zcs_server"
	}
	return ip + "_" + sid
}

// StorageNode 存储节点（ZCS）。
type StorageNode struct {
	ID          int64  `json:"id"`
	NodeID      string `json:"nodeId"`
	Name        string `json:"name"`
	IP          string `json:"ip"`
	HookIP      string `json:"hookIp"`
	Secret      string `json:"-"`
	HTTPPort    int    `json:"httpPort"`
	RTSPPort    int    `json:"rtspPort"`
	CapacityGB  int64  `json:"capacityGb"`
	UsedGB      int64  `json:"usedGb"`
	Slots       int    `json:"slots"`
	FreeSlots   int    `json:"freeSlots"`
	PlaybackApp string `json:"playbackApp"`
	Version     string `json:"version"`
	Online      bool   `json:"online"`
	LastHB      int64  `json:"lastHb"`
	CreateTime  string `json:"createTime"`
	UpdateTime  string `json:"updateTime"`
}

// StreamStat ZMS 上某一路流的运行态（看护器健康判定用）。
// BytesSpeed 为最近秒级码率；TotalBytes 为累计入流量（单调递增，适合判"流是否在进展"）。
// 注意：GopCount 是 GOP 环缓存当前个数（受 gop_target_gops 限制，会饱和），**不能**用来
// 判断"是否有新关键帧"——看护器请改用 TotalBytes 变化判进展。
type StreamStat struct {
	Stream     string  `json:"stream"`
	BytesSpeed int64   `json:"bytesSpeed"`
	TotalBytes int64   `json:"totalBytes"`
	GopCount   int64   `json:"gopCount"`
	VideoFps   float64 `json:"videoFps"`
	Readers    int     `json:"totalReaderCount"`
	AliveSec   int64   `json:"aliveSecond"`
}

// Repository 节点仓储。
type Repository interface {
	UpsertMediaServer(m *MediaServer) (*MediaServer, error)
	GetMediaServer(id int64) (*MediaServer, error)
	ListMediaServers() ([]*MediaServer, error)
	RenameMediaServer(id int64, name string) error
	// DeleteMediaServer 仅删除离线节点（条件删除，在线则不删）；返回是否真正删除。
	DeleteMediaServer(id int64) (bool, error)

	UpsertStorageNode(n *StorageNode) (*StorageNode, error)
	GetStorageNode(id int64) (*StorageNode, error)
	// GetStorageNodeByNodeID 按节点标识（<ip>_<server_id>）取节点，片段回放/删除按片段所属节点路由用。
	GetStorageNodeByNodeID(nodeID string) (*StorageNode, error)
	ListStorageNodes() ([]*StorageNode, error)
	RenameStorageNode(id int64, name string) error
	// DeleteStorageNode 仅删除离线节点（条件删除，在线则不删）；并连带删除该节点名下
	// 云端录像片段记录（zws_cloud_record.storage_node_id 为字符串快照）。返回是否真正删除。
	DeleteStorageNode(id int64) (bool, error)

	// SweepNodesOffline 心跳超时置离线（两类节点一起处理），返回置离线行数。
	SweepNodesOffline(cutoffMS int64) (int64, error)
}
