package model

// MediaServer 媒体节点（zws_media_server，ZMS 通过 hook 自注册）。
type MediaServer struct {
	ID            int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	MediaServerID string `gorm:"column:media_server_id;size:64;uniqueIndex:uk_media_server_id" json:"mediaServerId"`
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
	Version       string `gorm:"column:version;size:32" json:"version"`
	Online        bool   `gorm:"column:online" json:"online"`
	LastHB        int64  `gorm:"column:last_hb" json:"lastHb"`
	CreateTime    string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime    string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (MediaServer) TableName() string { return "zws_media_server" }

// StorageNode 存储节点（zws_storage_node，ZCS 通过 hook 自注册）。
type StorageNode struct {
	ID          int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	NodeID      string `gorm:"column:node_id;size:128;uniqueIndex:uk_storage_node_id" json:"nodeId"`
	Name        string `gorm:"column:name;size:128" json:"name"`
	IP          string `gorm:"column:ip;size:64" json:"ip"`
	HookIP      string `gorm:"column:hook_ip;size:64" json:"hookIp"`
	Secret      string `gorm:"column:secret;size:128" json:"-"`
	HTTPPort    int    `gorm:"column:http_port" json:"httpPort"`
	RTSPPort    int    `gorm:"column:rtsp_port" json:"rtspPort"`
	CapacityGB  int64  `gorm:"column:capacity_gb" json:"capacityGb"`
	UsedGB      int64  `gorm:"column:used_gb" json:"usedGb"`
	Slots       int    `gorm:"column:slots" json:"slots"`
	FreeSlots   int    `gorm:"column:free_slots" json:"freeSlots"`
	PlaybackApp string `gorm:"column:playback_app;size:32" json:"playbackApp"`
	Version     string `gorm:"column:version;size:32" json:"version"`
	Online      bool   `gorm:"column:online" json:"online"`
	LastHB      int64  `gorm:"column:last_hb" json:"lastHb"`
	CreateTime  string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime  string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (StorageNode) TableName() string { return "zws_storage_node" }
