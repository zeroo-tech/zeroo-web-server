package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/media"
	"zweb-server/internal/infrastructure/persistence/model"
)

const nodeTimeLayout = "2006-01-02 15:04:05"

// MediaRepository ZMF 统一节点仓储（zws_node，媒体/存储合一）。
type MediaRepository struct {
	db *gorm.DB
}

func NewMediaRepository(db *gorm.DB) *MediaRepository { return &MediaRepository{db: db} }

// UpsertNode 按 node_id 自注册/刷新节点：已存在则刷新运行态字段，保留用户改过的 name。
func (r *MediaRepository) UpsertNode(n *media.Node) (*media.Node, error) {
	now := time.Now().Format(nodeTimeLayout)
	var existing model.Node
	err := r.db.Where("node_id = ?", n.NodeID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		mn := &model.Node{
			NodeID: n.NodeID, ServerID: n.ServerID, Type: n.Type, Mode: n.Mode, Name: n.Name,
			IP: n.IP, HookIP: n.HookIP, Secret: n.Secret,
			HTTPPort: n.HTTPPort, HTTPSSLPort: n.HTTPSSLPort,
			RTSPPort: n.RTSPPort, RTSPSSLPort: n.RTSPSSLPort,
			RTMPPort: n.RTMPPort, RTMPSSLPort: n.RTMPSSLPort,
			SRTPort: n.SRTPort, WebRTCPortMin: n.WebRTCPortMin, WebRTCPortMax: n.WebRTCPortMax,
			EnableRTSP: n.EnableRTSP, EnableRTMP: n.EnableRTMP, EnableHLS: n.EnableHLS,
			EnableSRT: n.EnableSRT, EnableWebRTC: n.EnableWebRTC,
			CapacityGB: n.CapacityGB, UsedGB: n.UsedGB, Slots: n.Slots, FreeSlots: n.FreeSlots,
			Streams: n.Streams, Readers: n.Readers, RecordTasks: n.RecordTasks,
			Version: n.Version, Online: true, LastHB: n.LastHB,
			CreateTime: now, UpdateTime: now,
		}
		if err := r.db.Create(mn).Error; err != nil {
			return nil, err
		}
		return nodeModelToDomain(mn), nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.db.Model(&model.Node{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"server_id": n.ServerID, "type": n.Type, "mode": n.Mode,
		"ip": n.IP, "hook_ip": n.HookIP, "secret": n.Secret,
		"http_port": n.HTTPPort, "http_ssl_port": n.HTTPSSLPort,
		"rtsp_port": n.RTSPPort, "rtsp_ssl_port": n.RTSPSSLPort,
		"rtmp_port": n.RTMPPort, "rtmp_ssl_port": n.RTMPSSLPort,
		"srt_port": n.SRTPort, "webrtc_port_min": n.WebRTCPortMin, "webrtc_port_max": n.WebRTCPortMax,
		"enable_rtsp": n.EnableRTSP, "enable_rtmp": n.EnableRTMP, "enable_hls": n.EnableHLS,
		"enable_srt": n.EnableSRT, "enable_webrtc": n.EnableWebRTC,
		"capacity_gb": n.CapacityGB, "used_gb": n.UsedGB, "slots": n.Slots, "free_slots": n.FreeSlots,
		"streams": n.Streams, "readers": n.Readers, "record_tasks": n.RecordTasks,
		"version": n.Version, "online": true, "last_hb": n.LastHB, "update_time": now,
	}).Error; err != nil {
		return nil, err
	}
	return r.GetNode(existing.ID)
}

func (r *MediaRepository) GetNode(id int64) (*media.Node, error) {
	var m model.Node
	if err := r.db.First(&m, id).Error; err != nil {
		return nil, err
	}
	return nodeModelToDomain(&m), nil
}

// GetNodeByNodeID 按节点标识（<ip>_<server_id>）取节点；不存在返回 (nil, nil)。
func (r *MediaRepository) GetNodeByNodeID(nodeID string) (*media.Node, error) {
	if nodeID == "" {
		return nil, nil
	}
	var m model.Node
	err := r.db.Where("node_id = ?", nodeID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return nodeModelToDomain(&m), nil
}

// ListNodes 按角色过滤：media→type IN (media,all)；storage→type IN (storage,all)；空→全部。
func (r *MediaRepository) ListNodes(role string) ([]*media.Node, error) {
	q := r.db.Order("id asc")
	switch media.NormalizeNodeType(role) {
	case media.NodeTypeMedia:
		q = q.Where("type IN ?", []string{media.NodeTypeMedia, media.NodeTypeAll})
	case media.NodeTypeStorage:
		q = q.Where("type IN ?", []string{media.NodeTypeStorage, media.NodeTypeAll})
	default:
		if role != "" && media.NormalizeNodeType(role) == "" {
			// 未知角色按字面匹配，避免静默返回全部。
			q = q.Where("type = ?", role)
		}
	}
	var rows []model.Node
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*media.Node, 0, len(rows))
	for i := range rows {
		out = append(out, nodeModelToDomain(&rows[i]))
	}
	return out, nil
}

func (r *MediaRepository) RenameNode(id int64, name string) error {
	return r.db.Model(&model.Node{}).Where("id = ?", id).Updates(map[string]any{
		"name": name, "update_time": time.Now().Format(nodeTimeLayout),
	}).Error
}

// DeleteNode 条件删除离线节点；节点带存储能力时连带删除其名下云端录像片段记录。
// 片段表 storage_node_id 存节点标识（<ip>_<server_id>），按 node_id 精确匹配。
func (r *MediaRepository) DeleteNode(id int64) (bool, error) {
	deleted := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var n model.Node
		if err := tx.First(&n, id).Error; err != nil {
			return err
		}
		res := tx.Where("id = ? AND online = ?", id, false).Delete(&model.Node{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil // 在线节点：不删（服务层按在线拒绝返回）
		}
		if n.Type == media.NodeTypeStorage || n.Type == media.NodeTypeAll {
			if err := tx.Where("storage_node_id = ?", n.NodeID).Delete(&model.CloudRecord{}).Error; err != nil {
				return err
			}
		}
		deleted = true
		return nil
	})
	return deleted, err
}

