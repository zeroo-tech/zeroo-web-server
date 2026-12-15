package persistence

import (
	"errors"

	"gorm.io/gorm"

	domcatalog "zweb-server/internal/domain/catalog"
	domchannel "zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/infrastructure/persistence/model"
)

// DeviceRepository zws_device / zws_access_binding / zws_device_ext 的 GORM 实现。
type DeviceRepository struct {
	db *gorm.DB
}

func NewDeviceRepository(db *gorm.DB) *DeviceRepository { return &DeviceRepository{db: db} }

func toDevice(m *model.Device) *device.Device {
	d := &device.Device{
		ID:           m.ID,
		InternalCode: m.InternalCode,
		Name:         m.Name,
		Manufacturer: m.Manufacturer,
		Model:        m.Model,
		Firmware:     m.Firmware,
		SerialNumber: m.SerialNumber,
		DeviceType:   m.DeviceType,
		StorageKind:  m.StorageKind,
		Online:       m.Online,
		Enabled:      m.Enabled,
		Status:       m.Status,
		CreateTime:   m.CreateTime,
		UpdateTime:   m.UpdateTime,
	}
	if m.GBCode != nil {
		d.GBCode = *m.GBCode
	}
	return d
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (r *DeviceRepository) CreateDevice(d *device.Device) error {
	m := &model.Device{
		InternalCode: d.InternalCode,
		GBCode:       strPtr(d.GBCode),
		Name:         d.Name,
		Manufacturer: d.Manufacturer,
		Model:        d.Model,
		Firmware:     d.Firmware,
		SerialNumber: d.SerialNumber,
		DeviceType:   d.DeviceType,
		StorageKind:  d.StorageKind,
		Online:       d.Online,
		Enabled:      d.Enabled,
		Status:       d.Status,
		CreateTime:   d.CreateTime,
		UpdateTime:   d.UpdateTime,
	}
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	d.ID = m.ID
	return nil
}

func (r *DeviceRepository) UpdateDevice(d *device.Device) error {
	return r.db.Model(&model.Device{}).Where("id = ?", d.ID).Updates(map[string]any{
		"gb_code":       strPtr(d.GBCode),
		"name":          d.Name,
		"manufacturer":  d.Manufacturer,
		"model":         d.Model,
		"firmware":      d.Firmware,
		"serial_number": d.SerialNumber,
		"device_type":   d.DeviceType,
		"storage_kind":  d.StorageKind,
		"enabled":       d.Enabled,
		"update_time":   d.UpdateTime,
	}).Error
}

func (r *DeviceRepository) GetDevice(id int64) (*device.Device, error) {
	var m model.Device
	err := r.db.First(&m, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toDevice(&m), nil
}

func (r *DeviceRepository) GetDeviceByGBCode(gbCode string) (*device.Device, error) {
	if gbCode == "" {
		return nil, nil
	}
	var m model.Device
	err := r.db.Where("gb_code = ?", gbCode).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toDevice(&m), nil
}

func (r *DeviceRepository) GetDeviceByInternalCode(code string) (*device.Device, error) {
	var m model.Device
	err := r.db.Where("internal_code = ?", code).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toDevice(&m), nil
}

func (r *DeviceRepository) ListDevices(page, count int, query, protocol, status, deviceType string) ([]*device.Summary, int64, error) {
	q := r.db.Table("zws_device AS d")
	if query != "" {
		q = q.Where("d.name LIKE ? OR d.gb_code LIKE ? OR d.internal_code LIKE ?", "%"+query+"%", "%"+query+"%", "%"+query+"%")
	}
	if protocol != "" {
		q = q.Joins("JOIN zws_access_binding AS b ON b.device_id = d.id").Where("b.protocol = ?", protocol)
	}
	if status == "online" {
		q = q.Where("d.online = ?", true)
	} else if status == "offline" {
		q = q.Where("d.online = ?", false)
	}
	if deviceType != "" {
		q = q.Where("d.device_type = ?", deviceType)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var ds []model.Device
	offset := (page - 1) * count
	if err := q.Order("d.id DESC").Offset(offset).Limit(count).Find(&ds).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*device.Summary, 0, len(ds))
	for i := range ds {
		d := toDevice(&ds[i])
		sum := &device.Summary{Device: d}
		if b, err := r.GetBindingByDevice(d.ID); err == nil && b != nil {
			sum.Binding = b
		}
		if n, err := r.CountChannels(d.ID); err == nil {
			sum.ChannelCount = n
		}
		out = append(out, sum)
	}
	return out, total, nil
}

// ListLocations 返回有经纬度的设备（电子地图打点）。
func (r *DeviceRepository) ListLocations() ([]*device.Location, error) {
	type locRow struct {
		ID           int64   `gorm:"column:id"`
		Name         string  `gorm:"column:name"`
		GBCode       string  `gorm:"column:gb_code"`
		DeviceType   string  `gorm:"column:device_type"`
		Online       bool    `gorm:"column:online"`
		Longitude    float64 `gorm:"column:longitude"`
		Latitude     float64 `gorm:"column:latitude"`
		Address      string  `gorm:"column:address"`
		ChannelCount int     `gorm:"column:channel_count"`
	}
	var rows []locRow
	err := r.db.Table("zws_device AS d").
		Select("d.id AS id, d.name AS name, d.gb_code AS gb_code, d.device_type AS device_type, d.online AS online, " +
			"e.longitude AS longitude, e.latitude AS latitude, e.address AS address, " +
			"(SELECT COUNT(*) FROM zws_channel c WHERE c.device_id = d.id) AS channel_count").
		Joins("JOIN zws_device_ext AS e ON e.device_id = d.id").
		Where("e.longitude IS NOT NULL AND e.latitude IS NOT NULL").
		Order("d.id DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]*device.Location, 0, len(rows))
	for _, m := range rows {
		out = append(out, &device.Location{
			DeviceID: m.ID, Name: m.Name, GBCode: m.GBCode, DeviceType: m.DeviceType,
			Online: m.Online, Longitude: m.Longitude, Latitude: m.Latitude,
			Address: m.Address, ChannelCount: m.ChannelCount,
		})
	}
	return out, nil
}

// SetOnline 更新设备在线/状态；设备置离线时联动其通道置离线
// （通道自己不心跳，设备离线后通道仍显示在线会误导列表与目录在线数）。
func (r *DeviceRepository) SetOnline(id int64, online bool, status string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Device{}).Where("id = ?", id).Updates(map[string]any{
			"online": online,
			"status": status,
		}).Error; err != nil {
			return err
		}
		if online {
			return nil // 通道在线状态由协议同步回填，设备上线不代填
		}
		return tx.Model(&model.Channel{}).Where("device_id = ?", id).Updates(map[string]any{
			"online": false,
			"status": domchannel.StatusOff,
		}).Error
	})
}

