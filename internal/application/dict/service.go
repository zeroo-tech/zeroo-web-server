package dict

import (
	"context"
	"errors"
	"strings"

	"zweb-server/internal/domain/dict"
)

var (
	ErrCodeRequired  = errors.New("缺少类型码")
	ErrValueRequired = errors.New("缺少字典值")
)

// Service 字典应用服务。
type Service struct {
	repo dict.Repository
}

func NewService(repo dict.Repository) *Service { return &Service{repo: repo} }

// ListItems 按类型取字典项。
func (s *Service) ListItems(ctx context.Context, typeCode string, enabledOnly bool) ([]*dict.Item, error) {
	return s.repo.ListItems(typeCode, enabledOnly)
}

// ListTypes 全部字典类型。
func (s *Service) ListTypes(ctx context.Context) ([]*dict.Type, error) {
	return s.repo.ListTypes()
}

// CreateType 新增类型。
func (s *Service) CreateType(ctx context.Context, t *dict.Type) (*dict.Type, error) {
	t.Code = strings.TrimSpace(t.Code)
	if t.Code == "" {
		return nil, ErrCodeRequired
	}
	t.Name = strings.TrimSpace(t.Name)
	if err := s.repo.CreateType(t); err != nil {
		return nil, err
	}
	return t, nil
}

// UpdateType 编辑类型。
func (s *Service) UpdateType(ctx context.Context, t *dict.Type) error {
	t.Name = strings.TrimSpace(t.Name)
	return s.repo.UpdateType(t)
}

// DeleteType 删除类型（内置不可删）。
func (s *Service) DeleteType(ctx context.Context, id int64) error {
	return s.repo.DeleteType(id)
}

// CreateItem 新增字典项。
func (s *Service) CreateItem(ctx context.Context, it *dict.Item) (*dict.Item, error) {
	it.TypeCode = strings.TrimSpace(it.TypeCode)
	it.Value = strings.TrimSpace(it.Value)
	if it.TypeCode == "" {
		return nil, ErrCodeRequired
	}
	if it.Value == "" {
		return nil, ErrValueRequired
	}
	it.Label = strings.TrimSpace(it.Label)
	if it.Label == "" {
		it.Label = it.Value
	}
	if err := s.repo.CreateItem(it); err != nil {
		return nil, err
	}
	return it, nil
}

// UpdateItem 编辑字典项。
func (s *Service) UpdateItem(ctx context.Context, it *dict.Item) error {
	it.Label = strings.TrimSpace(it.Label)
	return s.repo.UpdateItem(it)
}

// DeleteItem 删除字典项（内置不可删）。
func (s *Service) DeleteItem(ctx context.Context, id int64) error {
	return s.repo.DeleteItem(id)
}
