package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/mapcfg"
	"zweb-server/internal/infrastructure/persistence/model"
)

// MapConfigRepository 电子地图配置仓储（单行 id=1）。
type MapConfigRepository struct {
	db *gorm.DB
}

func NewMapConfigRepository(db *gorm.DB) *MapConfigRepository { return &MapConfigRepository{db: db} }

func (r *MapConfigRepository) Get() (*mapcfg.Config, error) {
	var m model.MapConfig
	err := r.db.First(&m, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &mapcfg.Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &mapcfg.Config{CenterLng: m.CenterLng, CenterLat: m.CenterLat, Zoom: m.Zoom, UpdateTime: m.UpdateTime}, nil
}

func (r *MapConfigRepository) Save(c *mapcfg.Config) error {
	now := time.Now().Format(recordTimeLayout)
	var existing model.MapConfig
	err := r.db.First(&existing, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.Create(&model.MapConfig{
			ID: 1, CenterLng: c.CenterLng, CenterLat: c.CenterLat, Zoom: c.Zoom, UpdateTime: now,
		}).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.MapConfig{}).Where("id = 1").Updates(map[string]any{
		"center_lng": c.CenterLng, "center_lat": c.CenterLat, "zoom": c.Zoom, "update_time": now,
	}).Error
}