// SetStorageKind 仅更新存储来源（cloud/device）。
func (r *DeviceRepository) SetStorageKind(id int64, kind string) error {
	return r.db.Model(&model.Device{}).Where("id = ?", id).Update("storage_kind", kind).Error
}

func (r *DeviceRepository) DeleteDevice(id int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// zws_catalog.target_id 多态无外键：删设备前先清理其 device/channel 挂载，避免孤儿。
		// 删区划/分组节点时 catalog 行由 region_id/group_id 的 FK CASCADE 自动清除（不动设备）。
		if err := tx.Exec(
			`DELETE FROM zws_catalog
			  WHERE (target_type = ? AND target_id = ?)
			     OR (target_type = ? AND target_id IN (SELECT id FROM zws_channel WHERE device_id = ?))`,
			domcatalog.TargetDevice, id, domcatalog.TargetChannel, id,
		).Error; err != nil {
			return err
		}
		// 绑定/通道/扩展/码流/能力等由既有 FK ON DELETE CASCADE 清理。
		return tx.Delete(&model.Device{}, id).Error
	})
}

// --- 绑定 ---

func toBinding(m *model.AccessBinding) *device.Binding {
	b := &device.Binding{
		ID:               m.ID,
		DeviceID:         m.DeviceID,
		Protocol:         m.Protocol,
		Mode:             m.Mode,
		ExternalID:       m.ExternalID,
		PluginInstanceID: m.PluginInstanceID,
		Status:           m.Status,
		LastSeen:         m.LastSeen,
	}
	if m.Endpoint != nil {
		b.Endpoint = *m.Endpoint
	}
	if m.ConfigJSON != nil {
		b.ConfigJSON = *m.ConfigJSON
	}
	return b
}

func (r *DeviceRepository) UpsertBinding(b *device.Binding) error {
	m := &model.AccessBinding{
		DeviceID:         b.DeviceID,
		Protocol:         b.Protocol,
		Mode:             b.Mode,
		ExternalID:       b.ExternalID,
		PluginInstanceID: b.PluginInstanceID,
		Endpoint:         strPtr(b.Endpoint),
		ConfigJSON:       strPtr(b.ConfigJSON),
		Status:           b.Status,
		LastSeen:         b.LastSeen,
	}
	var existing model.AccessBinding
	err := r.db.Where("device_id = ?", b.DeviceID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if err := r.db.Create(m).Error; err != nil {
			return err
		}
		b.ID = m.ID
		return nil
	}
	if err != nil {
		return err
	}
	m.ID = existing.ID
	return r.db.Model(&model.AccessBinding{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"protocol":           m.Protocol,
		"mode":               m.Mode,
		"external_id":        m.ExternalID,
		"plugin_instance_id": m.PluginInstanceID,
		"endpoint":           m.Endpoint,
		"config_json":        m.ConfigJSON,
		"status":             m.Status,
	}).Error
}

