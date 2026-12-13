package auth

import (
	"context"
	"errors"
	"time"

	domainrole "zweb-server/internal/domain/role"
	"zweb-server/internal/domain/user"
)

var (
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	ErrUserDisabled       = errors.New("账号已被禁用")
	ErrUserNotFound       = errors.New("用户不存在")
)

// TokenIssuer 由 infrastructure 层实现（JWT）。application 只依赖此抽象。
type TokenIssuer interface {
	Issue(claims map[string]any, expireAt time.Time) (string, error)
}

// Clock 便于测试注入；默认 time.Now。
type Clock func() string

const timeLayout = "2006-01-02 15:04:05"

// Service 认证应用服务。
type Service struct {
	users  user.Repository
	issuer TokenIssuer
	expire time.Duration
	now    func() time.Time
}

func NewService(users user.Repository, issuer TokenIssuer, expire time.Duration) *Service {
	if expire <= 0 {
		expire = 24 * time.Hour
	}
	return &Service{users: users, issuer: issuer, expire: expire, now: time.Now}
}

// UserView 登录/资料返回的用户视图（附带菜单权限码）。
type UserView struct {
	*user.User
	Perms []string `json:"perms"`
}

func newUserView(u *user.User) *UserView {
	if u == nil {
		return nil
	}
	return &UserView{User: u, Perms: domainrole.ParseAuthority(u.RoleID, u.RoleAuthority)}
}

// LoginResult 登录成功返回。
type LoginResult struct {
	Token    string    `json:"token"`
	ExpireAt int64     `json:"expireAt"`
	User     *UserView `json:"user"`
}

// Login 校验账号密码并签发 token。
func (s *Service) Login(ctx context.Context, username, password string) (*LoginResult, error) {
	cred, err := s.users.FindCredentialsByUsername(username)
	if err != nil {
		return nil, err
	}
	if cred == nil {
		return nil, ErrInvalidCredentials
	}
	if !user.VerifyPassword(cred.PasswordHash, password) {
		return nil, ErrInvalidCredentials
	}
	if !cred.User.Enabled {
		return nil, ErrUserDisabled
	}

	expireAt := s.now().Add(s.expire)
	claims := map[string]any{
		"uid":      cred.User.ID,
		"username": cred.User.Username,
	}
	token, err := s.issuer.Issue(claims, expireAt)
	if err != nil {
		return nil, err
	}

	// 最后登录时间回写（失败不影响登录结果）。
	_ = s.users.TouchLastLogin(cred.User.ID, s.now().Format(timeLayout))

	return &LoginResult{Token: token, ExpireAt: expireAt.Unix(), User: newUserView(cred.User)}, nil
}

// Profile 返回当前登录用户的资料与权限码。
func (s *Service) Profile(ctx context.Context, uid int64) (*UserView, error) {
	u, err := s.users.GetByID(uid)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, ErrUserNotFound
	}
	return newUserView(u), nil
}
