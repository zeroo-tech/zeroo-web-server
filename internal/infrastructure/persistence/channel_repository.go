package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/infrastructure/persistence/model"
)

// ChannelRepository zws_channel 族表的 GORM 实现。
type ChannelRepository struct {
	db *gorm.DB
}

func NewChannelRepository(db *gorm.DB) *ChannelRepository { return &ChannelRepository{db: db} }

func toChannel(m *model.Channel) *channel.Channel {
	c := &channel.Channel{
		ID:           m.ID,
		DeviceID:     m.DeviceID,
		InternalCode: m.InternalCode,
		ExternalKey:  m.ExternalKey,
		Kind:         m.Kind,
		ChannelType:  m.ChannelType,
		Name:         m.Name,
		Online:       m.Online,
		Status:       m.Status,
		CreateTime:   m.CreateTime,
		UpdateTime:   m.UpdateTime,
	}
	if m.GBCode != nil {
		c.GBCode = *m.GBCode
	}
	return c
}

// UpsertChannel 幂等写入：先按 (device_id, external_key) 找，找不到再创建。
func (r *ChannelRepository) UpsertChannel(ch *channel.Channel) (*channel.Channel, error) {
	var existing model.Channel
	err := r.db.Where("device_id = ? AND external_key = ?", ch.DeviceID, ch.ExternalKey).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		m := &model.Channel{
			DeviceID:     ch.DeviceID,
			InternalCode: ch.InternalCode,
			GBCode:       strPtr(ch.GBCode),
			ExternalKey:  ch.ExternalKey,
			Kind:         ch.Kind,
			ChannelType:  ch.ChannelType,
			Name:         ch.Name,
			Online:       ch.Online,
			Status:       ch.Status,
			CreateTime:   ch.CreateTime,
			UpdateTime:   ch.UpdateTime,
		}
		if err := r.db.Create(m).Error; err != nil {
			// 并发同步可能撞 uk_channel_device_ext：回查已落库的行，按更新处理
			var again model.Channel
			if e := r.db.Where("device_id = ? AND external_key = ?", ch.DeviceID, ch.ExternalKey).First(&again).Error; e == nil {
				return r.updateChannelRow(again.ID, ch)
			}
			return nil, err
		}
		return toChannel(m), nil
	}
	if err != nil {
		return nil, err
	}
	return r.updateChannelRow(existing.ID, ch)
}

func (r *ChannelRepository) updateChannelRow(id int64, ch *channel.Channel) (*channel.Channel, error) {
	if err := r.db.Model(&model.Channel{}).Where("id = ?", id).Updates(map[string]any{
		"gb_code":      strPtr(ch.GBCode),
		"external_key": ch.ExternalKey,
		"kind":         ch.Kind,
		"channel_type": ch.ChannelType,
		"name":         ch.Name,
		"online":       ch.Online,
		"status":       ch.Status,
		"update_time":  ch.UpdateTime,
	}).Error; err != nil {
		return nil, err
	}
	return r.GetChannel(id)
}

// UpdateChannel 更新通道可编辑字段（不触碰协议侧标识）。
func (r *ChannelRepository) UpdateChannel(ch *channel.Channel) error {
	return r.db.Model(&model.Channel{}).Where("id = ?", ch.ID).Updates(map[string]any{
		"kind":         ch.Kind,
		"channel_type": ch.ChannelType,
		"name":         ch.Name,
		"online":       ch.Online,
		"status":       ch.Status,
		"update_time":  ch.UpdateTime,
	}).Error
}

