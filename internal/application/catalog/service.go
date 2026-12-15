// Package catalog 目录与归属应用服务：行政区划 / 业务分组树、设备挂载、区划编码映射。
package catalog

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	domcatalog "zweb-server/internal/domain/catalog"
	"zweb-server/internal/domain/civilcode"
	"zweb-server/internal/domain/gbcode"
	domaingb "zweb-server/internal/domain/gbconfig"
)

var (
	ErrCodeRequired     = errors.New("请输入编码")
	ErrNameRequired     = errors.New("请输入名称")
	ErrCodeExists       = errors.New("编码已存在")
	ErrRegionNotFound   = errors.New("行政区划不存在")
	ErrGroupNotFound    = errors.New("业务分组不存在")
	ErrNoDevices        = errors.New("请选择设备")
	ErrDeviceNotFound   = errors.New("所选设备不存在")
	ErrMoveCycle        = errors.New("不能移动到自身或其下级")
	ErrRegionMoveParent = errors.New("区划节点只支持同父级内调整排序，不支持跨级移动")
	ErrGroupRootType    = errors.New("根分组编码类型必须为 215（业务分组）")
	ErrGroupChildType   = errors.New("子分组编码类型必须为 216（虚拟组织）")
	ErrGroupDictInvalid = errors.New("国标节点编码的行业编码（9-10 位）或网络标识（第 14 位）不在国标字典内")
	ErrGroupRootMissing = errors.New("分组必须归属一个 215 业务分组根节点")
	ErrGroupCannotMount = errors.New("业务分组根节点（215）不能直接挂载设备，请在其下的虚拟组织（216）节点挂载")
	ErrGBCodeExists     = errors.New("国标编码已存在")
)

const timeLayout = "2006-01-02 15:04:05"

// Service 目录与归属应用服务。
type Service struct {
	repo domcatalog.Repository
	gb   domaingb.Repository  // 可空：用于读平台国标编号（编码前缀）与自动挂载开关
	seq  gbcode.SeqRepository // 可空：分组编码序号分配（装配层注入；空则回退时间戳取模）
	now  func() time.Time
}

func NewService(repo domcatalog.Repository, gb domaingb.Repository) *Service {
	return &Service{repo: repo, gb: gb, now: time.Now}
}

// SetSeqRepository 注入国标编码序号仓储（分组自动编码按前缀顺序取号，R8）。
func (s *Service) SetSeqRepository(seq gbcode.SeqRepository) { s.seq = seq }

