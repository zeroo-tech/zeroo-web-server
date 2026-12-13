//go:build plugaccess

package agent

import "errors"

// 应用层错误。
var (
	ErrAgentNotFound  = errors.New("agent 不存在")
	ErrPluginNotFound = errors.New("插件不存在")
)
