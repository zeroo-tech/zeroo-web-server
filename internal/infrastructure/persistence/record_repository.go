package persistence

import (
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zweb-server/internal/domain/record"
	"zweb-server/internal/infrastructure/persistence/model"
)

const recordTimeLayout = "2006-01-02 15:04:05"

// RecordRepository 录制仓储（GORM）。
type RecordRepository struct {
	db *gorm.DB
}

func NewRecordRepository(db *gorm.DB) *RecordRepository { return &RecordRepository{db: db} }

// ===== 设备录制配置 =====

func (r *RecordRepository) GetPlanByDevice(deviceID int64) (*record.Plan, error) {
	var m model.RecordPlan
	err := r.db.Where("device_id = ?", deviceID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return planModelToDomain(&m), nil
}

func (r *RecordRepository) ListPlans() ([]*record.Plan, error) {
	var rows []model.RecordPlan
	if err := r.db.Order("id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*record.Plan, 0, len(rows))
	for i := range rows {
		out = append(out, planModelToDomain(&rows[i]))
	}
	return out, nil
}

// UpsertPlan 按 device_id 幂等写入，返回落库后的计划。
func (r *RecordRepository) UpsertPlan(p *record.Plan) (*record.Plan, error) {
	now := time.Now().Format(recordTimeLayout)
	mode := p.Mode
	tz := p.TimeZone
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	format := p.RecordFormat
	if format == 0 {
		format = record.FormatPS
	}
	var existing model.RecordPlan
	err := r.db.Where("device_id = ?", p.DeviceID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		m := &model.RecordPlan{
			DeviceID: p.DeviceID, DeviceInternal: p.DeviceInternal, DeviceGBCode: p.DeviceGBCode,
			Mode: mode, TimeZone: tz, RetentionDays: p.RetentionDays, RecordFormat: format,
			Enabled: p.Enabled, Remark: p.Remark, CreateTime: now, UpdateTime: now,
		}
		if err := r.db.Create(m).Error; err != nil {
			return nil, err
		}
		return planModelToDomain(m), nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.db.Model(&model.RecordPlan{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"device_internal": p.DeviceInternal, "device_gb_code": p.DeviceGBCode,
		"mode": mode, "time_zone": tz, "retention_days": p.RetentionDays, "record_format": format,
		"enabled": p.Enabled, "remark": p.Remark, "update_time": now,
	}).Error; err != nil {
		return nil, err
	}
	return r.GetPlanByDevice(p.DeviceID)
}

func (r *RecordRepository) SetPlanEnabled(deviceID int64, enabled bool) error {
	return r.db.Model(&model.RecordPlan{}).Where("device_id = ?", deviceID).Updates(map[string]any{
		"enabled": enabled, "update_time": time.Now().Format(recordTimeLayout),
	}).Error
}

// DeletePlanByDevice 删除设备的录像计划及其时段/通道记录（设备删除清理用）。
func (r *RecordRepository) DeletePlanByDevice(deviceID int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var planIDs []int64
		if err := tx.Model(&model.RecordPlan{}).Where("device_id = ?", deviceID).Pluck("id", &planIDs).Error; err != nil {
			return err
		}
		if len(planIDs) == 0 {
			return nil
		}
		if err := tx.Where("plan_id IN ?", planIDs).Delete(&model.RecordSchedule{}).Error; err != nil {
			return err
		}
		if err := tx.Where("plan_id IN ?", planIDs).Delete(&model.RecordPlanChannel{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", planIDs).Delete(&model.RecordPlan{}).Error
	})
}

// ===== 时段规则 =====

// ReplaceSchedules 全量替换某计划的时段规则（先删后插）。
func (r *RecordRepository) ReplaceSchedules(planID int64, schedules []*record.Schedule) error {
	now := time.Now().Format(recordTimeLayout)
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("plan_id = ?", planID).Delete(&model.RecordSchedule{}).Error; err != nil {
			return err
		}
		for _, s := range schedules {
			m := &model.RecordSchedule{
				PlanID: planID, DaysOfWeek: s.DaysOfWeek, StartMin: s.StartMin, EndMin: s.EndMin,
				Enabled: s.Enabled, CreateTime: now, UpdateTime: now,
			}
			if err := tx.Create(m).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *RecordRepository) ListSchedules(planID int64) ([]*record.Schedule, error) {
	var rows []model.RecordSchedule
	if err := r.db.Where("plan_id = ?", planID).Order("start_min asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*record.Schedule, 0, len(rows))
	for i := range rows {
		m := &rows[i]
		out = append(out, &record.Schedule{
			ID: m.ID, PlanID: m.PlanID, DaysOfWeek: m.DaysOfWeek, StartMin: m.StartMin,
			EndMin: m.EndMin, Enabled: m.Enabled, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
		})
	}
	return out, nil
}

// ===== 录像记录（运行态通道任务） =====

// ReplacePlanChannels 全量替换某计划的通道任务（先删后插，保持与当前通道集合一致）。
func (r *RecordRepository) ReplacePlanChannels(planID int64, chs []*record.PlanChannel) error {
	now := time.Now().Format(recordTimeLayout)
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("plan_id = ?", planID).Delete(&model.RecordPlanChannel{}).Error; err != nil {
			return err
		}
		for _, c := range chs {
			m := &model.RecordPlanChannel{
				PlanID: planID, DeviceID: c.DeviceID, ChannelID: c.ChannelID,
				ChannelInternal: c.ChannelInternal, ChannelKey: c.ChannelKey,
				ActiveState: c.ActiveState, RecState: c.RecState,
				StorageNodeID: c.StorageNodeID, LastStartMs: c.LastStartMs,
				CreateTime: now, UpdateTime: now,
			}
			if err := tx.Create(m).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *RecordRepository) ListPlanChannels(planID int64) ([]*record.PlanChannel, error) {
	var rows []model.RecordPlanChannel
	if err := r.db.Where("plan_id = ?", planID).Order("id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	return planChannelModelsToDomain(rows), nil
}

func (r *RecordRepository) ListAllPlanChannels() ([]*record.PlanChannel, error) {
	var rows []model.RecordPlanChannel
	if err := r.db.Find(&rows).Error; err != nil {
		return nil, err
	}
	return planChannelModelsToDomain(rows), nil
}

func (r *RecordRepository) SetChannelRecState(channelKey string, state int) error {
	return r.db.Model(&model.RecordPlanChannel{}).Where("channel_key = ?", channelKey).Updates(map[string]any{
		"rec_state": state, "update_time": time.Now().Format(recordTimeLayout),
	}).Error
}

func (r *RecordRepository) SetChannelActiveState(channelKey string, state int) error {
	return r.db.Model(&model.RecordPlanChannel{}).Where("channel_key = ?", channelKey).Updates(map[string]any{
		"active_state": state, "update_time": time.Now().Format(recordTimeLayout),
	}).Error
}

// SetPlanChannelStorageNode 计划通道迁到另一存储节点（亲和节点失效换节点时落库）。
func (r *RecordRepository) SetPlanChannelStorageNode(channelKey, nodeID string) error {
	return r.db.Model(&model.RecordPlanChannel{}).Where("channel_key = ?", channelKey).Updates(map[string]any{
		"storage_node_id": nodeID, "update_time": time.Now().Format(recordTimeLayout),
	}).Error
}

// ===== 云端录像片段 =====

// UpsertCloudRecord 按 (storage_node_id, channel_key, locator) 幂等写入。
// 片段身份含节点：不同 ZCS 节点的槽位号各自编号（slot:5 每个节点都有），离开节点维度会跨节点互相覆盖。
func (r *RecordRepository) UpsertCloudRecord(c *record.CloudRecord) error {
	now := time.Now().Format(recordTimeLayout)
	locator := normalizeLocator(c)
	var existing model.CloudRecord
	err := r.db.Where("storage_node_id = ? AND channel_key = ? AND locator = ?", c.StorageNodeID, c.ChannelKey, locator).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		m := &model.CloudRecord{
			DeviceID: c.DeviceID, ChannelID: c.ChannelID,
			DeviceInternal: c.DeviceInternal, ChannelInternal: c.ChannelInternal, ChannelKey: c.ChannelKey,
			Format: normalizeFormat(c.Format), Locator: locator, SlotID: c.SlotID, PeriodKey: c.PeriodKey,
			StartMs: c.StartMs, EndMs: c.EndMs, DurationMs: c.DurationMs, SizeBytes: c.SizeBytes,
			StorageNodeID: c.StorageNodeID, Status: c.Status, CreateTime: now,
		}
		return r.db.Create(m).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.CloudRecord{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"device_id": c.DeviceID, "channel_id": c.ChannelID,
		"format": normalizeFormat(c.Format), "slot_id": c.SlotID, "period_key": c.PeriodKey,
		"start_ms": c.StartMs, "end_ms": c.EndMs, "duration_ms": c.DurationMs,
		"size_bytes": c.SizeBytes, "storage_node_id": c.StorageNodeID, "status": c.Status,
	}).Error
}

// CreateCloudRecordIfAbsent 仅当 (storage_node_id, channel_key, locator) 不存在时插入；
// 已存在（webhook 已登记）则原样保留，不覆盖 status/时长/大小。补录专用。
func (r *RecordRepository) CreateCloudRecordIfAbsent(c *record.CloudRecord) error {
	m := &model.CloudRecord{
		DeviceID: c.DeviceID, ChannelID: c.ChannelID,
		DeviceInternal: c.DeviceInternal, ChannelInternal: c.ChannelInternal, ChannelKey: c.ChannelKey,
		Format: normalizeFormat(c.Format), Locator: normalizeLocator(c), SlotID: c.SlotID, PeriodKey: c.PeriodKey,
		StartMs: c.StartMs, EndMs: c.EndMs, DurationMs: c.DurationMs, SizeBytes: c.SizeBytes,
		StorageNodeID: c.StorageNodeID, Status: c.Status, CreateTime: time.Now().Format(recordTimeLayout),
	}
	// 依赖唯一键 uk_node_channel_locator：冲突即跳过（MySQL: INSERT IGNORE 语义）。
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(m).Error
}

// ListStaleRecordingRecords 列出仍标记为「录制中」且 end_ms 早于 beforeMs 的全部片段。
// 活跃段的 end 会随 ZCS 周期上报（约每 3s）滚动擦新；长期停在旧 end 说明封口回调丢失、
// 该段早已封口。不限通道/计划：设备停录或离线后遗留的滞留行同样需要收敛。
func (r *RecordRepository) ListStaleRecordingRecords(beforeMs int64) ([]*record.CloudRecord, error) {
	var rows []model.CloudRecord
	if err := r.db.Where("status = ? AND end_ms < ?", record.CloudStatusRecording, beforeMs).
		Order("channel_key asc, start_ms asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*record.CloudRecord, 0, len(rows))
	for i := range rows {
		out = append(out, cloudModelToDomain(&rows[i]))
	}
	return out, nil
}

// SettleCloudRecord 用 ZCS 权威结果收敛一条「录制中」片段：回填 end/时长/大小并落定状态
// （已封口→正常；数据已不存在→残片）。不动 start/槽位/身份字段。
func (r *RecordRepository) SettleCloudRecord(id int64, endMs, durationMs, sizeBytes int64, status int) error {
	return r.db.Model(&model.CloudRecord{}).Where("id = ?", id).Updates(map[string]any{
		"end_ms": endMs, "duration_ms": durationMs, "size_bytes": sizeBytes, "status": status,
	}).Error
}

// normalizeLocator 保证 locator 非空且稳定：优先用回调给的 locator；缺失时按格式回退（PS→slot:<id>）。
func normalizeLocator(c *record.CloudRecord) string {
	if c.Locator != "" {
		return c.Locator
	}
	if c.Format == record.FormatPS || c.Format == 0 {
		if c.SlotID > 0 {
			return "slot:" + itoa(c.SlotID)
		}
	}
	return "" // 无 locator 且非 PS：调用方应先补 locator
}

func normalizeFormat(f int) int {
	if f == 0 {
		return record.FormatPS
	}
	return f
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func (r *RecordRepository) ListCloudRecords(channelID, fromMs, toMs int64) ([]*record.CloudRecord, error) {
	var rows []model.CloudRecord
	q := r.db.Where("channel_id = ?", channelID)
	if fromMs > 0 {
		q = q.Where("end_ms >= ?", fromMs)
	}
	if toMs > 0 {
		q = q.Where("start_ms <= ?", toMs)
	}
	if err := q.Order("start_ms asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*record.CloudRecord, 0, len(rows))
	for i := range rows {
		out = append(out, cloudModelToDomain(&rows[i]))
	}
	return out, nil
}

// GetCloudRecord 按 id 取单条云端录像片段（回放定位用）。
func (r *RecordRepository) GetCloudRecord(id int64) (*record.CloudRecord, error) {
	var row model.CloudRecord
	if err := r.db.Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return cloudModelToDomain(&row), nil
}

// DeleteCloudRecord 删除单条云端录像片段记录（物理录像文件由 ZCS 侧删除）。
func (r *RecordRepository) DeleteCloudRecord(id int64) error {
	return r.db.Where("id = ?", id).Delete(&model.CloudRecord{}).Error
}

// DeleteCloudRecordsByChannel 批量删除某通道全部云端录像记录（物理录像文件由 ZCS 侧删除）。
func (r *RecordRepository) DeleteCloudRecordsByChannel(channelID int64) error {
	return r.db.Where("channel_id = ?", channelID).Delete(&model.CloudRecord{}).Error
}

// ===== 映射 =====

func planModelToDomain(m *model.RecordPlan) *record.Plan {
	return &record.Plan{
		ID: m.ID, DeviceID: m.DeviceID, DeviceInternal: m.DeviceInternal, DeviceGBCode: m.DeviceGBCode,
		Mode: m.Mode, TimeZone: m.TimeZone, RetentionDays: m.RetentionDays, RecordFormat: m.RecordFormat,
		Enabled: m.Enabled, Remark: m.Remark, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
}

func planChannelModelsToDomain(rows []model.RecordPlanChannel) []*record.PlanChannel {
	out := make([]*record.PlanChannel, 0, len(rows))
	for i := range rows {
		m := &rows[i]
		out = append(out, &record.PlanChannel{
			ID: m.ID, PlanID: m.PlanID, DeviceID: m.DeviceID, ChannelID: m.ChannelID,
			ChannelInternal: m.ChannelInternal, ChannelKey: m.ChannelKey,
			ActiveState: m.ActiveState, RecState: m.RecState,
			StorageNodeID: m.StorageNodeID, LastStartMs: m.LastStartMs,
			CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
		})
	}
	return out
}

func cloudModelToDomain(m *model.CloudRecord) *record.CloudRecord {
	return &record.CloudRecord{
		ID: m.ID, DeviceID: m.DeviceID, ChannelID: m.ChannelID,
		DeviceInternal: m.DeviceInternal, ChannelInternal: m.ChannelInternal, ChannelKey: m.ChannelKey,
		Format: m.Format, Locator: m.Locator, SlotID: m.SlotID, PeriodKey: m.PeriodKey,
		StartMs: m.StartMs, EndMs: m.EndMs, DurationMs: m.DurationMs,
		SizeBytes: m.SizeBytes, StorageNodeID: m.StorageNodeID, Status: m.Status, CreateTime: m.CreateTime,
	}
}
