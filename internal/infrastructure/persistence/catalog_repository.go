package persistence

import (
	"errors"

	"gorm.io/gorm"

	"zweb-server/internal/domain/catalog"
	"zweb-server/internal/infrastructure/persistence/model"
)

// CatalogRepository 目录与归属（zws_region / zws_group / zws_catalog / zws_region_code_mapping）的 GORM 实现。
type CatalogRepository struct {
	db *gorm.DB
}

func NewCatalogRepository(db *gorm.DB) *CatalogRepository { return &CatalogRepository{db: db} }

// nullableInt 把 *int64 转为可写入 SQL 的值（nil → NULL）。
func nullableInt(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// ---------------- 行政区划 ----------------

func (r *CatalogRepository) ListRegionNodesByParent(parentID *int64) ([]*catalog.Node, error) {
	return r.listNodesByParent("zws_region", "region_id", parentID)
}

func (r *CatalogRepository) ListAllRegions() ([]*catalog.Region, error) {
	var ms []model.Region
	if err := r.db.Order("sort, id").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*catalog.Region, 0, len(ms))
	for _, m := range ms {
		out = append(out, &catalog.Region{ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name, Sort: m.Sort, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime})
	}
	return out, nil
}

func (r *CatalogRepository) GetRegion(id int64) (*catalog.Region, error) {
	var m model.Region
	err := r.db.First(&m, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &catalog.Region{ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name, Sort: m.Sort, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime}, nil
}

func (r *CatalogRepository) GetRegionByCode(code string) (*catalog.Region, error) {
	if code == "" {
		return nil, nil
	}
	var m model.Region
	err := r.db.Where("code = ?", code).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &catalog.Region{ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name, Sort: m.Sort, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime}, nil
}

func (r *CatalogRepository) CreateRegion(reg *catalog.Region) error {
	m := &model.Region{
		ParentID:   reg.ParentID,
		Code:       reg.Code,
		Name:       reg.Name,
		Sort:       reg.Sort,
		CreateTime: reg.CreateTime,
		UpdateTime: reg.UpdateTime,
	}
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	reg.ID = m.ID
	return nil
}

func (r *CatalogRepository) UpdateRegion(reg *catalog.Region) error {
	return r.db.Model(&model.Region{}).Where("id = ?", reg.ID).Updates(map[string]any{
		"parent_id":   reg.ParentID,
		"code":        reg.Code,
		"name":        reg.Name,
		"sort":        reg.Sort,
		"update_time": reg.UpdateTime,
	}).Error
}

func (r *CatalogRepository) DeleteRegionsByIDs(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	// catalog(region_id)/region_code_mapping 由 FK ON DELETE CASCADE 自动清。
	return r.db.Where("id IN ?", ids).Delete(&model.Region{}).Error
}

func (r *CatalogRepository) CollectRegionDescendantIDs(id int64) ([]int64, error) {
	return r.collectDescendantIDs("zws_region", id)
}

// ---------------- 业务分组 ----------------

func (r *CatalogRepository) ListGroupNodesByParent(parentID *int64) ([]*catalog.Node, error) {
	return r.listNodesByParent("zws_group", "group_id", parentID)
}

func (r *CatalogRepository) ListAllGroups() ([]*catalog.Group, error) {
	var ms []model.Group
	if err := r.db.Order("sort, id").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*catalog.Group, 0, len(ms))
	for _, m := range ms {
		out = append(out, &catalog.Group{ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name, Sort: m.Sort, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime})
	}
	return out, nil
}

