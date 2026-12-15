// Package channel 通道领域：通道、扩展、码流、能力（三态）。
package channel

// Kind 通道类型。
const (
	KindVideoSensor   = "video_sensor"
	KindAudioInput    = "audio_input"
	KindAlarmInput    = "alarm_input"
	KindMetadataPoint = "metadata_source"
)

// Role 码流角色。
const (
	RoleMain  = "main"
	RoleSub   = "sub"
	RoleThird = "third"
)

// 通道状态。
const (
	StatusOn  = "ON"
	StatusOff = "OFF"
)

// Channel 通道。
type Channel struct {
	ID           int64  `json:"id"`
	DeviceID     int64  `json:"deviceId"`
	InternalCode string `json:"internalCode"`
	GBCode       string `json:"gbCode"`
	ExternalKey  string `json:"externalKey"`
	Kind         string `json:"kind"`
	ChannelType  string `json:"channelType"`
	Name         string `json:"name"`
	Online       bool   `json:"online"`
	Status       string `json:"status"`
	CreateTime   string `json:"createTime"`
	UpdateTime   string `json:"updateTime"`
}

// Ext 通道扩展。
type Ext struct {
	Longitude *float64 `json:"longitude"`
	Latitude  *float64 `json:"latitude"`
	MapLevel  int      `json:"mapLevel"`
	PTZType   int      `json:"ptzType"`
	Direction int      `json:"direction"`
	HasAudio  bool     `json:"hasAudio"`
	Enabled   bool     `json:"enabled"`
	Tags      string   `json:"tags"`
	// GBJSON 国标原始属性存档（禁止用于归属/查询）。
	GBJSON string `json:"-"`
	// GB 目录上报的归一化字段：仅用于自动挂载/级联推导，不参与归属查询。
	CivilCode       string `json:"civilCode"`
	GBParentID      string `json:"gbParentId"`
	GBBusinessGroup string `json:"gbBusinessGroup"`
}

// Profile 码流。
type Profile struct {
	ID         int64  `json:"id"`
	ChannelID  int64  `json:"channelId"`
	Role       string `json:"role"`
	Name       string `json:"name"`
	Selector   string `json:"-"` // 协议选择器 JSON（ONVIF profileToken 等）
	Codec      string `json:"codec"`
	Resolution string `json:"resolution"`
	IsDefault  bool   `json:"isDefault"`
}

// Capability 通道能力（三态：supported ∩ configured ∩ available 才可用）。
type Capability struct {
	Operation  string `json:"operation"`
	Supported  bool   `json:"supported"`
	Configured bool   `json:"configured"`
	Available  bool   `json:"available"`
	ParamsJSON string `json:"-"`
	Source     string `json:"source"`
}

// Usable 三态均为真才算实际可用。
func (c Capability) Usable() bool {
	return c.Supported && c.Configured && c.Available
}

// Detail 通道详情（含扩展、码流、能力）。
type Detail struct {
	Channel      *Channel      `json:"channel"`
	Ext          *Ext          `json:"ext"`
	Profiles     []*Profile    `json:"profiles"`
	Capabilities []*Capability `json:"capabilities"`
}

// Patch 通道可编辑字段（nil 表示不改）。
type Patch struct {
	Name        *string `json:"name"`
	ChannelType *string `json:"channelType"`
	Direction   *int    `json:"direction"`
	Enabled     *bool   `json:"enabled"`
}

// Repository 通道仓储。
type Repository interface {
	// UpsertChannel 按 internal_code 或 (device_id, external_key) 幂等写入，返回实际落库的通道。
	UpsertChannel(ch *Channel) (*Channel, error)
	// UpdateChannel 更新通道可编辑字段（name/channel_type/kind/status/online/update_time）。
	UpdateChannel(ch *Channel) error
	GetChannel(id int64) (*Channel, error)
	GetChannelByInternalCode(code string) (*Channel, error)
	GetChannelByExternalKey(deviceID int64, externalKey string) (*Channel, error)
	ListChannels(deviceID int64, page, count int, query string) ([]*Channel, int64, error)
	SetChannelOnline(id int64, online bool) error
	DeleteChannelsNotIn(deviceID int64, keepExternalKeys []string) error
	DeleteChannel(id int64) error
	CountByDevice(deviceID int64) (int, error)

	UpsertExt(channelID int64, ext *Ext) error
	GetExt(channelID int64) (*Ext, error)

	UpsertProfile(p *Profile) error
	ListProfiles(channelID int64) ([]*Profile, error)

	ReplaceCapabilities(channelID int64, caps []*Capability) error
	ListCapabilities(channelID int64) ([]*Capability, error)
	// ListProtocolOperations 协议能力矩阵（zws_protocol_operation）中启用的操作。
	ListProtocolOperations(protocol string) ([]string, error)
}
