// Package event 事件与报警查询/处置应用服务。
package event

import (
	"context"
	"errors"
	"strings"
	"time"

	"zweb-server/internal/domain/event"
)

var ErrAlarmNotFound = errors.New("报警不存在")

const timeLayout = "2006-01-02 15:04:05"

// Service 事件/报警应用服务（只读 + 报警处置）。
type Service struct {
	repo event.Repository
	now  func() time.Time
}

func NewService(repo event.Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// ListEvents 分页事件。
func (s *Service) ListEvents(ctx context.Context, f event.Filter) ([]*event.Event, int64, error) {
	normalize(&f)
	return s.repo.ListEvents(f)
}

// ListAlarms 分页报警。
func (s *Service) ListAlarms(ctx context.Context, f event.Filter) ([]*event.Alarm, int64, error) {
	normalize(&f)
	return s.repo.ListAlarms(f)
}

// EventTypes 事件类型列表。
func (s *Service) EventTypes(ctx context.Context) ([]*event.Type, error) {
	return s.repo.ListEventTypes()
}

// DisposeAlarm 报警处置。handledBy 由调用方以登录态为准（空则记「系统」）。
func (s *Service) DisposeAlarm(ctx context.Context, id int64, status, handledBy, remark string) error {
	if status == "" {
		status = event.AlarmHandled
	}
	if status != event.AlarmHandled && status != event.AlarmIgnored && status != event.AlarmUnhandled {
		return errors.New("不支持的处置状态")
	}
	handledBy = strings.TrimSpace(handledBy)
	if handledBy == "" {
		handledBy = "系统"
	}
	return s.repo.UpdateAlarmDisposal(id, status, handledBy, strings.TrimSpace(remark), s.now().UnixMilli())
}

// GetEvent 单条事件。
func (s *Service) GetEvent(ctx context.Context, id int64) (*event.Event, error) {
	return s.repo.GetEvent(id)
}

// GetAlarm 单条报警。
func (s *Service) GetAlarm(ctx context.Context, id int64) (*event.Alarm, error) {
	return s.repo.GetAlarm(id)
}

// GetEventByEventID 按业务事件 ID 取事件（报警详情反查原始报文，未关联时返回 nil）。
func (s *Service) GetEventByEventID(ctx context.Context, eventID string) (*event.Event, error) {
	return s.repo.GetEventByEventID(eventID)
}

// PurgeEvents 删除事件记录（全量或时间范围），返回删除条数。
func (s *Service) PurgeEvents(ctx context.Context, f event.PurgeFilter) (int64, error) {
	if !f.All && (f.StartMs <= 0 || f.EndMs <= 0 || f.EndMs <= f.StartMs) {
		return 0, errors.New("时间范围无效")
	}
	return s.repo.DeleteEvents(f)
}

// PurgeAlarms 删除报警记录（全量或时间范围），返回删除条数。
func (s *Service) PurgeAlarms(ctx context.Context, f event.PurgeFilter) (int64, error) {
	if !f.All && (f.StartMs <= 0 || f.EndMs <= 0 || f.EndMs <= f.StartMs) {
		return 0, errors.New("时间范围无效")
	}
	return s.repo.DeleteAlarms(f)
}

func normalize(f *event.Filter) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.Count <= 0 || f.Count > 200 {
		f.Count = 20
	}
}
