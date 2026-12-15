// Package media 媒体/存储节点应用服务：hook 自注册入库、列表、改名、离线巡检。
// ZMF 统一节点：一个进程一条注册（node_id = <ip>_<server_id>，type = media/storage/all）。
// application 只依赖 domain/media。
package media

import (
	"errors"
	"fmt"
	"strings"
	"time"

	domainmedia "zweb-server/internal/domain/media"
)

const timeLayout = "2006-01-02 15:04:05"

// NodeOfflineWindow 心跳超时窗口：心跳 30s×3。超过即置离线。
const NodeOfflineWindow = 90 * time.Second

var (
	ErrNameRequired = errors.New("名称不能为空")
	ErrNodeNotFound = errors.New("节点不存在，请刷新后重试")
	ErrNodeOnline   = errors.New("在线节点不可删除，请先停止对应服务")
)

// HookPayload 节点 hook 上报载荷（ZMF on_node_* 统一载荷；兼容旧 on_server_* / on_storage_*）。
type HookPayload struct {
	Version string `json:"version"`
	// Type 节点角色：media/storage/all；新统一 hook 必填，旧 hook 按事件名兜底。
	Type string `json:"type"`
	// Mode 部署形态：media-alone/storage-alone/media-storage-all。
	Mode string `json:"mode"`
	// ServerID 实例标识（同机多实例必须不同），节点标识由平台拼 ip_serverId。
	ServerID string `json:"serverId"`
	// MediaServerID 旧版上报字段（ZMS/ZCS 各报各的），仅兼容旧 hook。
	MediaServerID string `json:"mediaServerId"`
	IP            string `json:"ip"`
	HookIP        string `json:"hookIp"`
	Secret        string `json:"secret"`

	HTTPPort      int `json:"httpPort"`
	HTTPSSLPort   int `json:"httpSslPort"`
	RTSPPort      int `json:"rtspPort"`
	RTSPSSLPort   int `json:"rtspSslPort"`
	RTMPPort      int `json:"rtmpPort"`
	RTMPSSLPort   int `json:"rtmpSslPort"`
	SRTPort       int `json:"srtPort"`
	WebRTCPortMin int `json:"webrtcPortMin"`
	WebRTCPortMax int `json:"webrtcPortMax"`

	EnableRTSP   bool `json:"enableRtsp"`
	EnableRTMP   bool `json:"enableRtmp"`
	EnableHLS    bool `json:"enableHls"`
	EnableSRT    bool `json:"enableSrt"`
	EnableWebRTC bool `json:"enableWebrtc"`

	CapacityGB int64 `json:"capacityGb"`
	UsedGB     int64 `json:"usedGb"`
	Slots      int   `json:"slots"`
	FreeSlots  int   `json:"freeSlots"`

	// 负载快照（选节点最小连接数用；可缺省=0）。
	Streams     int `json:"streams"`
	Readers     int `json:"readers"`
	RecordTasks int `json:"recordTasks"`
}

// Service 节点应用服务。
type Service struct {
	repo domainmedia.Repository
	now  func() time.Time
}

func NewService(repo domainmedia.Repository) *Service { return &Service{repo: repo, now: time.Now} }

// ListMediaServers 媒体节点列表（type = media/all）。
func (s *Service) ListMediaServers() ([]*domainmedia.Node, error) {
	return s.repo.ListNodes(domainmedia.NodeTypeMedia)
}

// RenameMediaServer 媒体节点改名（节点须具备流媒体能力）。
func (s *Service) RenameMediaServer(id int64, name string) (*domainmedia.Node, error) {
	if _, err := s.nodeForRole(id, domainmedia.NodeTypeMedia); err != nil {
		return nil, err
	}
	return s.renameNode(id, name)
}

// ListStorageNodes 存储节点列表（type = storage/all）。
func (s *Service) ListStorageNodes() ([]*domainmedia.Node, error) {
	return s.repo.ListNodes(domainmedia.NodeTypeStorage)
}

// RenameStorageNode 存储节点改名（节点须具备存储能力）。
func (s *Service) RenameStorageNode(id int64, name string) (*domainmedia.Node, error) {
	if _, err := s.nodeForRole(id, domainmedia.NodeTypeStorage); err != nil {
		return nil, err
	}
	return s.renameNode(id, name)
}

func (s *Service) renameNode(id int64, name string) (*domainmedia.Node, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if err := s.repo.RenameNode(id, name); err != nil {
		return nil, err
	}
	return s.repo.GetNode(id)
}

// DeleteMediaServer 删除离线媒体节点（清理脏数据；在线节点拒绝删除）。
func (s *Service) DeleteMediaServer(id int64) error {
	return s.deleteNode(id, domainmedia.NodeTypeMedia)
}

