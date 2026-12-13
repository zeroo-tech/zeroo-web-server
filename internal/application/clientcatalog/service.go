// Package clientcatalog 面向桌面客户端的统一目录树：行政区划/业务分组 → 设备 → 通道。
//
// 只做编排（复用 catalog/channel/device 仓储），不引入新表。
// 节点 id 带类型前缀（r:/g:/d:/c:）保证全局唯一；根节点按 scope 选择区划或业务分组，
// 区划为空时自动回退业务分组（部署可能只用其中一种组织方式）。
package clientcatalog

import (
	"errors"
	"fmt"
	"strings"

	"zweb-server/internal/capability"
	domcatalog "zweb-server/internal/domain/catalog"
	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
)

// 节点类型（与 api/openapi.json 的 TreeNode.type 对齐）。
const (
	TypeRoot    = "root"
	TypeRegion  = "region"
	TypeGroup   = "group"
	TypeDevice  = "device"
	TypeChannel = "channel"
)

// Node 客户端目录树节点。
type Node struct {
	ID           string
	Type         string
	Name         string
	Kind         string
	DeviceType   string
	Online       bool
	HasChildren  bool
	DeviceCount  int64
	RegionID     int64
	GroupID      int64
	DeviceID     int64
	ChannelID    int64
	GBCode       string
	DeviceCode   string
	ChannelCode  string
	Capabilities []string
}

// Summary 目录概览（客户端根节点徽标）：当前 scope 下通道总数 / 在线通道数（已去重）。
type Summary struct {
	ChannelTotal  int64
	ChannelOnline int64
}

// Service 客户端目录服务。
type Service struct {
	catalog  domcatalog.Repository
	devices  device.Repository
	channels channel.Repository
}

func NewService(catalog domcatalog.Repository, devices device.Repository, channels channel.Repository) *Service {
	return &Service{catalog: catalog, devices: devices, channels: channels}
}

// Children 懒加载某父节点的直接子节点。
// parentType: root|region|group|device；scope: root 时 region（默认）|group。
func (s *Service) Children(parentType string, parentID int64, scope string) ([]*Node, error) {
	switch strings.TrimSpace(parentType) {
	case "", TypeRoot:
		return s.root(scope)
	case TypeRegion:
		return s.regionChildren(parentID)
	case TypeGroup:
		return s.groupChildren(parentID)
	case TypeDevice:
		return s.deviceChildren(parentID)
	default:
		return nil, fmt.Errorf("不支持的 parentType: %s", parentType)
	}
}

// Summary 目录概览：与 root() 采用同一维度回退逻辑（region 为空回退 group），
// 只统计通道（不统计设备），归属只认 zws_catalog 挂载，多挂载按通道 id 去重。
func (s *Service) Summary(scope string) (*Summary, error) {
	if strings.TrimSpace(scope) != TypeGroup {
		regions, err := s.catalog.ListRegionNodesByParent(nil)
		if err != nil {
			return nil, err
		}
		if len(regions) > 0 {
			total, online, err := s.catalog.CountMountedChannels(domcatalog.MountScopeRegion)
			if err != nil {
				return nil, err
			}
			return &Summary{ChannelTotal: total, ChannelOnline: online}, nil
		}
	}
	total, online, err := s.catalog.CountMountedChannels(domcatalog.MountScopeGroup)
	if err != nil {
		return nil, err
	}
	return &Summary{ChannelTotal: total, ChannelOnline: online}, nil
}

// root 顶层：默认区划树；区划为空回退业务分组树。
func (s *Service) root(scope string) ([]*Node, error) {
	if strings.TrimSpace(scope) == "group" {
		return s.groupChildren(0)
	}
	nodes, err := s.catalog.ListRegionNodesByParent(nil)
	if err != nil {
		return nil, err
	}
	if len(nodes) > 0 {
		mounts := s.regionChannelMountCounts()
		out := make([]*Node, 0, len(nodes))
		for _, n := range nodes {
			out = append(out, regionNode(n, mounts[n.ID] > 0))
		}
		return out, nil
	}
	return s.groupChildren(0)
}

func (s *Service) regionChildren(regionID int64) ([]*Node, error) {
	parent := regionID
	nodes, err := s.catalog.ListRegionNodesByParent(&parent)
	if err != nil {
		return nil, err
	}
	mounts := s.regionChannelMountCounts()
	out := make([]*Node, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, regionNode(n, mounts[n.ID] > 0))
	}

	devs, _, err := s.catalog.ListMountedDevices(&parent, nil, 1, 200, "", "", "")
	if err != nil {
		return nil, err
	}
	for _, d := range devs {
		out = append(out, s.deviceNode(d))
	}

	// 区划下直挂通道（国标目录上报自动挂载产生）。
	direct, err := s.catalog.ListRegionChannelMounts()
	if err != nil {
		return nil, err
	}
	for _, m := range direct {
		if m.RegionID != regionID {
			continue
		}
		if n := s.channelNode(m.ChannelID, ""); n != nil {
			out = append(out, n)
		}
	}
	return out, nil
}

