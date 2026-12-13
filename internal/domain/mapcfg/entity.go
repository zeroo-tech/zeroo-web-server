// Package mapcfg 电子地图配置领域（G 切片）：默认中心点 + 缩放。单行（id=1）。
package mapcfg

// Config 电子地图配置。CenterLng/CenterLat 为高德底图显示坐标（GCJ02），可空=未配置。
type Config struct {
	CenterLng  *float64 `json:"centerLng"`
	CenterLat  *float64 `json:"centerLat"`
	Zoom       int      `json:"zoom"`
	UpdateTime string   `json:"updateTime"`
}

// Repository 地图配置仓储（单行）。
type Repository interface {
	Get() (*Config, error)
	Save(c *Config) error
}