func (r *CatalogRepository) GetGroup(id int64) (*catalog.Group, error) {
	var m model.Group
	err := r.db.First(&m, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &catalog.Group{ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name, Sort: m.Sort, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime}, nil
}

func (r *CatalogRepository) GetGroupByCode(code string) (*catalog.Group, error) {
	if code == "" {
		return nil, nil
	}
	var m model.Group
	err := r.db.Where("code = ?", code).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &catalog.Group{ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name, Sort: m.Sort, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime}, nil
}

func (r *CatalogRepository) CreateGroup(g *catalog.Group) error {
	m := &model.Group{
		ParentID:   g.ParentID,
		Code:       g.Code,
		Name:       g.Name,
		Sort:       g.Sort,
		CreateTime: g.CreateTime,
		UpdateTime: g.UpdateTime,
	}
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	g.ID = m.ID
	return nil
}

func (r *CatalogRepository) UpdateGroup(g *catalog.Group) error {
	return r.db.Model(&model.Group{}).Where("id = ?", g.ID).Updates(map[string]any{
		"parent_id":   g.ParentID,
		"code":        g.Code,
		"name":        g.Name,
		"sort":        g.Sort,
		"update_time": g.UpdateTime,
	}).Error
}

func (r *CatalogRepository) DeleteGroupsByIDs(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return r.db.Where("id IN ?", ids).Delete(&model.Group{}).Error
}

func (r *CatalogRepository) CollectGroupDescendantIDs(id int64) ([]int64, error) {
	return r.collectDescendantIDs("zws_group", id)
}

// GBCodeInUse 20 位国标编码统一查重（排除当前分组自身）。
func (r *CatalogRepository) GBCodeInUse(code string, excludeGroupID int64) (bool, error) {
	return gbCodeInUse(r.db, code, excludeGroupID)
}

// ---------------- 通用树辅助 ----------------

// listNodesByParent 按上级查询节点，附带「是否有子」与「挂载设备数」（单条 SQL 子查询）。
func (r *CatalogRepository) listNodesByParent(table, catalogCol string, parentID *int64) ([]*catalog.Node, error) {
	type row struct {
		ID          int64  `gorm:"column:id"`
		ParentID    *int64 `gorm:"column:parent_id"`
		Code        string `gorm:"column:code"`
		Name        string `gorm:"column:name"`
		Sort        int    `gorm:"column:sort"`
		ChildCount  int64  `gorm:"column:child_count"`
		DeviceCount int64  `gorm:"column:device_count"`
	}
	q := r.db.Table(table+" AS t").
		Select("t.id, t.parent_id, t.code, t.name, t.sort, "+
			"(SELECT COUNT(*) FROM "+table+" c WHERE c.parent_id = t.id) AS child_count, "+
			"(SELECT COUNT(*) FROM zws_catalog k WHERE k."+catalogCol+" = t.id AND k.target_type = ?) AS device_count", catalog.TargetDevice)
	if parentID == nil {
		q = q.Where("t.parent_id IS NULL")
	} else {
		q = q.Where("t.parent_id = ?", *parentID)
	}
	var rows []row
	if err := q.Order("t.sort, t.id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*catalog.Node, 0, len(rows))
	for _, x := range rows {
		out = append(out, &catalog.Node{
			ID: x.ID, ParentID: x.ParentID, Code: x.Code, Name: x.Name, Sort: x.Sort,
			HasChildren: x.ChildCount > 0, DeviceCount: x.DeviceCount,
		})
	}
	return out, nil
}

// collectDescendantIDs 逐层收集自身及全部后代 id（避免依赖递归 CTE，兼容旧 MySQL）。
func (r *CatalogRepository) collectDescendantIDs(table string, id int64) ([]int64, error) {
	ids := []int64{id}
	seen := map[int64]bool{id: true}
	frontier := []int64{id}
	for len(frontier) > 0 {
		var childIDs []int64
		if err := r.db.Table(table).Where("parent_id IN ?", frontier).Pluck("id", &childIDs).Error; err != nil {
			return nil, err
		}
		frontier = frontier[:0]
		for _, cid := range childIDs {
			if !seen[cid] {
				seen[cid] = true
				ids = append(ids, cid)
				frontier = append(frontier, cid)
			}
		}
	}
	return ids, nil
}

// ---------------- 目录挂载 ----------------

func (r *CatalogRepository) Mount(regionID, groupID *int64, targetType string, targetIDs []int64, now string) error {
	for _, tid := range targetIDs {
		// INSERT IGNORE 依赖唯一键实现幂等（同节点同对象不重复）。
		if err := r.db.Exec(
			"INSERT IGNORE INTO zws_catalog (region_id, group_id, target_type, target_id, sort, create_time) VALUES (?,?,?,?,0,?)",
			nullableInt(regionID), nullableInt(groupID), targetType, tid, now,
		).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *CatalogRepository) Unmount(regionID, groupID *int64, targetType string, targetIDs []int64) error {
	if len(targetIDs) == 0 {
		return nil
	}
	q := r.db.Where("target_type = ? AND target_id IN ?", targetType, targetIDs)
	if regionID != nil {
		q = q.Where("region_id = ?", *regionID)
	} else if groupID != nil {
		q = q.Where("group_id = ?", *groupID)
	} else {
		return errors.New("region or group required")
	}
	return q.Delete(&model.Catalog{}).Error
}

// RemoveChannelRegionMounts 清除某通道的全部区划挂载（自动挂载重算前清旧值；分组挂载不动）。
func (r *CatalogRepository) RemoveChannelRegionMounts(channelID int64) error {
	return r.db.Where("target_type = ? AND target_id = ? AND region_id IS NOT NULL",
		catalog.TargetChannel, channelID).Delete(&model.Catalog{}).Error
}

func (r *CatalogRepository) CountDevicesByIDs(ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var n int64
	err := r.db.Model(&model.Device{}).Where("id IN ?", ids).Count(&n).Error
	return n, err
}

// mountedQuery 构造节点下设备查询（regionID/groupID 恰传一个）。
func (r *CatalogRepository) mountedQuery(regionID, groupID *int64, query, protocol, status string) (*gorm.DB, error) {
	if regionID == nil && groupID == nil {
		return nil, errors.New("region or group required")
	}
	q := r.db.Table("zws_catalog AS k").
		Joins("JOIN zws_device AS d ON d.id = k.target_id").
		Where("k.target_type = ?", catalog.TargetDevice)
	if regionID != nil {
		q = q.Where("k.region_id = ?", *regionID)
	} else {
		q = q.Where("k.group_id = ?", *groupID)
	}
	if query != "" {
		like := "%" + query + "%"
		q = q.Where("d.name LIKE ? OR d.gb_code LIKE ?", like, like)
	}
	if status == "online" {
		q = q.Where("d.online = ?", true)
	} else if status == "offline" {
		q = q.Where("d.online = ?", false)
	}
	if protocol != "" {
		q = q.Where("EXISTS (SELECT 1 FROM zws_access_binding pb WHERE pb.device_id = d.id AND pb.protocol = ?)", protocol)
	}
	return q, nil
}

func (r *CatalogRepository) ListMountedDevices(regionID, groupID *int64, page, count int, query, protocol, status string) ([]*catalog.MountedDevice, int64, error) {
	base, err := r.mountedQuery(regionID, groupID, query, protocol, status)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	q, err := r.mountedQuery(regionID, groupID, query, protocol, status)
	if err != nil {
		return nil, 0, err
	}
	type row struct {
		ID           int64   `gorm:"column:id"`
		Name         string  `gorm:"column:name"`
		Manufacturer string  `gorm:"column:manufacturer"`
		DeviceType   string  `gorm:"column:device_type"`
		Protocol     string  `gorm:"column:protocol"`
		Online       bool    `gorm:"column:online"`
		ChannelCount int     `gorm:"column:channel_count"`
		LastSeen     int64   `gorm:"column:last_seen"`
		GBCode       *string `gorm:"column:gb_code"`
	}
	var rows []row
	offset := (page - 1) * count
	if err := q.Select(`d.id, d.name, d.manufacturer, d.device_type, d.online, d.gb_code,
			COALESCE((SELECT b.protocol FROM zws_access_binding b WHERE b.device_id = d.id LIMIT 1), '') AS protocol,
			COALESCE((SELECT b.last_seen FROM zws_access_binding b WHERE b.device_id = d.id LIMIT 1), 0) AS last_seen,
			(SELECT COUNT(*) FROM zws_channel c WHERE c.device_id = d.id) AS channel_count`).
		Order("k.sort, k.id").
		Offset(offset).Limit(count).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*catalog.MountedDevice, 0, len(rows))
	for _, x := range rows {
		md := &catalog.MountedDevice{
			ID: x.ID, Name: x.Name, Manufacturer: x.Manufacturer, DeviceType: x.DeviceType,
			Protocol: x.Protocol, Online: x.Online, ChannelCount: x.ChannelCount, LastSeen: x.LastSeen,
		}
		if x.GBCode != nil {
			md.GBCode = *x.GBCode
		}
		out = append(out, md)
	}
	return out, total, nil
}

// ListRegionChannelMounts 全部区划下挂载的通道（GB 目录预览）。
func (r *CatalogRepository) ListRegionChannelMounts() ([]*catalog.ChannelMount, error) {
	type row struct {
		RegionID      int64  `gorm:"column:region_id"`
		ChannelID     int64  `gorm:"column:channel_id"`
		ChannelGBCode string `gorm:"column:channel_gb_code"`
		ChannelName   string `gorm:"column:channel_name"`
		DeviceName    string `gorm:"column:device_name"`
	}
	var rows []row
	err := r.db.Table("zws_catalog AS k").
		Select("k.region_id, c.id AS channel_id, COALESCE(c.gb_code, '') AS channel_gb_code, c.name AS channel_name, d.name AS device_name").
		Joins("JOIN zws_channel AS c ON c.id = k.target_id").
		Joins("JOIN zws_device AS d ON d.id = c.device_id").
		Where("k.target_type = ? AND k.region_id IS NOT NULL", catalog.TargetChannel).
		Order("k.region_id, k.sort, k.id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]*catalog.ChannelMount, 0, len(rows))
	for _, x := range rows {
		out = append(out, &catalog.ChannelMount{
			RegionID: x.RegionID, ChannelID: x.ChannelID, ChannelGBCode: x.ChannelGBCode,
			ChannelName: x.ChannelName, DeviceName: x.DeviceName,
		})
	}
	return out, nil
}

// CountMountedChannels 统计某维度下按通道 id 去重后的总数 / 在线数。
// 归属唯一事实源 = zws_catalog：设备挂载 → 该设备的全部通道；
// region 维度另含 GB 目录自动挂载产生的区划直挂通道（group 维度不直挂通道）。
// 在线口径与树节点一致 = 通道在线且所属设备在线。
func (r *CatalogRepository) CountMountedChannels(scope string) (int64, int64, error) {
	dim := "k.region_id IS NOT NULL"
	if scope == catalog.MountScopeGroup {
		dim = "k.group_id IS NOT NULL"
	}

	// 子查询只产出挂载范围内的通道 id；UNION 自带去重，外层再 COUNT(DISTINCT)。
	sub := "SELECT ch.id FROM zws_catalog k " +
		"JOIN zws_device dv ON dv.id = k.target_id " +
		"JOIN zws_channel ch ON ch.device_id = dv.id " +
		"WHERE k.target_type = '" + catalog.TargetDevice + "' AND " + dim
	if scope != catalog.MountScopeGroup {
		sub += " UNION SELECT k.target_id FROM zws_catalog k " +
			"WHERE k.target_type = '" + catalog.TargetChannel + "' AND k.region_id IS NOT NULL"
	}

	query := "SELECT COUNT(DISTINCT c.id) AS total, " +
		"COUNT(DISTINCT CASE WHEN c.online = 1 AND d.online = 1 THEN c.id END) AS online " +
		"FROM zws_channel c JOIN zws_device d ON d.id = c.device_id " +
		"WHERE c.id IN (" + sub + ")"

	var row struct {
		Total  int64 `gorm:"column:total"`
		Online int64 `gorm:"column:online"`
	}
	if err := r.db.Raw(query).Scan(&row).Error; err != nil {
		return 0, 0, err
	}
	return row.Total, row.Online, nil
}

// ---------------- 区划编码映射 ----------------
func (r *CatalogRepository) ListMappings() ([]*catalog.RegionCodeMapping, error) {
	type row struct {
		RegionID int64  `gorm:"column:region_id"`
		Code     string `gorm:"column:code"`
		Name     string `gorm:"column:name"`
		GBCode   string `gorm:"column:gb_code"`
	}
	var rows []row
	err := r.db.Table("zws_region_code_mapping AS m").
		Select("m.region_id, r.code, r.name, m.gb_code").
		Joins("JOIN zws_region AS r ON r.id = m.region_id").
		Order("r.sort, r.id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]*catalog.RegionCodeMapping, 0, len(rows))
	for _, x := range rows {
		out = append(out, &catalog.RegionCodeMapping{RegionID: x.RegionID, Code: x.Code, Name: x.Name, GBCode: x.GBCode})
	}
	return out, nil
}

func (r *CatalogRepository) UpsertMapping(regionID int64, gbCode, now string) error {
	return r.db.Exec(
		"INSERT INTO zws_region_code_mapping (region_id, gb_code, update_time) VALUES (?,?,?) "+
			"ON DUPLICATE KEY UPDATE gb_code = VALUES(gb_code), update_time = VALUES(update_time)",
		regionID, gbCode, now,
	).Error
}

func (r *CatalogRepository) DeleteMapping(regionID int64) error {
	return r.db.Where("region_id = ?", regionID).Delete(&model.RegionCodeMapping{}).Error
}