// DeleteStorageNode 删除离线存储节点，并连带删除该节点名下云端录像片段记录。
func (s *Service) DeleteStorageNode(id int64) error {
	return s.deleteNode(id, domainmedia.NodeTypeStorage)
}

func (s *Service) deleteNode(id int64, role string) error {
	if _, err := s.nodeForRole(id, role); err != nil {
		return err
	}
	deleted, err := s.repo.DeleteNode(id)
	if err != nil {
		return err
	}
	if !deleted {
		// 查与删之间节点被心跳刷回在线：按在线拒绝处理。
		return ErrNodeOnline
	}
	return nil
}

// nodeForRole 取节点并校验是否具备对应角色能力（media→media/all；storage→storage/all）。
func (s *Service) nodeForRole(id int64, role string) (*domainmedia.Node, error) {
	n, err := s.repo.GetNode(id)
	if err != nil || n == nil {
		return nil, ErrNodeNotFound
	}
	if role == domainmedia.NodeTypeMedia && !n.SupportsLive() {
		return nil, ErrNodeNotFound
	}
	if role == domainmedia.NodeTypeStorage && !n.SupportsStorage() {
		return nil, ErrNodeNotFound
	}
	return n, nil
}

// IngestNode 处理 ZMF 统一节点注册/心跳（兼容旧 on_server_* / on_storage_*）。
// fallbackType 是旧版 hook 按事件名补的角色（on_server_* → media，on_storage_* → storage）；
// 新统一 hook 传空，由载荷 type/mode 决定。
func (s *Service) IngestNode(p *HookPayload, fallbackType string) (*domainmedia.Node, error) {
	serverID := strings.TrimSpace(p.ServerID)
	if serverID == "" {
		serverID = strings.TrimSpace(p.MediaServerID) // 旧版字段兼容
	}
	if serverID == "" {
		return nil, errors.New("缺少 serverId")
	}
	ntype := domainmedia.NormalizeNodeType(p.Type)
	if ntype == "" {
		ntype = domainmedia.NormalizeNodeType(p.Mode)
	}
	if ntype == "" {
		ntype = domainmedia.NormalizeNodeType(fallbackType)
	}
	if ntype == "" {
		return nil, errors.New("缺少节点类型（type 须为 media/storage/all）")
	}
	mode := strings.TrimSpace(p.Mode)
	if mode == "" {
		switch ntype {
		case domainmedia.NodeTypeStorage:
			mode = "storage-alone"
		case domainmedia.NodeTypeAll:
			mode = "media-storage-all"
		default:
			mode = "media-alone"
		}
	}
	n := &domainmedia.Node{
		NodeID:   domainmedia.NodeID(p.IP, serverID),
		ServerID: serverID, Type: ntype, Mode: mode,
		IP: p.IP, HookIP: p.HookIP, Secret: p.Secret,
		HTTPPort: p.HTTPPort, HTTPSSLPort: p.HTTPSSLPort,
		RTSPPort: p.RTSPPort, RTSPSSLPort: p.RTSPSSLPort,
		RTMPPort: p.RTMPPort, RTMPSSLPort: p.RTMPSSLPort,
		SRTPort: p.SRTPort, WebRTCPortMin: p.WebRTCPortMin, WebRTCPortMax: p.WebRTCPortMax,
		EnableRTSP: p.EnableRTSP, EnableRTMP: p.EnableRTMP, EnableHLS: p.EnableHLS,
		EnableSRT: p.EnableSRT, EnableWebRTC: p.EnableWebRTC,
		CapacityGB: p.CapacityGB, UsedGB: p.UsedGB, Slots: p.Slots, FreeSlots: p.FreeSlots,
		Streams: p.Streams, Readers: p.Readers, RecordTasks: p.RecordTasks,
		Version: p.Version, Online: true, LastHB: s.now().UnixMilli(),
	}
	n.Name = defaultNodeName("ZMF", n.IP, n.NodeID)
	return s.repo.UpsertNode(n)
}

// SweepOffline 心跳超时的节点置离线，返回受影响行数。
func (s *Service) SweepOffline(window time.Duration) (int64, error) {
	if window <= 0 {
		window = NodeOfflineWindow
	}
	return s.repo.SweepNodesOffline(s.now().Add(-window).UnixMilli())
}

func defaultNodeName(prefix, ip, id string) string {
	if strings.TrimSpace(ip) != "" {
		return fmt.Sprintf("%s-%s", prefix, ip)
	}
	return fmt.Sprintf("%s-%s", prefix, id)
}
