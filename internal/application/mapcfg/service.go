// Package mapcfg 电子地图配置应用服务：读取/保存默认中心点。
// application 只依赖 domain/mapcfg。
package mapcfg

import (
	"errors"

	domaincfg "zweb-server/internal/domain/mapcfg"
)

var (
	ErrCenterRequired = errors.New("请提供中心点经纬度")
	ErrCenterOutOfRang = errors.New("中心点经纬度超出范围")
)

// SaveInput 保存默认中心点入参。
type SaveInput struct {
	CenterLng *float64 `json:"centerLng"`
	CenterLat *float64 `json:"centerLat"`
	Zoom      int      `json:"zoom"`
}

// Service 地图配置应用服务。
type Service struct {
	repo domaincfg.Repository
}

func NewService(repo domaincfg.Repository) *Service { return &Service{repo: repo} }

// Get 读取配置（未配置时返回空，中心点为 nil）。
func (s *Service) Get() (*domaincfg.Config, error) {
	return s.repo.Get()
}

// Save 保存默认中心点与缩放。
func (s *Service) Save(in SaveInput) (*domaincfg.Config, error) {
	if in.CenterLng == nil || in.CenterLat == nil {
		return nil, ErrCenterRequired
	}
	if *in.CenterLng < -180 || *in.CenterLng > 180 || *in.CenterLat < -90 || *in.CenterLat > 90 {
		return nil, ErrCenterOutOfRang
	}
	zoom := in.Zoom
	if zoom < 1 || zoom > 20 {
		zoom = 12
	}
	if err := s.repo.Save(&domaincfg.Config{CenterLng: in.CenterLng, CenterLat: in.CenterLat, Zoom: zoom}); err != nil {
		return nil, err
	}
	return s.repo.Get()
}
