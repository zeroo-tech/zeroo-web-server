// Package gbconfig 国标 SIP 配置应用服务：读写单行配置（切片 G）。
// application 只依赖 domain/gbconfig（与 domain/catalog 的根区划校验通过接口注入）。
package gbconfig

import (
	"errors"
	"fmt"
	"strings"

	domcatalog "zweb-server/internal/domain/catalog"
	"zweb-server/internal/domain/gbcode"
	domaingb "zweb-server/internal/domain/gbconfig"
)

var (
	ErrDeviceIDRequired = errors.New("请填写平台国标编号")
	ErrDeviceIDInvalid  = errors.New("平台国标编号必须为 20 位数字")
	ErrDeviceIDType     = errors.New("平台国标编号类型编码（11-13 位）应为 200–211（平台设备）")
	ErrDeviceIDDict     = errors.New("平台国标编号行业编码（9-10 位）或网络标识（第 14 位）不在国标字典内")
	ErrPortInvalid      = errors.New("SIP 端口需在 1-65535 之间")
)

// RegionProvider 根区划读取能力（由装配层注入目录仓储；可空，空则跳过根区划一致性校验）。
type RegionProvider interface {
	ListAllRegions() ([]*domcatalog.Region, error)
}

// Service 国标配置应用服务。
type Service struct {
	repo    domaingb.Repository
	regions RegionProvider
}

func NewService(repo domaingb.Repository) *Service { return &Service{repo: repo} }

// SetRegionProvider 注入根区划读取能力（用于平台编号中心编码与根区划一致性校验）。
func (s *Service) SetRegionProvider(p RegionProvider) { s.regions = p }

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
// 平台国标编号校验（R5/R9）：20 位、类型 200-211、行业与网络在字典内、中心编码与根区划一致。
func (s *Service) Save(in *domaingb.Config) (*domaingb.Config, error) {
	in.IP = strings.TrimSpace(in.IP)
	in.Domain = strings.TrimSpace(in.Domain)
	in.DeviceID = strings.TrimSpace(in.DeviceID)
	if in.DeviceID == "" {
		return nil, ErrDeviceIDRequired
	}
	if !gbcode.Valid(in.DeviceID) {
		return nil, ErrDeviceIDInvalid
	}
	parts, _ := gbcode.Decode(in.DeviceID)
	if !gbcode.ValidPlatformType(parts.Type) {
		return nil, ErrDeviceIDType
	}
	if !gbcode.ValidIndustry(parts.Industry) || !gbcode.ValidNetwork(parts.Network) {
		return nil, ErrDeviceIDDict
	}
	if in.Port <= 0 || in.Port > 65535 {
		return nil, ErrPortInvalid
	}
	if in.Domain == "" {
		// 国标域默认取编号前 10 位（中心 8 + 行业 2）。
		in.Domain = in.DeviceID[:10]
	}
	if err := s.checkRootRegion(parts.Center); err != nil {
		return nil, err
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

// checkRootRegion 平台编号中心编码须落在某个根区划内（中心前 N 位 = 根区划码）。
// 未建区划树时不校验（允许先配平台再建区划）。
func (s *Service) checkRootRegion(center string) error {
	if s.regions == nil {
		return nil
	}
	regions, err := s.regions.ListAllRegions()
	if err != nil {
		return err
	}
	var roots []*domcatalog.Region
	for _, r := range regions {
		if r.ParentID == nil {
			roots = append(roots, r)
		}
	}
	if len(roots) == 0 {
		return nil
	}
	for _, r := range roots {
		if len(r.Code) <= len(center) && center[:len(r.Code)] == r.Code {
			return nil
		}
	}
	root := roots[0]
	return fmt.Errorf("平台国标编号的中心编码（%s）与根区划「%s」（%s）不一致，请检查编号或区划树", center, root.Name, root.Code)
}
