//go:build plugaccess

package pluginaccess

import (
	"strings"

	"zweb-server/internal/capability"
)

// manifestOps 把插件 manifest 的能力名映射为平台操作标识（capability.Op*）。
// 插件能力取值：login/logout/channels/live/playback/record_query/ptz/snapshot/arm/disarm/config/audio；
// 与平台操作对齐：live→play、ptz→ptz+preset、arm|disarm→event、record_query→record、playback→playback；
// snapshot/audio/config 等暂无对应操作，不投影。
func manifestOps(caps []string) []string {
	seen := make(map[string]bool, len(caps))
	out := make([]string, 0, len(caps))
	add := func(op string) {
		if !seen[op] {
			seen[op] = true
			out = append(out, op)
		}
	}
	for _, c := range caps {
		switch strings.ToLower(strings.TrimSpace(c)) {
		case "live":
			add(capability.OpPlay)
		case "ptz":
			add(capability.OpPTZ)
			add(capability.OpPreset)
		case "arm", "disarm":
			add(capability.OpEvent)
		case "record_query":
			add(capability.OpRecord)
		case "playback":
			add(capability.OpPlayback)
		}
	}
	return out
}

// intersectOps 取协议矩阵与插件声明的交集（保持矩阵顺序）；
// 插件未声明能力（老插件 manifest 为空）时按矩阵全集处理。
func intersectOps(matrix, claimed []string) []string {
	if len(claimed) == 0 {
		return matrix
	}
	set := make(map[string]bool, len(claimed))
	for _, op := range claimed {
		set[op] = true
	}
	out := make([]string, 0, len(matrix))
	for _, op := range matrix {
		if set[op] {
			out = append(out, op)
		}
	}
	return out
}
