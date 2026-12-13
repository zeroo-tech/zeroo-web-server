package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/role"
	"zweb-server/internal/infrastructure/persistence/model"
)

// RoleRepository zws_role 的 GORM 实现。
type RoleRepository struct {
	db *gorm.DB
}

func NewRoleRepository(db *gorm.DB) *RoleRepository { return &RoleRepository{db: db} }

func roleToDomain(m *model.Role) *role.Role {
	return &role.Role{
		ID: m.ID, Name: m.Name, Authority: m.Authority, Builtin: m.Builtin,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
}

func (r *RoleRepository) List() ([]*role.Role, error) {
	var rows []model.Role
	if err := r.db.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*role.Role, 0, len(rows))
	for i := range rows {
		out = append(out, roleToDomain(&rows[i]))
	}
	return out, nil
}

func (r *RoleRepository) GetByID(id int64) (*role.Role, error) {
	var m model.Role
	err := r.db.First(&m, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return roleToDomain(&m), nil
}

func (r *RoleRepository) GetByName(name string) (*role.Role, error) {
	var m model.Role
	err := r.db.Where("name = ?", name).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return roleToDomain(&m), nil
}

func (r *RoleRepository) Create(row *role.Role) error {
	now := time.Now().Format(userTimeLayout)
	m := &model.Role{
		Name: row.Name, Authority: row.Authority, Builtin: row.Builtin,
		CreateTime: now, UpdateTime: now,
	}
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	row.ID = m.ID
	row.CreateTime, row.UpdateTime = now, now
	return nil
}

func (r *RoleRepository) Update(row *role.Role) error {
	now := time.Now().Format(userTimeLayout)
	if err := r.db.Model(&model.Role{}).Where("id = ?", row.ID).Updates(map[string]any{
		"name": row.Name, "authority": row.Authority, "update_time": now,
	}).Error; err != nil {
		return err
	}
	row.UpdateTime = now
	return nil
}

func (r *RoleRepository) Delete(id int64) error {
	return r.db.Delete(&model.Role{}, id).Error
}
