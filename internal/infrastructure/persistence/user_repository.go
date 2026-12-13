package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	domainuser "zweb-server/internal/domain/user"
	"zweb-server/internal/infrastructure/persistence/model"
)

const userTimeLayout = "2006-01-02 15:04:05"

// UserRepository zws_user 的 GORM 实现（含角色名/权限联查）。
type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository { return &UserRepository{db: db} }

// userRow 联查载体：用户表 + 角色展示字段。
type userRow struct {
	model.User
	RoleName      string `gorm:"column:role_name"`
	RoleAuthority string `gorm:"column:role_authority"`
}

func userQuery(db *gorm.DB) *gorm.DB {
	return db.Table("zws_user AS u").
		Select("u.*, r.name AS role_name, r.authority AS role_authority").
		Joins("LEFT JOIN zws_role r ON r.id = u.role_id")
}

func toUser(row *userRow) *domainuser.User {
	return &domainuser.User{
		ID: row.ID, Username: row.Username, Nickname: row.Nickname, Enabled: row.Enabled,
		RoleID: row.RoleID, RoleName: row.RoleName, RoleAuthority: row.RoleAuthority,
		LastLogin: row.LastLogin, CreateTime: row.CreateTime,
	}
}

func (r *UserRepository) FindCredentialsByUsername(username string) (*domainuser.Credentials, error) {
	var row userRow
	err := userQuery(r.db).Where("u.username = ?", username).Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &domainuser.Credentials{User: toUser(&row), PasswordHash: row.Password}, nil
}

func (r *UserRepository) GetByUsername(username string) (*domainuser.User, error) {
	var row userRow
	err := userQuery(r.db).Where("u.username = ?", username).Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toUser(&row), nil
}

func (r *UserRepository) GetByID(id int64) (*domainuser.User, error) {
	var row userRow
	err := userQuery(r.db).Where("u.id = ?", id).Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toUser(&row), nil
}

func (r *UserRepository) List(page, count int, filter domainuser.ListFilter) ([]*domainuser.User, int64, error) {
	q := userQuery(r.db)
	if filter.Query != "" {
		like := "%" + filter.Query + "%"
		q = q.Where("(u.username LIKE ? OR u.nickname LIKE ?)", like, like)
	}
	if filter.RoleID > 0 {
		q = q.Where("u.role_id = ?", filter.RoleID)
	}
	switch filter.Status {
	case "enabled":
		q = q.Where("u.enabled = ?", true)
	case "disabled":
		q = q.Where("u.enabled = ?", false)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []userRow
	offset := (page - 1) * count
	if err := q.Order("u.id ASC").Offset(offset).Limit(count).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*domainuser.User, 0, len(rows))
	for i := range rows {
		out = append(out, toUser(&rows[i]))
	}
	return out, total, nil
}

func (r *UserRepository) Create(username, nickname, passwordHash string, roleID int64, enabled bool) (*domainuser.User, error) {
	now := time.Now().Format(userTimeLayout)
	m := &model.User{
		Username: username, Password: passwordHash, RoleID: roleID, Nickname: nickname,
		Enabled: enabled, CreateTime: now, UpdateTime: now,
	}
	if err := r.db.Create(m).Error; err != nil {
		return nil, err
	}
	return r.GetByID(m.ID)
}

func (r *UserRepository) Update(id int64, nickname string, roleID int64, enabled bool) error {
	return r.db.Model(&model.User{}).Where("id = ?", id).Updates(map[string]any{
		"nickname": nickname, "role_id": roleID, "enabled": enabled,
		"update_time": time.Now().Format(userTimeLayout),
	}).Error
}

func (r *UserRepository) UpdatePassword(id int64, passwordHash string) error {
	return r.db.Model(&model.User{}).Where("id = ?", id).Updates(map[string]any{
		"password": passwordHash, "update_time": time.Now().Format(userTimeLayout),
	}).Error
}

func (r *UserRepository) Delete(id int64) error {
	return r.db.Delete(&model.User{}, id).Error
}

func (r *UserRepository) TouchLastLogin(id int64, at string) error {
	return r.db.Model(&model.User{}).Where("id = ?", id).Update("last_login", at).Error
}

func (r *UserRepository) CountByRole(roleID int64) (int64, error) {
	var n int64
	err := r.db.Model(&model.User{}).Where("role_id = ?", roleID).Count(&n).Error
	return n, err
}

func (r *UserRepository) Count() (int64, error) {
	var n int64
	err := r.db.Model(&model.User{}).Count(&n).Error
	return n, err
}
