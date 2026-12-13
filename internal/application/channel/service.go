package channel

import (
	"context"
	"errors"
	"strings"
	"time"

	"zweb-server/internal/domain/channel"
)

var (
	ErrChannelNotFound = errors.New("通道不存在")
	ErrChannelName     = errors.New("请输入通道名称")
)

const timeLayout = "2006-01-02 15:04:05"

// Service 通道应用服务。
type Service struct {
	repo channel.Repository
	now  func() time.Time
}

func NewService(repo channel.Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// ListInput 通道列表查询条件（按设备）。
type ListInput struct {
	DeviceID int64
	Page     int
	Count    int
	Query    string
}

// ListByDevice 某设备的通道列表（含扩展与码流；码流用于 ONVIF 主/子/第三码流选择）。
func (s *Service) ListByDevice(ctx context.Context, in ListInput) ([]*channel.Detail, int64, error) {
	if in.Page <= 0 {
		in.Page = 1
	}
	if in.Count <= 0 || in.Count > 200 {
		in.Count = 15
	}
	list, total, err := s.repo.ListChannels(in.DeviceID, in.Page, in.Count, in.Query)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*channel.Detail, 0, len(list))
	for _, ch := range list {
		ext, err := s.repo.GetExt(ch.ID)
		if err != nil {
			return nil, 0, err
		}
		profiles, err := s.repo.ListProfiles(ch.ID)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, &channel.Detail{Channel: ch, Ext: ext, Profiles: profiles})
	}
	return out, total, nil
}

// Get 通道详情（含扩展、码流、能力三态）。
func (s *Service) Get(ctx context.Context, id int64) (*channel.Detail, error) {
	ch, err := s.repo.GetChannel(id)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, ErrChannelNotFound
	}
	ext, err := s.repo.GetExt(id)
	if err != nil {
		return nil, err
	}
	profiles, err := s.repo.ListProfiles(id)
	if err != nil {
		return nil, err
	}
	caps, err := s.repo.ListCapabilities(id)
	if err != nil {
		return nil, err
	}
	return &channel.Detail{Channel: ch, Ext: ext, Profiles: profiles, Capabilities: caps}, nil
}

// Update 编辑通道（名称/类型/方位/启用）。
func (s *Service) Update(ctx context.Context, id int64, p channel.Patch) (*channel.Detail, error) {
	ch, err := s.repo.GetChannel(id)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, ErrChannelNotFound
	}
	if p.Name != nil {
		name := strings.TrimSpace(*p.Name)
		if name == "" {
			return nil, ErrChannelName
		}
		ch.Name = name
	}
	if p.ChannelType != nil {
		ch.ChannelType = strings.TrimSpace(*p.ChannelType)
	}
	ch.UpdateTime = s.now().Format(timeLayout)
	if err := s.repo.UpdateChannel(ch); err != nil {
		return nil, err
	}

	ext, err := s.repo.GetExt(id)
	if err != nil {
		return nil, err
	}
	if ext == nil {
		ext = &channel.Ext{Enabled: true}
	}
	if p.Direction != nil {
		ext.Direction = *p.Direction
	}
	if p.Enabled != nil {
		ext.Enabled = *p.Enabled
	}
	if err := s.repo.UpsertExt(id, ext); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}
