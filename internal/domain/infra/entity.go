// Package infra 基础设施配置（切片 G，单行）：对象存储、消息队列（MQTT）。
// 为事件管道（图片归档、消息推送）提供配置；页面只做编辑与连通性检查。
package infra

// ObjectStoreConfig 对象存储配置（MinIO，S3 兼容）。
type ObjectStoreConfig struct {
	ID         int64  `json:"id"`
	Enabled    bool   `json:"enabled"`
	Endpoint   string `json:"endpoint"`
	Bucket     string `json:"bucket"`
	AccessKey  string `json:"accessKey"`
	SecretKey  string `json:"-"`
	UseSSL     bool   `json:"useSSL"`
	PublicBase string `json:"publicBase"`
	CreateTime string `json:"createTime"`
	UpdateTime string `json:"updateTime"`
}

// MQTTConfig 消息队列配置。
type MQTTConfig struct {
	ID          int64  `json:"id"`
	Enabled     bool   `json:"enabled"`
	Broker      string `json:"broker"`
	Username    string `json:"username"`
	Password    string `json:"-"`
	TopicPrefix string `json:"topicPrefix"`
	CreateTime  string `json:"createTime"`
	UpdateTime  string `json:"updateTime"`
}

// DefaultObjectStore 未配置时的默认值。
func DefaultObjectStore() *ObjectStoreConfig {
	return &ObjectStoreConfig{ID: 1}
}

// DefaultMQTT 未配置时的默认值。
func DefaultMQTT() *MQTTConfig {
	return &MQTTConfig{ID: 1, TopicPrefix: "zws/events"}
}

// Repository 配置仓储（单行，id=1）。
type Repository interface {
	// GetObjectStore 读取对象存储配置；不存在返回 (nil, nil)。
	GetObjectStore() (*ObjectStoreConfig, error)
	SaveObjectStore(c *ObjectStoreConfig) error

	// GetMQTT 读取 MQTT 配置；不存在返回 (nil, nil)。
	GetMQTT() (*MQTTConfig, error)
	SaveMQTT(c *MQTTConfig) error
}
