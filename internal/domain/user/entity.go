package user

import "golang.org/x/crypto/bcrypt"

// User 领域实体（不含密码哈希等内部细节以外的东西，保持纯）。
// 密码仅在仓储层内部使用，不向上暴露。
type User struct {
	ID         int64  `json:"id"`
	Username   string `json:"username"`
	Nickname   string `json:"nickname"`
	Enabled    bool   `json:"enabled"`
	RoleID     int64  `json:"roleId"`
	RoleName   string `json:"roleName"`
	// RoleAuthority 角色原始权限串（'*' 或 JSON 数组），不直接出参；登录/资料接口转成 perms。
	RoleAuthority string `json:"-"`
	LastLogin     string `json:"lastLogin"`
	CreateTime    string `json:"createTime"`
}

// Credentials 仓储层返回的登录凭据（含哈希，仅供认证服务校验）。
type Credentials struct {
	User         *User
	PasswordHash string
}

// VerifyPassword 校验明文密码与 bcrypt 哈希是否匹配（领域内纯逻辑，供应用层复用）。
func VerifyPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// HashPassword 生成 bcrypt 哈希（cost=10）。
func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ListFilter 用户列表筛选条件。
type ListFilter struct {
	Query  string // 用户名 / 昵称模糊
	RoleID int64  // 0 = 不限
	Status string // "" 不限 / enabled / disabled
}

// Repository 用户仓储接口（application 层只依赖此接口）。
type Repository interface {
	// FindCredentialsByUsername 按登录名取用户与密码哈希；不存在返回 (nil, nil)。
	FindCredentialsByUsername(username string) (*Credentials, error)
	// TouchLastLogin 更新最后登录时间。
	TouchLastLogin(id int64, at string) error
	// Count 返回用户总数（用于首次启动自检/种子）。
	Count() (int64, error)

	// GetByID 取用户（含角色名/权限串）；不存在返回 (nil, nil)。
	GetByID(id int64) (*User, error)
	// GetByUsername 按登录名取用户；不存在返回 (nil, nil)。
	GetByUsername(username string) (*User, error)
	// List 分页列表（含角色名）。
	List(page, count int, filter ListFilter) ([]*User, int64, error)
	// Create 新建用户（passwordHash 为 bcrypt 哈希）。
	Create(username, nickname, passwordHash string, roleID int64, enabled bool) (*User, error)
	// Update 更新昵称/角色/启用。
	Update(id int64, nickname string, roleID int64, enabled bool) error
	// UpdatePassword 更新密码哈希。
	UpdatePassword(id int64, passwordHash string) error
	// Delete 删除用户。
	Delete(id int64) error
	// CountByRole 统计角色下的用户数（角色删除前校验）。
	CountByRole(roleID int64) (int64, error)
}
