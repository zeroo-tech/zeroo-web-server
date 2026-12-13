package model

// MapConfig 电子地图配置（zws_map_config，单行 id=1）。
type MapConfig struct {
	ID         int64    `gorm:"column:id;primaryKey" json:"id"`
	CenterLng  *float64 `gorm:"column:center_lng" json:"centerLng"`
	CenterLat  *float64 `gorm:"column:center_lat" json:"centerLat"`
	Zoom       int      `gorm:"column:zoom" json:"zoom"`
	UpdateTime string   `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (MapConfig) TableName() string { return "zws_map_config" }
