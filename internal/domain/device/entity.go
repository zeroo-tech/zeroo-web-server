// Package device 设备领域：物理设备、接入绑定，以及协议能力定义。
package device

// Protocol 接入协议。
const (
	ProtocolGB28181 = "gb28181"
	ProtocolONVIF   = "onvif"
	// ProtocolPlugin 私有协议插件接入（H 切片，受 plugaccess 编译开关门控）。
	ProtocolPlugin = "plugin"
)

// AccessMode 接入模式。
const (
	ModePassive = "passive" // 设备主动注册/推流（国标）
	ModeActive  = "active"  // 平台主动连接（ONVIF）
)

// 内置设备类型（字典 device_type 的值；用于存储来源默认值等系统判定）。
// 其余设备类型为字典数据，业务代码按需引用值，不在此穷举。
const (
	TypeNVR = "nvr" // 硬盘录像机（自带本地存储）
)

// 存储来源（zws_device.storage_kind）：决定回放录像时走哪条链路。
//   - cloud：平台云端录像（ZCS）——非 NVR 设备默认；NVR 加入云端录制后也切换为 cloud。
//   - device：设备本地存储（NVR 硬盘等），回放走设备接入协议（GB/ONVIF 设备侧）。
//
// 客户端（zplayer）不感知该字段，只认通道+时间，由服务端按通道反查。
const (
	StorageCloud  = "cloud"  // 云端存储（ZCS）
	StorageDevice = "device" // 设备本地存储
)

// 设备注册状态。
const (
	StatusOn  = "ON"
	StatusOff = "OFF"
)

// Device 物理设备（稳定信息）。
type Device struct {
	ID           int64  `json:"id"`
	InternalCode string `json:"internalCode"`
	GBCode       string `json:"gbCode"`
	Name         string `json:"name"`
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
	Firmware     string `json:"firmware"`
	SerialNumber string `json:"serialNumber"`
	DeviceType   string `json:"deviceType"`
	// StorageKind 存储来源：cloud 云端（ZCS）/ device 设备本地（NVR）。回放按此反查链路。
	StorageKind string `json:"storageKind"`
	Online      bool   `json:"online"`
	Enabled     bool   `json:"enabled"`
	Status      string `json:"status"`
	CreateTime  string `json:"createTime"`
	UpdateTime  string `json:"updateTime"`
}

// Binding 设备接入绑定（1:1）。
type Binding struct {
	ID         int64  `json:"id"`
	DeviceID   int64  `json:"deviceId"`
	Protocol   string `json:"protocol"`
	Mode       string `json:"mode"`
	ExternalID string `json:"externalId"`
	Endpoint   string `json:"endpoint"`
	// PluginInstanceID 插件实例ID（protocol=plugin 时关联 zws_plugin.instance_id）。
	PluginInstanceID string `json:"pluginInstanceId"`
	// ConfigJSON 协议凭据/参数（JSON 字符串）。对外不直接暴露明文，由服务层按需脱敏。
	ConfigJSON string `json:"-"`
	Status     string `json:"status"`
	LastSeen   int64  `json:"lastSeen"`
}

// DeviceExt 设备扩展（易变）。
type DeviceExt struct {
	Longitude   *float64 `json:"longitude"`
	Latitude    *float64 `json:"latitude"`
	Address     string   `json:"address"`
	GeoCoordSys string   `json:"geoCoordSys"`
	Remark      string   `json:"remark"`
	Tags        string   `json:"tags"`
}

// Summary 设备列表项。
type Summary struct {
	Device       *Device  `json:"device"`
	Binding      *Binding `json:"binding"`
	ChannelCount int      `json:"channelCount"`
}

// Detail 设备详情。
type Detail struct {
	Device  *Device    `json:"device"`
	Ext     *DeviceExt `json:"ext"`
	Binding *Binding   `json:"binding"`
}

// Patch 设备可编辑字段（nil 表示不改）。
type Patch struct {
	Name         *string  `json:"name"`
	Manufacturer *string  `json:"manufacturer"`
	Model        *string  `json:"model"`
	Firmware     *string  `json:"firmware"`
	SerialNumber *string  `json:"serialNumber"`
	DeviceType   *string  `json:"deviceType"`
	StorageKind  *string  `json:"storageKind"`
	Enabled      *bool    `json:"enabled"`
	Longitude    *float64 `json:"longitude"`
	Latitude     *float64 `json:"latitude"`
	Address      *string  `json:"address"`
	GeoCoordSys  *string  `json:"geoCoordSys"`
	Remark       *string  `json:"remark"`
	Tags         *string  `json:"tags"`
}

// Location 设备地图定位项（电子地图用：设备 + 经纬度 + 概览）。
type Location struct {
	DeviceID     int64   `json:"deviceId"`
	Name         string  `json:"name"`
	GBCode       string  `json:"gbCode"`
	DeviceType   string  `json:"deviceType"`
	Online       bool    `json:"online"`
	Longitude    float64 `json:"longitude"`
	Latitude     float64 `json:"latitude"`
	Address      string  `json:"address"`
	ChannelCount int     `json:"channelCount"`
}

// Repository 设备仓储（application 只依赖此接口）。
type Repository interface {
	CreateDevice(d *Device) error
	UpdateDevice(d *Device) error
	GetDevice(id int64) (*Device, error)
	GetDeviceByGBCode(gbCode string) (*Device, error)
	GetDeviceByInternalCode(code string) (*Device, error)
	// ListDevices 分页设备列表；protocol/status/deviceType 为空表示不过滤（status: online|offline）。
	ListDevices(page, count int, query, protocol, status, deviceType string) ([]*Summary, int64, error)
	SetOnline(id int64, online bool, status string) error
	// SetStorageKind 仅更新存储来源（录制开启切云端等场景）。
	SetStorageKind(id int64, kind string) error
	DeleteDevice(id int64) error

	UpsertBinding(b *Binding) error
	GetBindingByDevice(deviceID int64) (*Binding, error)
	GetBindingByExternal(protocol, externalID string) (*Binding, error)
	TouchLastSeen(deviceID int64, ts int64) error
	// SetBindingState 更新接入绑定的地址/状态/最近心跳（注册/离线时用）。
	SetBindingState(deviceID int64, endpoint, status string, lastSeen int64) error
	// MarkStaleOffline 将某协议下 online=1 但 last_seen 早于 cutoffMs 的设备置为离线，
	// 返回受影响行数（离线巡检用，纯 DB 判定，不依赖 Redis）。
	MarkStaleOffline(protocol string, cutoffMs int64) (int64, error)
	// ListEnabledByProtocol 某协议下启用中的设备（主动接入轮询/工作协程拉起用）。
	ListEnabledByProtocol(protocol string) ([]*Device, error)

	GetDeviceExt(deviceID int64) (*DeviceExt, error)
	UpsertDeviceExt(deviceID int64, ext *DeviceExt) error

	// CountChannels 某设备通道数（列表展示用）。
	CountChannels(deviceID int64) (int, error)

	// ListLocations 返回有经纬度的设备（电子地图打点用）。
	ListLocations() ([]*Location, error)
	// GBCodeInUse 20 位国标编码是否已被占用（平台 / 分组 / 设备 / 通道 / 区划映射统一查重）。
	GBCodeInUse(code string) (bool, error)
}
