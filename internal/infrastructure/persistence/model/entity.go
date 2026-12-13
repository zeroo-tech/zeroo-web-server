package model

// User 用户（对应表 zws_user）。时间字段按契约存 VARCHAR(50)。
type User struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Username   string `gorm:"column:username;size:64;uniqueIndex:uk_user_username" json:"username"`
	Password   string `gorm:"column:password;size:100" json:"-"`
	RoleID     int64  `gorm:"column:role_id" json:"roleId"`
	Nickname   string `gorm:"column:nickname;size:64" json:"nickname"`
	Enabled    bool   `gorm:"column:enabled" json:"enabled"`
	LastLogin  string `gorm:"column:last_login;size:50" json:"lastLogin"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (User) TableName() string { return "zws_user" }

// Role 角色（zws_role）：authority 为 '*' 或一级菜单码 JSON 数组。
type Role struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Name       string `gorm:"column:name;size:50;uniqueIndex:uk_role_name" json:"name"`
	Authority  string `gorm:"column:authority;size:512" json:"authority"`
	Builtin    bool   `gorm:"column:builtin" json:"builtin"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Role) TableName() string { return "zws_role" }

// AccessToken 对外接入密钥（zws_access_token）。
type AccessToken struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Name       string `gorm:"column:name;size:128" json:"name"`
	Token      string `gorm:"column:token;size:128;uniqueIndex:uk_access_token_token" json:"token"`
	Enabled    bool   `gorm:"column:enabled" json:"enabled"`
	Remark     string `gorm:"column:remark;size:255" json:"remark"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (AccessToken) TableName() string { return "zws_access_token" }
