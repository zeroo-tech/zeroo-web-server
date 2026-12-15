package persistence

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zweb-server/internal/domain/event"
	"zweb-server/internal/infrastructure/persistence/model"
)

// EventRepository zws_event / zws_alarm / zws_event_type / zws_event_subscription 的 GORM 实现。
type EventRepository struct {
	db *gorm.DB
}

func NewEventRepository(db *gorm.DB) *EventRepository { return &EventRepository{db: db} }

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func eventModel(e *event.Event) *model.Event {
	return &model.Event{
		DeviceID:            e.DeviceID,
		ChannelID:           e.ChannelID,
		EventType:           e.EventType,
		Severity:            e.Severity,
		Status:              e.Status,
		OccurredAt:          e.OccurredAt,
		ReceivedAt:          e.ReceivedAt,
		DeviceInternalCode:  e.DeviceInternalCode,
		ChannelInternalCode: e.ChannelInternalCode,
		BBoxJSON:            strPtrOrNil(e.BBoxJSON),
		ImageURL:            strPtrOrNil(e.ImageURL),
		RawJSON:             strPtrOrNil(e.RawJSON),
		Source:              e.Source,
		CreateTime:          e.CreateTime,
	}
}

func alarmModel(a *event.Alarm) *model.Alarm {
	return &model.Alarm{
		EventRef:            a.EventRef,
		DeviceID:            a.DeviceID,
		ChannelID:           a.ChannelID,
		AlarmCode:           a.AlarmCode,
		Severity:            strPtrOrNil(a.Severity),
		AlarmTime:           a.AlarmTime,
		DeviceInternalCode:  a.DeviceInternalCode,
		ChannelInternalCode: a.ChannelInternalCode,
		Longitude:           a.Longitude,
		Latitude:            a.Latitude,
		BBoxJSON:            strPtrOrNil(a.BBoxJSON),
		Status:              a.Status,
		CreateTime:          a.CreateTime,
	}
}

// SaveEventWithAlarm 同一事务写入事件与报警：事件命中自然键唯一键 uk_event_dedup
// （source + 设备内码 + 通道内码 + 类型 + 发生时间；MQTT QoS1 重投、GB 报警重发都会被挡住）
// 时视为重复，不写报警；否则报警 EventRef 回填事件 id 后同事务写入，任一失败整体回滚。
func (r *EventRepository) SaveEventWithAlarm(e *event.Event, alarm *event.Alarm) (int64, bool, error) {
	var id int64
	var dup bool
	err := r.db.Transaction(func(tx *gorm.DB) error {
		m := eventModel(e)
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(m)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			dup = true
			return nil
		}
		id = m.ID
		if alarm == nil {
			return nil
		}
		alarm.EventRef = id
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_ref"}}, DoNothing: true}).
			Create(alarmModel(alarm)).Error
	})
	if err != nil {
		return 0, false, err
	}
	return id, dup, nil
}

func (r *EventRepository) GetEventType(code string) (*event.Type, error) {
	var m model.EventType
	err := r.db.Where("code = ?", code).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t := &event.Type{
		Code:          m.Code,
		Name:          m.Name,
		AlarmEligible: m.AlarmEligible,
		RequiresVideo: m.RequiresVideo,
		Enabled:       m.Enabled,
	}
	if m.Category != nil {
		t.Category = *m.Category
	}
	if m.Severity != nil {
		t.Severity = *m.Severity
	}
	return t, nil
}

func (r *EventRepository) ListEventTypes() ([]*event.Type, error) {
	var ms []model.EventType
	if err := r.db.Order("sort ASC, code ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*event.Type, 0, len(ms))
	for i := range ms {
		t := &event.Type{Code: ms[i].Code, Name: ms[i].Name, AlarmEligible: ms[i].AlarmEligible,
			RequiresVideo: ms[i].RequiresVideo, Enabled: ms[i].Enabled}
		if ms[i].Category != nil {
			t.Category = *ms[i].Category
		}
		if ms[i].Severity != nil {
			t.Severity = *ms[i].Severity
		}
		out = append(out, t)
	}
	return out, nil
}

func (r *EventRepository) UpsertSubscription(s *event.Subscription) error {
	m := &model.EventSubscription{
		DeviceID:    s.DeviceID,
		Protocol:    s.Protocol,
		Kind:        s.Kind,
		Enabled:     s.Enabled,
		CycleSec:    s.CycleSec,
		IntervalSec: s.IntervalSec,
		RemoteID:    strPtrOrNil(s.RemoteID),
		Status:      s.Status,
		LastError:   strPtrOrNil(s.LastError),
		LastNotify:  s.LastNotify,
		ExpireAt:    s.ExpireAt,
		CreateTime:  s.CreateTime,
		UpdateTime:  s.UpdateTime,
	}
	var existing model.EventSubscription
	err := r.db.Where("device_id = ? AND kind = ?", s.DeviceID, s.Kind).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if err := r.db.Create(m).Error; err != nil {
			return err
		}
		s.ID = m.ID
		return nil
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.EventSubscription{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"protocol":     m.Protocol,
		"enabled":      m.Enabled,
		"cycle_sec":    m.CycleSec,
		"interval_sec": m.IntervalSec,
		"remote_id":    m.RemoteID,
		"status":       m.Status,
		"last_error":   m.LastError,
		"expire_at":    m.ExpireAt,
		"update_time":  m.UpdateTime,
	}).Error
}

