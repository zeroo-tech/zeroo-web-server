//go:build plugaccess

// Package agent 代理/插件接入应用服务：接收 agent 上报（注册/心跳）落地 zws_agent /
// zws_plugin，远程启停插件，并维护可调用插件实例的运行态与 endpoint（切片 H）。
package agent

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"log"
	"strings"
	"time"

	"zweb-server/internal/domain/plugin"
)

const timeLayout = "2006-01-02 15:04:05"

// Report 是 agent 上报的单个插件信息。
type Report struct {
	InstanceID       string   `json:"instanceId"`
	PluginID         string   `json:"pluginId"`
	Name             string   `json:"name"`
	Vendor           string   `json:"vendor"`
	Version          string   `json:"version"`
	Protocols        []string `json:"protocols"`
	Capabilities     []string `json:"capabilities"`
	StreamTransports []string `json:"streamTransports"`
	EventTypes       []string `json:"eventTypes"`
	ConfigSchema     string   `json:"configSchema"`
	Enabled          bool     `json:"enabled"`
	DesiredState     string   `json:"desiredState"`
	ActualState      string   `json:"actualState"`
	LastError        string   `json:"lastError"`
	Source           string   `json:"source"`
}

// ReportRequest 是 agent 注册/心跳上报体。
type ReportRequest struct {
	AgentID  string   `json:"agentId"`
	Hostname string   `json:"hostname"`
	IP       string   `json:"ip"`
	Version  string   `json:"version"`
	Endpoint string   `json:"endpoint"`
	Plugins  []Report `json:"plugins"`
}

// DesiredState 回灌给 agent 的期望状态（心跳响应驱动 reconcile）。
type DesiredState struct {
	PluginID     string `json:"pluginId"`
	DesiredState string `json:"desiredState"`
}

// AgentCaller 向 agent 下发控制动作（infrastructure 实现，经 HTTP 调用 agent）。
type AgentCaller interface {
	Action(ctx context.Context, endpoint, token, pluginID, action string) ([]byte, error)
}

// Service 代理/插件应用服务。
type Service struct {
	repo   plugin.Repository
	caller AgentCaller
	token  string
}

func NewService(repo plugin.Repository, caller AgentCaller, token string) *Service {
	return &Service{repo: repo, caller: caller, token: token}
}

// Upsert 处理注册与心跳：先做口令鉴权/签发，再落地 agent 与插件，返回期望状态供 agent 对账。
// 平台已下达的期望状态优先于 agent 本地状态，避免 agent 重启翻转平台决定。
//
// presented 是 agent 上报头里的口令。返回的 issued 非空表示本次首连/再接入签发了独占口令，
// 需由调用方回传给 agent 持久化。鉴权规则：
//   - agent 已吊销 → ErrAgentRevoked；
//   - presented 命中该 agent 独占口令 → 通过；
//   - presented 命中全局接入口令（s.token）→ 通过（兼容旧 agent / 首次接入）；
//   - 两者都未配置（s.token 为空且 agent 无口令）→ 开发模式放行；
//   - 否则 → ErrUnauthorized。
func (s *Service) Upsert(ctx context.Context, req ReportRequest, presented string) (string, []DesiredState, error) {
	existing, err := s.repo.GetAgent(req.AgentID)
	if err != nil {
		return "", nil, err
	}
	if existing != nil && existing.Revoked {
		return "", nil, ErrAgentRevoked
	}
	issued, err := s.authenticate(existing, presented)
	if err != nil {
		return "", nil, err
	}

	now := time.Now()
	endpoint := strings.TrimRight(req.Endpoint, "/")
	a := &plugin.Agent{
		AgentID: req.AgentID, Hostname: req.Hostname, IP: req.IP, Version: req.Version,
		Endpoint: endpoint, Status: plugin.AgentOnline, LastSeen: now.UnixMilli(),
	}
	if err := s.repo.UpsertAgent(a); err != nil {
		return "", nil, err
	}
	// 首连/再接入：落库独占口令（agent 行此刻已存在）。
	if issued != "" {
		if err := s.repo.SetAgentToken(req.AgentID, issued); err != nil {
			return "", nil, err
		}
	}
	desired := make([]DesiredState, 0, len(req.Plugins))
	reported := make([]string, 0, len(req.Plugins))
	for _, rep := range req.Plugins {
		reported = append(reported, rep.PluginID)
		instanceID := rep.InstanceID
		if instanceID == "" {
			instanceID = req.AgentID + "-" + rep.PluginID
		}
		instanceID = plugin.ClipInstanceID(instanceID) // 约定最长 32，超长截断
		ds := rep.DesiredState
		if ds == "" {
			ds = plugin.DesiredEnabled
			if !rep.Enabled {
				ds = plugin.DesiredDisabled
			}
		}
		if existing, err := s.repo.GetPluginByAgentPlugin(req.AgentID, rep.PluginID); err == nil && existing != nil && existing.DesiredState != "" {
			ds = existing.DesiredState // 平台已下达，优先保留
		}
		p := &plugin.Plugin{
			InstanceID: instanceID, AgentID: req.AgentID, PluginID: rep.PluginID,
			Name: rep.Name, Vendor: rep.Vendor, Version: rep.Version,
			Protocols: rep.Protocols, Capabilities: rep.Capabilities,
			StreamTransports: rep.StreamTransports, EventTypes: rep.EventTypes,
			ConfigSchema: rep.ConfigSchema, Enabled: ds == plugin.DesiredEnabled,
			DesiredState: ds, ActualState: rep.ActualState, Source: rep.Source,
			LastError: rep.LastError, LastSeen: now.UnixMilli(),
		}
		s.syncRuntime(endpoint, p)
		if err := s.repo.UpsertPlugin(p); err != nil {
			return "", nil, err
		}
		desired = append(desired, DesiredState{PluginID: rep.PluginID, DesiredState: ds})
	}
	// 上报的插件列表是全量：本次没上报的插件置离线（online=0 / actual_state=unknown）。
	// plugins 字段缺省（nil）视为该 agent 未携带列表，不做清理；显式空数组则全部置离线。
	if req.Plugins != nil {
		if err := s.repo.MarkPluginsNotReported(req.AgentID, reported); err != nil {
			return "", nil, err
		}
	}
	return issued, desired, nil
}

