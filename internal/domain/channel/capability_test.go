package channel

import (
	"testing"

	"zweb-server/internal/capability"
)

func TestDeriveCapabilities(t *testing.T) {
	matrix := []string{
		capability.OpPlay, capability.OpEvent, capability.OpPTZ, capability.OpPreset,
		capability.OpRecord, capability.OpPlayback,
	}

	noPTZ := DeriveCapabilities(matrix, 0, false, "onvif")
	if len(noPTZ) != 2 || noPTZ[0].Operation != capability.OpPlay || noPTZ[1].Operation != capability.OpEvent {
		t.Errorf("无云台、非设备存储应只有 play/event: %+v", noPTZ)
	}
	for _, c := range noPTZ {
		if !c.Usable() {
			t.Errorf("能力 %s 应三态可用", c.Operation)
		}
	}

	withPTZ := DeriveCapabilities(matrix, 3, false, "onvif")
	if len(withPTZ) != 4 {
		t.Errorf("云台通道应为 4 项能力，实际 %d", len(withPTZ))
	}

	nvr := DeriveCapabilities(matrix, 3, true, "gb28181")
	if len(nvr) != 6 {
		t.Errorf("设备本地存储应为 6 项能力，实际 %d", len(nvr))
	}

	if got := DeriveCapabilities(nil, 3, true, "plugin"); len(got) != 0 {
		t.Errorf("协议矩阵为空时不应产出能力: %+v", got)
	}
}
