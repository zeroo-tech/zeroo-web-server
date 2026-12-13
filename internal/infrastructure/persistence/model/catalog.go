package model

// ---------------------------------------------------------------------------
// C. 目录与归属：行政区划 / 业务分组 / 目录挂载 / 区划编码映射
// 表结构唯一权威：sql/init_zws_mysql.sql；本文件仅 GORM 映射。
// ---------------------------------------------------------------------------

// Region 行政区划（zws_region，自关联树）。
type Region struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	ParentID   *int64 `gorm:"column:parent_id" json:"parentId"`
	Code       string `gorm:"column:code;size:20;uniqueIndex:uk_region_code" json:"code"`
	Name       string `gorm:"column:name;size:128" json:"name"`
	Sort       int    `gorm:"column:sort" json:"sort"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Region) TableName() string { return "zws_region" }

// Group 业务分组（zws_group，自关联树）。
type Group struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	ParentID   *int64 `gorm:"column:parent_id" json:"parentId"`
	Code       string `gorm:"column:code;size:20;uniqueIndex:uk_group_code" json:"code"`
	Name       string `gorm:"column:name;size:128" json:"name"`
	Sort       int    `gorm:"column:sort" json:"sort"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Group) TableName() string { return "zws_group" }

// Catalog 目录挂载（zws_catalog，多态多挂载）。
type Catalog struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	RegionID   *int64 `gorm:"column:region_id" json:"regionId"`
	GroupID    *int64 `gorm:"column:group_id" json:"groupId"`
	TargetType string `gorm:"column:target_type;size:16" json:"targetType"`
	TargetID   int64  `gorm:"column:target_id" json:"targetId"`
	Sort       int    `gorm:"column:sort" json:"sort"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
}

func (Catalog) TableName() string { return "zws_catalog" }

// RegionCodeMapping 区划→对外国标码映射（zws_region_code_mapping，region_id 为主键）。
type RegionCodeMapping struct {
	RegionID   int64  `gorm:"column:region_id;primaryKey" json:"regionId"`
	GBCode     string `gorm:"column:gb_code;size:20" json:"gbCode"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (RegionCodeMapping) TableName() string { return "zws_region_code_mapping" }
