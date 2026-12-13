//go:build plugaccess

package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	agentapp "zweb-server/internal/application/agent"
	"zweb-server/internal/interfaces/http/response"
)

// AgentHandler 代理/插件管理处理器（切片 H，受 plugaccess 门控）。
type AgentHandler struct {
	svc   *agentapp.Service
	token string
}

func NewAgentHandler(svc *agentapp.Service, token string) *AgentHandler {
	return &AgentHandler{svc: svc, token: token}
}

// checkToken 校验 agent 上报口令（token 为空则放行）。
func (h *AgentHandler) checkToken(c *gin.Context) bool {
	if h.token == "" {
		return true
	}
	if c.GetHeader("X-Agent-Token") != h.token {
		c.AbortWithStatus(http.StatusUnauthorized)
		return false
	}
	return true
}

// Register POST /api/v1/agents/register（无 JWT，X-Agent-Token）。
func (h *AgentHandler) Register(c *gin.Context) {
	if !h.checkToken(c) {
		return
	}
	var req agentapp.ReportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 7001, "参数错误： "+err.Error())
		return
	}
	if req.AgentID == "" {
		response.Fail(c, 7002, "agentId 不能为空")
		return
	}
	desired, err := h.svc.Upsert(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, 7003, err.Error())
		return
	}
	response.OK(c, gin.H{"plugins": desired})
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
