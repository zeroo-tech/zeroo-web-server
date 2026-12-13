//go:build hik && cgo

package agent

import (
	"log"

	"gopkg.in/yaml.v3"

	hikipc "zweb-server/tools/hik-ipc-plugin"
)

// 内嵌海康插件：agent 以 `-tags hik` + cgo 构建时编入，agent 启动即拉起。
// 未带该 tag 构建时不注册，plugin_dir 里的同 id 插件仍可按子进程方式工作。
func init() {
	raw := hikipc.ManifestYAML()
	if len(raw) == 0 {
		log.Printf("[plugin] hik-ipc 清单缺失，跳过内建注册")
		return
	}
	var m Manifest
	if err := yaml.Unmarshal(raw, &m); err != nil {
		log.Printf("[plugin] hik-ipc 清单解析失败: %v", err)
		return
	}
	m.Executable = nil // 内嵌形态不 exec
	m.ConfigSchema = string(hikipc.SchemaYAML())
	RegisterBuiltin(m, func(listen string, _ Manifest) (BuiltinInstance, error) {
		opts := hikipc.OptsFromEnv() // HIK_* 取自 agent 进程环境
		opts.Listen = listen
		s, err := hikipc.New(opts)
		if err != nil {
			return BuiltinInstance{}, err
		}
		return BuiltinInstance{Handler: s.Handler(), Close: s.Close}, nil
	})
}
