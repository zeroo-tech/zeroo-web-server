package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/gbconfig"
	"zweb-server/internal/infrastructure/persistence/model"
)

// GBConfigRepository zws_gb_sip_config 的 GORM 实现（单行 id=1）。
type GBConfigRepository struct {
	db *gorm.DB
}

func NewGBConfigRepository(db *gorm.DB) *GBConfigRepository { return &GBConfigRepository{db: db} }

func (r *GBConfigRepository) Get() (*gbconfig.Config, error) {
	var m model.GBSIPConfig
	err := r.db.First(&m, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &gbconfig.Config{
		IP:                 m.IP,
		Port:               m.Port,
		Domain:             m.Domain,
		DeviceID:           m.DeviceID,
		Password:           m.Password,
		Alarm:              m.Alarm,
		RequirePreRegister: m.RequirePreRegister,
		Transport:          m.Transport,
		StreamMode:         m.StreamMode,
		AutoMountCatalog:   m.AutoMountCatalog,
		CatalogWithRegion:  m.CatalogWithRegion,
	}, nil
}

func (r *GBConfigRepository) Update(c *gbconfig.Config) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	var existing model.GBSIPConfig
	err := r.db.First(&existing, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.Create(&model.GBSIPConfig{
			ID: 1, IP: c.IP, Port: c.Port, Domain: c.Domain, DeviceID: c.DeviceID,
			Password: c.Password, Alarm: c.Alarm, RequirePreRegister: c.RequirePreRegister,
			Transport: c.Transport, StreamMode: c.StreamMode, AutoMountCatalog: c.AutoMountCatalog,
			CatalogWithRegion: c.CatalogWithRegion,
			UpdateTime:        now,
		}).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.GBSIPConfig{}).Where("id = ?", 1).Updates(map[string]any{
		"ip":                   c.IP,
		"port":                 c.Port,
		"domain":               c.Domain,
		"device_id":            c.DeviceID,
		"password":             c.Password,
		"alarm":                c.Alarm,
		"require_pre_register": c.RequirePreRegister,
		"transport":            c.Transport,
		"stream_mode":          c.StreamMode,
		"auto_mount_catalog":   c.AutoMountCatalog,
		"catalog_with_region":  c.CatalogWithRegion,
		"update_time":          now,
	}).Error
}
