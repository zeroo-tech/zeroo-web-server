// Package civilcode 行政区划编码查询（数据内嵌，纯内存只读）。
//
// 数据源 civilCode.csv：编号,名称,上级。供「按区划编码一键建树」使用。
// 放在 domain 下以符合 application 层 import 白名单（只允许 domain/* 等）。
package civilcode

import (
	_ "embed"
	"sort"
	"strings"
	"sync"
)

//go:embed civilCode.csv
var csvData string

// Entry 一条区划编码记录。
type Entry struct {
	Code       string
	Name       string
	ParentCode string
}

// RegionItem 区划项（对外展示用）。
type RegionItem struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	ParentDeviceID string `json:"parentCode,omitempty"`
}

var (
	once   sync.Once
	byCode map[string]Entry
)

func load() {
	byCode = make(map[string]Entry)
	lines := strings.Split(csvData, "\n")
	for i, raw := range lines {
		if i == 0 { // 跳过表头
			continue
		}
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			continue
		}
		code := strings.TrimSpace(parts[0])
		parent := ""
		if len(parts) >= 3 {
			parent = strings.TrimSpace(parts[2])
		}
		byCode[code] = Entry{Code: code, Name: strings.TrimSpace(parts[1]), ParentCode: parent}
	}
}

func ensureLoaded() {
	once.Do(load)
}

// GetAllChild 返回指定上级编码的直接下级区划（parent 为空返回顶级）。
func GetAllChild(parent string) []RegionItem {
	ensureLoaded()
	parent = strings.TrimSpace(parent)
	out := make([]RegionItem, 0)
	for _, e := range byCode {
		if parent == "" {
			if e.ParentCode == "" {
				out = append(out, RegionItem{Code: e.Code, Name: e.Name})
			}
			continue
		}
		if e.ParentCode == parent {
			out = append(out, RegionItem{Code: e.Code, Name: e.Name, ParentDeviceID: parent})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// GetDescription 返回区划名称（未知编码返回空串）。
func GetDescription(code string) string {
	ensureLoaded()
	if e, ok := byCode[strings.TrimSpace(code)]; ok {
		return e.Name
	}
	return ""
}

// Ancestors 返回从根到指定编码的完整链路（含自身），用于按区划一键建树。
func Ancestors(code string) []RegionItem {
	ensureLoaded()
	code = strings.TrimSpace(code)
	e, ok := byCode[code]
	if !ok {
		return nil
	}
	chain := []RegionItem{{Code: e.Code, Name: e.Name, ParentDeviceID: e.ParentCode}}
	for parent := e.ParentCode; parent != ""; {
		p, ok := byCode[parent]
		if !ok {
			break
		}
		chain = append([]RegionItem{{Code: p.Code, Name: p.Name, ParentDeviceID: p.ParentCode}}, chain...)
		parent = p.ParentCode
	}
	return chain
}
