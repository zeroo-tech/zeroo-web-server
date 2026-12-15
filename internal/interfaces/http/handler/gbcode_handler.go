package handler

import (
	"github.com/gin-gonic/gin"

	"zweb-server/internal/domain/gbcode"
	"zweb-server/internal/interfaces/http/response"
)

// GBCodeHandler 国标编码字典接口（编码生成器用）。
type GBCodeHandler struct{}

func NewGBCodeHandler() *GBCodeHandler { return &GBCodeHandler{} }

// Dicts GET /api/v1/gbcode/dicts 返回行业 / 类型 / 网络字典与场景说明。
func (h *GBCodeHandler) Dicts(c *gin.Context) {
	response.OK(c, gin.H{
		"scenes": []gin.H{
			{"key": gbcode.ScenePlatform, "name": "平台国标编号", "types": gbcode.PlatformTypeDict()},
			{"key": gbcode.SceneBusiness, "name": "业务分组（根）", "types": gbcode.GroupTypeDict()},
			{"key": gbcode.SceneVirtual, "name": "虚拟组织（子分组）", "types": gbcode.GroupTypeDict()},
			{"key": gbcode.SceneDevice, "name": "设备 / 通道", "types": gbcode.DeviceTypeDict()},
		},
		"industry": gbcode.IndustryDict(),
		"network":  gbcode.NetworkDict(),
	})
}
