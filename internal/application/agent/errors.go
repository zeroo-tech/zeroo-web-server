//go:build plugaccess

package agent

import "errors"

// 应用层错误。
var (
	ErrAgentNotFound  = errors.New("agent 不存在")
	ErrPluginNotFound = errors.New("插件不存在")
	// ErrUnauthorized agent 上报口令无效（既非独占口令也非接入口令）。
	ErrUnauthorized = errors.New("agent 口令无效")
	// ErrAgentRevoked agent 已被吊销，拒绝上报与再接入。
	ErrAgentRevoked = errors.New("agent 已被吊销")
)
