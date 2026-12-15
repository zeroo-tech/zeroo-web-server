// Package catalog 目录与归属领域：行政区划、业务分组、目录挂载（多态多挂载）。
//
// 归属唯一事实源 = zws_catalog。zws_catalog.target_id 多态无外键，
// 删设备/通道时由持久层在事务内清理对应 target 行（见 DeviceRepository.DeleteDevice）。
package catalog

// 挂载对象类型。
const (
	TargetDevice  = "device"
	TargetChannel = "channel"
)

// 目录挂载维度（与客户端目录 scope 对齐）。
const (
	MountScopeRegion = "region"
	MountScopeGroup  = "group"
)

// Region 行政区划节点。
type Region struct {
	ID         int64  `json:"id"`
	ParentID   *int64 `json:"parentId"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	Sort       int    `json:"sort"`
	CreateTime string `json:"createTime"`
	UpdateTime string `json:"updateTime"`
}

// Group 业务分组节点。
type Group struct {
	ID         int64  `json:"id"`
	ParentID   *int64 `json:"parentId"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	Sort       int    `json:"sort"`
	CreateTime string `json:"createTime"`
	UpdateTime string `json:"updateTime"`
}

// Node 树节点（region/group 通用展示模型，含是否有子、该节点挂载设备数）。
type Node struct {
	ID          int64  `json:"id"`
	ParentID    *int64 `json:"parentId"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Sort        int    `json:"sort"`
	HasChildren bool   `json:"hasChildren"`
	DeviceCount int64  `json:"deviceCount"`
}

// RegionCodeMapping 区划→对外国标码映射。
type RegionCodeMapping struct {
	RegionID int64  `json:"regionId"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	GBCode   string `json:"gbCode"`
}

// MountedDevice 节点下挂载的设备（读模型，列表展示用）。
type MountedDevice struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Manufacturer string `json:"manufacturer"`
	DeviceType   string `json:"deviceType"`
	Protocol     string `json:"protocol"`
	Online       bool   `json:"online"`
	ChannelCount int    `json:"channelCount"`
	LastSeen     int64  `json:"lastSeen"`
	GBCode       string `json:"gbCode"`
}

// ChannelMount 区划节点下挂载的通道（GB 目录预览/级联推送用）。
type ChannelMount struct {
	RegionID      int64  `json:"regionId"`
	ChannelID     int64  `json:"channelId"`
	ChannelGBCode string `json:"channelGbCode"`
	ChannelName   string `json:"channelName"`
	DeviceName    string `json:"deviceName"`
}

// Repository 目录与归属仓储（application 只依赖此接口）。
type Repository interface {
	// --- 行政区划 ---
	ListRegionNodesByParent(parentID *int64) ([]*Node, error)
	ListAllRegions() ([]*Region, error)
	GetRegion(id int64) (*Region, error)
	GetRegionByCode(code string) (*Region, error)
	CreateRegion(r *Region) error
	UpdateRegion(r *Region) error
	DeleteRegionsByIDs(ids []int64) error
	// CollectRegionDescendantIDs 返回该节点及其全部后代的 id（含自身）。
	CollectRegionDescendantIDs(id int64) ([]int64, error)

	// --- 业务分组 ---
	ListGroupNodesByParent(parentID *int64) ([]*Node, error)
	ListAllGroups() ([]*Group, error)
	GetGroup(id int64) (*Group, error)
	GetGroupByCode(code string) (*Group, error)
	CreateGroup(g *Group) error
	UpdateGroup(g *Group) error
	DeleteGroupsByIDs(ids []int64) error
	CollectGroupDescendantIDs(id int64) ([]int64, error)
	// GBCodeInUse 20 位国标编码是否已被占用（平台 / 分组 / 设备 / 通道 / 区划映射统一查重）；
	// excludeGroupID > 0 时排除该分组自身（分组修改场景）。
	GBCodeInUse(code string, excludeGroupID int64) (bool, error)

	// --- 目录挂载（regionID/groupID 恰传一个；targetType=device）---
	Mount(regionID, groupID *int64, targetType string, targetIDs []int64, now string) error
	Unmount(regionID, groupID *int64, targetType string, targetIDs []int64) error
	// RemoveChannelRegionMounts 清除某通道的全部区划挂载（自动挂载重算前清旧值；分组挂载不动）。
	RemoveChannelRegionMounts(channelID int64) error
	// CountDevicesByIDs 统计给定设备 id 中真实存在的数量（挂载前校验）。
	CountDevicesByIDs(ids []int64) (int64, error)
	// CountMountedChannels 统计某维度下（按通道 id 去重）的通道总数 / 在线通道数。
	// 归属只认 zws_catalog 挂载：设备挂载取其全部通道；region 维度另含区划直挂通道。
	// 在线口径与树节点一致 = 通道在线且所属设备在线。
	CountMountedChannels(scope string) (total, online int64, err error)
	// ListMountedDevices 节点下设备分页（join 设备/绑定/通道计数）。
	ListMountedDevices(regionID, groupID *int64, page, count int, query, protocol, status string) ([]*MountedDevice, int64, error)
	// ListRegionChannelMounts 全部区划下挂载的通道（GB 目录预览）。
	ListRegionChannelMounts() ([]*ChannelMount, error)

	// --- 区划编码映射 ---
	ListMappings() ([]*RegionCodeMapping, error)
	UpsertMapping(regionID int64, gbCode, now string) error
	DeleteMapping(regionID int64) error
}
