// Package role 角色管理应用服务（切片 G）。
// application 只依赖 domain。
package role

import (
	"errors"
	"strings"
	"unicode/utf8"

	domainrole "zweb-server/internal/domain/role"
	domainuser "zweb-server/internal/domain/user"
)

var (
	ErrNameRequired = errors.New("角色名称不能为空")
	ErrNameTooLong  = errors.New("角色名称不能超过 50 个字符")
	ErrNameExists   = errors.New("角色名称已存在")
	ErrNotFound     = errors.New("角色不存在")
	ErrBuiltin      = errors.New("内置管理员角色不可删除")
	ErrInUse        = errors.New("该角色仍有用户，请先调整用户角色")
)

// Service 角色应用服务。
type Service struct {
	repo  domainrole.Repository
	users domainuser.Repository
}

func NewService(repo domainrole.Repository, users domainuser.Repository) *Service {
	return &Service{repo: repo, users: users}
}

// MenuOptions 可勾选的一级菜单定义。
func (s *Service) MenuOptions() []domainrole.MenuDef { return domainrole.MenuDefs }

// List 角色列表（含菜单码与用户数）。
func (s *Service) List() ([]*domainrole.Role, error) {
	list, err := s.repo.List()
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		r.Menus = r.Codes()
		if n, err := s.users.CountByRole(r.ID); err == nil {
			r.UserCount = n
		}
	}
	return list, nil
}

// Create 新建角色。
func (s *Service) Create(name string, codes []string) (*domainrole.Role, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(name) > 50 {
		return nil, ErrNameTooLong
	}
	authority, err := domainrole.EncodeCodes(codes)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.GetByName(name)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrNameExists
	}
	row := &domainrole.Role{Name: name, Authority: authority}
	if err := s.repo.Create(row); err != nil {
		return nil, err
	}
	row.Menus = row.Codes()
	return row, nil
}

// Update 修改角色名称与菜单权限（内置角色权限固定）。
func (s *Service) Update(id int64, name string, codes []string) (*domainrole.Role, error) {
	row, err := s.repo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNotFound
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(name) > 50 {
		return nil, ErrNameTooLong
	}
	if other, err := s.repo.GetByName(name); err != nil {
		return nil, err
	} else if other != nil && other.ID != id {
		return nil, ErrNameExists
	}
	row.Name = name
	if !row.Builtin {
		authority, err := domainrole.EncodeCodes(codes)
		if err != nil {
			return nil, err
		}
		row.Authority = authority
	}
	if err := s.repo.Update(row); err != nil {
		return nil, err
	}
	row.Menus = row.Codes()
	return row, nil
}

// Delete 删除角色（内置不可删；仍有用户引用时阻断）。
func (s *Service) Delete(id int64) error {
	row, err := s.repo.GetByID(id)
	if err != nil {
		return err
	}
	if row == nil {
		return ErrNotFound
	}
	if row.Builtin {
		return ErrBuiltin
	}
	n, err := s.users.CountByRole(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrInUse
	}
	return s.repo.Delete(id)
}
