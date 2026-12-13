package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	roleapp "zweb-server/internal/application/role"
	"zweb-server/internal/interfaces/http/response"
)

// RoleHandler 角色管理接口。
type RoleHandler struct {
	svc *roleapp.Service
}

func NewRoleHandler(svc *roleapp.Service) *RoleHandler { return &RoleHandler{svc: svc} }

// List GET /api/v1/roles
func (h *RoleHandler) List(c *gin.Context) {
	list, err := h.svc.List()
	if err != nil {
		response.Fail(c, 7210, "加载角色列表失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": len(list)})
}

// Menus GET /api/v1/roles/menus 可勾选的一级菜单定义
func (h *RoleHandler) Menus(c *gin.Context) {
	response.OK(c, gin.H{"list": h.svc.MenuOptions()})
}

type roleReq struct {
	Name  string   `json:"name"`
	Codes []string `json:"codes"`
}

// Create POST /api/v1/roles
func (h *RoleHandler) Create(c *gin.Context) {
	var req roleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	row, err := h.svc.Create(req.Name, req.Codes)
	if err != nil {
		response.Fail(c, 7210, err.Error())
		return
	}
	response.OK(c, row)
}

// Update PUT /api/v1/roles/:id
func (h *RoleHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "角色 ID 非法")
		return
	}
	var req roleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	row, err := h.svc.Update(id, req.Name, req.Codes)
	if err != nil {
		response.Fail(c, 7210, err.Error())
		return
	}
	response.OK(c, row)
}

// Delete DELETE /api/v1/roles/:id
func (h *RoleHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "角色 ID 非法")
		return
	}
	if err := h.svc.Delete(id); err != nil {
		response.Fail(c, 7210, err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true})
}
