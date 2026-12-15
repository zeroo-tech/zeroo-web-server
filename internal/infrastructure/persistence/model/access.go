package model

// ---------------------------------------------------------------------------
// A. 物模型与接入：设备 / 接入绑定 / 通道 / 扩展 / 码流
// 表结构唯一权威：sql/init_zws_mysql.sql；本文件仅 GORM 映射。
// ---------------------------------------------------------------------------

// Device 设备（zws_device）。
type Device struct {
	ID           int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	InternalCode string  `gorm:"column:internal_code;size:32;uniqueIndex:uk_device_internal_code" json:"internalCode"`
	GBCode       *string `gorm:"column:gb_code;size:20" json:"gbCode"`
	Name         string  `gorm:"column:name;size:255" json:"name"`
	Manufacturer string  `gorm:"column:manufacturer;size:255" json:"manufacturer"`
	Model        string  `gorm:"column:model;size:255" json:"model"`
	Firmware     string  `gorm:"column:firmware;size:255" json:"firmware"`
	SerialNumber string  `gorm:"column:serial_number;size:255" json:"serialNumber"`
	DeviceType   string  `gorm:"column:device_type;size:64" json:"deviceType"`
	StorageKind  string  `gorm:"column:storage_kind;size:16" json:"storageKind"`
	Online       bool    `gorm:"column:online" json:"online"`
	Enabled      bool    `gorm:"column:enabled" json:"enabled"`
	Status       string  `gorm:"column:status;size:32" json:"status"`
	CreateTime   string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime   string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Device) TableName() string { return "zws_device" }

