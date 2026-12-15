package channel

import "zweb-server/internal/capability"

// DeriveCapabilities 是通道能力的唯一推演入口，各协议同步时调用并整表覆盖 zws_capability。
//
// 输入 ops 是「协议矩阵 ∩ 设备/插件声明」的操作集（调用方负责取交集），外加通道云台类型与
// 是否设备本地存储，规则：
//   - play / event 按 ops；
//   - ptz / preset 还需 PTZType>0（设备目录 / ONVIF profile / 插件通道上报口径一致）；
//   - record / playback 指设备侧录像，还需设备本地存储（NVR）；云端录像不依赖设备。
//
// configured / available 目前取平台默认可用（暂无按操作单独关闭的入口与运行时探测）。
func DeriveCapabilities(ops []string, ptzType int, deviceSideStorage bool, source string) []*Capability {
	set := make(map[string]bool, len(ops))
	for _, op := range ops {
		set[op] = true
	}
	out := make([]*Capability, 0, len(ops))
	for _, op := range capability.AllOps {
		if !set[op] {
			continue
		}
		switch op {
		case capability.OpPTZ, capability.OpPreset:
			if ptzType <= 0 {
				continue
			}
		case capability.OpRecord, capability.OpPlayback:
			if !deviceSideStorage {
				continue
			}
		}
		out = append(out, &Capability{
			Operation: op, Supported: true, Configured: true, Available: true, Source: source,
		})
	}
	return out
}
