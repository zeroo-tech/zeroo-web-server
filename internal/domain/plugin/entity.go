//go:build plugaccess

// Package plugin 代理宿主（agent）与插件实例领域（切片 H，受 plugaccess 编译开关门控）。
package plugin

import "strings"

// 插件运行态。
const (
	DesiredEnabled  = "enabled"
	DesiredDisabled = "disabled"

	ActualRunning = "running"
	ActualStopped = "stopped"
	ActualError   = "error"
	// ActualUnknown 平台无法确认插件运行态（agent 心跳超时、本次未上报、被吊销）。
	ActualUnknown = "unknown"

	AgentOnline  = "online"
	AgentOffline = "offline"

	// 控制动作（平台 → agent）。
	ActionEnable  = "enable"
	ActionDisable = "disable"
	ActionRestart = "restart"
)

// InstanceIDMaxLen 是约定口径：instance_id / plugin_instance_id 各自最长 32 字符，超长截断。
const InstanceIDMaxLen = 32

// ClipInstanceID 把插件实例 ID 截断到约定长度（按字符截，与 VARCHAR(32) 口径一致）。
func ClipInstanceID(s string) string {
	r := []rune(s)
	if len(r) <= InstanceIDMaxLen {
		return s
	}
	return string(r[:InstanceIDMaxLen])
}

// Agent 代理宿主。
type Agent struct {
	ID       int64  `json:"id"`
	AgentID  string `json:"agentId"`
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	Version  string `json:"version"`
	Endpoint string `json:"endpoint"`
	Status   string `json:"status"`
	LastSeen int64  `json:"lastSeen"`
	// Token 是该 agent 独占的接入口令，只在服务端内部使用，绝不对外序列化。
	Token string `json:"-"`
	// Revoked 表示已吊销：拒绝该 agent 的上报与重新接入。
	Revoked    bool   `json:"revoked"`
	CreateTime string `json:"createTime"`
	UpdateTime string `json:"updateTime"`
}

// Plugin 插件实例（manifest + 运行态）。
type Plugin struct {
	ID               int64    `json:"id"`
	InstanceID       string   `json:"instanceId"`
	AgentID          string   `json:"agentId"`
	PluginID         string   `json:"pluginId"`
	Name             string   `json:"name"`
	Vendor           string   `json:"vendor"`
	Version          string   `json:"version"`
	Protocols        []string `json:"protocols"`
	Capabilities     []string `json:"capabilities"`
	StreamTransports []string `json:"streamTransports"`
	EventTypes       []string `json:"eventTypes"`
	// ConfigSchema 配置表单 JSON Schema（敏感值脱敏后对外）。
	ConfigSchema string `json:"configSchema"`
	Enabled      bool   `json:"enabled"`
	DesiredState string `json:"desiredState"`
	ActualState  string `json:"actualState"`
	Source       string `json:"source"`
	LastError    string `json:"lastError"`
	Endpoint     string `json:"endpoint"`
	Online       bool   `json:"online"`
	LastSeen     int64  `json:"lastSeen"`
	CreateTime   string `json:"createTime"`
	UpdateTime   string `json:"updateTime"`
}

// AgentAccessToken 取 agent 独占口令（平台出站调插件时的鉴权凭据）；
// 未签发或查询失败返回空，由 IPC 工厂回退全局接入口令。
func AgentAccessToken(repo Repository, agentID string) string {
	if repo == nil || strings.TrimSpace(agentID) == "" {
		return ""
	}
	ag, err := repo.GetAgent(agentID)
	if err != nil || ag == nil {
		return ""
	}
	return strings.TrimSpace(ag.Token)
}

// Repository 插件/代理仓储（application 只依赖此接口）。
type Repository interface {
	UpsertAgent(a *Agent) error
	GetAgent(agentID string) (*Agent, error)
	ListAgents() ([]*Agent, error)
	// MarkAgentsOffline 心跳超时的 agent 置离线，同时连带其插件置离线；返回受影响 agent 行数。
	MarkAgentsOffline(cutoffMs int64) (int64, error)
	// SetAgentToken 写入/轮换 agent 的独占口令。
	SetAgentToken(agentID, token string) error
	// RevokeAgentToken 吊销 agent：清空口令并置 revoked，拒绝其后续上报与再接入。
	RevokeAgentToken(agentID string) error

	UpsertPlugin(p *Plugin) error
	GetPluginByInstance(instanceID string) (*Plugin, error)
	GetPluginByAgentPlugin(agentID, pluginID string) (*Plugin, error)
	// ListPlugins agentID 为空表示全部。
	ListPlugins(agentID string) ([]*Plugin, error)
	SetPluginDesired(instanceID, desired string) error
	// MarkPluginsNotReported 把该 agent 本次心跳未上报的插件置离线（online=0、endpoint 清空、
	// actual_state=unknown）；keep 为空表示本次上报了空列表，即该 agent 当前没有插件。
	MarkPluginsNotReported(agentID string, keepPluginIDs []string) error
}
