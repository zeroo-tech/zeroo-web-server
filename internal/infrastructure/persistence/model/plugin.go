package model

// ---------------------------------------------------------------------------
// H. 插件与代理接入：代理宿主 / 插件实例（受 plugaccess 编译开关门控）
// 表结构唯一权威：sql/init_zws_mysql.sql；本文件仅 GORM 映射。
// ---------------------------------------------------------------------------

// Agent 代理宿主（zws_agent）。
type Agent struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	AgentID    string `gorm:"column:agent_id;size:128;uniqueIndex:uk_agent_id" json:"agentId"`
	Hostname   string `gorm:"column:hostname;size:64" json:"hostname"`
	IP         string `gorm:"column:ip;size:64" json:"ip"`
	Version    string `gorm:"column:version;size:32" json:"version"`
	Endpoint   string `gorm:"column:endpoint;size:255" json:"endpoint"`
	Status     string `gorm:"column:status;size:16" json:"status"`
	Token      string `gorm:"column:token;size:128" json:"-"`
	Revoked    bool   `gorm:"column:revoked" json:"revoked"`
	LastSeen   int64  `gorm:"column:last_seen" json:"lastSeen"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Agent) TableName() string { return "zws_agent" }

// Plugin 插件实例（zws_plugin，manifest + 运行态合一）。
type Plugin struct {
	ID               int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	InstanceID       string  `gorm:"column:instance_id;size:160;uniqueIndex:uk_plugin_instance" json:"instanceId"`
	AgentID          string  `gorm:"column:agent_id;size:128;uniqueIndex:uk_plugin_agent_plugin,priority:1;index:idx_plugin_agent" json:"agentId"`
	PluginID         string  `gorm:"column:plugin_id;size:128;uniqueIndex:uk_plugin_agent_plugin,priority:2" json:"pluginId"`
	Name             string  `gorm:"column:name;size:128" json:"name"`
	Vendor           string  `gorm:"column:vendor;size:128" json:"vendor"`
	Version          string  `gorm:"column:version;size:32" json:"version"`
	Protocols        *string `gorm:"column:protocols" json:"-"`
	Capabilities     *string `gorm:"column:capabilities" json:"-"`
	StreamTransports *string `gorm:"column:stream_transports" json:"-"`
	EventTypes       *string `gorm:"column:event_types" json:"-"`
	ConfigSchema     *string `gorm:"column:config_schema" json:"-"`
	Enabled          bool    `gorm:"column:enabled" json:"enabled"`
	DesiredState     string  `gorm:"column:desired_state;size:16" json:"desiredState"`
	ActualState      string  `gorm:"column:actual_state;size:16" json:"actualState"`
	Source           string  `gorm:"column:source;size:16" json:"source"`
	LastError        *string `gorm:"column:last_error;size:500" json:"lastError"`
	Endpoint         string  `gorm:"column:endpoint;size:255" json:"endpoint"`
	Online           bool    `gorm:"column:online" json:"online"`
	LastSeen         int64   `gorm:"column:last_seen" json:"lastSeen"`
	CreateTime       string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime       string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Plugin) TableName() string { return "zws_plugin" }
