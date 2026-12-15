package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	catalogapp "zweb-server/internal/application/catalog"
	"zweb-server/internal/interfaces/http/response"
)

// CatalogHandler 行政区划 / 业务分组 / 设备挂载 / 区划编码映射接口。
type CatalogHandler struct {
	svc *catalogapp.Service
}

func NewCatalogHandler(svc *catalogapp.Service) *CatalogHandler { return &CatalogHandler{svc: svc} }

type mountInput struct {
	DeviceIDs []int64 `json:"deviceIds"`
}

type buildInput struct {
	Code string `json:"code"`
}

type mappingInput struct {
	RegionCode string `json:"regionCode"`
	GBCode     string `json:"gbCode"`
}

// moveInput 移动节点：parentId 为空表示移到根。
type moveInput struct {
	ParentID *int64 `json:"parentId"`
}

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "ID 非法")
		return 0, false
	}
	return id, true
}

func parseParentQuery(c *gin.Context) *int64 {
	v := c.Query("parentId")
	if v == "" {
		return nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return nil
	}
	return &id
}

// ---------------- 行政区划 ----------------

// RegionChildren GET /api/v1/regions/children?parentId=
func (h *CatalogHandler) RegionChildren(c *gin.Context) {
	list, err := h.svc.RegionChildren(parseParentQuery(c))
	if err != nil {
		response.Fail(c, 3000, "加载行政区划失败")
		return
	}
	response.OK(c, gin.H{"list": list})
}

// RegionCreate POST /api/v1/regions
func (h *CatalogHandler) RegionCreate(c *gin.Context) {
	var in catalogapp.NodeInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	reg, err := h.svc.CreateRegion(in)
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, reg)
}

// RegionUpdate PUT /api/v1/regions/:id
func (h *CatalogHandler) RegionUpdate(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in catalogapp.NodeInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	reg, err := h.svc.UpdateRegion(id, in)
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, reg)
}

// RegionMove PUT /api/v1/regions/:id/parent（body: parentId，空表示根）
func (h *CatalogHandler) RegionMove(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in moveInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	reg, err := h.svc.MoveRegion(id, in.ParentID)
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, reg)
}

// RegionDelete DELETE /api/v1/regions/:id（连同下级，仅解除挂载不动设备）
func (h *CatalogHandler) RegionDelete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteRegion(id); err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// RegionBuildFromCivilCode POST /api/v1/regions/from-civil-code
func (h *CatalogHandler) RegionBuildFromCivilCode(c *gin.Context) {
	var in buildInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	created, err := h.svc.BuildFromCivilCode(in.Code)
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"created": created})
}

// RegionCivilChildren GET /api/v1/regions/civil-codes?parent=
func (h *CatalogHandler) RegionCivilChildren(c *gin.Context) {
	response.OK(c, gin.H{"list": h.svc.CivilChildren(c.Query("parent"))})
}

// RegionDevices GET /api/v1/regions/:id/devices
func (h *CatalogHandler) RegionDevices(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	count, _ := strconv.Atoi(c.DefaultQuery("count", "15"))
	list, total, err := h.svc.RegionDevices(id, page, count, c.Query("query"), c.Query("protocol"), c.Query("status"))
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// RegionMountDevices POST /api/v1/regions/:id/devices
func (h *CatalogHandler) RegionMountDevices(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in mountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := h.svc.MountRegionDevices(id, in.DeviceIDs); err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// RegionUnmountDevices DELETE /api/v1/regions/:id/devices
func (h *CatalogHandler) RegionUnmountDevices(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in mountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := h.svc.UnmountRegionDevices(id, in.DeviceIDs); err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// ---------------- 业务分组 ----------------

// GroupChildren GET /api/v1/groups/children?parentId=
func (h *CatalogHandler) GroupChildren(c *gin.Context) {
	list, err := h.svc.GroupChildren(parseParentQuery(c))
	if err != nil {
		response.Fail(c, 3000, "加载业务分组失败")
		return
	}
	response.OK(c, gin.H{"list": list})
}

// GroupCreate POST /api/v1/groups
func (h *CatalogHandler) GroupCreate(c *gin.Context) {
	var in catalogapp.NodeInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	g, err := h.svc.CreateGroup(in)
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, g)
}

// GroupUpdate PUT /api/v1/groups/:id
func (h *CatalogHandler) GroupUpdate(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in catalogapp.NodeInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	g, err := h.svc.UpdateGroup(id, in)
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, g)
}

// GroupMove PUT /api/v1/groups/:id/parent（body: parentId，空表示根）
func (h *CatalogHandler) GroupMove(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in moveInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	g, err := h.svc.MoveGroup(id, in.ParentID)
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, g)
}

