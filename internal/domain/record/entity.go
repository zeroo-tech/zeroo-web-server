// Package record 录制与云端录像领域（E 切片）：设备录制配置、计划通道任务、云端录像片段。
// 录制由 ZCS 承担，按设备连续录制；application 只依赖本包接口与其它 domain。
package record

// 通道录制状态。
const (
	RecStateIdle      = 0 // 未录制
	RecStateRecording = 1 // 录制中
	RecStateError     = 2 // 异常
)

// 计划录制模式。
const (
	ModeContinuous = 0 // 连续录制（全时段）
	ModeScheduled  = 1 // 按时段
)

// 云端录像片段状态。
const (
	CloudStatusRecording = 1 // 录制中
	CloudStatusNormal    = 2 // 正常
	CloudStatusFragment  = 3 // 残片
)

// 录像格式（ZCS record_object.format）。本平台默认 PS，MP4/fMP4 为可扩展。
const (
	FormatPS   = 1 // MPEG-PS 槽位
	FormatMP4  = 2 // MP4 文件分段
	FormatFMP4 = 3 // fMP4 HLS 分片
)

// Plan 录像计划（一台设备一条，配置层）。
type Plan struct {
	ID             int64  `json:"id"`
	DeviceID       int64  `json:"deviceId"`
	DeviceInternal string `json:"deviceInternal"`
	DeviceGBCode   string `json:"deviceGbCode"`
	Mode           int    `json:"mode"` // ModeContinuous / ModeScheduled
	TimeZone       string `json:"timeZone"`
	RetentionDays  int    `json:"retentionDays"` // 0=全局默认
	RecordFormat   int    `json:"recordFormat"`  // FormatPS / FormatMP4 / FormatFMP4
	Enabled        bool   `json:"enabled"`
	Remark         string `json:"remark"`
	CreateTime     string `json:"createTime"`
	UpdateTime     string `json:"updateTime"`
}

// Schedule 录像时段规则（计划子表，多规则取并集）。
type Schedule struct {
	ID         int64  `json:"id"`
	PlanID     int64  `json:"planId"`
	DaysOfWeek string `json:"daysOfWeek"` // CSV 0=周日..6=周六，空=每天
	StartMin   int    `json:"startMin"`   // 0..1439
	EndMin     int    `json:"endMin"`     // 1..1440
	Enabled    bool   `json:"enabled"`
	CreateTime string `json:"createTime"`
	UpdateTime string `json:"updateTime"`
}

// PlanChannel 录像记录（运行态：每通道应录/实录状态）。
type PlanChannel struct {
	ID              int64  `json:"id"`
	PlanID          int64  `json:"planId"`
	DeviceID        int64  `json:"deviceId"`
	ChannelID       int64  `json:"channelId"`
	ChannelInternal string `json:"channelInternal"`
	ChannelKey      string `json:"channelKey"`
	ActiveState     int    `json:"activeState"` // 计划应录 0/1
	RecState        int    `json:"recState"`    // 实际 0/1/2
	StorageNodeID   string `json:"storageNodeId"`
	LastStartMs     int64  `json:"lastStartMs"`
	CreateTime      string `json:"createTime"`
	UpdateTime      string `json:"updateTime"`
}

// CloudRecord 云端录像片段（格式无关，locator 为身份）。
type CloudRecord struct {
	ID              int64  `json:"id"`
	DeviceID        int64  `json:"deviceId"`
	ChannelID       int64  `json:"channelId"`
	DeviceInternal  string `json:"deviceInternal"`
	ChannelInternal string `json:"channelInternal"`
	ChannelKey      string `json:"channelKey"`
	Format          int    `json:"format"`
	Locator         string `json:"locator"`
	SlotID          int64  `json:"slotId"` // PS 专用，非 PS 为 0
	PeriodKey       string `json:"periodKey"`
	StartMs         int64  `json:"startMs"`
	EndMs           int64  `json:"endMs"`
	DurationMs      int64  `json:"durationMs"`
	SizeBytes       int64  `json:"sizeBytes"`
	StorageNodeID   string `json:"storageNodeId"`
	Status          int    `json:"status"`
	CreateTime      string `json:"createTime"`
}

// Repository 录制仓储。
type Repository interface {
	// 设备录制计划（按 device_id 唯一）。
	GetPlanByDevice(deviceID int64) (*Plan, error)
	ListPlans() ([]*Plan, error)
	UpsertPlan(p *Plan) (*Plan, error) // 按 device_id 幂等
	SetPlanEnabled(deviceID int64, enabled bool) error
	// DeletePlanByDevice 删除设备的录像计划及其时段/通道记录（设备删除清理用）。
	DeletePlanByDevice(deviceID int64) error

	// 时段规则（计划子表）。
	ReplaceSchedules(planID int64, schedules []*Schedule) error
	ListSchedules(planID int64) ([]*Schedule, error)

	// 录像记录（运行态通道任务）。
	ReplacePlanChannels(planID int64, chs []*PlanChannel) error
	ListPlanChannels(planID int64) ([]*PlanChannel, error)
	ListAllPlanChannels() ([]*PlanChannel, error)
	SetChannelRecState(channelKey string, state int) error
	SetChannelActiveState(channelKey string, state int) error
	// SetPlanChannelStorageNode 计划通道迁到另一存储节点（录制节点失效到阈值后换节点用）。
	SetPlanChannelStorageNode(channelKey, nodeID string) error

	// 云端录像片段（locator 为身份）。
	UpsertCloudRecord(r *CloudRecord) error
	// CreateCloudRecordIfAbsent 仅当 (channel_key, locator) 不存在时插入（补录用，不覆盖已登记片段）。
	CreateCloudRecordIfAbsent(r *CloudRecord) error
	// ListStaleRecordingRecords 列出仍标记为「录制中」且 end_ms 早于 beforeMs 的全部片段
	// （不限通道/计划是否启用：设备停录/离线后遗留的滞留行也要能收敛）。
	ListStaleRecordingRecords(beforeMs int64) ([]*CloudRecord, error)
	// SettleCloudRecord 用 ZCS 权威结果收敛一条「录制中」片段：回填 end/时长/大小并落定状态
	// （封口→正常 / 数据已不存在→残片）。
	SettleCloudRecord(id int64, endMs, durationMs, sizeBytes int64, status int) error
	ListCloudRecords(channelID, fromMs, toMs int64) ([]*CloudRecord, error)
	GetCloudRecord(id int64) (*CloudRecord, error)
	DeleteCloudRecord(id int64) error
	// DeleteCloudRecordsByChannel 批量删除某通道全部云端录像记录（物理文件由 ZCS 侧删除）。
	DeleteCloudRecordsByChannel(channelID int64) error
}
