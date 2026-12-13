// Package gbconfig 国标 SIP 配置应用服务：读写单行配置（切片 G）。
// application 只依赖 domain/gbconfig。
package gbconfig

import (
	"errors"
	"strings"

	domaingb "zweb-server/internal/domain/gbconfig"
)

var (
	ErrDeviceIDRequired = errors.New("请填写平台国标编号")
	ErrPortInvalid      = errors.New("SIP 端口需在 1-65535 之间")
)

// Service 国标配置应用服务。
type Service struct {
	repo domaingb.Repository
}

func NewService(repo domaingb.Repository) *Service { return &Service{repo: repo} }

// Get 读取配置；无记录时返回带默认值的空配置（Port 5060 / UDP）。
func (s *Service) Get() (*domaingb.Config, error) {
	c, err := s.repo.Get()
	if err != nil {
		return nil, err
	}
	if c == nil {
		return &domaingb.Config{Port: 5060, Transport: "UDP", StreamMode: "UDP", RequirePreRegister: true}, nil
	}
	return c, nil
}

// Save 校验并保存；密码留空表示不修改。
func (s *Service) Save(in *domaingb.Config) (*domaingb.Config, error) {
	in.IP = strings.TrimSpace(in.IP)
	in.Domain = strings.TrimSpace(in.Domain)
	in.DeviceID = strings.TrimSpace(in.DeviceID)
	if in.DeviceID == "" {
		return nil, ErrDeviceIDRequired
	}
	if in.Port <= 0 || in.Port > 65535 {
		return nil, ErrPortInvalid
	}
	if in.Transport == "" {
		in.Transport = "UDP"
	}
	if in.StreamMode == "" {
		in.StreamMode = "UDP"
	}
	existing, err := s.repo.Get()
	if err != nil {
		return nil, err
	}
	if in.Password == "" && existing != nil {
		in.Password = existing.Password
	}
	if err := s.repo.Update(in); err != nil {
		return nil, err
	}
	return s.Get()
}
