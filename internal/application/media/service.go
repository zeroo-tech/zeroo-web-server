// Package media 媒体/存储节点应用服务：hook 自注册入库、列表、改名、离线巡检。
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

// HookPayload 节点 hook 上报载荷（ZMS on_server_* / ZCS on_storage_* 字段并集）。
type HookPayload struct {
	Version       string `json:"version"`
	Type          string `json:"type"`
	IP            string `json:"ip"`
	HookIP        string `json:"hookIp"`
	Secret        string `json:"secret"`
	MediaServerID string `json:"mediaServerId"`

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
}

// Service 节点应用服务。
type Service struct {
	repo domainmedia.Repository
	now  func() time.Time
}

func NewService(repo domainmedia.Repository) *Service { return &Service{repo: repo, now: time.Now} }

// ListMediaServers 媒体节点列表。
func (s *Service) ListMediaServers() ([]*domainmedia.MediaServer, error) {
	return s.repo.ListMediaServers()
}

// RenameMediaServer 媒体节点改名。
func (s *Service) RenameMediaServer(id int64, name string) (*domainmedia.MediaServer, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if err := s.repo.RenameMediaServer(id, name); err != nil {
		return nil, err
	}
	return s.repo.GetMediaServer(id)
}

// ListStorageNodes 存储节点列表。
func (s *Service) ListStorageNodes() ([]*domainmedia.StorageNode, error) {
	return s.repo.ListStorageNodes()
}

// DeleteMediaServer 删除离线媒体节点（清理脏数据；在线节点拒绝删除）。
func (s *Service) DeleteMediaServer(id int64) error {
	m, err := s.repo.GetMediaServer(id)
	if err != nil {
		return ErrNodeNotFound
	}
	if m.Online {
		return ErrNodeOnline
	}
	deleted, err := s.repo.DeleteMediaServer(id)
	if err != nil {
		return err
	}
	if !deleted {
		// 查与删之间节点被心跳刷回在线：按在线拒绝处理。
		return ErrNodeOnline
	}
	return nil
}

// DeleteStorageNode 删除离线存储节点（清理脏数据；在线节点拒绝删除），
// 并连带删除该节点名下云端录像片段记录（离线节点的片段已不可回放，留着只会是悬空数据）。
func (s *Service) DeleteStorageNode(id int64) error {
	n, err := s.repo.GetStorageNode(id)
	if err != nil {
		return ErrNodeNotFound
	}
	if n.Online {
		return ErrNodeOnline
	}
	deleted, err := s.repo.DeleteStorageNode(id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrNodeOnline
	}
	return nil
}

// RenameStorageNode 存储节点改名。
func (s *Service) RenameStorageNode(id int64, name string) (*domainmedia.StorageNode, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if err := s.repo.RenameStorageNode(id, name); err != nil {
		return nil, err
	}
	return s.repo.GetStorageNode(id)
}

// IngestMediaServer 处理 ZMS 启动注册/心跳。
func (s *Service) IngestMediaServer(p *HookPayload) (*domainmedia.MediaServer, error) {
	m := &domainmedia.MediaServer{
		MediaServerID: strings.TrimSpace(p.MediaServerID),
		IP:            p.IP, HookIP: p.HookIP, Secret: p.Secret,
		HTTPPort: p.HTTPPort, HTTPSSLPort: p.HTTPSSLPort,
		RTSPPort: p.RTSPPort, RTSPSSLPort: p.RTSPSSLPort,
		RTMPPort: p.RTMPPort, RTMPSSLPort: p.RTMPSSLPort,
		SRTPort: p.SRTPort, WebRTCPortMin: p.WebRTCPortMin, WebRTCPortMax: p.WebRTCPortMax,
		EnableRTSP: p.EnableRTSP, EnableRTMP: p.EnableRTMP, EnableHLS: p.EnableHLS,
		EnableSRT: p.EnableSRT, EnableWebRTC: p.EnableWebRTC,
		Version: p.Version, Online: true, LastHB: s.now().UnixMilli(),
	}
	if m.MediaServerID == "" {
		return nil, errors.New("缺少 mediaServerId")
	}
	m.Name = defaultNodeName("ZMS", m.IP, m.MediaServerID)
	return s.repo.UpsertMediaServer(m)
}

// IngestStorageNode 处理 ZCS 启动注册/心跳。
// 节点标识统一为 <ip>_<server_id>：ZCS 缺省 server_id 相同，靠对外 IP 区分分布式部署的多个节点。
func (s *Service) IngestStorageNode(p *HookPayload) (*domainmedia.StorageNode, error) {
	n := &domainmedia.StorageNode{
		NodeID: domainmedia.StorageNodeID(p.IP, p.MediaServerID),
		IP:     p.IP, HookIP: p.HookIP, Secret: p.Secret,
		HTTPPort: p.HTTPPort, RTSPPort: p.RTSPPort,
		CapacityGB: p.CapacityGB, UsedGB: p.UsedGB,
		Slots: p.Slots, FreeSlots: p.FreeSlots,
		PlaybackApp: "playback",
		Version:     p.Version, Online: true, LastHB: s.now().UnixMilli(),
	}
	if strings.TrimSpace(p.MediaServerID) == "" {
		return nil, errors.New("缺少 mediaServerId")
	}
	n.Name = defaultNodeName("ZCS", n.IP, n.NodeID)
	return s.repo.UpsertStorageNode(n)
}

// SweepOffline 心跳超时的节点置离线，返回受影响行数（两类合计）。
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