func (r *MediaRepository) SweepNodesOffline(cutoffMS int64) (int64, error) {
	now := time.Now().Format(nodeTimeLayout)
	tx := r.db.Model(&model.Node{}).
		Where("online = ? AND last_hb < ?", true, cutoffMS).
		Updates(map[string]any{"online": false, "update_time": now})
	if tx.Error != nil {
		return 0, tx.Error
	}
	return tx.RowsAffected, nil
}

func nodeModelToDomain(m *model.Node) *media.Node {
	return &media.Node{
		ID: m.ID, NodeID: m.NodeID, ServerID: m.ServerID, Type: m.Type, Mode: m.Mode,
		Name: m.Name, IP: m.IP, HookIP: m.HookIP, Secret: m.Secret,
		HTTPPort: m.HTTPPort, HTTPSSLPort: m.HTTPSSLPort,
		RTSPPort: m.RTSPPort, RTSPSSLPort: m.RTSPSSLPort,
		RTMPPort: m.RTMPPort, RTMPSSLPort: m.RTMPSSLPort,
		SRTPort: m.SRTPort, WebRTCPortMin: m.WebRTCPortMin, WebRTCPortMax: m.WebRTCPortMax,
		EnableRTSP: m.EnableRTSP, EnableRTMP: m.EnableRTMP, EnableHLS: m.EnableHLS,
		EnableSRT: m.EnableSRT, EnableWebRTC: m.EnableWebRTC,
		CapacityGB: m.CapacityGB, UsedGB: m.UsedGB, Slots: m.Slots, FreeSlots: m.FreeSlots,
		Streams: m.Streams, Readers: m.Readers, RecordTasks: m.RecordTasks,
		Version: m.Version, Online: m.Online, LastHB: m.LastHB,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
}
