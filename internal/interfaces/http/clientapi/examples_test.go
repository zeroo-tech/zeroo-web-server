package clientapi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestExamplesMatchGeneratedTypes 校验 api/examples 下的契约样例能被生成的类型
// 严格解析（DisallowUnknownFields）：服务端/契约/样例任何一处字段漂移都会在这里翻红。
func TestExamplesMatchGeneratedTypes(t *testing.T) {
	cases := map[string]any{
		"login.json":             &LoginResult{},
		"catalog-children.json":  &TreeNodeList{},
		"live-start.json":        &StreamResult{},
		"presets.json":           &PresetList{},
		"playback-segments.json": &PlaybackSegmentsResult{},
		"playback-start.json":    &PlaybackStartResult{},
	}
	dir := filepath.Join("..", "..", "..", "..", "api", "examples")
	for file, v := range cases {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatalf("读取样例 %s 失败: %v", file, err)
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(v); err != nil {
			t.Errorf("样例 %s 与生成类型不一致: %v", file, err)
		}
	}
}
