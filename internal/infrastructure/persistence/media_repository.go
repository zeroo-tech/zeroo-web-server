package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/media"
	"zweb-server/internal/infrastructure/persistence/model"
)

const nodeTimeLayout = "2006-01-02 15:04:05"

// MediaRepository 媒体/存储节点仓储（GORM）。
type MediaRepository struct {
	db *gorm.DB
}

func NewMediaRepository(db *gorm.DB) *MediaRepository { return &MediaRepository{db: db} }

// ===== 媒体节点 =====

func (r *MediaRepository) UpsertMediaServer(m *media.MediaServer) (*media.MediaServer, error) {
	now := time.Now().Format(nodeTimeLayout)
	var existing model.MediaServer
	err := r.db.Where("media_server_id = ?", m.MediaServerID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		mm := &model.MediaServer{
			MediaServerID: m.MediaServerID, Name: m.Name,
			IP: m.IP, HookIP: m.HookIP, Secret: m.Secret,
			HTTPPort: m.HTTPPort, HTTPSSLPort: m.HTTPSSLPort,
			RTSPPort: m.RTSPPort, RTSPSSLPort: m.RTSPSSLPort,
			RTMPPort: m.RTMPPort, RTMPSSLPort: m.RTMPSSLPort,
			SRTPort: m.SRTPort, WebRTCPortMin: m.WebRTCPortMin, WebRTCPortMax: m.WebRTCPortMax,
			EnableRTSP: m.EnableRTSP, EnableRTMP: m.EnableRTMP, EnableHLS: m.EnableHLS,
			EnableSRT: m.EnableSRT, EnableWebRTC: m.EnableWebRTC,
			Version: m.Version, Online: true, LastHB: m.LastHB,
			CreateTime: now, UpdateTime: now,
		}
		if err := r.db.Create(mm).Error; err != nil {
			return nil, err
		}
		return mediaModelToDomain(mm), nil
	}
	if err != nil {
		return nil, err
	}
	// 已存在：刷新运行字段，保留用户改过的 name。
	if err := r.db.Model(&model.MediaServer{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"ip": m.IP, "hook_ip": m.HookIP, "secret": m.Secret,
		"http_port": m.HTTPPort, "http_ssl_port": m.HTTPSSLPort,
		"rtsp_port": m.RTSPPort, "rtsp_ssl_port": m.RTSPSSLPort,
		"rtmp_port": m.RTMPPort, "rtmp_ssl_port": m.RTMPSSLPort,
		"srt_port": m.SRTPort, "webrtc_port_min": m.WebRTCPortMin, "webrtc_port_max": m.WebRTCPortMax,
		"enable_rtsp": m.EnableRTSP, "enable_rtmp": m.EnableRTMP, "enable_hls": m.EnableHLS,
		"enable_srt": m.EnableSRT, "enable_webrtc": m.EnableWebRTC,
		"version": m.Version, "online": true, "last_hb": m.LastHB, "update_time": now,
	}).Error; err != nil {
		return nil, err
	}
	return r.GetMediaServer(existing.ID)
}

func (r *MediaRepository) GetMediaServer(id int64) (*media.MediaServer, error) {
	var m model.MediaServer
	if err := r.db.First(&m, id).Error; err != nil {
		return nil, err
	}
	return mediaModelToDomain(&m), nil
}

