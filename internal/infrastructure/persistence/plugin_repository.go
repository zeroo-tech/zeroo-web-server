//go:build plugaccess

package persistence

import (
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/plugin"
	"zweb-server/internal/infrastructure/persistence/model"
)

// PluginAccessRepository 代理/插件仓储（zws_agent + zws_plugin，切片 H）。
type PluginAccessRepository struct {
	db *gorm.DB
}

func NewPluginAccessRepository(db *gorm.DB) *PluginAccessRepository {
	return &PluginAccessRepository{db: db}
}

// ===== Agent =====

func (r *PluginAccessRepository) UpsertAgent(a *plugin.Agent) error {
	now := time.Now().Format(pluginTimeLayout)
	existing, err := r.getAgentModel(a.AgentID)
	if err != nil {
		return err
	}
	if existing == nil {
		m := &model.Agent{
			AgentID: a.AgentID, Hostname: a.Hostname, IP: a.IP, Version: a.Version,
			Endpoint: a.Endpoint, Status: a.Status, LastSeen: a.LastSeen,
			CreateTime: now, UpdateTime: now,
		}
		if err := r.db.Create(m).Error; err != nil {
			return err
		}
		a.ID, a.CreateTime, a.UpdateTime = m.ID, now, now
		return nil
	}
	if err := r.db.Model(existing).Updates(map[string]any{
		"hostname": a.Hostname, "ip": a.IP, "version": a.Version,
		"endpoint": a.Endpoint, "status": a.Status, "last_seen": a.LastSeen,
		"update_time": now,
	}).Error; err != nil {
		return err
	}
	a.ID, a.CreateTime, a.UpdateTime = existing.ID, existing.CreateTime, now
	return nil
}

func (r *PluginAccessRepository) GetAgent(agentID string) (*plugin.Agent, error) {
	m, err := r.getAgentModel(agentID)
	if err != nil || m == nil {
		return nil, err
	}
	return toAgent(m), nil
}

func (r *PluginAccessRepository) getAgentModel(agentID string) (*model.Agent, error) {
	var m model.Agent
	err := r.db.Where("agent_id = ?", agentID).First(&m).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *PluginAccessRepository) ListAgents() ([]*plugin.Agent, error) {
	var ms []model.Agent
	if err := r.db.Order("id ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*plugin.Agent, 0, len(ms))
	for i := range ms {
		out = append(out, toAgent(&ms[i]))
	}
	return out, nil
}

func (r *PluginAccessRepository) MarkAgentsOffline(cutoffMs int64) (int64, error) {
	now := time.Now().Format(pluginTimeLayout)
	var stale []model.Agent
	if err := r.db.Where("status = ? AND last_seen < ?", plugin.AgentOnline, cutoffMs).Find(&stale).Error; err != nil {
		return 0, err
	}
	if len(stale) == 0 {
		return 0, nil
	}
	ids := make([]string, 0, len(stale))
	for _, a := range stale {
		ids = append(ids, a.AgentID)
	}
	if err := r.db.Model(&model.Agent{}).Where("agent_id IN ? AND status = ?", ids, plugin.AgentOnline).
		Updates(map[string]any{"status": plugin.AgentOffline, "update_time": now}).Error; err != nil {
		return 0, err
	}
	if err := r.db.Model(&model.Plugin{}).Where("agent_id IN ?", ids).
		Updates(map[string]any{
			"online": false, "endpoint": "", "actual_state": plugin.ActualUnknown, "update_time": now,
		}).Error; err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

// SetAgentToken 写入/轮换 agent 的独占口令。
func (r *PluginAccessRepository) SetAgentToken(agentID, token string) error {
	return r.db.Model(&model.Agent{}).Where("agent_id = ?", agentID).
		Updates(map[string]any{"token": token, "update_time": time.Now().Format(pluginTimeLayout)}).Error
}

// RevokeAgentToken 吊销 agent：清空口令、置 revoked，其插件一并置离线（不会再有心跳纠正）。
func (r *PluginAccessRepository) RevokeAgentToken(agentID string) error {
	now := time.Now().Format(pluginTimeLayout)
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Agent{}).Where("agent_id = ?", agentID).
			Updates(map[string]any{
				"token": "", "revoked": true, "status": plugin.AgentOffline,
				"update_time": now,
			}).Error; err != nil {
			return err
		}
		return tx.Model(&model.Plugin{}).Where("agent_id = ?", agentID).
			Updates(map[string]any{
				"online": false, "endpoint": "", "actual_state": plugin.ActualUnknown, "update_time": now,
			}).Error
	})
}

// ===== Plugin =====

