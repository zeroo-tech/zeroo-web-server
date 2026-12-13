// Package dict 数据字典领域：可维护的枚举（设备类型/通道类型/坐标系/厂商…）。
package dict

// 内置字典类型码（与种子、前端下拉对齐；禁止业务代码硬编码这些字符串）。
const (
	TypeDeviceType       = "device_type"
	TypeChannelType      = "channel_type"
	TypeCoordinateSystem = "coordinate_system"
	TypeManufacturer     = "manufacturer"
)

// Type 字典类型。
type Type struct {
	ID      int64  `json:"id"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Remark  string `json:"remark"`
	Builtin bool   `json:"builtin"`
	Sort    int    `json:"sort"`
}

// Item 字典项。
type Item struct {
	ID       int64  `json:"id"`
	TypeCode string `json:"typeCode"`
	Value    string `json:"value"`
	Label    string `json:"label"`
	Sort     int    `json:"sort"`
	Enabled  bool   `json:"enabled"`
	Builtin  bool   `json:"builtin"`
	Remark   string `json:"remark"`
}

// Repository 字典仓储（application 只依赖此接口）。
type Repository interface {
	// ListItems 按类型取字典项；enabledOnly=true 只返回启用的；按 sort,id 升序。
	ListItems(typeCode string, enabledOnly bool) ([]*Item, error)

	ListTypes() ([]*Type, error)
	CreateType(t *Type) error
	UpdateType(t *Type) error
	DeleteType(id int64) error

	CreateItem(it *Item) error
	UpdateItem(it *Item) error
	DeleteItem(id int64) error
}
