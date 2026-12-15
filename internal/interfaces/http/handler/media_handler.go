package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	mediaapp "zweb-server/internal/application/media"
	"zweb-server/internal/interfaces/http/response"
)

// MediaHandler 媒体/存储节点接口（含 hook 自注册入口）。
type MediaHandler struct {
	svc *mediaapp.Service
}

func NewMediaHandler(svc *mediaapp.Service) *MediaHandler { return &MediaHandler{svc: svc} }

// ListMediaServers GET /api/v1/media-servers
func (h *MediaHandler) ListMediaServers(c *gin.Context) {
	list, err := h.svc.ListMediaServers()
	if err != nil {
		response.Fail(c, 7000, "加载媒体节点失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": len(list)})
}

// RenameMediaServer PUT /api/v1/media-servers/:id {name}
func (h *MediaHandler) RenameMediaServer(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "节点 ID 非法")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	m, err := h.svc.RenameMediaServer(id, req.Name)
	if err != nil {
		response.Fail(c, 7000, err.Error())
		return
	}
	response.OK(c, m)
}

// DeleteMediaServer DELETE /api/v1/media-servers/:id
func (h *MediaHandler) DeleteMediaServer(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "节点 ID 非法")
		return
	}
	if err := h.svc.DeleteMediaServer(id); err != nil {
		response.Fail(c, 7000, err.Error())
		return
	}
	response.OK(c, gin.H{"message": "已删除"})
}

// ListStorageNodes GET /api/v1/storage-nodes
func (h *MediaHandler) ListStorageNodes(c *gin.Context) {
	list, err := h.svc.ListStorageNodes()
	if err != nil {
		response.Fail(c, 7001, "加载存储节点失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": len(list)})
}

// RenameStorageNode PUT /api/v1/storage-nodes/:id {name}
func (h *MediaHandler) RenameStorageNode(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "节点 ID 非法")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	n, err := h.svc.RenameStorageNode(id, req.Name)
	if err != nil {
		response.Fail(c, 7001, err.Error())
		return
	}
	response.OK(c, n)
}

// DeleteStorageNode DELETE /api/v1/storage-nodes/:id
func (h *MediaHandler) DeleteStorageNode(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "节点 ID 非法")
		return
	}
	if err := h.svc.DeleteStorageNode(id); err != nil {
		response.Fail(c, 7001, err.Error())
		return
	}
	response.OK(c, gin.H{"message": "已删除"})
}

// Hook POST /index/hook/:event  节点自注册/心跳（ZMF 调用，无需鉴权）。
// 新统一事件 on_node_started/on_node_keepalive；旧 on_server_*/on_storage_* 兼容映射。
func (h *MediaHandler) Hook(c *gin.Context) {
	event := c.Param("event")
	var p mediaapp.HookPayload
	if err := c.ShouldBindJSON(&p); err != nil {
		// 仍返回 200，避免 hook 端持续重试。
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "ok"})
		return
	}
	switch event {
	case "on_node_started", "on_node_keepalive":
		_, _ = h.svc.IngestNode(&p, "")
	case "on_server_started", "on_server_keepalive":
		_, _ = h.svc.IngestNode(&p, "media")
	case "on_storage_started", "on_storage_keepalive":
		_, _ = h.svc.IngestNode(&p, "storage")
	}
	// 其余事件（on_stream_changed 等）后续批次处理，先应答 200。
	// 注：录像封口回调 on_record_object / on_record_ps 在 router 中已提前分派给录制处理器。
	c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "ok"})
}
