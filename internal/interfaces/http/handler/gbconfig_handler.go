package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	gbconfigapp "zweb-server/internal/application/gbconfig"
	domaingb "zweb-server/internal/domain/gbconfig"
	"zweb-server/internal/interfaces/http/response"
)

// GBConfigHandler 国标 SIP 配置接口。
type GBConfigHandler struct {
	svc *gbconfigapp.Service
}

func NewGBConfigHandler(svc *gbconfigapp.Service) *GBConfigHandler {
	return &GBConfigHandler{svc: svc}
}

// Get GET /api/v1/gb-config 读取国标 SIP 配置（密码不回填）。
func (h *GBConfigHandler) Get(c *gin.Context) {
	cfg, err := h.svc.Get()
	if err != nil {
		response.Fail(c, 6000, "读取国标配置失败")
		return
	}
	response.OK(c, cfg)
}

type gbConfigReq struct {
	IP                 string `json:"ip"`
	Port               int    `json:"port"`
	Domain             string `json:"domain"`
	DeviceID           string `json:"deviceId"`
	Password           string `json:"password"`
	Alarm              bool   `json:"alarm"`
	RequirePreRegister bool   `json:"requirePreRegister"`
	Transport          string `json:"transport"`
	StreamMode         string `json:"streamMode"`
	AutoMountCatalog   bool   `json:"autoMountCatalog"`
	CatalogWithRegion  bool   `json:"catalogWithRegion"`
}

// Save PUT /api/v1/gb-config 保存国标 SIP 配置（密码留空=不修改；保存后需重启生效）。
func (h *GBConfigHandler) Save(c *gin.Context) {
	var req gbConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	cfg := &domaingb.Config{
		IP: req.IP, Port: req.Port, Domain: req.Domain, DeviceID: req.DeviceID, Password: req.Password,
		Alarm: req.Alarm, RequirePreRegister: req.RequirePreRegister, Transport: req.Transport, StreamMode: req.StreamMode,
		AutoMountCatalog: req.AutoMountCatalog, CatalogWithRegion: req.CatalogWithRegion,
	}
	saved, err := h.svc.Save(cfg)
	if err != nil {
		response.Fail(c, 6000, err.Error())
		return
	}
	response.OK(c, saved)
}
