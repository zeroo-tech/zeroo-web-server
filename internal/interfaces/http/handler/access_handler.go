package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	accessapp "zweb-server/internal/application/access"
	"zweb-server/internal/interfaces/http/response"
)

// AccessHandler 接入控制（同步/订阅/云台）接口。
type AccessHandler struct {
	svc *accessapp.Service
}

func NewAccessHandler(svc *accessapp.Service) *AccessHandler { return &AccessHandler{svc: svc} }

// Sync POST /api/v1/devices/:id/sync 触发目录同步。
func (h *AccessHandler) Sync(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	if err := h.svc.Sync(c.Request.Context(), id); err != nil {
		response.Fail(c, accessErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// ListSubscriptions GET /api/v1/devices/:id/subscriptions
func (h *AccessHandler) ListSubscriptions(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	list, err := h.svc.ListSubscriptions(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, 5000, "读取订阅状态失败")
		return
	}
	response.OK(c, gin.H{"list": list})
}

type subReq struct {
	Enabled bool `json:"enabled"`
}

// SetSubscription PUT /api/v1/devices/:id/subscriptions/:kind
func (h *AccessHandler) SetSubscription(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	var req subReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	sub, err := h.svc.SetSubscription(c.Request.Context(), id, c.Param("kind"), req.Enabled)
	if err != nil {
		response.Fail(c, accessErrCode(err), err.Error())
		return
	}
	response.OK(c, sub)
}

func accessErrCode(err error) int {
	switch {
	case errors.Is(err, accessapp.ErrDeviceNotFound):
		return 3004
	case errors.Is(err, accessapp.ErrNotGBDevice):
		return http.StatusBadRequest
	case errors.Is(err, accessapp.ErrBadSubKind):
		return http.StatusBadRequest
	default:
		return 5000
	}
}
