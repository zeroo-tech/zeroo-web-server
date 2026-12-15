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

	// imageURL 把库里的图片 key 转成可访问地址（读路径现生成）；未注入时原样返回。
	imageURL func(key string) string
	// removeImages 删除对象存储中的事件图片（尽力而为）；未注入时不处理。
	removeImages func(keys []string)
}

func NewService(repo event.Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// SetImageURLResolver 注入事件图片地址转换（公网直链或短时预签名，每次查询现生成，不落库）。
func (s *Service) SetImageURLResolver(fn func(key string) string) {
	s.imageURL = fn
}

// SetImageCleaner 注入事件图片清理（删事件/删设备时同步删除对象存储文件，尽力而为）。
func (s *Service) SetImageCleaner(fn func(keys []string)) {
	s.removeImages = fn
}

// resolveImage 图片字段统一转换：空值、已是 http(s) 地址（历史数据/外部上报）原样返回；
// 其余按对象 key 现生成访问地址。
func (s *Service) resolveImage(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || s.imageURL == nil {
		return v
	}
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		return v
	}
	return s.imageURL(v)
}

func (s *Service) resolveEventImages(list []*event.Event) {
	for _, e := range list {
		if e != nil {
			e.ImageURL = s.resolveImage(e.ImageURL)
		}
	}
}

func (s *Service) resolveAlarmImages(list []*event.Alarm) {
	for _, a := range list {
		if a != nil {
			a.ImageURL = s.resolveImage(a.ImageURL)
		}
	}
}

// ListEvents 分页事件。
func (s *Service) ListEvents(ctx context.Context, f event.Filter) ([]*event.Event, int64, error) {
	normalize(&f)
	list, total, err := s.repo.ListEvents(f)
	if err != nil {
		return list, total, err
	}
	s.resolveEventImages(list)
	return list, total, nil
}

// ListAlarms 分页报警。
func (s *Service) ListAlarms(ctx context.Context, f event.Filter) ([]*event.Alarm, int64, error) {
	normalize(&f)
	list, total, err := s.repo.ListAlarms(f)
	if err != nil {
		return list, total, err
	}
	s.resolveAlarmImages(list)
	return list, total, nil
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
	e, err := s.repo.GetEvent(id)
	if err == nil && e != nil {
		e.ImageURL = s.resolveImage(e.ImageURL)
	}
	return e, err
}

// GetAlarm 单条报警。
func (s *Service) GetAlarm(ctx context.Context, id int64) (*event.Alarm, error) {
	a, err := s.repo.GetAlarm(id)
	if err == nil && a != nil {
		a.ImageURL = s.resolveImage(a.ImageURL)
	}
	return a, err
}

// GetEventByEventID 按业务事件 ID 取事件（报警详情反查原始报文，未关联时返回 nil）。
func (s *Service) GetEventByEventID(ctx context.Context, eventID string) (*event.Event, error) {
	e, err := s.repo.GetEventByEventID(eventID)
	if err == nil && e != nil {
		e.ImageURL = s.resolveImage(e.ImageURL)
	}
	return e, err
}

// PurgeEvents 删除事件记录（全量或时间范围），返回删除条数；关联图片同步清理（尽力而为）。
func (s *Service) PurgeEvents(ctx context.Context, f event.PurgeFilter) (int64, error) {
	if !f.All && (f.StartMs <= 0 || f.EndMs <= 0 || f.EndMs <= f.StartMs) {
		return 0, errors.New("时间范围无效")
	}
	// 行删掉后图片 key 就查不到了：删之前先收集，删除成功后清理对象存储。
	var keys []string
	if s.removeImages != nil {
		if ks, err := s.repo.ListEventImageKeys(f); err == nil {
			keys = ks
		}
	}
	n, err := s.repo.DeleteEvents(f)
	if err != nil {
		return n, err
	}
	if s.removeImages != nil && len(keys) > 0 {
		s.removeImages(keys)
	}
	return n, nil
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