// GroupDelete DELETE /api/v1/groups/:id
func (h *CatalogHandler) GroupDelete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteGroup(id); err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// GroupDevices GET /api/v1/groups/:id/devices
func (h *CatalogHandler) GroupDevices(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	count, _ := strconv.Atoi(c.DefaultQuery("count", "15"))
	list, total, err := h.svc.GroupDevices(id, page, count, c.Query("query"), c.Query("protocol"), c.Query("status"))
	if err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// GroupMountDevices POST /api/v1/groups/:id/devices
func (h *CatalogHandler) GroupMountDevices(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in mountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := h.svc.MountGroupDevices(id, in.DeviceIDs); err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// GroupUnmountDevices DELETE /api/v1/groups/:id/devices
func (h *CatalogHandler) GroupUnmountDevices(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in mountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := h.svc.UnmountGroupDevices(id, in.DeviceIDs); err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// ---------------- 区划编码映射 ----------------

// ListMappings GET /api/v1/regions/code-mappings
func (h *CatalogHandler) ListMappings(c *gin.Context) {
	list, err := h.svc.ListMappings()
	if err != nil {
		response.Fail(c, 3000, "加载编码映射失败")
		return
	}
	response.OK(c, gin.H{"list": list})
}

// UpsertMapping PUT /api/v1/regions/code-mappings
func (h *CatalogHandler) UpsertMapping(c *gin.Context) {
	var in mappingInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := h.svc.UpsertMappingByCode(in.RegionCode, in.GBCode); err != nil {
		response.Fail(c, catalogErrCode(err), err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// DeleteMapping DELETE /api/v1/regions/code-mappings/:id（id=区划节点 id）
func (h *CatalogHandler) DeleteMapping(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteMapping(id); err != nil {
		response.Fail(c, 3000, "删除编码映射失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

// CatalogPreview GET /api/v1/catalog/preview（当前目录的国标视图，供级联/预览）
func (h *CatalogHandler) CatalogPreview(c *gin.Context) {
	list, err := h.svc.BuildCatalog()
	if err != nil {
		response.Fail(c, 3000, "生成国标目录失败")
		return
	}
	response.OK(c, gin.H{"list": list})
}

func catalogErrCode(err error) int {
	switch {
	case errors.Is(err, catalogapp.ErrRegionNotFound), errors.Is(err, catalogapp.ErrGroupNotFound):
		return 3404
	case errors.Is(err, catalogapp.ErrCodeRequired),
		errors.Is(err, catalogapp.ErrNameRequired),
		errors.Is(err, catalogapp.ErrCodeExists),
		errors.Is(err, catalogapp.ErrGBCodeExists),
		errors.Is(err, catalogapp.ErrGroupRootType),
		errors.Is(err, catalogapp.ErrGroupChildType),
		errors.Is(err, catalogapp.ErrGroupDictInvalid),
		errors.Is(err, catalogapp.ErrGroupRootMissing),
		errors.Is(err, catalogapp.ErrGroupCannotMount),
		errors.Is(err, catalogapp.ErrNoDevices),
		errors.Is(err, catalogapp.ErrDeviceNotFound),
		errors.Is(err, catalogapp.ErrMoveCycle),
		errors.Is(err, catalogapp.ErrRegionMoveParent):
		return http.StatusBadRequest
	default:
		return 3000
	}
}
