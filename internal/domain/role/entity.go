// Package role 角色与菜单权限（切片 G）。
// 权限码与前端一级菜单（layout/menu.js primaryMenus[].id）一一对应；authority 存 '*' 或 JSON 数组。
package role

import (
	"encoding/json"
	"errors"
	"strings"
)

// MenuDef 一级菜单（能力域）定义。
type MenuDef struct {
	Code  string `json:"code"`
	Title string `json:"title"`
}

// MenuDefs 可授权的菜单清单（顺序即侧栏顺序）。
var MenuDefs = []MenuDef{
	{Code: "app", Title: "应用管理"},
	{Code: "access", Title: "接入管理"},
	{Code: "media", Title: "媒体管理"},
	{Code: "storage", Title: "存储管理"},
	{Code: "org", Title: "组织管理"},
	{Code: "ops", Title: "运维管理"},
	{Code: "user", Title: "用户管理"},
}

const (
	// AuthorityAll 表示全部菜单权限。
	AuthorityAll = "*"
	// AdminRoleID 内置管理员角色 id（固定全权限、不可删）。
	AdminRoleID = int64(1)
)

var menuIndex = func() map[string]int {
	m := make(map[string]int, len(MenuDefs))
	for i, d := range MenuDefs {
		m[d.Code] = i
	}
	return m
}()

var ErrUnknownMenu = errors.New("包含未知的菜单权限码")

// AllCodes 全部菜单码（按侧栏顺序）。
func AllCodes() []string {
	out := make([]string, 0, len(MenuDefs))
	for _, d := range MenuDefs {
		out = append(out, d.Code)
	}
	return out
}

// IsFullAccess authority 是否表示全部菜单。
func IsFullAccess(authority string) bool {
	return strings.TrimSpace(authority) == AuthorityAll
}

// ParseAuthority 解析角色权限为菜单码列表：内置管理员或 '*' → 全部；否则 JSON 数组（过滤未知码）。
func ParseAuthority(roleID int64, authority string) []string {
	if roleID == AdminRoleID || IsFullAccess(authority) {
		return AllCodes()
	}
	raw := strings.TrimSpace(authority)
	if raw == "" {
		return []string{}
	}
	var codes []string
	if err := json.Unmarshal([]byte(raw), &codes); err != nil {
		return []string{}
	}
	return normalize(codes)
}

// EncodeCodes 菜单码 → 存库字符串；全选存 '*'，空存 '[]'；含未知码返回错误。
func EncodeCodes(codes []string) (string, error) {
	for _, c := range codes {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, ok := menuIndex[c]; !ok {
			return "", ErrUnknownMenu
		}
	}
	normalized := normalize(codes)
	if len(normalized) == len(MenuDefs) {
		return AuthorityAll, nil
	}
	if normalized == nil {
		normalized = []string{}
	}
	b, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// normalize 去重并按 MenuDefs 顺序排列，丢弃未知码。
func normalize(codes []string) []string {
	set := make(map[string]bool, len(codes))
	for _, c := range codes {
		c = strings.TrimSpace(c)
		if _, ok := menuIndex[c]; ok {
			set[c] = true
		}
	}
	out := make([]string, 0, len(set))
	for _, d := range MenuDefs {
		if set[d.Code] {
			out = append(out, d.Code)
		}
	}
	return out
}

// Role 角色实体。
type Role struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Authority  string   `json:"authority"`
	Builtin    bool     `json:"builtin"`
	Menus      []string `json:"menus"`
	UserCount  int64    `json:"userCount"`
	CreateTime string   `json:"createTime"`
	UpdateTime string   `json:"updateTime"`
}

// Codes 角色的菜单码列表。
func (r *Role) Codes() []string {
	if r == nil {
		return []string{}
	}
	return ParseAuthority(r.ID, r.Authority)
}

// Repository 角色仓储。
type Repository interface {
	List() ([]*Role, error)
	GetByID(id int64) (*Role, error)
	GetByName(name string) (*Role, error)
	Create(r *Role) error
	Update(r *Role) error
	Delete(id int64) error
}
