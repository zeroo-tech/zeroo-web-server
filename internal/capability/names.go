// Package capability 定义能力/操作标识常量。
// 业务代码只引用这些常量，禁止硬编码字符串（CLAUDE.md §3）。
package capability

// 操作标识（与 zws_protocol_operation.operation、zws_capability.operation 对齐）。
// 本期 gb28181/onvif 实现：预览 / 事件订阅 / 云台（控制 + 预置位）。
// 云台/预置位供**客户端播放器**使用，web 播放器不接入。
// 录像查询、回放本期不做。
const (
	OpPlay     = "play"     // 实时预览
	OpEvent    = "event"    // 事件订阅
	OpPTZ      = "ptz"      // 云台控制
	OpPreset   = "preset"   // 预置位
	OpRecord   = "record"   // 设备侧录像检索
	OpPlayback = "playback" // 设备侧录像回放
)

// AllOps 全部在册操作标识（用于展示/校验）。
var AllOps = []string{OpPlay, OpEvent, OpPTZ, OpPreset, OpRecord, OpPlayback}
