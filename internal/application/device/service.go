package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/gbcode"
	"zweb-server/internal/domain/port"
)

var (
	ErrNameRequired      = errors.New("请输入设备名称")
	ErrBadProtocol       = errors.New("不支持的接入协议")
	ErrGBCodeRequired    = errors.New("请输入国标编号")
	ErrGBCodeInvalid     = errors.New("国标编号必须为 20 位数字")
	ErrGBCodeTypeInvalid = errors.New("国标编号类型编码（11-13 位）应为 111–143（设备/通道）")
	ErrGBCodeDictInvalid = errors.New("国标编号行业编码（9-10 位）或网络标识（第 14 位）不在国标字典内")
	ErrGBCodeExists      = errors.New("国标编号已存在")
	ErrONVIFAddrInvalid  = errors.New("请输入设备 IP")
	ErrONVIFAddrExists   = errors.New("该 IP:端口 已存在")
	ErrDeviceNotFound    = errors.New("设备不存在")
	ErrBadStorageKind    = errors.New("存储类型非法（cloud/device）")
)

const timeLayout = "2006-01-02 15:04:05"

// Service 设备应用服务。
// GBAllocator 本地国标码分配（平台前缀 + 序号原子取号）。未配置平台编码时返回错误。
type GBAllocator interface {
	NextDeviceGBCode() (string, error)
}

// RecordCleaner 设备录像清理（设备删除前调用：停录、删云端录像片段与计划；由装配层注入）。
type RecordCleaner interface {
	CleanDeviceRecordings(ctx context.Context, deviceID int64) error
}

// Service 设备应用服务。
type Service struct {
	repo        device.Repository
	allocator   GBAllocator
	provisioner port.DeviceProvisioner
	now         func() time.Time

	// 删设备前收集/删成功后清理该设备事件图片（由装配层注入；未注入时不处理）。
	collectImages func(ctx context.Context, deviceID int64) []string
	removeImages  func(keys []string)
	// 删设备前清理录像配置与云端录像（由装配层注入；未注入时不处理）。
	recordCleaner RecordCleaner
}