func (r *ChannelRepository) GetChannel(id int64) (*channel.Channel, error) {
	var m model.Channel
	err := r.db.First(&m, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toChannel(&m), nil
}

func (r *ChannelRepository) GetChannelByInternalCode(code string) (*channel.Channel, error) {
	var m model.Channel
	err := r.db.Where("internal_code = ?", code).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toChannel(&m), nil
}

func (r *ChannelRepository) GetChannelByExternalKey(deviceID int64, externalKey string) (*channel.Channel, error) {
	var m model.Channel
	err := r.db.Where("device_id = ? AND external_key = ?", deviceID, externalKey).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toChannel(&m), nil
}

func (r *ChannelRepository) ListChannels(deviceID int64, page, count int, query string) ([]*channel.Channel, int64, error) {
	q := r.db.Model(&model.Channel{}).Where("device_id = ?", deviceID)
	if query != "" {
		q = q.Where("name LIKE ? OR gb_code LIKE ? OR external_key LIKE ?", "%"+query+"%", "%"+query+"%", "%"+query+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var ms []model.Channel
	offset := (page - 1) * count
	if err := q.Order("id ASC").Offset(offset).Limit(count).Find(&ms).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*channel.Channel, 0, len(ms))
	for i := range ms {
		out = append(out, toChannel(&ms[i]))
	}
	return out, total, nil
}

func (r *ChannelRepository) SetChannelOnline(id int64, online bool) error {
	return r.db.Model(&model.Channel{}).Where("id = ?", id).Update("online", online).Error
}

// DeleteChannelsNotIn 删除某设备下 external_key 不在 keep 列表中的通道（目录同步收敛用）。
// 事务内一并清理这些通道的 zws_catalog 挂载行（target_type=channel 多态无外键）。
func (r *ChannelRepository) DeleteChannelsNotIn(deviceID int64, keepExternalKeys []string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&model.Channel{}).Where("device_id = ?", deviceID)
		if len(keepExternalKeys) > 0 {
			q = q.Where("external_key NOT IN ?", keepExternalKeys)
		}
		var ids []int64
		if err := q.Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := tx.Exec("DELETE FROM zws_catalog WHERE target_type = 'channel' AND target_id IN ?", ids).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", ids).Delete(&model.Channel{}).Error
	})
}

func (r *ChannelRepository) DeleteChannel(id int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM zws_catalog WHERE target_type = 'channel' AND target_id = ?", id).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Channel{}, id).Error
	})
}

func (r *ChannelRepository) CountByDevice(deviceID int64) (int, error) {
	var n int64
	err := r.db.Model(&model.Channel{}).Where("device_id = ?", deviceID).Count(&n).Error
	return int(n), err
}

// --- 扩展 ---

func (r *ChannelRepository) GetExt(channelID int64) (*channel.Ext, error) {
	var m model.ChannelExt
	err := r.db.Where("channel_id = ?", channelID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ext := &channel.Ext{
		Longitude:       m.Longitude,
		Latitude:        m.Latitude,
		MapLevel:        m.MapLevel,
		PTZType:         m.PTZType,
		Direction:       m.Direction,
		HasAudio:        m.HasAudio,
		Enabled:         m.Enabled,
		CivilCode:       m.CivilCode,
		GBParentID:      m.GBParentID,
		GBBusinessGroup: m.GBBusinessGroup,
	}
	if m.Tags != nil {
		ext.Tags = *m.Tags
	}
	if m.GBJSON != nil {
		ext.GBJSON = *m.GBJSON
	}
	return ext, nil
}

func (r *ChannelRepository) UpsertExt(channelID int64, ext *channel.Ext) error {
	m := &model.ChannelExt{
		ChannelID:       channelID,
		Longitude:       ext.Longitude,
		Latitude:        ext.Latitude,
		MapLevel:        ext.MapLevel,
		PTZType:         ext.PTZType,
		Direction:       ext.Direction,
		HasAudio:        ext.HasAudio,
		Enabled:         ext.Enabled,
		Tags:            strPtr(ext.Tags),
		GBJSON:          strPtr(ext.GBJSON),
		CivilCode:       ext.CivilCode,
		GBParentID:      ext.GBParentID,
		GBBusinessGroup: ext.GBBusinessGroup,
	}
	var existing model.ChannelExt
	err := r.db.Where("channel_id = ?", channelID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.Create(m).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.ChannelExt{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"longitude":         m.Longitude,
		"latitude":          m.Latitude,
		"map_level":         m.MapLevel,
		"ptz_type":          m.PTZType,
		"direction":         m.Direction,
		"has_audio":         m.HasAudio,
		"enabled":           m.Enabled,
		"tags":              m.Tags,
		"gb_json":           m.GBJSON,
		"civil_code":        m.CivilCode,
		"gb_parent_id":      m.GBParentID,
		"gb_business_group": m.GBBusinessGroup,
	}).Error
}

// --- 码流 ---

func (r *ChannelRepository) UpsertProfile(p *channel.Profile) error {
	m := &model.StreamProfile{
		ChannelID:    p.ChannelID,
		Role:         p.Role,
		Name:         p.Name,
		SelectorJSON: strPtr(p.Selector),
		Codec:        strPtr(p.Codec),
		Resolution:   strPtr(p.Resolution),
		IsDefault:    p.IsDefault,
	}
	var existing model.StreamProfile
	err := r.db.Where("channel_id = ? AND role = ?", p.ChannelID, p.Role).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.Create(m).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.StreamProfile{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"name":          m.Name,
		"selector_json": m.SelectorJSON,
		"codec":         m.Codec,
		"resolution":    m.Resolution,
		"is_default":    m.IsDefault,
	}).Error
}

