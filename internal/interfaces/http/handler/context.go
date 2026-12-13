package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

// currentUID 取鉴权中间件写入的用户 id（JWT claims 解析后通常是 float64）。
func currentUID(c *gin.Context) int64 {
	v, ok := c.Get("uid")
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case string:
		id, _ := strconv.ParseInt(n, 10, 64)
		return id
	default:
		return 0
	}
}
