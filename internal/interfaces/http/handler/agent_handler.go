//go:build plugaccess

package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	agentapp "zweb-server/internal/application/agent"
	"zweb-server/internal/interfaces/http/response"
)

// AgentHandler 代理/插件管理处理器（切片 H，受 plugaccess 门控）。
type AgentHandler struct {
	svc *agentapp.Service
}

func NewAgentHandler(svc *agentapp.Service) *AgentHandler {
	return &AgentHandler{svc: svc}
}

// Register POST /api/v1/agents/register（无 JWT，X-Agent-Token）。
// 鉴权与独占口令签发在 service 内完成；首次/再接入时响应回带 token 供 agent 持久化。
func (h *AgentHandler) Register(c *gin.Context) {
	var req agentapp.ReportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 7001, "参数错误： "+err.Error())
		return
	}
	if req.AgentID == "" {
		response.Fail(c, 7002, "agentId 不能为空")
		return
	}
	issued, desired, err := h.svc.Upsert(c.Request.Context(), req, c.GetHeader("X-Agent-Token"))
	if err != nil {
		switch {
		case errors.Is(err, agentapp.ErrUnauthorized):
			c.AbortWithStatus(http.StatusUnauthorized)
		case errors.Is(err, agentapp.ErrAgentRevoked):
			c.AbortWithStatus(http.StatusForbidden)
		default:
			response.Fail(c, 7003, err.Error())
		}
		return
	}
	resp := gin.H{"plugins": desired}
	if issued != "" {
		resp["token"] = issued
	}
	response.OK(c, resp)
}

// Heartbeat POST /api/v1/agents/heartbeat（无 JWT，X-Agent-Token）。
func (h *AgentHandler) Heartbeat(c *gin.Context) {
	h.Register(c)
}

// ListAgents GET /api/v1/agents
func (h *AgentHandler) ListAgents(c *gin.Context) {
	list, err := h.svc.ListAgents()
	if err != nil {
		response.Fail(c, 7003, err.Error())
		return
	}
	response.OK(c, gin.H{"list": list})
}

// ListPlugins GET /api/v1/agents/:agentId/plugins
func (h *AgentHandler) ListPlugins(c *gin.Context) {
	agentID := c.Param("agentId")
	if agentID == "all" {
		agentID = ""
	}
	list, err := h.svc.ListPlugins(agentID)
	if err != nil {
		response.Fail(c, 7003, err.Error())
		return
	}
	response.OK(c, gin.H{"list": list})
}

// SetState POST /api/v1/agents/:agentId/plugins/:pluginId/:action
func (h *AgentHandler) SetState(c *gin.Context) {
	agentID := c.Param("agentId")
	pluginID := c.Param("pluginId")
	action := c.Param("action")
	switch action {
	case "enable", "disable", "restart":
	default:
		response.Fail(c, 7004, "不支持的动作")
		return
	}
	if err := h.svc.SetState(c.Request.Context(), agentID, pluginID, action); err != nil {
		response.Fail(c, 7005, err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// Revoke POST /api/v1/agents/:agentId/revoke
// 吊销某 agent：清空其独占口令并标记 revoked，拒绝其后续上报与再接入。
func (h *AgentHandler) Revoke(c *gin.Context) {
	agentID := c.Param("agentId")
	if agentID == "" {
		response.Fail(c, 7006, "agentId 不能为空")
		return
	}
	if err := h.svc.Revoke(agentID); err != nil {
		if errors.Is(err, agentapp.ErrAgentNotFound) {
			response.Fail(c, 7003, err.Error())
			return
		}
		response.Fail(c, 7005, err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true})
}
