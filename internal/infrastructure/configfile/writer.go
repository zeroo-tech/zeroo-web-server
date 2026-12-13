// Package configfile 回写 configs/config.yaml 中指定段落的键值（基础设施页修改 MySQL/Redis 用）。
// 只改动目标段落的已知键，保留文件其余内容与注释；写前备份 .bak，原子替换。
package configfile

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Writer 配置文件写入器（路径在构造时固定）。
type Writer struct {
	path string
}

func New(path string) *Writer { return &Writer{path: path} }

// UpdateSection 将 values 写入顶层 section（不存在则追加），保存并备份。
func (w *Writer) UpdateSection(section string, values map[string]any) error {
	raw, err := os.ReadFile(w.path)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("配置文件根节点不是映射")
	}
	doc := root.Content[0]

	sec := mappingValue(doc, section)
	if sec == nil {
		sec = &yaml.Node{Kind: yaml.MappingNode}
		doc.Content = append(doc.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: section}, sec)
	}
	if sec.Kind != yaml.MappingNode {
		return fmt.Errorf("配置段 %q 不是映射", section)
	}
	for key, val := range values {
		setMappingValue(sec, key, scalarNode(val))
	}

	out, err := yaml.Marshal(&root)
	if err != nil {
		return fmt.Errorf("序列化配置文件失败: %w", err)
	}
	if err := os.WriteFile(w.path+".bak", raw, 0o600); err != nil {
		return fmt.Errorf("备份配置文件失败: %w", err)
	}
	dir := filepath.Dir(w.path)
	tmp, err := os.CreateTemp(dir, ".config-*.yaml")
	if err != nil {
		return fmt.Errorf("创建临时配置文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return fmt.Errorf("写入临时配置文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时配置文件失败: %w", err)
	}
	_ = os.Chmod(tmpName, 0o600)
	if err := os.Rename(tmpName, w.path); err != nil {
		return fmt.Errorf("替换配置文件失败: %w", err)
	}
	return nil
}

// mappingValue 返回映射节点中 key 对应的值节点；不存在返回 nil。
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// setMappingValue 设置/覆盖映射节点中的 key。
func setMappingValue(m *yaml.Node, key string, val *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = val
			return
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
}

// scalarNode 把 Go 值转为 yaml 标量节点（字符串一律加引号风格由 marshal 决定）。
func scalarNode(v any) *yaml.Node {
	n := &yaml.Node{}
	_ = n.Encode(v)
	return n
}
