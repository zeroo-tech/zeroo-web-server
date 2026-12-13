package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/infra"
	"zweb-server/internal/infrastructure/persistence/model"
)

const infraTimeLayout = "2006-01-02 15:04:05"

// InfraRepository 基础设施配置（对象存储 / MQTT）的 GORM 实现（单行 id=1）。
type InfraRepository struct {
	db *gorm.DB
}

func NewInfraRepository(db *gorm.DB) *InfraRepository { return &InfraRepository{db: db} }

// ===== 对象存储 =====

func (r *InfraRepository) GetObjectStore() (*infra.ObjectStoreConfig, error) {
	var m model.ObjectStoreConfig
	err := r.db.First(&m, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &infra.ObjectStoreConfig{
		ID: m.ID, Enabled: m.Enabled,
		Endpoint: m.Endpoint, Bucket: m.Bucket,
		AccessKey: m.AccessKey, SecretKey: m.SecretKey,
		UseSSL: m.UseSSL, PublicBase: m.PublicBase,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}, nil
}

func (r *InfraRepository) SaveObjectStore(c *infra.ObjectStoreConfig) error {
	now := time.Now().Format(infraTimeLayout)
	var existing model.ObjectStoreConfig
	err := r.db.First(&existing, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.Create(&model.ObjectStoreConfig{
			ID: 1, Enabled: c.Enabled,
			Endpoint: c.Endpoint, Bucket: c.Bucket,
			AccessKey: c.AccessKey, SecretKey: c.SecretKey,
			UseSSL: c.UseSSL, PublicBase: c.PublicBase,
			CreateTime: now, UpdateTime: now,
		}).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.ObjectStoreConfig{}).Where("id = ?", 1).Updates(map[string]any{
		"enabled":     c.Enabled,
		"endpoint":    c.Endpoint,
		"bucket":      c.Bucket,
		"access_key":  c.AccessKey,
		"secret_key":  c.SecretKey,
		"use_ssl":     c.UseSSL,
		"public_base": c.PublicBase,
		"update_time": now,
	}).Error
}

// ===== MQTT =====

func (r *InfraRepository) GetMQTT() (*infra.MQTTConfig, error) {
	var m model.MQTTConfig
	err := r.db.First(&m, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &infra.MQTTConfig{
		ID: m.ID, Enabled: m.Enabled, Broker: m.Broker,
		Username: m.Username, Password: m.Password,
		TopicPrefix: m.TopicPrefix,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}, nil
}

func (r *InfraRepository) SaveMQTT(c *infra.MQTTConfig) error {
	now := time.Now().Format(infraTimeLayout)
	var existing model.MQTTConfig
	err := r.db.First(&existing, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.Create(&model.MQTTConfig{
			ID: 1, Enabled: c.Enabled, Broker: c.Broker,
			Username: c.Username, Password: c.Password,
			TopicPrefix: c.TopicPrefix,
			CreateTime: now, UpdateTime: now,
		}).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.MQTTConfig{}).Where("id = ?", 1).Updates(map[string]any{
		"enabled":      c.Enabled,
		"broker":       c.Broker,
		"username":     c.Username,
		"password":     c.Password,
		"topic_prefix": c.TopicPrefix,
		"update_time":  now,
	}).Error
}