// authenticate 校验口令；返回非空表示应为该 agent 签发新的独占口令。
func (s *Service) authenticate(existing *plugin.Agent, presented string) (string, error) {
	hasOwn := existing != nil && existing.Token != ""
	if hasOwn && tokenEq(presented, existing.Token) {
		return "", nil
	}
	if s.token != "" && tokenEq(presented, s.token) {
		// 接入口令通过；agent 尚无独占口令（首连）时签发一把。
		if !hasOwn {
			return newToken()
		}
		return "", nil
	}
	// 未配置任何口令：开发模式放行。
	if s.token == "" && !hasOwn {
		return "", nil
	}
	return "", ErrUnauthorized
}

// tokenEq 常量时间比较，避免口令长度/前缀时序泄露。
func tokenEq(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// newToken 生成 32 字节随机口令（hex 编码）。
func newToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// Revoke 吊销 agent：清空口令并置 revoked，拒绝其后续上报与再接入。
func (s *Service) Revoke(agentID string) error {
	ag, err := s.repo.GetAgent(agentID)
	if err != nil {
		return err
	}
	if ag == nil {
		return ErrAgentNotFound
	}
	return s.repo.RevokeAgentToken(agentID)
}

// syncRuntime 依据运行态生成可调用实例的 endpoint（经 agent 反代）与在线标记。
func (s *Service) syncRuntime(agentEndpoint string, p *plugin.Plugin) {
	if p.Enabled && p.ActualState == plugin.ActualRunning {
		p.Endpoint = agentEndpoint + "/plugins/" + p.PluginID
		p.Online = true
	} else {
		p.Endpoint = ""
		p.Online = false
	}
}

// SetState 远程启停插件：下发控制动作给 agent，并更新平台期望状态。
func (s *Service) SetState(ctx context.Context, agentID, pluginID, action string) error {
	ag, err := s.repo.GetAgent(agentID)
	if err != nil {
		return err
	}
	if ag == nil {
		return ErrAgentNotFound
	}
	p, err := s.repo.GetPluginByAgentPlugin(agentID, pluginID)
	if err != nil {
		return err
	}
	if p == nil {
		return ErrPluginNotFound
	}
	// 出站用该 agent 的独占口令（与 agent 校验口径一致）；尚无独占口令时回退接入口令。
	token := strings.TrimSpace(ag.Token)
	if token == "" {
		token = s.token
	}
	if _, err := s.caller.Action(ctx, ag.Endpoint, token, pluginID, action); err != nil {
		return err
	}
	desired := plugin.DesiredEnabled
	if action == plugin.ActionDisable {
		desired = plugin.DesiredDisabled
	}
	return s.repo.SetPluginDesired(p.InstanceID, desired)
}

// ListAgents 返回全部代理宿主。
func (s *Service) ListAgents() ([]*plugin.Agent, error) { return s.repo.ListAgents() }

// ListPlugins 返回插件（agentID 为空=全部）。
func (s *Service) ListPlugins(agentID string) ([]*plugin.Plugin, error) {
	return s.repo.ListPlugins(agentID)
}

// Sweep 将心跳超时的 agent 及其插件置离线。
func (s *Service) Sweep(timeout time.Duration) (int64, error) {
	cutoff := time.Now().Add(-timeout).UnixMilli()
	return s.repo.MarkAgentsOffline(cutoff)
}

// Run 后台巡检：周期将心跳超时的 agent/插件置离线。
func (s *Service) Run(ctx context.Context, interval, timeout time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if n, err := s.Sweep(timeout); err != nil {
				log.Printf("插件/代理离线巡检失败: %v", err)
			} else if n > 0 {
				log.Printf("插件/代理离线巡检：%d 个 agent 心跳超时置离线", n)
			}
		}
	}
}
