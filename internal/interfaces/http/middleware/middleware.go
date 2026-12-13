package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"zweb-server/internal/infrastructure/token"
	"zweb-server/internal/interfaces/http/response"
)

// CORS 开发期宽松跨域（前端 Vite 独立端口）。
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == "" {
			origin = "*"
		}
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}

// Auth JWT 鉴权中间件。
func Auth(issuer *token.Issuer) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		tokenStr := strings.TrimPrefix(header, "Bearer ")
		if tokenStr == "" || tokenStr == header {
			response.Unauthorized(c, "未登录或登录已过期")
			c.Abort()
			return
		}
		claims, err := issuer.Parse(tokenStr)
		if err != nil {
			response.Unauthorized(c, "登录已过期，请重新登录")
			c.Abort()
			return
		}
		c.Set("uid", claims["uid"])
		c.Set("username", claims["username"])
		c.Next()
	}
}