func (r *EventRepository) GetSubscription(deviceID int64, kind string) (*event.Subscription, error) {
	var m model.EventSubscription
	err := r.db.Where("device_id = ? AND kind = ?", deviceID, kind).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toSubscription(&m), nil
}

func (r *EventRepository) ListSubscriptions(deviceID int64) ([]*event.Subscription, error) {
	var ms []model.EventSubscription
	if err := r.db.Where("device_id = ?", deviceID).Order("kind ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*event.Subscription, 0, len(ms))
	for i := range ms {
		out = append(out, toSubscription(&ms[i]))
	}
	return out, nil
}

func (r *EventRepository) TouchSubscriptionNotify(deviceID int64, kind string, ts int64) error {
	return r.db.Model(&model.EventSubscription{}).Where("device_id = ? AND kind = ?", deviceID, kind).
		Update("last_notify", ts).Error
}

// ListRenewDue 返回 enabled 且 expire_at 落在 (0, nowMs+leadMs] 的订阅（待续订）。
func (r *EventRepository) ListRenewDue(nowMs, leadMs int64) ([]*event.Subscription, error) {
	var ms []model.EventSubscription
	if err := r.db.Where("enabled = ? AND expire_at > 0 AND expire_at <= ?", true, nowMs+leadMs).
		Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*event.Subscription, 0, len(ms))
	for i := range ms {
		out = append(out, toSubscription(&ms[i]))
	}
	return out, nil
}

func (r *EventRepository) ListEvents(f event.Filter) ([]*event.Event, int64, error) {
	q := r.db.Model(&model.Event{})
	q = applyEventFilter(q, f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var ms []model.Event
	if err := q.Order(orderClause(f, "occurred_at")).Offset((f.Page - 1) * f.Count).Limit(f.Count).Find(&ms).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*event.Event, 0, len(ms))
	for i := range ms {
		out = append(out, toEvent(&ms[i]))
	}
	r.fillEventNames(out)
	return out, total, nil
}

func (r *EventRepository) ListAlarms(f event.Filter) ([]*event.Alarm, int64, error) {
	q := r.db.Model(&model.Alarm{})
	q = applyAlarmFilter(q, f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var ms []model.Alarm
	if err := q.Order(orderClause(f, "alarm_time")).Offset((f.Page - 1) * f.Count).Limit(f.Count).Find(&ms).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*event.Alarm, 0, len(ms))
	for i := range ms {
		out = append(out, toAlarm(&ms[i]))
	}
	r.fillAlarmNames(out)
	return out, total, nil
}

func (r *EventRepository) UpdateAlarmDisposal(id int64, status, handledBy, remark string, handledAt int64) error {
	return r.db.Model(&model.Alarm{}).Where("id = ?", id).Updates(map[string]any{
		"status":     status,
		"handled_by": strPtrOrNil(handledBy),
		"remark":     strPtrOrNil(remark),
		"handled_at": handledAt,
	}).Error
}

// GetEvent 取单条事件（含名称补全）。
func (r *EventRepository) GetEvent(id int64) (*event.Event, error) {
	var m model.Event
	err := r.db.Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e := toEvent(&m)
	r.fillEventNames([]*event.Event{e})
	return e, nil
}

// GetAlarm 取单条报警（含名称与图片补全）。
func (r *EventRepository) GetAlarm(id int64) (*event.Alarm, error) {
	var m model.Alarm
	err := r.db.Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a := toAlarm(&m)
	r.fillAlarmNames([]*event.Alarm{a})
	return a, nil
}

// purgeBatchSize 单批删除行数：事件很多时避免一条超长 DELETE 长时间持锁。
const purgeBatchSize = 500

// DeleteEvents 按条件删除事件；zws_alarm 经外键级联删除。
// 分批按主键删除：全量清空时显式给 `1 = 1`（GORM 拒绝无 WHERE 的删除）。
func (r *EventRepository) DeleteEvents(f event.PurgeFilter) (int64, error) {
	return r.purge(&model.Event{}, func(q *gorm.DB) *gorm.DB {
		if f.All {
			return q.Where("1 = 1")
		}
		return q.Where("occurred_at >= ? AND occurred_at <= ?", f.StartMs, f.EndMs)
	})
}