func (r *MediaRepository) ListMediaServers() ([]*media.MediaServer, error) {
	var rows []model.MediaServer
	if err := r.db.Order("id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*media.MediaServer, 0, len(rows))
	for i := range rows {
		out = append(out, mediaModelToDomain(&rows[i]))
	}
	return out, nil
}

func (r *MediaRepository) RenameMediaServer(id int64, name string) error {
	return r.db.Model(&model.MediaServer{}).Where("id = ?", id).Updates(map[string]any{
		"name": name, "update_time": time.Now().Format(nodeTimeLayout),
	}).Error
}

func (r *MediaRepository) DeleteMediaServer(id int64) (bool, error) {
	// 条件删除：online=0 才删，堵住"先查离线→心跳刷回在线→误删"的竞态窗口。
	tx := r.db.Where("id = ? AND online = ?", id, false).Delete(&model.MediaServer{})
	return tx.RowsAffected > 0, tx.Error
}

// ===== 存储节点 =====

func (r *MediaRepository) UpsertStorageNode(n *media.StorageNode) (*media.StorageNode, error) {
	now := time.Now().Format(nodeTimeLayout)
	var existing model.StorageNode
	err := r.db.Where("node_id = ?", n.NodeID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		nm := &model.StorageNode{
			NodeID: n.NodeID, Name: n.Name, IP: n.IP, HookIP: n.HookIP, Secret: n.Secret,
			HTTPPort: n.HTTPPort, RTSPPort: n.RTSPPort,
			CapacityGB: n.CapacityGB, UsedGB: n.UsedGB, Slots: n.Slots, FreeSlots: n.FreeSlots,
			PlaybackApp: n.PlaybackApp, Version: n.Version, Online: true, LastHB: n.LastHB,
			CreateTime: now, UpdateTime: now,
		}
		if err := r.db.Create(nm).Error; err != nil {
			return nil, err
		}
		return storageModelToDomain(nm), nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.db.Model(&model.StorageNode{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"ip": n.IP, "hook_ip": n.HookIP, "secret": n.Secret,
		"http_port": n.HTTPPort, "rtsp_port": n.RTSPPort,
		"capacity_gb": n.CapacityGB, "used_gb": n.UsedGB,
		"slots": n.Slots, "free_slots": n.FreeSlots,
		"playback_app": n.PlaybackApp, "version": n.Version,
		"online": true, "last_hb": n.LastHB, "update_time": now,
	}).Error; err != nil {
		return nil, err
	}
	return r.GetStorageNode(existing.ID)
}

func (r *MediaRepository) GetStorageNode(id int64) (*media.StorageNode, error) {
	var m model.StorageNode
	if err := r.db.First(&m, id).Error; err != nil {
		return nil, err
	}
	return storageModelToDomain(&m), nil
}

// GetStorageNodeByNodeID 按节点标识取节点；不存在返回 (nil, nil)。
func (r *MediaRepository) GetStorageNodeByNodeID(nodeID string) (*media.StorageNode, error) {
	if nodeID == "" {
		return nil, nil
	}
	var m model.StorageNode
	err := r.db.Where("node_id = ?", nodeID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return storageModelToDomain(&m), nil
}

func (r *MediaRepository) ListStorageNodes() ([]*media.StorageNode, error) {
	var rows []model.StorageNode
	if err := r.db.Order("id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*media.StorageNode, 0, len(rows))
	for i := range rows {
		out = append(out, storageModelToDomain(&rows[i]))
	}
	return out, nil
}

func (r *MediaRepository) RenameStorageNode(id int64, name string) error {
	return r.db.Model(&model.StorageNode{}).Where("id = ?", id).Updates(map[string]any{
		"name": name, "update_time": time.Now().Format(nodeTimeLayout),
	}).Error
}

// DeleteStorageNode 条件删除离线存储节点，并连带删除该节点名下云端录像片段记录。
// 片段表 storage_node_id 存节点标识（<ip>_<server_id>），按 node_id 精确匹配。
func (r *MediaRepository) DeleteStorageNode(id int64) (bool, error) {
	deleted := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var n model.StorageNode
		if err := tx.First(&n, id).Error; err != nil {
			return err
		}
		res := tx.Where("id = ? AND online = ?", id, false).Delete(&model.StorageNode{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil // 在线节点：不删（服务层按在线拒绝返回）
		}
		if err := tx.Where("storage_node_id = ?", n.NodeID).Delete(&model.CloudRecord{}).Error; err != nil {
			return err
		}
		deleted = true
		return nil
	})
	return deleted, err
}

func (r *MediaRepository) SweepNodesOffline(cutoffMS int64) (int64, error) {
	now := time.Now().Format(nodeTimeLayout)
	tx := r.db.Model(&model.MediaServer{}).
		Where("online = ? AND last_hb < ?", true, cutoffMS).
		Updates(map[string]any{"online": false, "update_time": now})
	if tx.Error != nil {
		return 0, tx.Error
	}
	n := tx.RowsAffected
	tx = r.db.Model(&model.StorageNode{}).
		Where("online = ? AND last_hb < ?", true, cutoffMS).
		Updates(map[string]any{"online": false, "update_time": now})
	if tx.Error != nil {
		return n, tx.Error
	}
	return n + tx.RowsAffected, nil
}

// ===== 映射 =====

func mediaModelToDomain(m *model.MediaServer) *media.MediaServer {
	return &media.MediaServer{
		ID: m.ID, MediaServerID: m.MediaServerID, Name: m.Name, IP: m.IP, HookIP: m.HookIP, Secret: m.Secret,
		HTTPPort: m.HTTPPort, HTTPSSLPort: m.HTTPSSLPort, RTSPPort: m.RTSPPort, RTSPSSLPort: m.RTSPSSLPort,
		RTMPPort: m.RTMPPort, RTMPSSLPort: m.RTMPSSLPort, SRTPort: m.SRTPort,
		WebRTCPortMin: m.WebRTCPortMin, WebRTCPortMax: m.WebRTCPortMax,
		EnableRTSP: m.EnableRTSP, EnableRTMP: m.EnableRTMP, EnableHLS: m.EnableHLS,
		EnableSRT: m.EnableSRT, EnableWebRTC: m.EnableWebRTC,
		Version: m.Version, Online: m.Online, LastHB: m.LastHB,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
}

func storageModelToDomain(m *model.StorageNode) *media.StorageNode {
	return &media.StorageNode{
		ID: m.ID, NodeID: m.NodeID, Name: m.Name, IP: m.IP, HookIP: m.HookIP, Secret: m.Secret,
		HTTPPort: m.HTTPPort, RTSPPort: m.RTSPPort,
		CapacityGB: m.CapacityGB, UsedGB: m.UsedGB, Slots: m.Slots, FreeSlots: m.FreeSlots,
		PlaybackApp: m.PlaybackApp, Version: m.Version, Online: m.Online, LastHB: m.LastHB,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
}
