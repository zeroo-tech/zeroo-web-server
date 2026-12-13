// Package infra 基础设施配置应用服务：对象存储 / MQTT 单行配置读写、校验与连通性检查（切片 G）。
// application 只依赖 domain/infra；端口探测经 Prober 接口由 infrastructure 实现。
package infra

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"

	"zweb-server/internal/config"
	domaininfra "zweb-server/internal/domain/infra"
)

var (
	ErrEndpointRequired  = errors.New("启用对象存储时 Endpoint 必填")
	ErrBucketRequired    = errors.New("启用对象存储时 Bucket 必填")
	ErrAccessKeyRequired = errors.New("启用对象存储时 AccessKey 必填")
	ErrBrokerRequired    = errors.New("启用 MQTT 时 Broker 必填")
	ErrMySQLFields       = errors.New("Host / Port / User / Database 不能为空")
	ErrRedisFields       = errors.New("Host / Port 不能为空")
)

// Prober 连通性探测（TCP 端口）。
type Prober interface {
	Probe(addr string) error
}

// Pinger 运行时连通性探测（MySQL/Redis 当前连接）。
type Pinger interface {
	Ping() error
}

// ConfigWriter 回写 configs/config.yaml 的指定段落（MySQL/Redis 部署配置）。
type ConfigWriter interface {
	UpdateSection(section string, values map[string]any) error
}

// CheckResult 连通性检查结果。
type CheckResult struct {
	OK      bool   `json:"ok"`
	Address string `json:"address"`
	Error   string `json:"error,omitempty"`
}

// Status 运行时状态。
type Status struct {
	Online bool   `json:"online"`
	Error  string `json:"error"`
}

// MySQLView MySQL 配置与运行时状态（密码不出参）。
type MySQLView struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Database string `json:"database"`
	Status   Status `json:"status"`
}

// RedisView Redis 配置与运行时状态（密码不出参）。
type RedisView struct {
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Status Status `json:"status"`
}

// DatabaseOverview MySQL / Redis 配置与状态汇总。
type DatabaseOverview struct {
	RestartRequired bool      `json:"restartRequired"`
	MySQL           MySQLView `json:"mysql"`
	Redis           RedisView `json:"redis"`
}

// MySQLInput MySQL 保存入参。
type MySQLInput struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
}

// RedisInput Redis 保存入参。
type RedisInput struct {
	Host     string
	Port     int
	Password string
}

// Service 基础设施配置应用服务。
type Service struct {
	repo   domaininfra.Repository
	prober Prober

	cfg        *config.Config
	writer     ConfigWriter
	mysqlPing  Pinger
	redisPing  Pinger

	mu              sync.Mutex
	restartRequired bool
	// redisRuntimeConfigured 启动时 Redis 是否已配置（探测客户端按启动配置建连）。
	redisRuntimeConfigured bool
}

func NewService(
	repo domaininfra.Repository,
	prober Prober,
	cfg *config.Config,
	writer ConfigWriter,
	mysqlPing, redisPing Pinger,
) *Service {
	return &Service{
		repo: repo, prober: prober,
		cfg: cfg, writer: writer, mysqlPing: mysqlPing, redisPing: redisPing,
		redisRuntimeConfigured: cfg != nil && cfg.Redis.Addr() != "",
	}
}

// ===== 对象存储 =====

// GetObjectStore 读取对象存储配置；无记录返回默认值。
func (s *Service) GetObjectStore() (*domaininfra.ObjectStoreConfig, error) {
	c, err := s.repo.GetObjectStore()
	if err != nil {
		return nil, err
	}
	if c == nil {
		return domaininfra.DefaultObjectStore(), nil
	}
	return c, nil
}

// SaveObjectStore 校验并保存对象存储配置；SecretKey 留空表示不修改。
func (s *Service) SaveObjectStore(in *domaininfra.ObjectStoreConfig) (*domaininfra.ObjectStoreConfig, error) {
	in.Endpoint = strings.TrimSpace(in.Endpoint)
	in.Bucket = strings.TrimSpace(in.Bucket)
	in.AccessKey = strings.TrimSpace(in.AccessKey)
	in.PublicBase = strings.TrimSpace(in.PublicBase)
	if in.Enabled {
		if in.Endpoint == "" {
			return nil, ErrEndpointRequired
		}
		if in.Bucket == "" {
			return nil, ErrBucketRequired
		}
		if in.AccessKey == "" {
			return nil, ErrAccessKeyRequired
		}
	}
	existing, err := s.repo.GetObjectStore()
	if err != nil {
		return nil, err
	}
	if in.SecretKey == "" && existing != nil {
		in.SecretKey = existing.SecretKey
	}
	in.ID = 1
	if err := s.repo.SaveObjectStore(in); err != nil {
		return nil, err
	}
	return s.GetObjectStore()
}

