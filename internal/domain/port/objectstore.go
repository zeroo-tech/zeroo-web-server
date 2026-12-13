//go:build plugaccess

package port

import (
	"context"
	"time"
)

// ObjectStore 对象存储端口（事件图片归档）。
type ObjectStore interface {
	// Enabled 是否已配置可用（provider/endpoint/bucket）。
	Enabled() bool
	// PublicURL 生成对象直链（公网前缀或 path-style 直连）。
	PublicURL(key string) string
	// PresignGet 生成对象下载预签名 URL。
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}