// AccessBinding 设备接入绑定（zws_access_binding，1:1 设备）。
type AccessBinding struct {
	ID         int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID   int64   `gorm:"column:device_id;uniqueIndex:uk_binding_device" json:"deviceId"`
	Protocol   string  `gorm:"column:protocol;size:16" json:"protocol"`
	Mode       string  `gorm:"column:mode;size:16" json:"mode"`
	ExternalID string  `gorm:"column:external_id;size:255" json:"externalId"`
	Endpoint   *string `gorm:"column:endpoint;size:255" json:"endpoint"`
	// PluginInstanceID 插件实例ID（protocol=plugin 时关联 zws_plugin.instance_id，约定最长 32）。
	PluginInstanceID string  `gorm:"column:plugin_instance_id;size:32;index:idx_binding_plugin" json:"pluginInstanceId"`
	ConfigJSON       *string `gorm:"column:config_json" json:"-"`
	Status           string  `gorm:"column:status;size:32" json:"status"`
	LastSeen         int64   `gorm:"column:last_seen" json:"lastSeen"`
	CreateTime       string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime       string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (AccessBinding) TableName() string { return "zws_access_binding" }

// Channel 通道（zws_channel）。
type Channel struct {
	ID           int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID     int64   `gorm:"column:device_id;index:idx_channel_device" json:"deviceId"`
	InternalCode string  `gorm:"column:internal_code;size:32;uniqueIndex:uk_channel_internal_code" json:"internalCode"`
	GBCode       *string `gorm:"column:gb_code;size:20" json:"gbCode"`
	// (device_id, external_key) 由 DDL 函数唯一索引 uk_channel_device_ext 约束（空串按 NULLIF 处理）
	ExternalKey string `gorm:"column:external_key;size:255" json:"externalKey"`
	Kind        string `gorm:"column:kind;size:32" json:"kind"`
	ChannelType string `gorm:"column:channel_type;size:32" json:"channelType"`
	Name        string `gorm:"column:name;size:255" json:"name"`
	Online      bool   `gorm:"column:online" json:"online"`
	Status      string `gorm:"column:status;size:32" json:"status"`
	CreateTime  string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime  string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Channel) TableName() string { return "zws_channel" }

// DeviceExt 设备扩展（zws_device_ext）。
type DeviceExt struct {
	ID          int64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID    int64    `gorm:"column:device_id;uniqueIndex:uk_device_ext_device" json:"deviceId"`
	Longitude   *float64 `gorm:"column:longitude" json:"longitude"`
	Latitude    *float64 `gorm:"column:latitude" json:"latitude"`
	Address     *string  `gorm:"column:address;size:255" json:"address"`
	GeoCoordSys *string  `gorm:"column:geo_coord_sys;size:50" json:"geoCoordSys"`
	Remark      *string  `gorm:"column:remark;size:255" json:"remark"`
	Tags        *string  `gorm:"column:tags;size:255" json:"tags"`
	ExtraJSON   *string  `gorm:"column:extra_json" json:"-"`
	CreateTime  string   `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime  string   `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (DeviceExt) TableName() string { return "zws_device_ext" }

// ChannelExt 通道扩展（zws_channel_ext）。
type ChannelExt struct {
	ID        int64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	ChannelID int64    `gorm:"column:channel_id;uniqueIndex:uk_channel_ext_channel" json:"channelId"`
	Longitude *float64 `gorm:"column:longitude;index:idx_channel_ext_geo" json:"longitude"`
	Latitude  *float64 `gorm:"column:latitude;index:idx_channel_ext_geo" json:"latitude"`
	MapLevel  int      `gorm:"column:map_level" json:"mapLevel"`
	PTZType   int      `gorm:"column:ptz_type" json:"ptzType"`
	Direction int      `gorm:"column:direction" json:"direction"`
	HasAudio  bool     `gorm:"column:has_audio" json:"hasAudio"`
	Enabled   bool     `gorm:"column:enabled" json:"enabled"`
	Tags      *string  `gorm:"column:tags;size:255" json:"tags"`
	GBJSON    *string  `gorm:"column:gb_json" json:"-"`
	// GB 目录上报的归一化字段：仅用于自动挂载/级联推导，不参与归属查询。
	CivilCode       string  `gorm:"column:civil_code;size:16" json:"civilCode"`
	GBParentID      string  `gorm:"column:gb_parent_id;size:160" json:"gbParentId"`
	GBBusinessGroup string  `gorm:"column:gb_business_group;size:20" json:"gbBusinessGroup"`
	ExtraJSON       *string `gorm:"column:extra_json" json:"-"`
	CreateTime      string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime      string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (ChannelExt) TableName() string { return "zws_channel_ext" }

// StreamProfile 码流（zws_stream_profile）。
type StreamProfile struct {
	ID           int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	ChannelID    int64   `gorm:"column:channel_id;uniqueIndex:uk_profile_channel_role,priority:1" json:"channelId"`
	Role         string  `gorm:"column:role;size:16;uniqueIndex:uk_profile_channel_role,priority:2" json:"role"`
	Name         string  `gorm:"column:name;size:128" json:"name"`
	SelectorJSON *string `gorm:"column:selector_json" json:"-"`
	Codec        *string `gorm:"column:codec;size:64" json:"codec"`
	Resolution   *string `gorm:"column:resolution;size:64" json:"resolution"`
	IsDefault    bool    `gorm:"column:is_default" json:"isDefault"`
	CreateTime   string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime   string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (StreamProfile) TableName() string { return "zws_stream_profile" }

// ProtocolOperation 协议能力矩阵（zws_protocol_operation，静态）。
type ProtocolOperation struct {
	Protocol   string `gorm:"column:protocol;size:16;primaryKey" json:"protocol"`
	Operation  string `gorm:"column:operation;size:64;primaryKey" json:"operation"`
	Label      string `gorm:"column:label;size:64" json:"label"`
	Enabled    bool   `gorm:"column:enabled" json:"enabled"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (ProtocolOperation) TableName() string { return "zws_protocol_operation" }

// Capability 通道实例能力（zws_capability，三态）。
type Capability struct {
	ID         int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	ChannelID  int64   `gorm:"column:channel_id;uniqueIndex:uk_cap_channel_op,priority:1" json:"channelId"`
	Operation  string  `gorm:"column:operation;size:64;uniqueIndex:uk_cap_channel_op,priority:2" json:"operation"`
	Supported  bool    `gorm:"column:supported" json:"supported"`
	Configured bool    `gorm:"column:configured" json:"configured"`
	Available  bool    `gorm:"column:available" json:"available"`
	ParamsJSON *string `gorm:"column:params_json" json:"-"`
	Source     *string `gorm:"column:source;size:32" json:"source"`
	UpdateTime string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Capability) TableName() string { return "zws_capability" }

// GBSIPConfig 国标 SIP 配置（zws_gb_sip_config，单行 id=1）。
type GBSIPConfig struct {
	ID                 int64  `gorm:"column:id;primaryKey" json:"id"`
	IP                 string `gorm:"column:ip;size:64" json:"ip"`
	Port               int    `gorm:"column:port" json:"port"`
	Domain             string `gorm:"column:domain;size:32" json:"domain"`
	DeviceID           string `gorm:"column:device_id;size:32" json:"deviceId"`
	Password           string `gorm:"column:password;size:64" json:"-"`
	Alarm              bool   `gorm:"column:alarm" json:"alarm"`
	RequirePreRegister bool   `gorm:"column:require_pre_register" json:"requirePreRegister"`
	Transport          string `gorm:"column:transport;size:16" json:"transport"`
	StreamMode         string `gorm:"column:stream_mode;size:16" json:"streamMode"`
	AutoMountCatalog   bool   `gorm:"column:auto_mount_catalog" json:"autoMountCatalog"`
	CatalogWithRegion  bool   `gorm:"column:catalog_with_region" json:"catalogWithRegion"`
	CreateTime         string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime         string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (GBSIPConfig) TableName() string { return "zws_gb_sip_config" }

// GBCodeSeq 国标编码序号分配（zws_gb_code_seq，按 prefix 原子取号）。
type GBCodeSeq struct {
	Prefix     string `gorm:"column:prefix;size:14;primaryKey" json:"prefix"`
	NextSeq    int64  `gorm:"column:next_seq" json:"nextSeq"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (GBCodeSeq) TableName() string { return "zws_gb_code_seq" }