// CheckObjectStore 对已保存配置做 TCP 端口探测（不校验凭据）。
func (s *Service) CheckObjectStore() (*CheckResult, error) {
	cfg, err := s.GetObjectStore()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return &CheckResult{Error: "对象存储未启用"}, nil
	}
	addr := tcpAddress(cfg.Endpoint, cfg.UseSSL, 80, 443)
	if addr == "" {
		return &CheckResult{Error: "Endpoint 为空"}, nil
	}
	if err := s.prober.Probe(addr); err != nil {
		return &CheckResult{Address: addr, Error: err.Error()}, nil
	}
	return &CheckResult{OK: true, Address: addr}, nil
}

// ===== MQTT =====

// GetMQTT 读取 MQTT 配置；无记录返回默认值。
func (s *Service) GetMQTT() (*domaininfra.MQTTConfig, error) {
	c, err := s.repo.GetMQTT()
	if err != nil {
		return nil, err
	}
	if c == nil {
		return domaininfra.DefaultMQTT(), nil
	}
	return c, nil
}

// SaveMQTT 校验并保存 MQTT 配置；密码留空表示不修改。
func (s *Service) SaveMQTT(in *domaininfra.MQTTConfig) (*domaininfra.MQTTConfig, error) {
	in.Broker = strings.TrimSpace(in.Broker)
	in.Username = strings.TrimSpace(in.Username)
	in.TopicPrefix = strings.TrimSpace(in.TopicPrefix)
	if in.Enabled && in.Broker == "" {
		return nil, ErrBrokerRequired
	}
	if in.TopicPrefix == "" {
		in.TopicPrefix = "zws/events"
	}
	existing, err := s.repo.GetMQTT()
	if err != nil {
		return nil, err
	}
	if in.Password == "" && existing != nil {
		in.Password = existing.Password
	}
	in.ID = 1
	if err := s.repo.SaveMQTT(in); err != nil {
		return nil, err
	}
	return s.GetMQTT()
}

// CheckMQTT 对已保存配置的 Broker 做 TCP 端口探测（不校验凭据）。
func (s *Service) CheckMQTT() (*CheckResult, error) {
	cfg, err := s.GetMQTT()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return &CheckResult{Error: "MQTT 未启用"}, nil
	}
	addr := mqttAddress(cfg.Broker)
	if addr == "" {
		return &CheckResult{Error: "Broker 为空"}, nil
	}
	if err := s.prober.Probe(addr); err != nil {
		return &CheckResult{Address: addr, Error: err.Error()}, nil
	}
	return &CheckResult{OK: true, Address: addr}, nil
}

// ===== MySQL / Redis（部署配置 configs/config.yaml，保存后重启生效） =====

// DatabaseOverview 返回 MySQL / Redis 配置与运行时状态（密码不出参）。
func (s *Service) DatabaseOverview() *DatabaseOverview {
	s.mu.Lock()
	my := s.cfg.MySQL
	rd := s.cfg.Redis
	restart := s.restartRequired
	s.mu.Unlock()
	return &DatabaseOverview{
		RestartRequired: restart,
		MySQL: MySQLView{
			Host: my.Host, Port: my.Port, User: my.User, Database: my.Database,
			Status: pingStatus(s.mysqlPing),
		},
		Redis: RedisView{
			Host: rd.Host, Port: rd.Port,
			Status: s.redisStatus(),
		},
	}
}

