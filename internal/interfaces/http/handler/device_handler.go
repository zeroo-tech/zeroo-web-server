package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	deviceapp "zweb-server/internal/application/device"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/interfaces/http/response"
)

// DeviceHandler 设备接口。
type DeviceHandler struct {
	svc *deviceapp.Service
}

func NewDeviceHandler(svc *deviceapp.Service) *DeviceHandler { return &DeviceHandler{svc: svc} }

// MapLocations GET /api/v1/map/devices  电子地图打点（有经纬度的设备）。
func (h *DeviceHandler) MapLocations(c *gin.Context) {
	list, err := h.svc.Locations(c.Request.Context())
	if err != nil {
		response.Fail(c, 7200, "加载地图设备失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": len(list)})
}

// List GET /api/v1/devices
func (h *DeviceHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	count, _ := strconv.Atoi(c.DefaultQuery("count", "15"))
	list, total, err := h.svc.List(c.Request.Context(), deviceapp.ListInput{
		Page:       page,
		Count:      count,
		Query:      c.Query("query"),
		Protocol:   c.Query("protocol"),
		Status:     c.Query("status"),
		DeviceType: c.Query("deviceType"),
	})
	if err != nil {
		response.Fail(c, 3000, "加载设备列表失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// Create POST /api/v1/devices
func (h *DeviceHandler) Create(c *gin.Context) {
	var in deviceapp.CreateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	detail, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		response.Fail(c, deviceErrCode(err), err.Error())
		return
	}
	response.OK(c, detail)
}

// Get GET /api/v1/devices/:id
func (h *DeviceHandler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	detail, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, deviceErrCode(err), err.Error())
		return
	}
	response.OK(c, detail)
}

// Update PUT /api/v1/devices/:id
func (h *DeviceHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	var p device.Patch
	if err := c.ShouldBindJSON(&p); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	detail, err := h.svc.Update(c.Request.Context(), id, p)
	if err != nil {
		response.Fail(c, deviceErrCode(err), err.Error())
		return
	}
	response.OK(c, detail)
}

// Delete DELETE /api/v1/devices/:id
func (h *DeviceHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		response.Fail(c, deviceErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

func deviceErrCode(err error) int {
	switch {
	case errors.Is(err, deviceapp.ErrDeviceNotFound):
		return 3004
	case errors.Is(err, deviceapp.ErrGBCodeExists), errors.Is(err, deviceapp.ErrONVIFAddrExists):
		return 3009
	case errors.Is(err, deviceapp.ErrNameRequired),
		errors.Is(err, deviceapp.ErrBadProtocol),
		errors.Is(err, deviceapp.ErrGBCodeRequired),
		errors.Is(err, deviceapp.ErrBadStorageKind),
		errors.Is(err, deviceapp.ErrONVIFAddrInvalid):
		return http.StatusBadRequest
	default:
		return 3000
	}
}
