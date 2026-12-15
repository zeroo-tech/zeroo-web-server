package model

// Node 媒体/存储统一节点（zws_node，ZMF 通过 hook 自注册）。
// node_id = <ip>_<server_id>；type 区分 media/storage/all。
type Node struct {
	ID            int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	NodeID        string `gorm:"column:node_id;size:128;uniqueIndex:uk_node_id" json:"nodeId"`
	ServerID      string `gorm:"column:server_id;size:64" json:"serverId"`
	Type          string `gorm:"column:type;size:16;index:idx_node_type" json:"type"`
	Mode          string `gorm:"column:mode;size:32" json:"mode"`
	Name          string `gorm:"column:name;size:128" json:"name"`
	IP            string `gorm:"column:ip;size:64" json:"ip"`
	HookIP        string `gorm:"column:hook_ip;size:64" json:"hookIp"`
	Secret        string `gorm:"column:secret;size:128" json:"-"`
	HTTPPort      int    `gorm:"column:http_port" json:"httpPort"`
	HTTPSSLPort   int    `gorm:"column:http_ssl_port" json:"httpSslPort"`
	RTSPPort      int    `gorm:"column:rtsp_port" json:"rtspPort"`
	RTSPSSLPort   int    `gorm:"column:rtsp_ssl_port" json:"rtspSslPort"`
	RTMPPort      int    `gorm:"column:rtmp_port" json:"rtmpPort"`
	RTMPSSLPort   int    `gorm:"column:rtmp_ssl_port" json:"rtmpSslPort"`
	SRTPort       int    `gorm:"column:srt_port" json:"srtPort"`
	WebRTCPortMin int    `gorm:"column:webrtc_port_min" json:"webrtcPortMin"`
	WebRTCPortMax int    `gorm:"column:webrtc_port_max" json:"webrtcPortMax"`
	EnableRTSP    bool   `gorm:"column:enable_rtsp" json:"enableRtsp"`
	EnableRTMP    bool   `gorm:"column:enable_rtmp" json:"enableRtmp"`
	EnableHLS     bool   `gorm:"column:enable_hls" json:"enableHls"`
	EnableSRT     bool   `gorm:"column:enable_srt" json:"enableSrt"`
	EnableWebRTC  bool   `gorm:"column:enable_webrtc" json:"enableWebrtc"`
	CapacityGB    int64  `gorm:"column:capacity_gb" json:"capacityGb"`
	UsedGB        int64  `gorm:"column:used_gb" json:"usedGb"`
	Slots         int    `gorm:"column:slots" json:"slots"`
	FreeSlots     int    `gorm:"column:free_slots" json:"freeSlots"`
	Streams       int    `gorm:"column:streams" json:"streams"`
	Readers       int    `gorm:"column:readers" json:"readers"`
	RecordTasks   int    `gorm:"column:record_tasks" json:"recordTasks"`
	Version       string `gorm:"column:version;size:32" json:"version"`
	Online        bool   `gorm:"column:online;index:idx_node_online" json:"online"`
	LastHB        int64  `gorm:"column:last_hb" json:"lastHb"`
	CreateTime    string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime    string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (Node) TableName() string { return "zws_node" }