func (r *ChannelRepository) ListProfiles(channelID int64) ([]*channel.Profile, error) {
	var ms []model.StreamProfile
	if err := r.db.Where("channel_id = ?", channelID).Order("is_default DESC, id ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*channel.Profile, 0, len(ms))
	for i := range ms {
		p := &channel.Profile{
			ID:        ms[i].ID,
			ChannelID: ms[i].ChannelID,
			Role:      ms[i].Role,
			Name:      ms[i].Name,
			IsDefault: ms[i].IsDefault,
		}
		if ms[i].SelectorJSON != nil {
			p.Selector = *ms[i].SelectorJSON
		}
		if ms[i].Codec != nil {
			p.Codec = *ms[i].Codec
		}
		if ms[i].Resolution != nil {
			p.Resolution = *ms[i].Resolution
		}
		out = append(out, p)
	}
	return out, nil
}

// --- 能力 ---

func (r *ChannelRepository) ReplaceCapabilities(channelID int64, caps []*channel.Capability) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("channel_id = ?", channelID).Delete(&model.Capability{}).Error; err != nil {
			return err
		}
		for _, c := range caps {
			m := &model.Capability{
				ChannelID:  channelID,
				Operation:  c.Operation,
				Supported:  c.Supported,
				Configured: c.Configured,
				Available:  c.Available,
				ParamsJSON: strPtr(c.ParamsJSON),
				Source:     strPtr(c.Source),
				UpdateTime: now,
			}
			if err := tx.Create(m).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ListProtocolOperations 协议能力矩阵中启用的操作（种子见 sql/init_zws_mysql.sql B 切片）。
func (r *ChannelRepository) ListProtocolOperations(protocol string) ([]string, error) {
	var ops []string
	if err := r.db.Model(&model.ProtocolOperation{}).
		Where("protocol = ? AND enabled = ?", protocol, true).
		Order("operation ASC").Pluck("operation", &ops).Error; err != nil {
		return nil, err
	}
	return ops, nil
}

func (r *ChannelRepository) ListCapabilities(channelID int64) ([]*channel.Capability, error) {
	var ms []model.Capability
	if err := r.db.Where("channel_id = ?", channelID).Order("operation ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*channel.Capability, 0, len(ms))
	for i := range ms {
		c := &channel.Capability{
			Operation:  ms[i].Operation,
			Supported:  ms[i].Supported,
			Configured: ms[i].Configured,
			Available:  ms[i].Available,
		}
		if ms[i].ParamsJSON != nil {
			c.ParamsJSON = *ms[i].ParamsJSON
		}
		if ms[i].Source != nil {
			c.Source = *ms[i].Source
		}
		out = append(out, c)
	}
	return out, nil
}
