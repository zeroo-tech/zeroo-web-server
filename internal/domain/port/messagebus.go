//go:build plugaccess

package port

import "context"

// MessageHandler 主题消息处理回调。
type MessageHandler func(topic string, payload []byte)

// MessageBus 消息总线端口（MQTT）。插件将事件发布到主题，平台订阅后入库。
type MessageBus interface {
	// Subscribe 订阅主题（支持共享订阅 `$share/<group>/<prefix>/#`）。
	Subscribe(ctx context.Context, topic string, handler MessageHandler) error
	Close() error
}
