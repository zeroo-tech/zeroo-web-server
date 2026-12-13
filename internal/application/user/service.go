// Package user 用户管理应用服务（切片 G）。
// application 只依赖 domain；密码哈希由 domain/user 提供。
package user

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	domainrole "zweb-server/internal/domain/role"
	domainuser "zweb-server/internal/domain/user"
)

const (
	// BuiltinAdminID 内置管理员用户 id（不可删除/禁用；角色固定为内置管理员）。
	BuiltinAdminID = int64(1)
	minPasswordLen = 6
)

var (
	ErrUsernameInvalid  = errors.New("用户名需为 3-32 位字母、数字或 . _ -")
	ErrPasswordTooShort = errors.New("密码至少 6 位")
	ErrUsernameExists   = errors.New("用户名已存在")
	ErrNotFound         = errors.New("用户不存在")
	ErrRoleNotFound     = errors.New("角色不存在")
	ErrNicknameTooLong  = errors.New("昵称不能超过 64 个字符")
	ErrSelfDelete       = errors.New("不能删除当前登录用户")
	ErrSelfDisable      = errors.New("不能禁用当前登录用户")
	ErrBuiltinProtect   = errors.New("内置管理员不可删除、禁用或变更角色")
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

// Service 用户应用服务。
type Service struct {
	users domainuser.Repository
	roles domainrole.Repository
}

func NewService(users domainuser.Repository, roles domainrole.Repository) *Service {
	return &Service{users: users, roles: roles}
}

// List 用户分页列表。
func (s *Service) List(page, count int, filter domainuser.ListFilter) ([]*domainuser.User, int64, error) {
	if page <= 0 {
		page = 1
	}
	if count <= 0 || count > 200 {
		count = 15
	}
	filter.Query = strings.TrimSpace(filter.Query)
	return s.users.List(page, count, filter)
}

// CreateInput 新建用户入参。
type CreateInput struct {
	Username string
	Password string
	Nickname string
	RoleID   int64
	Enabled  bool
}

// Create 新建用户。
func (s *Service) Create(in CreateInput) (*domainuser.User, error) {
	username := strings.TrimSpace(in.Username)
	if !usernamePattern.MatchString(username) {
		return nil, ErrUsernameInvalid
	}
	if len(in.Password) < minPasswordLen {
		return nil, ErrPasswordTooShort
	}
	nickname := strings.TrimSpace(in.Nickname)
	if utf8.RuneCountInString(nickname) > 64 {
		return nil, ErrNicknameTooLong
	}
	if err := s.ensureRole(in.RoleID); err != nil {
		return nil, err
	}
	existing, err := s.users.GetByUsername(username)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrUsernameExists
	}
	hash, err := domainuser.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	return s.users.Create(username, nickname, hash, in.RoleID, in.Enabled)
}

// Update 修改昵称 / 角色 / 启用状态。
func (s *Service) Update(id int64, nickname string, roleID int64, enabled bool, actorID int64) (*domainuser.User, error) {
	target, err := s.users.GetByID(id)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, ErrNotFound
	}
	nickname = strings.TrimSpace(nickname)
	if utf8.RuneCountInString(nickname) > 64 {
		return nil, ErrNicknameTooLong
	}
	if err := s.ensureRole(roleID); err != nil {
		return nil, err
	}
	if id == BuiltinAdminID {
		if roleID != domainrole.AdminRoleID || !enabled {
			return nil, ErrBuiltinProtect
		}
	}
	if id == actorID && !enabled {
		return nil, ErrSelfDisable
	}
	if err := s.users.Update(id, nickname, roleID, enabled); err != nil {
		return nil, err
	}
	return s.users.GetByID(id)
}

// ResetPassword 管理员重置密码。
func (s *Service) ResetPassword(id int64, password string) error {
	if len(password) < minPasswordLen {
		return ErrPasswordTooShort
	}
	target, err := s.users.GetByID(id)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrNotFound
	}
	hash, err := domainuser.HashPassword(password)
	if err != nil {
		return err
	}
	return s.users.UpdatePassword(id, hash)
}

// Delete 删除用户。
func (s *Service) Delete(id int64, actorID int64) error {
	if id == actorID {
		return ErrSelfDelete
	}
	if id == BuiltinAdminID {
		return ErrBuiltinProtect
	}
	target, err := s.users.GetByID(id)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrNotFound
	}
	return s.users.Delete(id)
}

func (s *Service) ensureRole(roleID int64) error {
	if roleID <= 0 {
		return ErrRoleNotFound
	}
	row, err := s.roles.GetByID(roleID)
	if err != nil {
		return err
	}
	if row == nil {
		return ErrRoleNotFound
	}
	return nil
}
