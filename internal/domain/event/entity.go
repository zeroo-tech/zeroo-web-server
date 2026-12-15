// Package event 事件与报警领域：事件类型、事件信封、报警投影、订阅状态。
package event

// 订阅种类（与 gbsip 一致；gb28181 用前三个，onvif 用 event）。
const (
	SubCatalog        = "catalog"
	SubMobilePosition = "mobile_position"
	SubAlarm          = "alarm"
	SubEvent          = "event"
)

// 订阅状态。
const (
	SubStatusActive = "active"
	// SubStatusPending 待重新下发：插件重启丢会话后订阅状态待补下发，探活对账重试直至成功。
	SubStatusPending = "pending"
	SubStatusEnded   = "ended"
	SubStatusError   = "error"
)

// 报警处置状态。
const (
	AlarmUnhandled = "unhandled"
	AlarmHandled   = "handled"
	AlarmIgnored   = "ignored"
)

// 事件处置状态。
const (
	EventNew     = "new"
	EventHandled = "handled"
	EventIgnored = "ignored"
)

// 来源协议。
const (
	SourceGB28181 = "gb28181"
	SourceONVIF   = "onvif"
	SourcePlugin  = "plugin"
)

// 事件类型码（与 zws_event_type.code 种子一致；未注册值写入时归一为 TypeOther）。
const (
	TypeMotion         = "motion"
	TypeLineCrossing   = "line_crossing"
	TypeIntrusion      = "intrusion"
	TypeRegionEntrance = "region_entrance"
	TypeRegionExiting  = "region_exiting"
	TypeLoitering      = "loitering"
	TypeVideoLoss      = "video_loss"
	TypeTamper         = "tamper"
	TypeAudioAbnormal  = "audio_abnormal"
	TypeFace           = "face"
	TypeSceneChange    = "scene_change"
	TypeDefocus        = "defocus"
	TypePlate          = "plate"
	TypeAlarmInput     = "alarm_input"
	// TypeOther 未识别事件的兜底码（词典种子存在，不投影报警）。
	TypeOther = "other"
	// TypeGenericAlarm GB 未识别报警类型的兜底码（词典种子 'alarm'，投影报警）。
	TypeGenericAlarm = "alarm"
)

// 严重级别（与 zws_event_type.severity 一致）。
const (
	SeverityCritical = "critical"
	SeverityMajor    = "major"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"
)

// Type 事件类型。
type Type struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	Severity      string `json:"severity"`
	AlarmEligible bool   `json:"alarmEligible"`
	RequiresVideo bool   `json:"requiresVideo"`
	Enabled       bool   `json:"enabled"`
}

// Event 事件信封。事件身份由平台自增 id 唯一表示（不再有外部事件号）。
type Event struct {	ID                  int64  `json:"id"`
	DeviceID            int64  `json:"deviceId"`
	ChannelID           *int64 `json:"channelId"`
	EventType           string `json:"eventType"`
	Severity            string `json:"severity"`
	Status              string `json:"status"`
	OccurredAt          int64  `json:"occurredAt"`
	ReceivedAt          int64  `json:"receivedAt"`
	DeviceInternalCode  string `json:"deviceInternalCode"`
	ChannelInternalCode string `json:"channelInternalCode"`
	// 可读名称（查询时 join 补全，仅读投影，不落库）。
	DeviceName  string `json:"deviceName"`
	ChannelName string `json:"channelName"`
	BBoxJSON    string `json:"bboxJson"`
	ImageURL    string `json:"imageUrl"`
	RawJSON     string `json:"-"`
	Source      string `json:"source"`
	CreateTime  string `json:"createTime"`
}

// IngestInput 协议层归一后的统一事件入库输入（GB28181 / ONVIF / 插件 MQTT 共用）。
// 归一（类型字典、严重级别、是否投影报警）由 eventingest.Service 统一完成；
// 事件身份由平台自增 id 生成，去重按自然键 uk_event_dedup。
type IngestInput struct {
	DeviceID            int64
	ChannelID           *int64
	DeviceInternalCode  string
	ChannelInternalCode string
	// EventType 协议/插件上报的事件类型码（以 zws_event_type 字典为 SSOT，未注册归一为 other）。
	EventType string
	// Severity 上报级别：字典有值以字典为准，字典缺失时才作为兜底（空→warning）。
	Severity   string
	OccurredAt int64 // 发生时间（unix ms）；0=当前时间
	ReceivedAt int64 // 接收时间（unix ms）；0=当前时间
	ImageURL   string
	BBoxJSON   string
	RawJSON    string
	Source     string
	// 报警附加信息（仅报警来源提供；是否投影为报警仍由事件类型字典 alarm_eligible 决定）。
	Longitude *float64
	Latitude  *float64
}

