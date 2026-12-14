//go:build plugaccess

package persistence

import (
	"encoding/json"

	"zweb-server/internal/domain/plugin"
	"zweb-server/internal/infrastructure/persistence/model"
)

const pluginTimeLayout = "2006-01-02 15:04:05"

func toAgent(m *model.Agent) *plugin.Agent {
	return &plugin.Agent{
		ID: m.ID, AgentID: m.AgentID, Hostname: m.Hostname, IP: m.IP, Version: m.Version,
		Endpoint: m.Endpoint, Status: m.Status, LastSeen: m.LastSeen,
		Token: m.Token, Revoked: m.Revoked,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
}

// jsonList 编码为可为空的 JSON 文本列。
func jsonList(v []string) *string {
	if len(v) == 0 {
		return nil
	}
	b, _ := json.Marshal(v)
	s := string(b)
	return &s
}

// parseList 解析 JSON 文本列为切片（空/非法返回 nil）。
func parseList(s *string) []string {
	if s == nil || *s == "" {
		return nil
	}
	var v []string
	if json.Unmarshal([]byte(*s), &v) != nil {
		return nil
	}
	return v
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
