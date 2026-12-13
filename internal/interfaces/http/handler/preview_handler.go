package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	previewapp "zweb-server/internal/application/preview"
	"zweb-server/internal/interfaces/http/response"
)

// PreviewHandler 预览接口（web 播放器：只取播放地址，不含云台/预置位）。
type PreviewHandler struct {
	svc *previewapp.Service
}

func NewPreviewHandler(svc *previewapp.Service) *PreviewHandler { return &PreviewHandler{svc: svc} }

// Start POST /api/v1/channels/:id/live/start （body 可选 {"role":"main|sub|third"}，ONVIF 多码流用）
func (h *PreviewHandler) Start(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return
	}
	res, err := h.svc.Start(c.Request.Context(), id, liveRole(c))
	if err != nil {
		response.Fail(c, 7002, err.Error())
		return
	}
	response.OK(c, res)
}

// Stop POST /api/v1/channels/:id/live/stop （body 可选 {"role":...}，与 start 一致）
func (h *PreviewHandler) Stop(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return
	}
	if err := h.svc.Stop(c.Request.Context(), id, liveRole(c)); err != nil {
		response.Fail(c, 7002, err.Error())
		return
	}
	response.OK(c, gin.H{"stopped": true})
}

// Heartbeat POST /api/v1/channels/:id/live/heartbeat （body 可选 {"role":...}）
// 观看者心跳：续租并返回当前播放地址（媒体节点切换时前端可自动切播）。
func (h *PreviewHandler) Heartbeat(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return
	}
	res, err := h.svc.ViewerHeartbeat(id, liveRole(c))
	if err != nil {
		response.Fail(c, 7002, err.Error())
		return
	}
	response.OK(c, res)
}

// liveRole 解析可选码流角色（非法值按主码流处理）。
func liveRole(c *gin.Context) string {
	var req struct {
		Role string `json:"role"`
	}
	_ = c.ShouldBindJSON(&req)
	switch req.Role {
	case "main", "sub", "third":
		return req.Role
	}
	return ""
}

// ListSessions GET /api/v1/media-sessions 活动媒体会话。
func (h *PreviewHandler) ListSessions(c *gin.Context) {
	list := h.svc.ListSessions()
	response.OK(c, gin.H{"list": list, "total": len(list)})
}
