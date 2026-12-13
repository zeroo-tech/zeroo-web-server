package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	accesstokenapp "zweb-server/internal/application/accesstoken"
	"zweb-server/internal/interfaces/http/response"
)

// AccessTokenHandler 接入鉴权（对外接入密钥）接口。
type AccessTokenHandler struct {
	svc *accesstokenapp.Service
}

func NewAccessTokenHandler(svc *accesstokenapp.Service) *AccessTokenHandler {
	return &AccessTokenHandler{svc: svc}
}

// List GET /api/v1/access-tokens?page=&count= （Token 已掩码）
func (h *AccessTokenHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	count, _ := strconv.Atoi(c.DefaultQuery("count", "15"))
	list, total, err := h.svc.List(page, count)
	if err != nil {
		response.Fail(c, 7220, "加载接入密钥失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

type accessTokenCreateReq struct {
	Name    string `json:"name"`
	Token   string `json:"token"`
	Remark  string `json:"remark"`
	Enabled *bool  `json:"enabled"`
}

// Create POST /api/v1/access-tokens 返回完整 Token（仅此一次）
func (h *AccessTokenHandler) Create(c *gin.Context) {
	var req accessTokenCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	row, err := h.svc.Create(accesstokenapp.CreateInput{
		Name: req.Name, Token: req.Token, Remark: req.Remark, Enabled: enabled,
	})
	if err != nil {
		response.Fail(c, 7220, err.Error())
		return
	}
	response.OK(c, row)
}

type accessTokenUpdateReq struct {
	Name    string `json:"name"`
	Remark  string `json:"remark"`
	Enabled *bool  `json:"enabled"`
}

// Update PUT /api/v1/access-tokens/:id
func (h *AccessTokenHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "密钥 ID 非法")
		return
	}
	var req accessTokenUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	row, err := h.svc.Update(id, req.Name, req.Remark, enabled)
	if err != nil {
		response.Fail(c, 7220, err.Error())
		return
	}
	response.OK(c, row)
}

type accessTokenEnabledReq struct {
	Enabled bool `json:"enabled"`
}

// SetEnabled PUT /api/v1/access-tokens/:id/enabled
func (h *AccessTokenHandler) SetEnabled(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "密钥 ID 非法")
		return
	}
	var req accessTokenEnabledReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := h.svc.SetEnabled(id, req.Enabled); err != nil {
		response.Fail(c, 7220, err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// Reset POST /api/v1/access-tokens/:id/reset 返回新 Token（仅此一次）
func (h *AccessTokenHandler) Reset(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "密钥 ID 非法")
		return
	}
	token, err := h.svc.Reset(id)
	if err != nil {
		response.Fail(c, 7220, err.Error())
		return
	}
	response.OK(c, gin.H{"token": token})
}

// Delete DELETE /api/v1/access-tokens/:id
func (h *AccessTokenHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "密钥 ID 非法")
		return
	}
	if err := h.svc.Delete(id); err != nil {
		response.Fail(c, 7220, err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true})
}