func NewService(repo device.Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// SetRecordCleaner 注入设备录像清理能力。
func (s *Service) SetRecordCleaner(c RecordCleaner) { s.recordCleaner = c }

// SetImageCleanup 注入设备事件图片清理钩子：collect 在删设备前收集待删图片 key
// （设备删除后事件随外键级联，须先收集）；remove 在删除成功后尽力删除对象存储文件。
func (s *Service) SetImageCleanup(collect func(ctx context.Context, deviceID int64) []string, remove func(keys []string)) {
	s.collectImages = collect
	s.removeImages = remove
}

// SetGBAllocator 注入国标码分配能力（可空：未注入则不给无码设备自动编码）。
func (s *Service) SetGBAllocator(a GBAllocator) { s.allocator = a }

// SetProvisioner 注入插件协议设备供给能力（切片 H；未注入则 protocol=plugin 不支持）。
func (s *Service) SetProvisioner(p port.DeviceProvisioner) { s.provisioner = p }

// Locations 电子地图打点：有经纬度的设备列表。
func (s *Service) Locations(ctx context.Context) ([]*device.Location, error) {
	return s.repo.ListLocations()
}

// ListInput 设备列表查询条件。
type ListInput struct {
	Page       int
	Count      int
	Query      string
	Protocol   string
	Status     string
	DeviceType string
}

// List 分页设备列表。
func (s *Service) List(ctx context.Context, in ListInput) ([]*device.Summary, int64, error) {
	if in.Page <= 0 {
		in.Page = 1
	}
	if in.Count <= 0 || in.Count > 200 {
		in.Count = 15
	}
	return s.repo.ListDevices(in.Page, in.Count, in.Query, in.Protocol, in.Status, in.DeviceType)
}

// GBInput 国标接入参数。
type GBInput struct {
	DeviceID string `json:"deviceId"`
	Password string `json:"password"`
	Charset  string `json:"charset"`
}

// ONVIFInput ONVIF 接入参数。
type ONVIFInput struct {
	IP       string `json:"ip"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// PluginInput 插件接入参数（切片 H，受 plugaccess 门控）。
type PluginInput struct {
	PluginID  string         `json:"pluginId"`
	DeviceUID string         `json:"deviceUid"`
	Params    map[string]any `json:"params"`
}

// CreateInput 添加设备入参。
type CreateInput struct {
	Protocol     string       `json:"protocol"`
	Name         string       `json:"name"`
	Manufacturer string       `json:"manufacturer"`
	DeviceType   string       `json:"deviceType"`
	StorageKind  string       `json:"storageKind"`
	GB           *GBInput     `json:"gb"`
	ONVIF        *ONVIFInput  `json:"onvif"`
	Plugin       *PluginInput `json:"plugin"`
}

// normalizeStorageKind 归一化存储来源：空值按设备类型给默认（NVR→设备本地，其余→云端），
// 显式值只接受 cloud/device。不做运行时“自动探测”，来源以落库字段为准。
func normalizeStorageKind(kind, deviceType string) (string, error) {
	switch k := strings.TrimSpace(kind); k {
	case "":
		if strings.TrimSpace(deviceType) == device.TypeNVR {
			return device.StorageDevice, nil
		}
		return device.StorageCloud, nil
	case device.StorageCloud, device.StorageDevice:
		return k, nil
	default:
		return "", ErrBadStorageKind
	}
}

// Create 添加设备（设备主表 + 接入绑定）。
func (s *Service) Create(ctx context.Context, in CreateInput) (*device.Detail, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrNameRequired
	}
	now := s.now().Format(timeLayout)

	// 插件接入（切片 H）：委派给注入的 DeviceProvisioner；未编入则视为不支持。
	if in.Protocol == device.ProtocolPlugin {
		if in.Plugin == nil || s.provisioner == nil {
			return nil, ErrBadProtocol
		}
		kind, err := normalizeStorageKind(in.StorageKind, in.DeviceType)
		if err != nil {
			return nil, err
		}
		return s.provisioner.CreatePluginDevice(ctx, port.PluginCreateInput{
			Name:         name,
			Manufacturer: strings.TrimSpace(in.Manufacturer),
			DeviceType:   strings.TrimSpace(in.DeviceType),
			StorageKind:  kind,
			PluginID:     strings.TrimSpace(in.Plugin.PluginID),
			DeviceUID:    strings.TrimSpace(in.Plugin.DeviceUID),
			Params:       in.Plugin.Params,
		})
	}

	kind, err := normalizeStorageKind(in.StorageKind, in.DeviceType)
	if err != nil {
		return nil, err
	}
	d := &device.Device{
		Name:         name,
		Manufacturer: strings.TrimSpace(in.Manufacturer),
		DeviceType:   strings.TrimSpace(in.DeviceType),
		StorageKind:  kind,
		Online:       false,
		Enabled:      true,
		Status:       device.StatusOff,
		CreateTime:   now,
		UpdateTime:   now,
	}

	b := &device.Binding{Mode: "", Status: ""}
	switch in.Protocol {
	case device.ProtocolGB28181:
		if in.GB == nil || strings.TrimSpace(in.GB.DeviceID) == "" {
			return nil, ErrGBCodeRequired
		}
		gbCode := strings.TrimSpace(in.GB.DeviceID)
		if !gbcode.Valid(gbCode) {
			return nil, ErrGBCodeInvalid
		}
		gbParts, _ := gbcode.Decode(gbCode)
		if !gbcode.ValidDeviceType(gbParts.Type) {
			return nil, ErrGBCodeTypeInvalid
		}
		if !gbcode.ValidIndustry(gbParts.Industry) || !gbcode.ValidNetwork(gbParts.Network) {
			return nil, ErrGBCodeDictInvalid
		}
		exist, err := s.repo.GetDeviceByGBCode(gbCode)
		if err != nil {
			return nil, err
		}
		if exist != nil {
			return nil, ErrGBCodeExists
		}
		dup, err := s.repo.GetBindingByExternal(device.ProtocolGB28181, gbCode)
		if err != nil {
			return nil, err
		}
		if dup != nil {
			return nil, ErrGBCodeExists
		}
		// 全系统唯一：平台 / 分组 / 设备 / 通道 / 区划映射统一查重（R13）。
		used, err := s.repo.GBCodeInUse(gbCode)
		if err != nil {
			return nil, err
		}
		if used {
			return nil, ErrGBCodeExists
		}
		d.GBCode = gbCode
		b.Protocol = device.ProtocolGB28181
		b.Mode = device.ModePassive
		b.ExternalID = gbCode
		b.ConfigJSON = marshal(map[string]string{
			"password": in.GB.Password,
			"charset":  in.GB.Charset,
		})

	case device.ProtocolONVIF:
		if in.ONVIF == nil || strings.TrimSpace(in.ONVIF.IP) == "" {
			return nil, ErrONVIFAddrInvalid
		}
		port := in.ONVIF.Port
		if port <= 0 {
			port = 80
		}
		endpoint := fmt.Sprintf("%s:%d", strings.TrimSpace(in.ONVIF.IP), port)
		dup, err := s.repo.GetBindingByExternal(device.ProtocolONVIF, endpoint)
		if err != nil {
			return nil, err
		}
		if dup != nil {
			return nil, ErrONVIFAddrExists
		}
		b.Protocol = device.ProtocolONVIF
		b.Mode = device.ModeActive
		b.ExternalID = endpoint
		b.Endpoint = endpoint
		b.ConfigJSON = marshal(map[string]string{
			"username": in.ONVIF.Username,
			"password": in.ONVIF.Password,
		})

	default:
		return nil, ErrBadProtocol
	}

	code, err := s.genInternalCode()
	if err != nil {
		return nil, err
	}
	d.InternalCode = code
	// ONVIF/自建设备无国标码：平台编码已配置时自动分配（已有码或 SIP 未配置则跳过）。
	if d.GBCode == "" && s.allocator != nil {
		if gb, err := s.allocator.NextDeviceGBCode(); err == nil && gb != "" {
			d.GBCode = gb
		}
	}
	if err := s.repo.CreateDevice(d); err != nil {
		return nil, err
	}
	b.DeviceID = d.ID
	if err := s.repo.UpsertBinding(b); err != nil {
		return nil, err
	}
	return s.Get(ctx, d.ID)
}

// Get 设备详情（主表 + 扩展 + 绑定）。
func (s *Service) Get(ctx context.Context, id int64) (*device.Detail, error) {
	d, err := s.repo.GetDevice(id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrDeviceNotFound
	}
	ext, err := s.repo.GetDeviceExt(id)
	if err != nil {
		return nil, err
	}
	b, err := s.repo.GetBindingByDevice(id)
	if err != nil {
		return nil, err
	}
	return &device.Detail{Device: d, Ext: ext, Binding: b}, nil
}

// Update 编辑设备（主表 + 扩展）。
func (s *Service) Update(ctx context.Context, id int64, p device.Patch) (*device.Detail, error) {
	d, err := s.repo.GetDevice(id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrDeviceNotFound
	}
	if p.StorageKind != nil {
		kind, err := normalizeStorageKind(*p.StorageKind, "")
		if err != nil {
			return nil, err
		}
		p.StorageKind = &kind
	}
	applyDevicePatch(d, p)
	if strings.TrimSpace(d.Name) == "" {
		return nil, ErrNameRequired
	}
	d.UpdateTime = s.now().Format(timeLayout)
	if err := s.repo.UpdateDevice(d); err != nil {
		return nil, err
	}

	ext, err := s.repo.GetDeviceExt(id)
	if err != nil {
		return nil, err
	}
	if ext == nil {
		ext = &device.DeviceExt{}
	}
	applyExtPatch(ext, p)
	if err := s.repo.UpsertDeviceExt(id, ext); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// Delete 删除设备（外键级联清理绑定/扩展/通道）。
func (s *Service) Delete(ctx context.Context, id int64) error {
	d, err := s.repo.GetDevice(id)
	if err != nil {
		return err
	}
	if d == nil {
		return ErrDeviceNotFound
	}
	// 录像清理须在设备（及其通道）删除前做：通道随设备级联删除，之后查不到通道。
	if s.recordCleaner != nil {
		if err := s.recordCleaner.CleanDeviceRecordings(ctx, id); err != nil {
			return err
		}
	}
	// 插件设备先释放插件侧登录会话（失败不影响删除：会话随插件重启自然消失）。
	if s.provisioner != nil {
		_ = s.provisioner.ReleasePluginDevice(ctx, id)
	}
	// 事件随设备外键级联删除，图片 key 须在删之前收集。
	var imageKeys []string
	if s.collectImages != nil {
		imageKeys = s.collectImages(ctx, id)
	}
	if err := s.repo.DeleteDevice(id); err != nil {
		return err
	}
	if s.removeImages != nil && len(imageKeys) > 0 {
		s.removeImages(imageKeys)
	}
	return nil
}

func (s *Service) genInternalCode() (string, error) {
	for i := 0; i < 5; i++ {
		code := "D" + strings.ToUpper(strconv.FormatInt(s.now().UnixNano()+int64(i), 36))
		exist, err := s.repo.GetDeviceByInternalCode(code)
		if err != nil {
			return "", err
		}
		if exist == nil {
			return code, nil
		}
	}
	return "", errors.New("生成设备内码失败，请重试")
}

func marshal(v any) string {
	buf, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(buf)
}

func applyDevicePatch(d *device.Device, p device.Patch) {
	if p.Name != nil {
		d.Name = strings.TrimSpace(*p.Name)
	}
	if p.Manufacturer != nil {
		d.Manufacturer = strings.TrimSpace(*p.Manufacturer)
	}
	if p.Model != nil {
		d.Model = strings.TrimSpace(*p.Model)
	}
	if p.Firmware != nil {
		d.Firmware = strings.TrimSpace(*p.Firmware)
	}
	if p.SerialNumber != nil {
		d.SerialNumber = strings.TrimSpace(*p.SerialNumber)
	}
	if p.DeviceType != nil {
		d.DeviceType = strings.TrimSpace(*p.DeviceType)
	}
	if p.StorageKind != nil {
		d.StorageKind = strings.TrimSpace(*p.StorageKind)
	}
	if p.Enabled != nil {
		d.Enabled = *p.Enabled
	}
}

func applyExtPatch(ext *device.DeviceExt, p device.Patch) {
	if p.Longitude != nil {
		ext.Longitude = p.Longitude
	}
	if p.Latitude != nil {
		ext.Latitude = p.Latitude
	}
	if p.Address != nil {
		ext.Address = strings.TrimSpace(*p.Address)
	}
	if p.GeoCoordSys != nil {
		ext.GeoCoordSys = strings.TrimSpace(*p.GeoCoordSys)
	}
	if p.Remark != nil {
		ext.Remark = strings.TrimSpace(*p.Remark)
	}
	if p.Tags != nil {
		ext.Tags = strings.TrimSpace(*p.Tags)
	}
}