func (s *Service) groupChildren(groupID int64) ([]*Node, error) {
	var parent *int64
	if groupID > 0 {
		parent = &groupID
	}
	nodes, err := s.catalog.ListGroupNodesByParent(parent)
	if err != nil {
		return nil, err
	}
	out := make([]*Node, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, &Node{
			ID:          nodeID(TypeGroup, n.ID),
			Type:        TypeGroup,
			Name:        n.Name,
			GroupID:     n.ID,
			GBCode:      n.Code,
			HasChildren: n.HasChildren || n.DeviceCount > 0,
			DeviceCount: n.DeviceCount,
		})
	}
	if groupID > 0 {
		devs, _, err := s.catalog.ListMountedDevices(nil, &groupID, 1, 200, "", "", "")
		if err != nil {
			return nil, err
		}
		for _, d := range devs {
			out = append(out, s.deviceNode(d))
		}
	}
	return out, nil
}

func (s *Service) deviceChildren(deviceID int64) ([]*Node, error) {
	dev, err := s.devices.GetDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if dev == nil {
		return nil, errors.New("设备不存在")
	}
	list, _, err := s.channels.ListChannels(deviceID, 1, 200, "")
	if err != nil {
		return nil, err
	}
	out := make([]*Node, 0, len(list))
	for _, ch := range list {
		out = append(out, s.channelNodeFrom(ch, dev))
	}
	return out, nil
}

// ===== 节点构造 =====

func regionNode(n *domcatalog.Node, hasChannelMount bool) *Node {
	return &Node{
		ID:          nodeID(TypeRegion, n.ID),
		Type:        TypeRegion,
		Name:        n.Name,
		RegionID:    n.ID,
		GBCode:      n.Code,
		HasChildren: n.HasChildren || n.DeviceCount > 0 || hasChannelMount,
		DeviceCount: n.DeviceCount,
	}
}

// deviceNode 设备节点（挂载设备读模型 + 补内码）。
func (s *Service) deviceNode(d *domcatalog.MountedDevice) *Node {
	n := &Node{
		ID:          nodeID(TypeDevice, d.ID),
		Type:        TypeDevice,
		Name:        d.Name,
		Kind:        d.Protocol,
		DeviceType:  d.DeviceType,
		Online:      d.Online,
		HasChildren: d.ChannelCount > 0,
		DeviceID:    d.ID,
		GBCode:      d.GBCode,
	}
	if dev, err := s.devices.GetDevice(d.ID); err == nil && dev != nil {
		n.DeviceCode = dev.InternalCode
		if !n.Online {
			n.Online = dev.Online
		}
	}
	return n
}

func (s *Service) channelNodeFrom(ch *channel.Channel, dev *device.Device) *Node {
	n := &Node{
		ID:           nodeID(TypeChannel, ch.ID),
		Type:         TypeChannel,
		Name:         ch.Name,
		Kind:         ch.Kind,
		Online:       ch.Online && (dev == nil || dev.Online),
		ChannelID:    ch.ID,
		DeviceID:     ch.DeviceID,
		GBCode:       ch.GBCode,
		ChannelCode:  ch.InternalCode,
		Capabilities: s.capabilities(ch, dev),
	}
	if dev != nil {
		n.DeviceCode = dev.InternalCode
	}
	return n
}

// channelNode 按通道 id 补全节点（区划直挂通道用）。
func (s *Service) channelNode(channelID int64, deviceCode string) *Node {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil || ch == nil {
		return nil
	}
	dev, _ := s.devices.GetDevice(ch.DeviceID)
	n := s.channelNodeFrom(ch, dev)
	if deviceCode != "" {
		n.DeviceCode = deviceCode
	}
	return n
}

// capabilities 读取通道能力（play 恒有；ptz/preset 以能力表 + 扩展 PTZType 为准；
// 设备本地存储（NVR）的通道额外带 record/playback —— 设备侧录像由接入协议支持）。
func (s *Service) capabilities(ch *channel.Channel, dev *device.Device) []string {
	out := []string{capability.OpPlay}
	seen := map[string]bool{capability.OpPlay: true}
	add := func(op string) {
		if op == "" || seen[op] {
			return
		}
		seen[op] = true
		out = append(out, op)
	}
	if caps, err := s.channels.ListCapabilities(ch.ID); err == nil {
		for _, c := range caps {
			if c == nil || !c.Supported {
				continue
			}
			add(c.Operation)
		}
	}
	// 国标设备目录里的 PTZType>0 表示支持云台（与 ONVIF profile 落库语义一致）。
	if !seen[capability.OpPTZ] {
		if ext, err := s.channels.GetExt(ch.ID); err == nil && ext != nil && ext.PTZType > 0 {
			add(capability.OpPTZ)
			add(capability.OpPreset)
		}
	}
	// 设备本地存储（NVR 等）：录像查询/回放走设备接入协议（GB28181 已实现）。
	if dev != nil && dev.StorageKind == device.StorageDevice {
		add(capability.OpRecord)
		add(capability.OpPlayback)
	}
	return out
}

// regionChannelMountCounts 每个区划直挂通道数（一次查询，避免逐区划扫表）。
func (s *Service) regionChannelMountCounts() map[int64]int {
	counts := map[int64]int{}
	mounts, err := s.catalog.ListRegionChannelMounts()
	if err != nil {
		return counts
	}
	for _, m := range mounts {
		counts[m.RegionID]++
	}
	return counts
}

func nodeID(typ string, id int64) string {
	switch typ {
	case TypeRegion:
		return fmt.Sprintf("r:%d", id)
	case TypeGroup:
		return fmt.Sprintf("g:%d", id)
	case TypeDevice:
		return fmt.Sprintf("d:%d", id)
	default:
		return fmt.Sprintf("c:%d", id)
	}
}
