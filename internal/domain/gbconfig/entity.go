// Package gbconfig 国标 SIP 平台配置（切片 G，单行）。
package gbconfig

// Config 平台 SIP 身份配置。
type Config struct {
	IP                 string `json:"ip"`
	Port               int    `json:"port"`
	Domain             string `json:"domain"`
	DeviceID           string `json:"deviceId"`
	Password           string `json:"-"`
	Alarm              bool   `json:"alarm"`
	RequirePreRegister bool   `json:"requirePreRegister"`
	Transport          string `json:"transport"`
	StreamMode         string `json:"streamMode"`
	// AutoMountCatalog 设备上报目录时按区划自动建树并挂载（默认关）。
	AutoMountCatalog bool `json:"autoMountCatalog"`
	// CatalogWithRegion 国标目录中是否包含区划节点（默认关；开启后按 R12 派生 216 节点）。
	CatalogWithRegion bool `json:"catalogWithRegion"`
}

// Repository 配置仓储。
type Repository interface {
	// Get 读取单行配置；不存在返回 (nil, nil)。
	Get() (*Config, error)
	Update(c *Config) error
}
