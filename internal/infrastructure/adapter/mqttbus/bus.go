//go:build plugaccess

// Package mqttbus MQTT 消息总线适配（paho）。插件将 zws.event.v1 事件发布到主题，
// 平台以共享订阅 `$share/<group>/<prefix>/#` 消费后入库。切片 H。
package mqttbus

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"zweb-server/internal/domain/infra"
	"zweb-server/internal/domain/port"
)

// Bus 实现 port.MessageBus。
type Bus struct {
	client mqtt.Client
	qos    byte
}

// New 依据 MQTT 配置建立连接（broker 形如 tcp://host:1883）。
// ClientID 前缀 / KeepAlive / QoS 用固定合理值，不开放页面配置。
func New(cfg *infra.MQTTConfig) (*Bus, error) {
	if cfg == nil || !cfg.Enabled {
		return nil, fmt.Errorf("MQTT 未启用")
	}
	broker := strings.TrimSpace(cfg.Broker)
	if broker == "" {
		return nil, fmt.Errorf("MQTT Broker 为空")
	}
	const qos = 1
	opts := mqtt.NewClientOptions().
		AddBroker(broker).
		SetClientID("zws-" + randomSuffix()).
		SetKeepAlive(30 * time.Second).
		SetAutoReconnect(true).
		SetConnectRetry(true)
	if cfg.Username != "" {
		opts.SetUsername(cfg.Username)
	}
	if cfg.Password != "" {
		opts.SetPassword(cfg.Password)
	}
	client := mqtt.NewClient(opts)
	tok := client.Connect()
	tok.Wait()
	if err := tok.Error(); err != nil {
		return nil, fmt.Errorf("MQTT 连接失败: %w", err)
	}
	return &Bus{client: client, qos: byte(qos)}, nil
}

func (b *Bus) Subscribe(ctx context.Context, topic string, handler port.MessageHandler) error {
	tok := b.client.Subscribe(strings.TrimSpace(topic), b.qos, func(_ mqtt.Client, m mqtt.Message) {
		handler(m.Topic(), m.Payload())
	})
	tok.Wait()
	return tok.Error()
}

func (b *Bus) Close() error {
	if b.client != nil && b.client.IsConnected() {
		b.client.Disconnect(250)
	}
	return nil
}

func randomSuffix() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
