package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Body 统一响应体：code=0 成功，非 0 为业务错误。
type Body struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data,omitempty"`
}

// OK 成功响应。
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Body{Code: 0, Msg: "ok", Data: data})
}

// Fail 业务失败响应（HTTP 200，code 非 0，便于前端统一处理）。
func Fail(c *gin.Context, code int, msg string) {
	c.JSON(http.StatusOK, Body{Code: code, Msg: msg})
}

// Unauthorized 未认证（HTTP 401）。
func Unauthorized(c *gin.Context, msg string) {
	c.JSON(http.StatusUnauthorized, Body{Code: http.StatusUnauthorized, Msg: msg})
}
