package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	mapcfgapp "zweb-server/internal/application/mapcfg"
	"zweb-server/internal/interfaces/http/response"
)

// MapConfigHandler 电子地图配置（默认中心点/缩放）。
type MapConfigHandler struct {
	svc *mapcfgapp.Service
}

func NewMapConfigHandler(svc *mapcfgapp.Service) *MapConfigHandler { return &MapConfigHandler{svc: svc} }

// Get GET /api/v1/map/config
func (h *MapConfigHandler) Get(c *gin.Context) {
	cfg, err := h.svc.Get()
	if err != nil {
		response.Fail(c, 7201, "加载地图配置失败")
		return
	}
	response.OK(c, gin.H{"config": cfg})
}

// Save PUT /api/v1/map/config {centerLng,centerLat,zoom}
func (h *MapConfigHandler) Save(c *gin.Context) {
	var in mapcfgapp.SaveInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	cfg, err := h.svc.Save(in)
	if err != nil {
		response.Fail(c, 7201, err.Error())
		return
	}
	response.OK(c, gin.H{"config": cfg})
}
