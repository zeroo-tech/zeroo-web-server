package config

import (
	"net"
	"strconv"

	"github.com/spf13/viper"
)

// Config 应用配置（对应 configs/config.yaml）。
type Config struct {
	Server ServerConfig `mapstructure:"server"`
	MySQL  MySQLConfig  `mapstructure:"mysql"`
	Redis  RedisConfig  `mapstructure:"redis"`
	JWT    JWTConfig    `mapstructure:"jwt"`
	Agent  AgentConfig  `mapstructure:"agent"`
}

type ServerConfig struct {
	Port int    `mapstructure:"port"`
	Mode string `mapstructure:"mode"`
}

// AgentConfig 是本地协议宿主（zero-agent）的托管配置。
//   - mode=local（默认）：zws-server 启动时自动拉起并守护 zero-agent；
//   - mode=remote：agent 由外部单独部署，server 不派生进程；
//   - mode=off：不启用 agent。
type AgentConfig struct {
	Mode    string   `mapstructure:"mode"`
	Exe     string   `mapstructure:"exe"`
	Config  string   `mapstructure:"config"`
	Token   string   `mapstructure:"token"` // 空则用 ZWS_AGENT_TOKEN 环境变量
	Args    []string `mapstructure:"args"`
}

// MySQLConfig 数据库连接参数。字符集固定 utf8mb4（不开放配置）。
type MySQLConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	Database string `mapstructure:"database"`
}

// RedisConfig Redis 连接参数（单库，db 固定 0）。
type RedisConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Password string `mapstructure:"password"`
}

// Addr 返回 Redis 连接地址；未配置时为空。
func (c RedisConfig) Addr() string {
	if c.Host == "" || c.Port <= 0 {
		return ""
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

type JWTConfig struct {
	Secret      string `mapstructure:"secret"`
	ExpireHours int    `mapstructure:"expire_hours"`
}

// Load 从指定路径加载配置（yaml）。
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return nil, err
	}
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