// SaveMySQL 校验并写回 config.yaml 的 mysql 段；密码留空表示不修改。保存后需重启生效。
func (s *Service) SaveMySQL(in MySQLInput) (*MySQLView, error) {
	in.Host = strings.TrimSpace(in.Host)
	in.User = strings.TrimSpace(in.User)
	in.Database = strings.TrimSpace(in.Database)
	if in.Host == "" || in.Port <= 0 || in.User == "" || in.Database == "" {
		return nil, ErrMySQLFields
	}
	if s.writer == nil {
		return nil, errors.New("配置文件不可写")
	}
	s.mu.Lock()
	password := in.Password
	if password == "" {
		password = s.cfg.MySQL.Password
	}
	s.mu.Unlock()
	if err := s.writer.UpdateSection("mysql", map[string]any{
		"host":     in.Host,
		"port":     in.Port,
		"user":     in.User,
		"password": password,
		"database": in.Database,
	}); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cfg.MySQL = config.MySQLConfig{
		Host: in.Host, Port: in.Port, User: in.User, Password: password,
		Database: in.Database,
	}
	s.restartRequired = true
	my := s.cfg.MySQL
	s.mu.Unlock()
	return &MySQLView{
		Host: my.Host, Port: my.Port, User: my.User, Database: my.Database,
		Status: pingStatus(s.mysqlPing),
	}, nil
}

// SaveRedis 校验并写回 config.yaml 的 redis 段；密码留空表示不修改。保存后需重启生效。
func (s *Service) SaveRedis(in RedisInput) (*RedisView, error) {
	in.Host = strings.TrimSpace(in.Host)
	if in.Host == "" || in.Port <= 0 {
		return nil, ErrRedisFields
	}
	if s.writer == nil {
		return nil, errors.New("配置文件不可写")
	}
	s.mu.Lock()
	password := in.Password
	if password == "" {
		password = s.cfg.Redis.Password
	}
	s.mu.Unlock()
	if err := s.writer.UpdateSection("redis", map[string]any{
		"host":     in.Host,
		"port":     in.Port,
		"password": password,
	}); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cfg.Redis = config.RedisConfig{
		Host: in.Host, Port: in.Port, Password: password,
	}
	s.restartRequired = true
	rd := s.cfg.Redis
	s.mu.Unlock()
	return &RedisView{
		Host: rd.Host, Port: rd.Port,
		Status: s.redisStatus(),
	}, nil
}

func pingStatus(p Pinger) Status {
	if p == nil {
		return Status{Error: "未初始化"}
	}
	if err := p.Ping(); err != nil {
		return Status{Error: err.Error()}
	}
	return Status{Online: true}
}

// redisStatus 当前运行态：启动时未配置 Redis 时，保存后需重启才生效。
func (s *Service) redisStatus() Status {
	s.mu.Lock()
	configured := s.cfg.Redis.Addr() != ""
	restart := s.restartRequired
	runtimeConfigured := s.redisRuntimeConfigured
	s.mu.Unlock()
	if !configured {
		return Status{Error: "未配置"}
	}
	if !runtimeConfigured {
		if restart {
			return Status{Error: "已保存，重启后生效"}
		}
		return Status{Error: "未配置"}
	}
	return pingStatus(s.redisPing)
}

// ===== 地址解析 =====

// tcpAddress 解析 "host[:port]" / "scheme://host[:port][/path]"；缺省端口按 useSSL 取 plain/ssl。
func tcpAddress(raw string, useSSL bool, plainPort, sslPort int) string {
	host, port := splitHostPort(raw)
	if host == "" {
		return ""
	}
	if port == "" {
		if useSSL {
			port = strconv.Itoa(sslPort)
		} else {
			port = strconv.Itoa(plainPort)
		}
	}
	return net.JoinHostPort(host, port)
}

// mqttAddress 解析 Broker 地址；缺省端口 tcp=1883 / ssl=8883。
func mqttAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	scheme := "tcp"
	if i := strings.Index(raw, "://"); i >= 0 {
		scheme = strings.ToLower(raw[:i])
		raw = raw[i+3:]
	}
	if i := strings.IndexByte(raw, '/'); i >= 0 {
		raw = raw[:i]
	}
	host, port := raw, ""
	if h, p, err := net.SplitHostPort(raw); err == nil {
		host, port = h, p
	}
	if port == "" {
		switch scheme {
		case "ssl", "tls", "mqtts":
			port = "8883"
		default:
			port = "1883"
		}
	}
	return net.JoinHostPort(host, port)
}

// splitHostPort 去 scheme/路径后拆分 host:port（无端口时 port 为空）。
func splitHostPort(raw string) (host, port string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if i := strings.Index(raw, "://"); i >= 0 {
		raw = raw[i+3:]
	}
	if i := strings.IndexByte(raw, '/'); i >= 0 {
		raw = raw[:i]
	}
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		raw = raw[:i]
	}
	if h, p, err := net.SplitHostPort(raw); err == nil {
		return h, p
	}
	return raw, ""
}