// DeleteAlarms 按条件删除报警（事件保留）。
func (r *EventRepository) DeleteAlarms(f event.PurgeFilter) (int64, error) {
	return r.purge(&model.Alarm{}, func(q *gorm.DB) *gorm.DB {
		if f.All {
			return q.Where("1 = 1")
		}
		return q.Where("alarm_time >= ? AND alarm_time <= ?", f.StartMs, f.EndMs)
	})
}

// ListEventImageKeys 取满足删除条件的事件图片 key（只取对象 key，跳过 http(s) 完整地址）。
func (r *EventRepository) ListEventImageKeys(f event.PurgeFilter) ([]string, error) {
	q := r.db.Model(&model.Event{}).
		Where("image_url IS NOT NULL AND image_url <> '' AND image_url NOT LIKE 'http%'")
	if !f.All {
		q = q.Where("occurred_at >= ? AND occurred_at <= ?", f.StartMs, f.EndMs)
	}
	var keys []string
	if err := q.Pluck("image_url", &keys).Error; err != nil {
		return nil, err
	}
	return keys, nil
}

// ListEventImageKeysByDevice 取某设备全部事件的图片 key（删设备前收集，供清理对象存储）。
func (r *EventRepository) ListEventImageKeysByDevice(deviceID int64) ([]string, error) {
	var keys []string
	err := r.db.Model(&model.Event{}).
		Where("device_id = ? AND image_url IS NOT NULL AND image_url <> '' AND image_url NOT LIKE 'http%'", deviceID).
		Pluck("image_url", &keys).Error
	if err != nil {
		return nil, err
	}
	return keys, nil
}

// purge 按条件下的主键分批删除，返回总删除行数。
func (r *EventRepository) purge(m any, scope func(*gorm.DB) *gorm.DB) (int64, error) {
	var total int64
	for {
		var ids []int64
		if err := scope(r.db.Model(m)).Order("id ASC").Limit(purgeBatchSize).Pluck("id", &ids).Error; err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		res := scope(r.db).Where("id IN ?", ids).Delete(m)
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
		// 无进展（如外键约束拒绝）时终止，避免死循环。
		if res.RowsAffected == 0 || len(ids) < purgeBatchSize {
			return total, nil
		}
	}
}

// fillEventNames 批量补全设备/通道可读名称（内码 → 名称），避免前端展示内码。
func (r *EventRepository) fillEventNames(list []*event.Event) {
	if len(list) == 0 {
		return
	}
	dc := make([]string, 0, len(list))
	cc := make([]string, 0, len(list))
	for _, e := range list {
		dc = append(dc, e.DeviceInternalCode)
		cc = append(cc, e.ChannelInternalCode)
	}
	dm := r.nameMap(&model.Device{}, dc)
	cm := r.nameMap(&model.Channel{}, cc)
	for _, e := range list {
		e.DeviceName = dm[e.DeviceInternalCode]
		e.ChannelName = cm[e.ChannelInternalCode]
	}
}

func (r *EventRepository) fillAlarmNames(list []*event.Alarm) {
	if len(list) == 0 {
		return
	}
	dc := make([]string, 0, len(list))
	cc := make([]string, 0, len(list))
	ec := make([]int64, 0, len(list))
	for _, a := range list {
		dc = append(dc, a.DeviceInternalCode)
		cc = append(cc, a.ChannelInternalCode)
		ec = append(ec, a.EventRef)
	}
	dm := r.nameMap(&model.Device{}, dc)
	cm := r.nameMap(&model.Channel{}, cc)
	im := r.eventImageMap(ec)
	for _, a := range list {
		a.DeviceName = dm[a.DeviceInternalCode]
		a.ChannelName = cm[a.ChannelInternalCode]
		a.ImageURL = im[a.EventRef]
	}
}

// eventImageMap 按事件 id 批量取图片地址（报警展示快照，图随事件走，不在报警表冗余）。
func (r *EventRepository) eventImageMap(eventIDs []int64) map[int64]string {
	out := map[int64]string{}
	if len(eventIDs) == 0 {
		return out
	}
	var rows []struct {
		ID       int64  `gorm:"column:id"`
		ImageURL string `gorm:"column:image_url"`
	}
	if err := r.db.Model(&model.Event{}).Select("id, image_url").
		Where("id IN ? AND image_url IS NOT NULL AND image_url <> ''", eventIDs).Scan(&rows).Error; err != nil {
		return out
	}
	for _, x := range rows {
		out[x.ID] = x.ImageURL
	}
	return out
}

