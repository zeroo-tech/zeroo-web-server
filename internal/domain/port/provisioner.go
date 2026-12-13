package port

import (
	"context"

	"zweb-server/internal/domain/device"
)

// PluginCreateInput 插件协议设备创建入参（由设备应用服务转发给插件接入实现）。
type PluginCreateInput struct {
	Name         string
	Manufacturer string
	DeviceType   string
	StorageKind  string
	PluginID     string
	DeviceUID    string
	Params       map[string]any
}

// DeviceProvisioner 插件协议设备供给端口。
// 由「插件接入」商业模块实现并注入（device.Service.SetProvisioner）；核心未编入时为空，
// 此时 protocol=plugin 视为不支持。跨层端口：application 依赖、基础设施/商业适配实现。
type DeviceProvisioner interface {
	CreatePluginDevice(ctx context.Context, in PluginCreateInput) (*device.Detail, error)
	// ReleasePluginDevice 设备删除前释放插件侧登录会话；非插件设备/插件不可达时为空操作。
	ReleasePluginDevice(ctx context.Context, deviceID int64) error
}
