package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"zweb-server/internal/application/auth"
	"zweb-server/internal/interfaces/http/response"
)

// AuthHandler 认证接口。
type AuthHandler struct {
	svc *auth.Service
}

func NewAuthHandler(svc *auth.Service) *AuthHandler { return &AuthHandler{svc: svc} }

type loginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// Login POST /api/v1/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请输入用户名和密码")
		return
	}
	result, err := h.svc.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			response.Fail(c, 1001, "用户名或密码错误")
		case errors.Is(err, auth.ErrUserDisabled):
			response.Fail(c, 1002, "账号已被禁用")
		default:
			response.Fail(c, 1000, "登录失败，请稍后再试")
		}
		return
	}
	response.OK(c, result)
}

// Profile GET /api/v1/auth/profile
func (h *AuthHandler) Profile(c *gin.Context) {
	view, err := h.svc.Profile(c.Request.Context(), currentUID(c))
	if err != nil {
		response.Fail(c, 1003, "读取用户资料失败")
		return
	}
	response.OK(c, view)
}

// Logout POST /api/v1/auth/logout  JWT 无状态：客户端本地清 token 即可，服务端幂等确认。
func (h *AuthHandler) Logout(c *gin.Context) {
	response.OK(c, gin.H{"ok": true})
}
