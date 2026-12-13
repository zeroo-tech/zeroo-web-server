package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	channelapp "zweb-server/internal/application/channel"
	"zweb-server/internal/domain/channel"
	"zweb-server/internal/interfaces/http/response"
)

// ChannelHandler 通道接口。
type ChannelHandler struct {
	svc *channelapp.Service
}

func NewChannelHandler(svc *channelapp.Service) *ChannelHandler { return &ChannelHandler{svc: svc} }

// ListByDevice GET /api/v1/devices/:id/channels
func (h *ChannelHandler) ListByDevice(c *gin.Context) {
	deviceID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	count, _ := strconv.Atoi(c.DefaultQuery("count", "15"))
	list, total, err := h.svc.ListByDevice(c.Request.Context(), channelapp.ListInput{
		DeviceID: deviceID,
		Page:     page,
		Count:    count,
		Query:    c.Query("query"),
	})
	if err != nil {
		response.Fail(c, 4000, "加载通道列表失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// Get GET /api/v1/channels/:id
func (h *ChannelHandler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return
	}
	detail, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, channelErrCode(err), err.Error())
		return
	}
	response.OK(c, detail)
}

// Update PUT /api/v1/channels/:id
func (h *ChannelHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return
	}
	var p channel.Patch
	if err := c.ShouldBindJSON(&p); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	detail, err := h.svc.Update(c.Request.Context(), id, p)
	if err != nil {
		response.Fail(c, channelErrCode(err), err.Error())
		return
	}
	response.OK(c, detail)
}

func channelErrCode(err error) int {
	switch {
	case errors.Is(err, channelapp.ErrChannelNotFound):
		return 4004
	case errors.Is(err, channelapp.ErrChannelName):
		return http.StatusBadRequest
	default:
		return 4000
	}
}
