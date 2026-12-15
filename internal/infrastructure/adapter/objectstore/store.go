//go:build plugaccess

// Package objectstore MinIO 对象存储适配（事件图片归档直链/预签名）。切片 H。
package objectstore

import (
	"context"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"zweb-server/internal/domain/infra"
)

// Store 实现 port.ObjectStore。
type Store struct {
	client   *minio.Client
	endpoint string // 规范为 scheme://host:port
	bucket   string
	public   string
	enabled  bool
}

// New 依据对象存储配置构建客户端（MinIO / S3 兼容，固定 path-style）。
func New(cfg *infra.ObjectStoreConfig) (*Store, error) {
	if cfg == nil || !cfg.Enabled {
		return &Store{enabled: false}, nil
	}
	endpoint := normalizeEndpoint(cfg.Endpoint, cfg.UseSSL)
	bucket := strings.TrimSpace(cfg.Bucket)
	if endpoint == "" || bucket == "" {
		return &Store{enabled: false}, nil
	}
	opts := &minio.Options{
		Creds:       credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:      cfg.UseSSL,
		BucketLookup: minio.BucketLookupPath,
	}
	cli, err := minio.New(endpoint, opts)
	if err != nil {
		return nil, err
	}
	return &Store{
		client: cli, endpoint: endpoint, bucket: bucket,
		public: strings.TrimRight(strings.TrimSpace(cfg.PublicBase), "/"), enabled: true,
	}, nil
}

func (s *Store) Enabled() bool { return s != nil && s.enabled }

// PublicURL 直链：优先公网前缀，否则 path-style 直连 endpoint/bucket/key。
func (s *Store) PublicURL(key string) string {
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if key == "" {
		return ""
	}
	if s == nil {
		return ""
	}
	if s.public != "" {
		return s.public + "/" + s.bucket + "/" + key
	}
	return s.endpoint + "/" + s.bucket + "/" + key
}

func (s *Store) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if s == nil || !s.enabled || key == "" {
		return "", nil
	}
	u, err := s.client.PresignedGetObject(ctx, s.bucket, key, ttl, nil)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// AccessURL 生成对象的可访问地址（读路径用：每次现生成，不落库）。
// 配了公网前缀给稳定直链；否则现签一个短时效链接。未启用/空 key 返回空。
func (s *Store) AccessURL(ctx context.Context, key string, ttl time.Duration) string {
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if s == nil || !s.enabled || key == "" {
		return ""
	}
	if s.public != "" {
		return s.PublicURL(key)
	}
	u, err := s.PresignGet(ctx, key, ttl)
	if err != nil {
		return ""
	}
	return u
}

// RemoveObject 删除对象（尽力而为：对象不存在不视为错误）。未启用/空 key 直接返回。
func (s *Store) RemoveObject(ctx context.Context, key string) error {
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if s == nil || !s.enabled || key == "" {
		return nil
	}
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

// normalizeEndpoint 补全 scheme；MinIO 需要 host:port 或 scheme://host:port。
func normalizeEndpoint(endpoint string, useSSL bool) string {
	e := strings.TrimSpace(endpoint)
	if e == "" {
		return ""
	}
	if strings.Contains(e, "://") {
		return strings.TrimRight(e, "/")
	}
	scheme := "http://"
	if useSSL {
		scheme = "https://"
	}
	return scheme + strings.TrimRight(e, "/")
}