func (r *PluginAccessRepository) UpsertPlugin(p *plugin.Plugin) error {
	now := time.Now().Format(pluginTimeLayout)
	existing, err := r.getPluginModel(p.AgentID, p.PluginID)
	if err != nil {
		return err
	}
	if existing == nil {
		m := toPluginModel(p)
		m.CreateTime, m.UpdateTime = now, now
		if err := r.db.Create(m).Error; err != nil {
			return err
		}
		p.ID, p.CreateTime, p.UpdateTime = m.ID, now, now
		return nil
	}
	err = r.db.Model(existing).Updates(map[string]any{
		"instance_id":       p.InstanceID,
		"name":              p.Name,
		"vendor":            p.Vendor,
		"version":           p.Version,
		"protocols":         jsonList(p.Protocols),
		"capabilities":      jsonList(p.Capabilities),
		"stream_transports": jsonList(p.StreamTransports),
		"event_types":       jsonList(p.EventTypes),
		"config_schema":     nullStr(p.ConfigSchema),
		"enabled":           p.Enabled,
		"desired_state":     p.DesiredState,
		"actual_state":      p.ActualState,
		"source":            p.Source,
		"last_error":        nullStr(p.LastError),
		"endpoint":          p.Endpoint,
		"online":            p.Online,
		"last_seen":         p.LastSeen,
		"update_time":       now,
	}).Error
	if err != nil {
		return err
	}
	p.ID, p.CreateTime, p.UpdateTime = existing.ID, existing.CreateTime, now
	return nil
}

func (r *PluginAccessRepository) GetPluginByInstance(instanceID string) (*plugin.Plugin, error) {
	var m model.Plugin
	err := r.db.Where("instance_id = ?", instanceID).First(&m).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toPlugin(&m), nil
}

func (r *PluginAccessRepository) GetPluginByAgentPlugin(agentID, pluginID string) (*plugin.Plugin, error) {
	m, err := r.getPluginModel(agentID, pluginID)
	if err != nil || m == nil {
		return nil, err
	}
	return toPlugin(m), nil
}

func (r *PluginAccessRepository) getPluginModel(agentID, pluginID string) (*model.Plugin, error) {
	var m model.Plugin
	err := r.db.Where("agent_id = ? AND plugin_id = ?", agentID, pluginID).First(&m).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *PluginAccessRepository) ListPlugins(agentID string) ([]*plugin.Plugin, error) {
	q := r.db.Order("id ASC")
	if agentID != "" {
		q = q.Where("agent_id = ?", agentID)
	}
	var ms []model.Plugin
	if err := q.Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*plugin.Plugin, 0, len(ms))
	for i := range ms {
		out = append(out, toPlugin(&ms[i]))
	}
	return out, nil
}

func (r *PluginAccessRepository) SetPluginDesired(instanceID, desired string) error {
	now := time.Now().Format(pluginTimeLayout)
	return r.db.Model(&model.Plugin{}).Where("instance_id = ?", instanceID).
		Updates(map[string]any{
			"desired_state": desired,
			"enabled":       desired == plugin.DesiredEnabled,
			"update_time":   now,
		}).Error
}

// MarkPluginsNotReported 本次心跳未上报的插件置离线：清 endpoint、online=0、actual_state=unknown。
// agent 上报的插件列表是它的全量视图，少了的插件即已不在运行。
func (r *PluginAccessRepository) MarkPluginsNotReported(agentID string, keep []string) error {
	now := time.Now().Format(pluginTimeLayout)
	q := r.db.Model(&model.Plugin{}).Where("agent_id = ?", agentID)
	if len(keep) > 0 {
		q = q.Where("plugin_id NOT IN ?", keep)
	}
	return q.Updates(map[string]any{
		"online": false, "endpoint": "", "actual_state": plugin.ActualUnknown, "update_time": now,
	}).Error
}

func toPluginModel(p *plugin.Plugin) *model.Plugin {
	return &model.Plugin{
		InstanceID: p.InstanceID, AgentID: p.AgentID, PluginID: p.PluginID,
		Name: p.Name, Vendor: p.Vendor, Version: p.Version,
		Protocols: jsonList(p.Protocols), Capabilities: jsonList(p.Capabilities),
		StreamTransports: jsonList(p.StreamTransports), EventTypes: jsonList(p.EventTypes),
		ConfigSchema: nullStr(p.ConfigSchema), Enabled: p.Enabled,
		DesiredState: p.DesiredState, ActualState: p.ActualState, Source: p.Source,
		LastError: nullStr(p.LastError), Endpoint: p.Endpoint, Online: p.Online, LastSeen: p.LastSeen,
	}
}

func toPlugin(m *model.Plugin) *plugin.Plugin {
	p := &plugin.Plugin{
		ID: m.ID, InstanceID: m.InstanceID, AgentID: m.AgentID, PluginID: m.PluginID,
		Name: m.Name, Vendor: m.Vendor, Version: m.Version,
		Protocols: parseList(m.Protocols), Capabilities: parseList(m.Capabilities),
		StreamTransports: parseList(m.StreamTransports), EventTypes: parseList(m.EventTypes),
		Enabled: m.Enabled, DesiredState: m.DesiredState, ActualState: m.ActualState,
		Source: m.Source, Endpoint: m.Endpoint, Online: m.Online, LastSeen: m.LastSeen,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
	if m.ConfigSchema != nil {
		p.ConfigSchema = *m.ConfigSchema
	}
	if m.LastError != nil {
		p.LastError = *m.LastError
	}
	return p
}