// Alarm 报警投影。
type Alarm struct {
	ID      int64 `json:"id"`
	EventRef int64 `json:"eventRef"` // 关联事件 id（zws_event.id）
	DeviceID            int64  `json:"deviceId"`
	ChannelID           *int64 `json:"channelId"`
	AlarmCode           string `json:"alarmCode"`
	Severity            string `json:"severity"`
	AlarmTime           int64  `json:"alarmTime"`
	DeviceInternalCode  string `json:"deviceInternalCode"`
	ChannelInternalCode string `json:"channelInternalCode"`
	// 可读名称（查询时 join 补全，仅读投影，不落库）。
	DeviceName  string   `json:"deviceName"`
	ChannelName string   `json:"channelName"`
	// ImageURL 来自关联事件的图片（查询时补全，报警表不落图片）。
	ImageURL  string   `json:"imageUrl"`
	Longitude *float64 `json:"longitude"`
	Latitude  *float64 `json:"latitude"`
	BBoxJSON  string   `json:"bboxJson"`
	Status    string   `json:"status"`
	HandledBy string   `json:"handledBy"`
	HandledAt int64    `json:"handledAt"`
	Remark    string   `json:"remark"`
	CreateTime string  `json:"createTime"`
}

// Subscription 订阅状态。
type Subscription struct {
	ID          int64  `json:"id"`
	DeviceID    int64  `json:"deviceId"`
	Protocol    string `json:"protocol"`
	Kind        string `json:"kind"`
	Enabled     bool   `json:"enabled"`
	CycleSec    int    `json:"cycleSec"`
	IntervalSec int    `json:"intervalSec"`
	RemoteID    string `json:"remoteId"`
	Status      string `json:"status"`
	LastError   string `json:"lastError"`
	LastNotify  int64  `json:"lastNotify"`
	ExpireAt    int64  `json:"expireAt"`
	CreateTime  string `json:"createTime"`
	UpdateTime  string `json:"updateTime"`
}

// Filter 事件查询条件。
type Filter struct {
	Page      int
	Count     int
	DeviceID  int64
	ChannelID int64
	EventType string
	Severity  string
	Status    string
	StartMs   int64
	EndMs     int64
	// Order 时间排序方向："asc" 最早在前；其它/空 = "desc" 最新在前。
	Order string
}

// PurgeFilter 删除记录条件：All=true 全量清空；否则按时间范围（含边界）。
type PurgeFilter struct {
	All     bool
	StartMs int64
	EndMs   int64
}

// Repository 事件/报警/订阅仓储。
type Repository interface {
	// SaveEventWithAlarm 同一事务写入事件与（可选的）报警投影：事件自然键命中重复时
	// 返回 duplicated=true 且不写报警；报警 EventRef 自动回填为事件 id。
	SaveEventWithAlarm(e *Event, alarm *Alarm) (id int64, duplicated bool, err error)
	GetEventType(code string) (*Type, error)
	ListEventTypes() ([]*Type, error)

	UpsertSubscription(s *Subscription) error
	GetSubscription(deviceID int64, kind string) (*Subscription, error)
	ListSubscriptions(deviceID int64) ([]*Subscription, error)
	// ListRenewDue 返回需续订的订阅：enabled 且 expire_at 落在 (0, nowMs+leadMs]。
	ListRenewDue(nowMs, leadMs int64) ([]*Subscription, error)
	TouchSubscriptionNotify(deviceID int64, kind string, ts int64) error

	ListEvents(f Filter) ([]*Event, int64, error)
	ListAlarms(f Filter) ([]*Alarm, int64, error)
	GetEvent(id int64) (*Event, error)
	GetAlarm(id int64) (*Alarm, error)
	UpdateAlarmDisposal(id int64, status, handledBy, remark string, handledAt int64) error
	// DeleteEvents 按条件删除事件；关联报警随外键级联删除。
	DeleteEvents(f PurgeFilter) (int64, error)
	DeleteAlarms(f PurgeFilter) (int64, error)
	// ListEventImageKeys 取满足删除条件的事件图片 key（只取对象 key，跳过 http(s) 完整地址）。
	ListEventImageKeys(f PurgeFilter) ([]string, error)
	// ListEventImageKeysByDevice 取某设备全部事件的图片 key（删设备前收集，供清理对象存储）。
	ListEventImageKeysByDevice(deviceID int64) ([]string, error)
}
