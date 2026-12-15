// Package gbcode GB/T 28181 20 位国标编码的唯一编解码入口（编码规则 A）。
//
// 20 位 = 中心编码(8) + 行业编码(2) + 类型编码(3) + 网络标识(1) + 序号(6)。
//   - 中心编码 1-8 位：行政区划码由左填入（省2/市4/区6/基层8），余位补 0；
//   - 类型编码 11-13 位：200=平台/系统，215=业务分组，216=虚拟组织，131=摄像机…（<200 为通道类）；
//   - 网络标识第 14 位；序号第 15-20 位。
//
// 全系统（目录、级联、设备/通道编码分配）只允许通过本包解析/生成，禁止散落 substring。
package gbcode

import "strings"

// Len 标准国标编码长度（2022 只保留 20 位规则 A）。
const Len = 20

// 常见类型编码。
const (
	TypePlatform   = "200" // 系统 / 平台
	TypeBusiness   = "215" // 业务分组
	TypeVirtualOrg = "216" // 虚拟组织
	TypeCamera     = "131" // 摄像机（IPC）
)

// IsDigits 是否全为十进制数字。
func IsDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Valid 是否为合法的 20 位国标编码。
func Valid(s string) bool { return len(s) == Len && IsDigits(s) }

// Parts 20 位编码分段。
type Parts struct {
	Center   string // 1-8 位：中心编码（区划码左填、余位补 0）
	Industry string // 9-10 位：行业编码
	Type     string // 11-13 位：类型编码
	Network  string // 14 位：网络标识
	Seq      string // 15-20 位：序号
}

// Decode 解析 20 位编码；非法返回 ok=false。
func Decode(s string) (Parts, bool) {
	if !Valid(s) {
		return Parts{}, false
	}
	return Parts{
		Center:   s[0:8],
		Industry: s[8:10],
		Type:     s[10:13],
		Network:  s[13:14],
		Seq:      s[14:20],
	}, true
}

// TypeCode 返回类型编码（11-13 位）；非法返回空串。
func TypeCode(s string) string {
	if !Valid(s) {
		return ""
	}
	return s[10:13]
}

// IsBusinessGroup 是否业务分组节点（215）。
func IsBusinessGroup(s string) bool { return TypeCode(s) == TypeBusiness }

// IsVirtualOrg 是否虚拟组织节点（216）。
func IsVirtualOrg(s string) bool { return TypeCode(s) == TypeVirtualOrg }

// IsGroupNode 是否业务分组/虚拟组织节点（215/216，可作为目录树节点）。
func IsGroupNode(s string) bool {
	t := TypeCode(s)
	return t == TypeBusiness || t == TypeVirtualOrg
}

// IsPlatform 是否平台/系统（200）。
func IsPlatform(s string) bool { return TypeCode(s) == TypePlatform }

// IsChannel 是否通道类设备（类型编码 < 200）。
func IsChannel(s string) bool {
	p, ok := Decode(s)
	if !ok {
		return false
	}
	return strings.Compare(p.Type, TypePlatform) < 0
}

// Build 按分段拼 20 位编码（调用方保证各段长度与数字）。
func Build(center, industry, typeCode, network, seq string) string {
	return center + industry + typeCode + network + seq
}

// New 用「前缀 10 位 + 类型 3 位 + 网络 1 位 + 6 位序号」生成编码。
// prefix10 = 中心编码(8) + 行业编码(2)。seq 取 [0, 999999]。
func New(prefix10, typeCode, network string, seq int64) string {
	return prefix10 + typeCode + network + pad6(seq)
}

// CenterOfRegion 把 2/4/6/8 位行政区划码补齐为 8 位中心编码（右补 0）。
func CenterOfRegion(regionCode string) string {
	if len(regionCode) >= 8 {
		return regionCode[:8]
	}
	return regionCode + strings.Repeat("0", 8-len(regionCode))
}

// RegionNode 按 R12 派生「目录带区划」时的区划虚拟组织节点码（可选开关，默认关闭）：
// 中心编码 = 区划码右补 0 到 8 位，行业 / 网络 = 平台编号对应位，类型 216，序号 000000。
// 区划默认不派生 20 位码（R10），仅在开启平台配置 catalogWithRegion 时使用。
func RegionNode(regionCode, industry, network string) string {
	return CenterOfRegion(regionCode) + industry + TypeVirtualOrg + network + "000000"
}

func pad6(n int64) string {
	if n < 0 {
		n = 0
	}
	if n > 999999 {
		n = n % 1000000
	}
	s := make([]byte, 6)
	for i := 5; i >= 0; i-- {
		s[i] = byte('0' + n%10)
		n /= 10
	}
	return string(s)
}
