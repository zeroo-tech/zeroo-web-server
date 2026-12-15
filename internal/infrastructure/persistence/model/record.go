package model

// RecordPlan 录像计划（zws_record_plan，配置层：一台设备一条，何时录/保留/格式）。
type RecordPlan struct {
	ID             int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID       int64  `gorm:"column:device_id;uniqueIndex:uk_device_id" json:"deviceId"`
	DeviceInternal string `gorm:"column:device_internal;size:64" json:"deviceInternal"`
	DeviceGBCode   string `gorm:"column:device_gb_code;size:64" json:"deviceGbCode"`
	Mode           int    `gorm:"column:mode" json:"mode"`                 // 0 连续 / 1 按时段
	TimeZone       string `gorm:"column:time_zone;size:64" json:"timeZone"` // 时段判定时区
	RetentionDays  int    `gorm:"column:retention_days" json:"retentionDays"`
	RecordFormat   int    `gorm:"column:record_format" json:"recordFormat"` // 1 PS / 2 MP4 / 3 fMP4
	Enabled        bool   `gorm:"column:enabled" json:"enabled"`
	Remark         string `gorm:"column:remark;size:255" json:"remark"`
	CreateTime     string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime     string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (RecordPlan) TableName() string { return "zws_record_plan" }

// RecordSchedule 录像时段规则（zws_record_schedule，计划子表，多规则取并集）。
type RecordSchedule struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	PlanID     int64  `gorm:"column:plan_id;index:idx_plan_id" json:"planId"`
	DaysOfWeek string `gorm:"column:days_of_week;size:20" json:"daysOfWeek"` // CSV 0=周日..6=周六，空=每天
	StartMin   int    `gorm:"column:start_min" json:"startMin"`              // 0..1439
	EndMin     int    `gorm:"column:end_min" json:"endMin"`                  // 1..1440
	Enabled    bool   `gorm:"column:enabled" json:"enabled"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (RecordSchedule) TableName() string { return "zws_record_schedule" }

// RecordPlanChannel 录像记录（zws_record_plan_channel，运行态：每通道应录/实录状态）。
type RecordPlanChannel struct {
	ID              int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	PlanID          int64  `gorm:"column:plan_id;index:idx_plan_id" json:"planId"`
	DeviceID        int64  `gorm:"column:device_id;index:idx_device_id" json:"deviceId"`
	ChannelID       int64  `gorm:"column:channel_id" json:"channelId"`
	ChannelInternal string `gorm:"column:channel_internal;size:64" json:"channelInternal"`
	ChannelKey      string `gorm:"column:channel_key;size:160;uniqueIndex:uk_channel_key" json:"channelKey"`
	ActiveState     int    `gorm:"column:active_state" json:"activeState"` // 计划应录 0/1
	RecState        int    `gorm:"column:rec_state" json:"recState"`       // 实际 0/1/2
	StorageNodeID   string `gorm:"column:storage_node_id;size:128" json:"storageNodeId"`
	LastStartMs     int64  `gorm:"column:last_start_ms" json:"lastStartMs"`
	CreateTime      string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime      string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (RecordPlanChannel) TableName() string { return "zws_record_plan_channel" }

// CloudRecord 云端录像片段（zws_cloud_record，格式无关，locator 为身份）。
type CloudRecord struct {
	ID              int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID        int64  `gorm:"column:device_id" json:"deviceId"`
	ChannelID       int64  `gorm:"column:channel_id;index:idx_channel_time,priority:1" json:"channelId"`
	DeviceInternal  string `gorm:"column:device_internal;size:64" json:"deviceInternal"`
	ChannelInternal string `gorm:"column:channel_internal;size:64" json:"channelInternal"`
	ChannelKey      string `gorm:"column:channel_key;size:160;uniqueIndex:uk_node_channel_locator,priority:2" json:"channelKey"`
	Format          int    `gorm:"column:format" json:"format"`
	Locator         string `gorm:"column:locator;size:512;uniqueIndex:uk_node_channel_locator,priority:3,length:255" json:"locator"`
	SlotID          int64  `gorm:"column:slot_id" json:"slotId"` // PS 专用，非 PS 为 0
	PeriodKey       string `gorm:"column:period_key;size:16;index:idx_channel_period,priority:2" json:"periodKey"`
	StartMs         int64  `gorm:"column:start_ms;index:idx_channel_time,priority:2;index:idx_start_ms" json:"startMs"`
	EndMs           int64  `gorm:"column:end_ms" json:"endMs"`
	DurationMs      int64  `gorm:"column:duration_ms" json:"durationMs"`
	SizeBytes       int64  `gorm:"column:size_bytes" json:"sizeBytes"`
	StorageNodeID   string `gorm:"column:storage_node_id;size:128;uniqueIndex:uk_node_channel_locator,priority:1" json:"storageNodeId"`
	Status          int    `gorm:"column:status" json:"status"`
	CreateTime      string `gorm:"column:create_time;size:50" json:"createTime"`
}

func (CloudRecord) TableName() string { return "zws_cloud_record" }
