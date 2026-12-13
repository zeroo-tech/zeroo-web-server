package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	infraapp "zweb-server/internal/application/infra"
	domaininfra "zweb-server/internal/domain/infra"
	"zweb-server/internal/interfaces/http/response"
)

// InfraHandler 基础设施配置接口（对象存储 / MQTT）。
type InfraHandler struct {
	svc *infraapp.Service
}

func NewInfraHandler(svc *infraapp.Service) *InfraHandler { return &InfraHandler{svc: svc} }

// GetObjectStore GET /api/v1/infra/object-store 读取对象存储配置（SecretKey 不回填）。
func (h *InfraHandler) GetObjectStore(c *gin.Context) {
	cfg, err := h.svc.GetObjectStore()
	if err != nil {
		response.Fail(c, 7100, "读取对象存储配置失败")
		return
	}
	response.OK(c, cfg)
}

type objectStoreReq struct {
	Enabled    bool   `json:"enabled"`
	Endpoint   string `json:"endpoint"`
	Bucket     string `json:"bucket"`
	AccessKey  string `json:"accessKey"`
	SecretKey  string `json:"secretKey"`
	UseSSL     bool   `json:"useSSL"`
	PublicBase string `json:"publicBase"`
}

// SaveObjectStore PUT /api/v1/infra/object-store 保存对象存储配置（SecretKey 留空=不修改）。
func (h *InfraHandler) SaveObjectStore(c *gin.Context) {
	var req objectStoreReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	saved, err := h.svc.SaveObjectStore(&domaininfra.ObjectStoreConfig{
		Enabled: req.Enabled,
		Endpoint: req.Endpoint, Bucket: req.Bucket,
		AccessKey: req.AccessKey, SecretKey: req.SecretKey,
		UseSSL: req.UseSSL, PublicBase: req.PublicBase,
	})
	if err != nil {
		response.Fail(c, 7100, err.Error())
		return
	}
	response.OK(c, saved)
}

// CheckObjectStore POST /api/v1/infra/object-store/check 对已保存配置做 TCP 端口探测。
func (h *InfraHandler) CheckObjectStore(c *gin.Context) {
	res, err := h.svc.CheckObjectStore()
	if err != nil {
		response.Fail(c, 7100, "检查失败")
		return
	}
	response.OK(c, res)
}

// GetMQTT GET /api/v1/infra/mqtt 读取 MQTT 配置（密码不回填）。
func (h *InfraHandler) GetMQTT(c *gin.Context) {
	cfg, err := h.svc.GetMQTT()
	if err != nil {
		response.Fail(c, 7101, "读取 MQTT 配置失败")
		return
	}
	response.OK(c, cfg)
}

type mqttReq struct {
	Enabled     bool   `json:"enabled"`
	Broker      string `json:"broker"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	TopicPrefix string `json:"topicPrefix"`
}

// SaveMQTT PUT /api/v1/infra/mqtt 保存 MQTT 配置（密码留空=不修改）。
func (h *InfraHandler) SaveMQTT(c *gin.Context) {
	var req mqttReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	saved, err := h.svc.SaveMQTT(&domaininfra.MQTTConfig{
		Enabled: req.Enabled, Broker: req.Broker,
		Username: req.Username, Password: req.Password,
		TopicPrefix: req.TopicPrefix,
	})
	if err != nil {
		response.Fail(c, 7101, err.Error())
		return
	}
	response.OK(c, saved)
}

// CheckMQTT POST /api/v1/infra/mqtt/check 对已保存配置的 Broker 做 TCP 端口探测。
func (h *InfraHandler) CheckMQTT(c *gin.Context) {
	res, err := h.svc.CheckMQTT()
	if err != nil {
		response.Fail(c, 7101, "检查失败")
		return
	}
	response.OK(c, res)
}

// DatabaseOverview GET /api/v1/infra/database 读取 MySQL/Redis 配置与运行时状态（密码不回填）。
func (h *InfraHandler) DatabaseOverview(c *gin.Context) {
	response.OK(c, h.svc.DatabaseOverview())
}

type mysqlReq struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
}

// SaveMySQL PUT /api/v1/infra/mysql 保存 MySQL 配置到 config.yaml（密码留空=不修改；重启生效）。
func (h *InfraHandler) SaveMySQL(c *gin.Context) {
	var req mysqlReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	view, err := h.svc.SaveMySQL(infraapp.MySQLInput{
		Host: req.Host, Port: req.Port, User: req.User, Password: req.Password,
		Database: req.Database,
	})
	if err != nil {
		response.Fail(c, 7102, err.Error())
		return
	}
	response.OK(c, view)
}

type redisReq struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Password string `json:"password"`
}

// SaveRedis PUT /api/v1/infra/redis 保存 Redis 配置到 config.yaml（密码留空=不修改；重启生效）。
func (h *InfraHandler) SaveRedis(c *gin.Context) {
	var req redisReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	view, err := h.svc.SaveRedis(infraapp.RedisInput{
		Host: req.Host, Port: req.Port, Password: req.Password,
	})
	if err != nil {
		response.Fail(c, 7103, err.Error())
		return
	}
	response.OK(c, view)
}
