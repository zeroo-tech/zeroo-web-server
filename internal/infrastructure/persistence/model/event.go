package model

// ---------------------------------------------------------------------------
// D. 事件与报警：event_type / event / alarm / event_source / event_subscription
// 表结构唯一权威：sql/init_zws_mysql.sql；本文件仅 GORM 映射。
// ---------------------------------------------------------------------------

// EventType 事件类型（zws_event_type，静态注册表）。
type EventType struct {
	Code          string  `gorm:"column:code;size:64;primaryKey" json:"code"`
	Name          string  `gorm:"column:name;size:128" json:"name"`
	Category      *string `gorm:"column:category;size:32" json:"category"`
	Severity      *string `gorm:"column:severity;size:32" json:"severity"`
	AlarmEligible bool    `gorm:"column:alarm_eligible" json:"alarmEligible"`
	RequiresVideo bool    `gorm:"column:requires_video" json:"requiresVideo"`
	Sort          int     `gorm:"column:sort" json:"sort"`
	Enabled       bool    `gorm:"column:enabled" json:"enabled"`
	CreateTime    string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime    string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (EventType) TableName() string { return "zws_event_type" }

// Event 事件（zws_event，统一信封）。
type Event struct {
	ID                  int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	EventID             string  `gorm:"column:event_id;size:64;uniqueIndex:uk_event_id" json:"eventId"`
	DeviceID            int64   `gorm:"column:device_id;index:idx_event_device_time,priority:1" json:"deviceId"`
	ChannelID           *int64  `gorm:"column:channel_id;index:idx_event_channel_time,priority:1" json:"channelId"`
	EventType           string  `gorm:"column:event_type;size:64;index:idx_event_type_time,priority:1" json:"eventType"`
	Severity            string  `gorm:"column:severity;size:16" json:"severity"`
	Status              string  `gorm:"column:status;size:16" json:"status"`
	OccurredAt          int64   `gorm:"column:occurred_at;index:idx_event_device_time,priority:2" json:"occurredAt"`
	ReceivedAt          int64   `gorm:"column:received_at" json:"receivedAt"`
	DeviceInternalCode  string  `gorm:"column:device_internal_code;size:64" json:"deviceInternalCode"`
	ChannelInternalCode string  `gorm:"column:channel_internal_code;size:64" json:"channelInternalCode"`
	BBoxJSON            *string `gorm:"column:bbox_json" json:"bboxJson"`
	ImageURL            *string `gorm:"column:image_url;size:1024" json:"imageUrl"`
	RawJSON             *string `gorm:"column:raw_json" json:"-"`
	Source              string  `gorm:"column:source;size:16" json:"source"`
	CreateTime          string  `gorm:"column:create_time;size:50" json:"createTime"`
}

func (Event) TableName() string { return "zws_event" }

// Alarm 报警（zws_alarm，事件投影，与事件 1:1）。
type Alarm struct {
	ID                  int64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	EventID             string   `gorm:"column:event_id;size:64;uniqueIndex:uk_alarm_event" json:"eventId"`
	DeviceID            int64    `gorm:"column:device_id;index:idx_alarm_device" json:"deviceId"`
	ChannelID           *int64   `gorm:"column:channel_id" json:"channelId"`
	AlarmCode           string   `gorm:"column:alarm_code;size:64" json:"alarmCode"`
	Severity            *string  `gorm:"column:severity;size:32" json:"severity"`
	AlarmTime           int64    `gorm:"column:alarm_time;index:idx_alarm_time" json:"alarmTime"`
	DeviceInternalCode  string   `gorm:"column:device_internal_code;size:64" json:"deviceInternalCode"`
	ChannelInternalCode string   `gorm:"column:channel_internal_code;size:64" json:"channelInternalCode"`
	Longitude           *float64 `gorm:"column:longitude" json:"longitude"`
	Latitude            *float64 `gorm:"column:latitude" json:"latitude"`
	BBoxJSON            *string  `gorm:"column:bbox_json" json:"bboxJson"`
	Status              string   `gorm:"column:status;size:32;index:idx_alarm_status" json:"status"`
	HandledBy           *string  `gorm:"column:handled_by;size:128" json:"handledBy"`
	HandledAt           *int64   `gorm:"column:handled_at" json:"handledAt"`
	Remark              *string  `gorm:"column:remark;size:255" json:"remark"`
	CreateTime          string   `gorm:"column:create_time;size:50" json:"createTime"`
}

func (Alarm) TableName() string { return "zws_alarm" }

// EventSource 事件来源（zws_event_source）。
type EventSource struct {
	ID          int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID    int64   `gorm:"column:device_id;index:idx_evsrc_device" json:"deviceId"`
	ChannelID   *int64  `gorm:"column:channel_id" json:"channelId"`
	Kind        *string `gorm:"column:kind;size:32" json:"kind"`
	ExternalKey *string `gorm:"column:external_key;size:255" json:"externalKey"`
	Enabled     bool    `gorm:"column:enabled" json:"enabled"`
	ConfigJSON  *string `gorm:"column:config_json" json:"-"`
	CreateTime  string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime  string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (EventSource) TableName() string { return "zws_event_source" }

// EventSubscription 订阅/布防状态（zws_event_subscription）。
type EventSubscription struct {
	ID          int64   `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID    int64   `gorm:"column:device_id;uniqueIndex:uk_sub_device_kind,priority:1;index:idx_evsub_device" json:"deviceId"`
	Protocol    string  `gorm:"column:protocol;size:16" json:"protocol"`
	Kind        string  `gorm:"column:kind;size:32;uniqueIndex:uk_sub_device_kind,priority:2" json:"kind"`
	Enabled     bool    `gorm:"column:enabled" json:"enabled"`
	CycleSec    int     `gorm:"column:cycle_sec" json:"cycleSec"`
	IntervalSec int     `gorm:"column:interval_sec" json:"intervalSec"`
	RemoteID    *string `gorm:"column:remote_id;size:128" json:"remoteId"`
	Status      string  `gorm:"column:status;size:16" json:"status"`
	LastError   *string `gorm:"column:last_error;size:500" json:"lastError"`
	LastNotify  int64   `gorm:"column:last_notify" json:"lastNotify"`
	ExpireAt    int64   `gorm:"column:expire_at" json:"expireAt"`
	CreateTime  string  `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime  string  `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (EventSubscription) TableName() string { return "zws_event_subscription" }