// NodeInput 树节点新增/编辑入参。
type NodeInput struct {
	ParentID *int64 `json:"parentId"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Sort     int    `json:"sort"`
}

// ---------------- 行政区划 ----------------

func (s *Service) RegionChildren(parentID *int64) ([]*domcatalog.Node, error) {
	return s.repo.ListRegionNodesByParent(parentID)
}

func (s *Service) CreateRegion(in NodeInput) (*domcatalog.Region, error) {
	name, err := s.validateName(in)
	if err != nil {
		return nil, err
	}
	var parent *domcatalog.Region
	if in.ParentID != nil {
		parent, err = s.repo.GetRegion(*in.ParentID)
		if err != nil {
			return nil, err
		}
		if parent == nil {
			return nil, ErrRegionNotFound
		}
	}
	code, err := validateRegionCode(strings.TrimSpace(in.Code), parent)
	if err != nil {
		return nil, err
	}
	exist, err := s.repo.GetRegionByCode(code)
	if err != nil {
		return nil, err
	}
	if exist != nil {
		return nil, ErrCodeExists
	}
	now := s.now().Format(timeLayout)
	reg := &domcatalog.Region{ParentID: in.ParentID, Code: code, Name: name, Sort: in.Sort, CreateTime: now, UpdateTime: now}
	if err := s.repo.CreateRegion(reg); err != nil {
		if isDupKey(err) {
			return nil, ErrCodeExists
		}
		return nil, err
	}
	return reg, nil
}

func (s *Service) UpdateRegion(id int64, in NodeInput) (*domcatalog.Region, error) {
	reg, err := s.repo.GetRegion(id)
	if err != nil {
		return nil, err
	}
	if reg == nil {
		return nil, ErrRegionNotFound
	}
	name, err := s.validateName(in)
	if err != nil {
		return nil, err
	}
	// 上级不在此修改（移动节点走 MoveRegion）。
	// 编码留空或未改动表示保留原区划码（区划码即层级身份，改名/调序不应触发编码校验）。
	code := strings.TrimSpace(in.Code)
	if code != "" && code != reg.Code {
		var parent *domcatalog.Region
		if reg.ParentID != nil {
			parent, err = s.repo.GetRegion(*reg.ParentID)
			if err != nil {
				return nil, err
			}
		}
		code, err = validateRegionCode(code, parent)
		if err != nil {
			return nil, err
		}
		exist, err := s.repo.GetRegionByCode(code)
		if err != nil {
			return nil, err
		}
		if exist != nil && exist.ID != id {
			return nil, ErrCodeExists
		}
		reg.Code = code
	}
	reg.Name = name
	reg.Sort = in.Sort
	reg.UpdateTime = s.now().Format(timeLayout)
	if err := s.repo.UpdateRegion(reg); err != nil {
		if isDupKey(err) {
			return nil, ErrCodeExists
		}
		return nil, err
	}
	return reg, nil
}

// MoveRegion 区划节点移动：策略只允许同父级内调整排序（跨级移动会让层级编码与上级脱节，
// 一律拒绝，需人工删除后重建）。禁止移到自身或后代下；编码不变（编码即身份）。
func (s *Service) MoveRegion(id int64, parentID *int64) (*domcatalog.Region, error) {
	reg, err := s.repo.GetRegion(id)
	if err != nil {
		return nil, err
	}
	if reg == nil {
		return nil, ErrRegionNotFound
	}
	if !sameParentID(reg.ParentID, parentID) {
		return nil, ErrRegionMoveParent
	}
	if err := s.checkRegionMove(id, parentID); err != nil {
		return nil, err
	}
	reg.ParentID = parentID
	reg.UpdateTime = s.now().Format(timeLayout)
	if err := s.repo.UpdateRegion(reg); err != nil {
		return nil, err
	}
	return reg, nil
}

func sameParentID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *Service) checkRegionMove(id int64, parentID *int64) error {
	if parentID == nil {
		return nil
	}
	if *parentID == id {
		return ErrMoveCycle
	}
	p, err := s.repo.GetRegion(*parentID)
	if err != nil {
		return err
	}
	if p == nil {
		return ErrRegionNotFound
	}
	for depth := 0; p != nil && depth < 64; depth++ {
		if p.ID == id {
			return ErrMoveCycle
		}
		if p.ParentID == nil {
			return nil
		}
		p, err = s.repo.GetRegion(*p.ParentID)
		if err != nil {
			return err
		}
	}
	return nil
}

// DeleteRegion 删除该区划节点及其全部下级；catalog 挂载与编码映射由 FK 级联清除，不动设备。
func (s *Service) DeleteRegion(id int64) error {
	reg, err := s.repo.GetRegion(id)
	if err != nil {
		return err
	}
	if reg == nil {
		return ErrRegionNotFound
	}
	ids, err := s.repo.CollectRegionDescendantIDs(id)
	if err != nil {
		return err
	}
	return s.repo.DeleteRegionsByIDs(ids)
}

// BuildFromCivilCode 按区划编码一键建树：自动补齐上级链路，已存在的跳过。返回新建节点数。
func (s *Service) BuildFromCivilCode(code string) (int, error) {
	chain := civilcode.Ancestors(strings.TrimSpace(code))
	if len(chain) == 0 {
		return 0, fmt.Errorf("未找到行政区划编码: %s", strings.TrimSpace(code))
	}
	var parentID *int64
	created := 0
	for _, item := range chain {
		exist, err := s.repo.GetRegionByCode(item.Code)
		if err != nil {
			return created, err
		}
		if exist != nil {
			pid := exist.ID
			parentID = &pid
			continue
		}
		now := s.now().Format(timeLayout)
		reg := &domcatalog.Region{ParentID: parentID, Code: item.Code, Name: item.Name, CreateTime: now, UpdateTime: now}
		if err := s.repo.CreateRegion(reg); err != nil {
			return created, err
		}
		pid := reg.ID
		parentID = &pid
		created++
	}
	return created, nil
}

// CivilChildren 区划编码的直接下级（一键建树三级联想）。
func (s *Service) CivilChildren(parent string) []civilcode.RegionItem {
	return civilcode.GetAllChild(parent)
}

// ---------------- 业务分组 ----------------

func (s *Service) GroupChildren(parentID *int64) ([]*domcatalog.Node, error) {
	return s.repo.ListGroupNodesByParent(parentID)
}

// CreateGroup 新建业务分组节点。编码即「20 位国标节点码」：选填，留空自动生成
// （根节点类型 215，子节点类型 216；级联时该编码作为 GB 目录节点 DeviceID）。
func (s *Service) CreateGroup(in NodeInput) (*domcatalog.Group, error) {
	name, err := s.validateName(in)
	if err != nil {
		return nil, err
	}
	root := in.ParentID == nil
	if in.ParentID != nil {
		p, err := s.repo.GetGroup(*in.ParentID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, ErrGroupNotFound
		}
		if err := s.checkGroupRoot(p); err != nil {
			return nil, err
		}
	}
	code, err := s.resolveNewGroupCode(in.Code, root)
	if err != nil {
		return nil, err
	}
	now := s.now().Format(timeLayout)
	g := &domcatalog.Group{ParentID: in.ParentID, Code: code, Name: name, Sort: in.Sort, CreateTime: now, UpdateTime: now}
	if err := s.repo.CreateGroup(g); err != nil {
		if isDupKey(err) {
			return nil, ErrCodeExists
		}
		return nil, err
	}
	return g, nil
}

func (s *Service) UpdateGroup(id int64, in NodeInput) (*domcatalog.Group, error) {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, ErrGroupNotFound
	}
	name, err := s.validateName(in)
	if err != nil {
		return nil, err
	}
	// 编码留空或未改动表示保留原国标节点码（历史内部码沿用，不强制整改）。
	code := strings.TrimSpace(in.Code)
	if code != "" && code != g.Code {
		if err := validateGroupCode(code, g.ParentID == nil); err != nil {
			return nil, err
		}
		if err := s.ensureGroupCodeFree(code, id); err != nil {
			return nil, err
		}
		g.Code = code
	}
	g.Name = name
	g.Sort = in.Sort
	g.UpdateTime = s.now().Format(timeLayout)
	if err := s.repo.UpdateGroup(g); err != nil {
		if isDupKey(err) {
			return nil, ErrCodeExists
		}
		return nil, err
	}
	return g, nil
}

// MoveGroup 同树内移动业务分组节点；禁止移到自身或后代下。编码不变（编码即身份）。
func (s *Service) MoveGroup(id int64, parentID *int64) (*domcatalog.Group, error) {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, ErrGroupNotFound
	}
	if parentID != nil {
		if *parentID == id {
			return nil, ErrMoveCycle
		}
		p, err := s.repo.GetGroup(*parentID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, ErrGroupNotFound
		}
		for depth := 0; p != nil && depth < 64; depth++ {
			if p.ID == id {
				return nil, ErrMoveCycle
			}
			if p.ParentID == nil {
				break
			}
			p, err = s.repo.GetGroup(*p.ParentID)
			if err != nil {
				return nil, err
			}
		}
	}
	g.ParentID = parentID
	g.UpdateTime = s.now().Format(timeLayout)
	if err := s.repo.UpdateGroup(g); err != nil {
		return nil, err
	}
	return g, nil
}

func (s *Service) DeleteGroup(id int64) error {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		return err
	}
	if g == nil {
		return ErrGroupNotFound
	}
	ids, err := s.repo.CollectGroupDescendantIDs(id)
	if err != nil {
		return err
	}
	return s.repo.DeleteGroupsByIDs(ids)
}

// ---------------- 设备挂载 ----------------

func (s *Service) MountRegionDevices(regionID int64, deviceIDs []int64) error {
	if err := s.ensureRegion(regionID); err != nil {
		return err
	}
	return s.mountDevices(&regionID, nil, deviceIDs)
}

func (s *Service) UnmountRegionDevices(regionID int64, deviceIDs []int64) error {
	if err := s.ensureRegion(regionID); err != nil {
		return err
	}
	return s.unmountDevices(&regionID, nil, deviceIDs)
}

func (s *Service) RegionDevices(regionID int64, page, count int, query, protocol, status string) ([]*domcatalog.MountedDevice, int64, error) {
	if err := s.ensureRegion(regionID); err != nil {
		return nil, 0, err
	}
	page, count = normalizePage(page, count)
	return s.repo.ListMountedDevices(&regionID, nil, page, count, query, protocol, status)
}

func (s *Service) MountGroupDevices(groupID int64, deviceIDs []int64) error {
	if err := s.ensureGroup(groupID); err != nil {
		return err
	}
	// R13：215 业务分组根节点不可直接挂设备，通道只能挂在 216 虚拟组织下。
	g, err := s.repo.GetGroup(groupID)
	if err != nil {
		return err
	}
	if g != nil && gbcode.IsBusinessGroup(g.Code) {
		return ErrGroupCannotMount
	}
	return s.mountDevices(nil, &groupID, deviceIDs)
}

func (s *Service) UnmountGroupDevices(groupID int64, deviceIDs []int64) error {
	if err := s.ensureGroup(groupID); err != nil {
		return err
	}
	return s.unmountDevices(nil, &groupID, deviceIDs)
}

func (s *Service) GroupDevices(groupID int64, page, count int, query, protocol, status string) ([]*domcatalog.MountedDevice, int64, error) {
	if err := s.ensureGroup(groupID); err != nil {
		return nil, 0, err
	}
	page, count = normalizePage(page, count)
	return s.repo.ListMountedDevices(nil, &groupID, page, count, query, protocol, status)
}

func (s *Service) mountDevices(regionID, groupID *int64, deviceIDs []int64) error {
	ids := dedupePositive(deviceIDs)
	if len(ids) == 0 {
		return ErrNoDevices
	}
	n, err := s.repo.CountDevicesByIDs(ids)
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return ErrDeviceNotFound
	}
	return s.repo.Mount(regionID, groupID, domcatalog.TargetDevice, ids, s.now().Format(timeLayout))
}

func (s *Service) unmountDevices(regionID, groupID *int64, deviceIDs []int64) error {
	ids := dedupePositive(deviceIDs)
	if len(ids) == 0 {
		return ErrNoDevices
	}
	return s.repo.Unmount(regionID, groupID, domcatalog.TargetDevice, ids)
}

// ---------------- 区划编码映射 ----------------

func (s *Service) ListMappings() ([]*domcatalog.RegionCodeMapping, error) {
	return s.repo.ListMappings()
}

func (s *Service) UpsertMappingByCode(regionCode, gbCode string) error {
	regionCode = strings.TrimSpace(regionCode)
	gbCode = strings.TrimSpace(gbCode)
	if regionCode == "" {
		return errors.New("区划编码不能为空")
	}
	if len(gbCode) != 20 || !isDigits(gbCode) {
		return errors.New("对外国标码必须为 20 位数字")
	}
	if !gbcode.IsVirtualOrg(gbCode) {
		return errors.New("对外国标码的类型编码（11-13 位）应为 216（虚拟组织）")
	}
	reg, err := s.repo.GetRegionByCode(regionCode)
	if err != nil {
		return err
	}
	if reg == nil {
		return ErrRegionNotFound
	}
	return s.repo.UpsertMapping(reg.ID, gbCode, s.now().Format(timeLayout))
}

func (s *Service) DeleteMapping(regionID int64) error {
	return s.repo.DeleteMapping(regionID)
}

// ---------------- 辅助 ----------------

// validateRegionCode 区划编码：纯数字；根 2 位，逐级 +2（2/4/6/8），子码以父码为前缀。
func validateRegionCode(code string, parent *domcatalog.Region) (string, error) {
	if code == "" {
		return "", ErrCodeRequired
	}
	if !gbcode.IsDigits(code) {
		return "", errors.New("区划编码必须为纯数字")
	}
	n := len(code)
	if n != 2 && n != 4 && n != 6 && n != 8 {
		return "", errors.New("区划编码长度必须为 2、4、6 或 8 位")
	}
	if parent == nil {
		if n != 2 {
			return "", errors.New("根区划编码必须为 2 位省级编码")
		}
		return code, nil
	}
	if n != len(parent.Code)+2 || !strings.HasPrefix(code, parent.Code) {
		return "", fmt.Errorf("下级区划编码必须以 %s 开头且比上级多 2 位", parent.Code)
	}
	return code, nil
}

// validateName 名称必填。
func (s *Service) validateName(in NodeInput) (string, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return "", ErrNameRequired
	}
	return name, nil
}

// validateGroupCode 业务分组编码即 20 位国标节点码：
// 根节点必须是 215（业务分组），子节点必须是 216（虚拟组织）；行业与网络须在国标字典内（R5/R6）。
func validateGroupCode(code string, root bool) error {
	if !gbcode.Valid(code) {
		return errors.New("国标节点编码必须为 20 位数字")
	}
	parts, _ := gbcode.Decode(code)
	if !gbcode.ValidIndustry(parts.Industry) || !gbcode.ValidNetwork(parts.Network) {
		return ErrGroupDictInvalid
	}
	if root {
		if parts.Type != gbcode.TypeBusiness {
			return ErrGroupRootType
		}
		return nil
	}
	if parts.Type != gbcode.TypeVirtualOrg {
		return ErrGroupChildType
	}
	return nil
}

// checkGroupRoot 沿父链上溯，标准 20 位码的根节点必须是 215 业务分组（R13）。
// 历史非标准内部码不强行整改（跳过校验）。
func (s *Service) checkGroupRoot(parent *domcatalog.Group) error {
	cur := parent
	for depth := 0; cur != nil && depth < 64; depth++ {
		if cur.ParentID == nil {
			if gbcode.Valid(cur.Code) && !gbcode.IsBusinessGroup(cur.Code) {
				return ErrGroupRootMissing
			}
			return nil
		}
		next, err := s.repo.GetGroup(*cur.ParentID)
		if err != nil {
			return err
		}
		cur = next
	}
	return nil
}

// ensureGroupCodeFree 20 位国标编码统一查重：平台 / 分组 / 设备 / 通道 / 区划映射（排除自身 id）。
func (s *Service) ensureGroupCodeFree(code string, excludeGroupID int64) error {
	inUse, err := s.repo.GBCodeInUse(code, excludeGroupID)
	if err != nil {
		return err
	}
	if inUse {
		return ErrGBCodeExists
	}
	return nil
}

// resolveNewGroupCode 新建分组编码：留空自动生成（根 215 / 子 216）。
func (s *Service) resolveNewGroupCode(raw string, root bool) (string, error) {
	code := strings.TrimSpace(raw)
	if code != "" {
		if err := validateGroupCode(code, root); err != nil {
			return "", err
		}
		if err := s.ensureGroupCodeFree(code, 0); err != nil {
			return "", err
		}
		return code, nil
	}
	return s.genGroupCode(root)
}

// genGroupCode 生成 20 位国标节点码：platformPrefix10 + 类型(215/216) + 平台网络位 + 6 位序号。
// 前缀 = 中心 8 + 行业 2 + 类型 3 + 网络 1；注入了序号仓储时按前缀顺序取号（R8），否则回退时间戳取模。
func (s *Service) genGroupCode(root bool) (string, error) {
	typ := gbcode.TypeVirtualOrg
	if root {
		typ = gbcode.TypeBusiness
	}
	prefix := s.platformPrefix10()
	network := s.platformNetwork()
	if s.seq != nil {
		for i := 0; i < 16; i++ {
			n, err := s.seq.NextSeq(prefix + typ + network)
			if err != nil {
				return "", err
			}
			if n > 999999 {
				return "", errors.New("该国标编码前缀下的 6 位序号已用尽")
			}
			cand := gbcode.New(prefix, typ, network, n)
			inUse, err := s.repo.GBCodeInUse(cand, 0)
			if err != nil {
				return "", err
			}
			if !inUse {
				return cand, nil
			}
		}
	}
	base := s.now().UnixNano()
	for i := int64(0); i < 8; i++ {
		cand := gbcode.New(prefix, typ, network, (base/1000+i)%1000000)
		exist, err := s.repo.GetGroupByCode(cand)
		if err != nil {
			return "", err
		}
		if exist == nil {
			return cand, nil
		}
	}
	return "", errors.New("生成分组编码失败，请重试")
}

// platformPrefix10 平台国标编号前 10 位（中心 8 + 行业 2）；未配置时用全 0 兜底。
func (s *Service) platformPrefix10() string {
	if s.gb != nil {
		if c, err := s.gb.Get(); err == nil && c != nil && len(c.DeviceID) >= 10 && gbcode.IsDigits(c.DeviceID[:10]) {
			return c.DeviceID[:10]
		}
	}
	return "0000000000"
}

// platformNetwork 平台国标编号的网络标识（第 14 位）；未配置时用 0 兜底。
func (s *Service) platformNetwork() string {
	if s.gb != nil {
		if c, err := s.gb.Get(); err == nil && c != nil && len(c.DeviceID) >= 14 && gbcode.IsDigits(c.DeviceID[:14]) {
			return c.DeviceID[13:14]
		}
	}
	return "0"
}

// catalogWithRegion 国标目录中是否包含区划节点（平台配置开关，默认关）。
func (s *Service) catalogWithRegion() bool {
	if s.gb == nil {
		return false
	}
	c, err := s.gb.Get()
	return err == nil && c != nil && c.CatalogWithRegion
}

// AutoMountEnabled 目录上报自动挂载开关（读国标 SIP 配置）。
func (s *Service) AutoMountEnabled() (bool, error) {
	if s.gb == nil {
		return false, nil
	}
	c, err := s.gb.Get()
	if err != nil {
		return false, err
	}
	return c != nil && c.AutoMountCatalog, nil
}

// EnsureMountChannel 按设备上报区划码补齐区划树，并把通道挂到该区划节点（幂等）。
// 先清掉该通道旧的区划自动挂载再挂新值：civil_code 变化时旧区划挂载随之解除；
// 区划码为空/无法识别时只解除旧挂载、不挂新值（保守：不猜区划）。
func (s *Service) EnsureMountChannel(civilCode string, channelID int64) error {
	if channelID <= 0 {
		return nil
	}
	code := strings.TrimSpace(civilCode)
	mountable := code != "" && gbcode.IsDigits(code)
	if mountable {
		if _, err := s.BuildFromCivilCode(code); err != nil {
			mountable = false // 未收录的区划码：跳过挂载
		}
	}
	if err := s.repo.RemoveChannelRegionMounts(channelID); err != nil {
		return err
	}
	if !mountable {
		return nil
	}
	reg, err := s.repo.GetRegionByCode(code)
	if err != nil || reg == nil {
		return err
	}
	return s.repo.Mount(&reg.ID, nil, domcatalog.TargetChannel, []int64{channelID}, s.now().Format(timeLayout))
}

// GBCatalogItem 国标目录预览项（对齐 GB/T 28181 目录结构，供级联推送与页面预览）。
// 默认（catalogWithRegion 关闭）：区划不是目录节点，DeviceID / ParentID 为空，只带 CivilCode（R10）；
// 通道挂区划时 ParentID = 平台编号、CivilCode = 区划码（R11）。
// 开启目录带区划后：区划按 R12 派生 20 位虚拟组织节点码（映射可覆盖）。
type GBCatalogItem struct {
	DeviceID      string `json:"deviceId"`
	Name          string `json:"name"`
	ParentID      string `json:"parentId"`
	Parental      int    `json:"parental"`
	CivilCode     string `json:"civilCode"`
	BusinessGroup string `json:"businessGroup"`
	ItemType      string `json:"itemType"` // region | group | channel
	RegionID      int64  `json:"regionId,omitempty"`
	GroupID       int64  `json:"groupId,omitempty"`
}

// BuildCatalog 生成当前目录的国标视图：区划 / 业务分组（215/216）/ 区划下挂载的通道。
// 区划默认不派生 20 位码（R10）；开启平台配置「目录带区划」后按 R12 派生，
// 编码映射可覆盖（映射值类型位应为 216）。
func (s *Service) BuildCatalog() ([]*GBCatalogItem, error) {
	regions, err := s.repo.ListAllRegions()
	if err != nil {
		return nil, err
	}
	groups, err := s.repo.ListAllGroups()
	if err != nil {
		return nil, err
	}
	mounts, err := s.repo.ListRegionChannelMounts()
	if err != nil {
		return nil, err
	}
	mappings, err := s.repo.ListMappings()
	if err != nil {
		return nil, err
	}
	platform := s.platformDeviceID()
	withRegion := s.catalogWithRegion()
	prefix10 := s.platformPrefix10()
	industry := prefix10[8:10]
	network := s.platformNetwork()
	override := make(map[int64]string, len(mappings))
	if withRegion {
		for _, m := range mappings {
			override[m.RegionID] = m.GBCode
		}
	}
	regionByID := make(map[int64]*domcatalog.Region, len(regions))
	for _, r := range regions {
		regionByID[r.ID] = r
	}
	regionGB := make(map[int64]string, len(regions))
	if withRegion {
		for _, r := range regions {
			if v, ok := override[r.ID]; ok && v != "" {
				regionGB[r.ID] = v
			} else {
				regionGB[r.ID] = gbcode.RegionNode(r.Code, industry, network)
			}
		}
	}
	groupByID := make(map[int64]*domcatalog.Group, len(groups))
	for _, g := range groups {
		groupByID[g.ID] = g
	}
	// 所属业务分组根码（沿父链上溯到根）。
	groupRoot := make(map[int64]string, len(groups))
	for _, g := range groups {
		root := g
		for depth := 0; root.ParentID != nil && depth < 64; depth++ {
			p := groupByID[*root.ParentID]
			if p == nil {
				break
			}
			root = p
		}
		groupRoot[g.ID] = root.Code
	}

	out := make([]*GBCatalogItem, 0, len(regions)+len(groups)+len(mounts))
	for _, r := range regions {
		item := &GBCatalogItem{
			Name: r.Name, CivilCode: r.Code, ItemType: "region", RegionID: r.ID,
		}
		if withRegion {
			item.DeviceID = regionGB[r.ID]
			item.ParentID = platform
			if r.ParentID != nil {
				if pc, ok := regionGB[*r.ParentID]; ok {
					item.ParentID = pc
				}
			}
		}
		out = append(out, item)
	}
	for _, g := range groups {
		parent := platform
		if g.ParentID != nil {
			if p := groupByID[*g.ParentID]; p != nil {
				parent = p.Code
			}
		}
		out = append(out, &GBCatalogItem{
			DeviceID: g.Code, Name: g.Name, ParentID: parent, BusinessGroup: groupRoot[g.ID],
			ItemType: "group", GroupID: g.ID,
		})
	}
	for _, m := range mounts {
		parent := platform
		if withRegion {
			if pc, ok := regionGB[m.RegionID]; ok {
				parent = pc
			}
		}
		out = append(out, &GBCatalogItem{
			DeviceID: m.ChannelGBCode, Name: m.ChannelName, ParentID: parent,
			CivilCode: regionCodeOf(regionByID, m.RegionID), ItemType: "channel",
			Parental: 1, RegionID: m.RegionID,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ItemType != out[j].ItemType {
			return out[i].ItemType < out[j].ItemType
		}
		return out[i].DeviceID < out[j].DeviceID
	})
	return out, nil
}

func (s *Service) platformDeviceID() string {
	if s.gb != nil {
		if c, err := s.gb.Get(); err == nil && c != nil && strings.TrimSpace(c.DeviceID) != "" {
			return c.DeviceID
		}
	}
	return "0"
}

func regionCodeOf(m map[int64]*domcatalog.Region, id int64) string {
	if r := m[id]; r != nil {
		return r.Code
	}
	return ""
}

func (s *Service) ensureRegion(id int64) error {
	reg, err := s.repo.GetRegion(id)
	if err != nil {
		return err
	}
	if reg == nil {
		return ErrRegionNotFound
	}
	return nil
}

func (s *Service) ensureGroup(id int64) error {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		return err
	}
	if g == nil {
		return ErrGroupNotFound
	}
	return nil
}

func normalizePage(page, count int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if count <= 0 || count > 200 {
		count = 15
	}
	return page, count
}

func dedupePositive(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isDupKey(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "1062")
}
