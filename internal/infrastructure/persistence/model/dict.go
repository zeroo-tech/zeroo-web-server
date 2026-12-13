package model

// ---------------------------------------------------------------------------
// G. 数据字典：zws_dict_type / zws_dict_item
// 表结构唯一权威：sql/init_zws_mysql.sql；本文件仅 GORM 映射。
// ---------------------------------------------------------------------------

// DictType 字典类型（zws_dict_type）。
type DictType struct {
	ID         int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Code       string  `gorm:"column:code;size:64;uniqueIndex:uk_dict_type_code" json:"code"`
	Name       string  `gorm:"column:name;size:128" json:"name"`
	Remark     *string `gorm:"column:remark;size:255" json:"remark"`
	Builtin    bool    `gorm:"column:builtin" json:"builtin"`
	Sort       int     `gorm:"column:sort" json:"sort"`
	CreateTime string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (DictType) TableName() string { return "zws_dict_type" }

// DictItem 字典项（zws_dict_item）。
type DictItem struct {
	ID         int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	TypeCode   string  `gorm:"column:type_code;size:64;uniqueIndex:uk_dict_item,priority:1" json:"typeCode"`
	Value      string  `gorm:"column:value;size:64;uniqueIndex:uk_dict_item,priority:2" json:"value"`
	Label      string  `gorm:"column:label;size:128" json:"label"`
	Sort       int     `gorm:"column:sort" json:"sort"`
	Enabled    bool    `gorm:"column:enabled" json:"enabled"`
	Builtin    bool    `gorm:"column:builtin" json:"builtin"`
	Remark     *string `gorm:"column:remark;size:255" json:"remark"`
	CreateTime string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (DictItem) TableName() string { return "zws_dict_item" }
