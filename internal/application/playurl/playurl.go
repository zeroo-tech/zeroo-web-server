// Package playurl 为下发给播放端的地址追加防盗链签名（token/exp）。
//
// 设计：全局配置一个 Signer；未配置或未启用时 Append 原样返回，调用方零判断。
// 播放地址的拼装分散在 preview / playback / record 三个包，用包级签名器注入，
// 避免逐个构造函数透传依赖。
package playurl

import (
	"strconv"
	"strings"
)

// Signer 由基础设施层的密钥管理器实现。
type Signer interface {
	// Enabled 是否启用签名。
	Enabled() bool
	// SignToken 返回 app/stream 的签名 token 与过期时间（Unix 秒）。
	SignToken(app, stream string) (token string, exp int64, ok bool)
}

var current Signer

// Configure 注册全局签名器（启动时调用一次）。传 nil 表示禁用。
func Configure(s Signer) { current = s }

// Enabled 当前是否启用签名。
func Enabled() bool { return current != nil && current.Enabled() }

// Append 给 rawURL 追加 token/exp 查询参数；未启用或无法签名时原样返回。
// 已有查询串（如 rtsp 的 ?start= 或 flv 的 ?start=&end=）时用 & 追加。
func Append(rawURL, app, stream string) string {
	if rawURL == "" || current == nil || !current.Enabled() {
		return rawURL
	}
	tok, exp, ok := current.SignToken(app, stream)
	if !ok || tok == "" {
		return rawURL
	}
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return rawURL + sep + "token=" + tok + "&exp=" + strconv.FormatInt(exp, 10)
}
