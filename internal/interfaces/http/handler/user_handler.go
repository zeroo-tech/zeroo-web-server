package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	userapp "zweb-server/internal/application/user"
	"zweb-server/internal/domain/user"
	"zweb-server/internal/interfaces/http/response"
)

// UserHandler 用户管理接口。
type UserHandler struct {
	svc *userapp.Service
}

func NewUserHandler(svc *userapp.Service) *UserHandler { return &UserHandler{svc: svc} }

// List GET /api/v1/users?page=&count=&query=&roleId=&status=
func (h *UserHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	count, _ := strconv.Atoi(c.DefaultQuery("count", "15"))
	roleID, _ := strconv.ParseInt(c.Query("roleId"), 10, 64)
	list, total, err := h.svc.List(page, count, user.ListFilter{
		Query: c.Query("query"), RoleID: roleID, Status: c.Query("status"),
	})
	if err != nil {
		response.Fail(c, 7200, "加载用户列表失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

type userCreateReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Nickname string `json:"nickname"`
	RoleID   int64  `json:"roleId"`
	Enabled  *bool  `json:"enabled"`
}

// Create POST /api/v1/users
func (h *UserHandler) Create(c *gin.Context) {
	var req userCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	created, err := h.svc.Create(userapp.CreateInput{
		Username: req.Username, Password: req.Password, Nickname: req.Nickname,
		RoleID: req.RoleID, Enabled: enabled,
	})
	if err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	response.OK(c, created)
}

type userUpdateReq struct {
	Nickname string `json:"nickname"`
	RoleID   int64  `json:"roleId"`
	Enabled  *bool  `json:"enabled"`
}

// Update PUT /api/v1/users/:id
func (h *UserHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "用户 ID 非法")
		return
	}
	var req userUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	updated, err := h.svc.Update(id, req.Nickname, req.RoleID, enabled, currentUID(c))
	if err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	response.OK(c, updated)
}

type userPasswordReq struct {
	Password string `json:"password"`
}

// ResetPassword PUT /api/v1/users/:id/password
func (h *UserHandler) ResetPassword(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "用户 ID 非法")
		return
	}
	var req userPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := h.svc.ResetPassword(id, req.Password); err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// Delete DELETE /api/v1/users/:id
func (h *UserHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "用户 ID 非法")
		return
	}
	if err := h.svc.Delete(id, currentUID(c)); err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true})
}
