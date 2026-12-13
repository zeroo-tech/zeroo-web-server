package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	dictapp "zweb-server/internal/application/dict"
	"zweb-server/internal/domain/dict"
	"zweb-server/internal/interfaces/http/response"
)

// DictHandler 数据字典接口。
type DictHandler struct {
	svc *dictapp.Service
}

func NewDictHandler(svc *dictapp.Service) *DictHandler { return &DictHandler{svc: svc} }

// Items GET /api/v1/dict/items?type=device_type&enabled=1
func (h *DictHandler) Items(c *gin.Context) {
	typeCode := c.Query("type")
	if typeCode == "" {
		response.Fail(c, http.StatusBadRequest, "缺少字典类型 type")
		return
	}
	enabledOnly := c.Query("enabled") == "1" || c.Query("enabled") == "true"
	items, err := h.svc.ListItems(c.Request.Context(), typeCode, enabledOnly)
	if err != nil {
		response.Fail(c, 2001, "读取字典失败")
		return
	}
	response.OK(c, gin.H{"list": items})
}

// ListTypes GET /api/v1/dict/types
func (h *DictHandler) ListTypes(c *gin.Context) {
	list, err := h.svc.ListTypes(c.Request.Context())
	if err != nil {
		response.Fail(c, 2001, "读取字典类型失败")
		return
	}
	response.OK(c, gin.H{"list": list})
}

// CreateType POST /api/v1/dict/types
func (h *DictHandler) CreateType(c *gin.Context) {
	var t dict.Type
	if err := c.ShouldBindJSON(&t); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	created, err := h.svc.CreateType(c.Request.Context(), &t)
	if err != nil {
		response.Fail(c, 2002, err.Error())
		return
	}
	response.OK(c, created)
}

// UpdateType PUT /api/v1/dict/types/:id
func (h *DictHandler) UpdateType(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "ID 非法")
		return
	}
	var t dict.Type
	if err := c.ShouldBindJSON(&t); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	t.ID = id
	if err := h.svc.UpdateType(c.Request.Context(), &t); err != nil {
		response.Fail(c, 2002, err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// DeleteType DELETE /api/v1/dict/types/:id
func (h *DictHandler) DeleteType(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "ID 非法")
		return
	}
	if err := h.svc.DeleteType(c.Request.Context(), id); err != nil {
		response.Fail(c, 2002, err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// CreateItem POST /api/v1/dict/items
func (h *DictHandler) CreateItem(c *gin.Context) {
	var it dict.Item
	if err := c.ShouldBindJSON(&it); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	created, err := h.svc.CreateItem(c.Request.Context(), &it)
	if err != nil {
		response.Fail(c, 2002, err.Error())
		return
	}
	response.OK(c, created)
}

// UpdateItem PUT /api/v1/dict/items/:id
func (h *DictHandler) UpdateItem(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "ID 非法")
		return
	}
	var it dict.Item
	if err := c.ShouldBindJSON(&it); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	it.ID = id
	if err := h.svc.UpdateItem(c.Request.Context(), &it); err != nil {
		response.Fail(c, 2002, err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

// DeleteItem DELETE /api/v1/dict/items/:id
func (h *DictHandler) DeleteItem(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "ID 非法")
		return
	}
	if err := h.svc.DeleteItem(c.Request.Context(), id); err != nil {
		response.Fail(c, 2002, err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}
