package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/accesstoken"
	"zweb-server/internal/infrastructure/persistence/model"
)

// AccessTokenRepository zws_access_token 的 GORM 实现。
type AccessTokenRepository struct {
	db *gorm.DB
}

func NewAccessTokenRepository(db *gorm.DB) *AccessTokenRepository {
	return &AccessTokenRepository{db: db}
}

func tokenToDomain(m *model.AccessToken) *accesstoken.AccessToken {
	return &accesstoken.AccessToken{
		ID: m.ID, Name: m.Name, Token: m.Token, Enabled: m.Enabled, Remark: m.Remark,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
}

func (r *AccessTokenRepository) List(page, count int) ([]*accesstoken.AccessToken, int64, error) {
	var total int64
	if err := r.db.Model(&model.AccessToken{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.AccessToken
	offset := (page - 1) * count
	if err := r.db.Order("id ASC").Offset(offset).Limit(count).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*accesstoken.AccessToken, 0, len(rows))
	for i := range rows {
		out = append(out, tokenToDomain(&rows[i]))
	}
	return out, total, nil
}

func (r *AccessTokenRepository) GetByID(id int64) (*accesstoken.AccessToken, error) {
	var m model.AccessToken
	err := r.db.First(&m, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return tokenToDomain(&m), nil
}

func (r *AccessTokenRepository) GetByToken(token string) (*accesstoken.AccessToken, error) {
	var m model.AccessToken
	err := r.db.Where("token = ?", token).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return tokenToDomain(&m), nil
}

func (r *AccessTokenRepository) Create(row *accesstoken.AccessToken) error {
	now := time.Now().Format(userTimeLayout)
	m := &model.AccessToken{
		Name: row.Name, Token: row.Token, Enabled: row.Enabled, Remark: row.Remark,
		CreateTime: now, UpdateTime: now,
	}
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	row.ID, row.CreateTime, row.UpdateTime = m.ID, now, now
	return nil
}

func (r *AccessTokenRepository) Update(row *accesstoken.AccessToken) error {
	now := time.Now().Format(userTimeLayout)
	if err := r.db.Model(&model.AccessToken{}).Where("id = ?", row.ID).Updates(map[string]any{
		"name": row.Name, "token": row.Token, "enabled": row.Enabled, "remark": row.Remark,
		"update_time": now,
	}).Error; err != nil {
		return err
	}
	row.UpdateTime = now
	return nil
}

func (r *AccessTokenRepository) Delete(id int64) error {
	return r.db.Delete(&model.AccessToken{}, id).Error
}