func (r *DeviceRepository) GetBindingByDevice(deviceID int64) (*device.Binding, error) {
	var m model.AccessBinding
	err := r.db.Where("device_id = ?", deviceID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toBinding(&m), nil
}

func (r *DeviceRepository) GetBindingByExternal(protocol, externalID string) (*device.Binding, error) {
	var m model.AccessBinding
	err := r.db.Where("protocol = ? AND external_id = ?", protocol, externalID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toBinding(&m), nil
}

func (r *DeviceRepository) TouchLastSeen(deviceID int64, ts int64) error {
	return r.db.Model(&model.AccessBinding{}).Where("device_id = ?", deviceID).Update("last_seen", ts).Error
}

// MarkStaleOffline 将某协议下 online=1 但 last_seen 早于 cutoffMs 的设备置离线，
// 同事务联动把这些设备的通道一并置离线。
// last_seen>0 兜底：从未上报过心跳的设备（在线标记异常）不会被误判，交由注册/心跳纠正。
func (r *DeviceRepository) MarkStaleOffline(protocol string, cutoffMs int64) (int64, error) {
	var affected int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		sub := tx.Model(&model.AccessBinding{}).Select("device_id").
			Where("protocol = ? AND last_seen > 0 AND last_seen < ?", protocol, cutoffMs)
		var ids []int64
		if err := tx.Model(&model.Device{}).
			Where("online = ? AND id IN (?)", true, sub).
			Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		res := tx.Model(&model.Device{}).Where("id IN ?", ids).
			Updates(map[string]any{"online": false, "status": device.StatusOff})
		if res.Error != nil {
			return res.Error
		}
		affected = res.RowsAffected
		return tx.Model(&model.Channel{}).Where("device_id IN ?", ids).
			Updates(map[string]any{"online": false, "status": domchannel.StatusOff}).Error
	})
	return affected, err
}

// SetBindingState 更新绑定地址/状态/最近心跳。
func (r *DeviceRepository) SetBindingState(deviceID int64, endpoint, status string, lastSeen int64) error {
	updates := map[string]any{"status": status, "last_seen": lastSeen}
	if endpoint != "" {
		updates["endpoint"] = endpoint
	}
	return r.db.Model(&model.AccessBinding{}).Where("device_id = ?", deviceID).Updates(updates).Error
}

// ListEnabledByProtocol 某协议下启用中的设备（主动接入轮询用）。
func (r *DeviceRepository) ListEnabledByProtocol(protocol string) ([]*device.Device, error) {
	sub := r.db.Model(&model.AccessBinding{}).Select("device_id").Where("protocol = ?", protocol)
	var ms []model.Device
	if err := r.db.Where("enabled = ?", true).Where("id IN (?)", sub).Order("id ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*device.Device, 0, len(ms))
	for i := range ms {
		out = append(out, toDevice(&ms[i]))
	}
	return out, nil
}

// --- 扩展 ---

func (r *DeviceRepository) GetDeviceExt(deviceID int64) (*device.DeviceExt, error) {
	var m model.DeviceExt
	err := r.db.Where("device_id = ?", deviceID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ext := &device.DeviceExt{
		Longitude: m.Longitude,
		Latitude:  m.Latitude,
	}
	if m.Address != nil {
		ext.Address = *m.Address
	}
	if m.GeoCoordSys != nil {
		ext.GeoCoordSys = *m.GeoCoordSys
	}
	if m.Remark != nil {
		ext.Remark = *m.Remark
	}
	if m.Tags != nil {
		ext.Tags = *m.Tags
	}
	return ext, nil
}

func (r *DeviceRepository) UpsertDeviceExt(deviceID int64, ext *device.DeviceExt) error {
	m := &model.DeviceExt{
		DeviceID:    deviceID,
		Longitude:   ext.Longitude,
		Latitude:    ext.Latitude,
		Address:     strPtr(ext.Address),
		GeoCoordSys: strPtr(ext.GeoCoordSys),
		Remark:      strPtr(ext.Remark),
		Tags:        strPtr(ext.Tags),
	}
	var existing model.DeviceExt
	err := r.db.Where("device_id = ?", deviceID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.Create(m).Error
	}
	if err != nil {
		return err
	}
	m.ID = existing.ID
	return r.db.Model(&model.DeviceExt{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"longitude":     m.Longitude,
		"latitude":      m.Latitude,
		"address":       m.Address,
		"geo_coord_sys": m.GeoCoordSys,
		"remark":        m.Remark,
		"tags":          m.Tags,
	}).Error
}

func (r *DeviceRepository) CountChannels(deviceID int64) (int, error) {
	var n int64
	err := r.db.Model(&model.Channel{}).Where("device_id = ?", deviceID).Count(&n).Error
	return int(n), err
}

// GBCodeInUse 20 位国标编码统一查重（平台 / 分组 / 设备 / 通道 / 区划映射）。
func (r *DeviceRepository) GBCodeInUse(code string) (bool, error) {
	return gbCodeInUse(r.db, code, 0)
}