// nameMap 按 internal_code 批量取 name（空/缺失的跳过）。
func (r *EventRepository) nameMap(m any, codes []string) map[string]string {
	out := map[string]string{}
	if len(codes) == 0 {
		return out
	}
	var rows []struct {
		InternalCode string `gorm:"column:internal_code"`
		Name         string `gorm:"column:name"`
	}
	if err := r.db.Model(m).Select("internal_code, name").Where("internal_code IN ?", codes).Scan(&rows).Error; err != nil {
		return out
	}
	for _, x := range rows {
		out[x.InternalCode] = x.Name
	}
	return out
}

// orderClause 按 Filter.Order 生成排序：asc=最早在前，其它=最新在前（默认）。
func orderClause(f event.Filter, timeCol string) string {
	if strings.EqualFold(f.Order, "asc") {
		return timeCol + " ASC, id ASC"
	}
	return timeCol + " DESC, id DESC"
}

func applyEventFilter(q *gorm.DB, f event.Filter) *gorm.DB {
	if f.DeviceID > 0 {
		q = q.Where("device_id = ?", f.DeviceID)
	}
	if f.ChannelID > 0 {
		q = q.Where("channel_id = ?", f.ChannelID)
	}
	if f.EventType != "" {
		q = q.Where("event_type = ?", f.EventType)
	}
	if f.Severity != "" {
		q = q.Where("severity = ?", f.Severity)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.StartMs > 0 {
		q = q.Where("occurred_at >= ?", f.StartMs)
	}
	if f.EndMs > 0 {
		q = q.Where("occurred_at <= ?", f.EndMs)
	}
	return q
}

func applyAlarmFilter(q *gorm.DB, f event.Filter) *gorm.DB {
	if f.DeviceID > 0 {
		q = q.Where("device_id = ?", f.DeviceID)
	}
	if f.ChannelID > 0 {
		q = q.Where("channel_id = ?", f.ChannelID)
	}
	if f.EventType != "" {
		q = q.Where("alarm_code = ?", f.EventType)
	}
	if f.Severity != "" {
		q = q.Where("severity = ?", f.Severity)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.StartMs > 0 {
		q = q.Where("alarm_time >= ?", f.StartMs)
	}
	if f.EndMs > 0 {
		q = q.Where("alarm_time <= ?", f.EndMs)
	}
	return q
}

func toEvent(m *model.Event) *event.Event {
	e := &event.Event{
		ID: m.ID, DeviceID: m.DeviceID, ChannelID: m.ChannelID,
		EventType: m.EventType, Severity: m.Severity, Status: m.Status,
		OccurredAt: m.OccurredAt, ReceivedAt: m.ReceivedAt,
		DeviceInternalCode: m.DeviceInternalCode, ChannelInternalCode: m.ChannelInternalCode,
		Source: m.Source, CreateTime: m.CreateTime,
	}
	if m.BBoxJSON != nil {
		e.BBoxJSON = *m.BBoxJSON
	}
	if m.ImageURL != nil {
		e.ImageURL = *m.ImageURL
	}
	if m.RawJSON != nil {
		e.RawJSON = *m.RawJSON
	}
	return e
}

func toAlarm(m *model.Alarm) *event.Alarm {
	a := &event.Alarm{
		ID: m.ID, EventRef: m.EventRef, DeviceID: m.DeviceID, ChannelID: m.ChannelID,
		AlarmCode: m.AlarmCode, AlarmTime: m.AlarmTime,
		DeviceInternalCode: m.DeviceInternalCode, ChannelInternalCode: m.ChannelInternalCode,
		Longitude: m.Longitude, Latitude: m.Latitude,
		Status: m.Status, HandledAt: zeroOr(m.HandledAt), CreateTime: m.CreateTime,
	}
	if m.Severity != nil {
		a.Severity = *m.Severity
	}
	if m.BBoxJSON != nil {
		a.BBoxJSON = *m.BBoxJSON
	}
	if m.HandledBy != nil {
		a.HandledBy = *m.HandledBy
	}
	if m.Remark != nil {
		a.Remark = *m.Remark
	}
	return a
}

func toSubscription(m *model.EventSubscription) *event.Subscription {
	s := &event.Subscription{
		ID: m.ID, DeviceID: m.DeviceID, Protocol: m.Protocol, Kind: m.Kind,
		Enabled: m.Enabled, CycleSec: m.CycleSec, IntervalSec: m.IntervalSec,
		Status: m.Status, LastNotify: m.LastNotify, ExpireAt: m.ExpireAt,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
	if m.RemoteID != nil {
		s.RemoteID = *m.RemoteID
	}
	if m.LastError != nil {
		s.LastError = *m.LastError
	}
	return s
}

func zeroOr(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
