package handler

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	eventapp "zweb-server/internal/application/event"
	recordapp "zweb-server/internal/application/record"
	"zweb-server/internal/domain/event"
	"zweb-server/internal/interfaces/http/response"
)

// EventHandler 事件/报警接口。
type EventHandler struct {
	svc  *eventapp.Service
	clip EventClipPlayer
}

// EventClipPlayer 按通道+时间点生成 web 回放地址（record.Service 实现）。
type EventClipPlayer interface {
	PlaybackAt(ctx context.Context, channelID, atMs int64) (*recordapp.WebClipResult, error)
}

// SetClipPlayer 注入回放能力（事件/报警「回放」按钮）。
func (h *EventHandler) SetClipPlayer(p EventClipPlayer) { h.clip = p }

func NewEventHandler(svc *eventapp.Service) *EventHandler { return &EventHandler{svc: svc} }

// ListEvents GET /api/v1/events
func (h *EventHandler) ListEvents(c *gin.Context) {
	f := parseEventFilter(c)
	list, total, err := h.svc.ListEvents(c.Request.Context(), f)
	if err != nil {
		response.Fail(c, 6000, "加载事件失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// ListAlarms GET /api/v1/alarms
func (h *EventHandler) ListAlarms(c *gin.Context) {
	f := parseEventFilter(c)
	list, total, err := h.svc.ListAlarms(c.Request.Context(), f)
	if err != nil {
		response.Fail(c, 6000, "加载报警失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// EventTypes GET /api/v1/event-types
func (h *EventHandler) EventTypes(c *gin.Context) {
	list, err := h.svc.EventTypes(c.Request.Context())
	if err != nil {
		response.Fail(c, 6000, "加载事件类型失败")
		return
	}
	response.OK(c, gin.H{"list": list})
}

type disposalReq struct {
	Status string `json:"status"`
	Remark string `json:"remark"`
}

// DisposeAlarm PUT /api/v1/alarms/:id/disposal
func (h *EventHandler) DisposeAlarm(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "报警 ID 非法")
		return
	}
	var req disposalReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	// 处置人以登录态为准（URL 里的 username），接口不接受前端传值（§5 /alarm 契约）。
	handledBy := c.GetString("username")
	if err := h.svc.DisposeAlarm(c.Request.Context(), id, req.Status, handledBy, req.Remark); err != nil {
		response.Fail(c, 6000, err.Error())
		return
	}
	updated, _ := h.svc.GetAlarm(c.Request.Context(), id)
	response.OK(c, updated)
}

// GetEvent GET /api/v1/events/:id 事件详情（图片/原始报文，详情抽屉用）。
func (h *EventHandler) GetEvent(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "事件 ID 非法")
		return
	}
	e, err := h.svc.GetEvent(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, 6000, "加载事件失败")
		return
	}
	if e == nil {
		response.Fail(c, http.StatusNotFound, "事件不存在")
		return
	}
	// 列表不返回原始报文（体积大、排障用），详情单独返回：拷贝一份剥掉 RawJSON，不修改原实体。
	detail := *e
	raw := detail.RawJSON
	detail.RawJSON = ""
	response.OK(c, gin.H{"event": &detail, "rawJson": raw})
}

// GetAlarm GET /api/v1/alarms/:id 报警详情（含关联事件的原始报文，详情抽屉用）。
func (h *EventHandler) GetAlarm(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "报警 ID 非法")
		return
	}
	a, err := h.svc.GetAlarm(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, 6000, "加载报警失败")
		return
	}
	if a == nil {
		response.Fail(c, http.StatusNotFound, "报警不存在")
		return
	}
	// 原始报文取自关联事件（报警是事件的投影，本身不落报文）；事件已被删除时为空。
	raw := ""
	if e, err := h.svc.GetEventByEventID(c.Request.Context(), a.EventID); err == nil && e != nil {
		raw = e.RawJSON
	}
	response.OK(c, gin.H{"alarm": a, "rawJson": raw})
}

// EventPlayback POST /api/v1/events/:id/playback 事件回放（通道 + 事件时刻）。
// 用 POST：会打开 ZCS 回放源 / ZMS 回放会话，属有副作用的操作（同 §2.10 cloud-record play）。
func (h *EventHandler) EventPlayback(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "事件 ID 非法")
		return
	}
	e, err := h.svc.GetEvent(c.Request.Context(), id)
	if err != nil || e == nil {
		response.Fail(c, http.StatusNotFound, "事件不存在")
		return
	}
	h.playbackAt(c, e.ChannelID, e.OccurredAt)
}

// AlarmPlayback POST /api/v1/alarms/:id/playback 报警回放（通道 + 报警时刻）。
func (h *EventHandler) AlarmPlayback(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "报警 ID 非法")
		return
	}
	a, err := h.svc.GetAlarm(c.Request.Context(), id)
	if err != nil || a == nil {
		response.Fail(c, http.StatusNotFound, "报警不存在")
		return
	}
	h.playbackAt(c, a.ChannelID, a.AlarmTime)
}

func (h *EventHandler) playbackAt(c *gin.Context, channelID *int64, atMs int64) {
	if channelID == nil {
		response.OK(c, recordapp.WebClipResult{Reason: "事件未关联通道"})
		return
	}
	if h.clip == nil {
		response.OK(c, recordapp.WebClipResult{Reason: "回放能力未启用"})
		return
	}
	res, err := h.clip.PlaybackAt(c.Request.Context(), *channelID, atMs)
	if err != nil {
		response.Fail(c, 6000, err.Error())
		return
	}
	response.OK(c, res)
}

type purgeReq struct {
	All   bool  `json:"all"`
	Start int64 `json:"start"` // unix ms
	End   int64 `json:"end"`
}

// PurgeEvents POST /api/v1/events/purge 删除事件记录（全量或时间范围），报警级联删除。
func (h *EventHandler) PurgeEvents(c *gin.Context) {
	var req purgeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	n, err := h.svc.PurgeEvents(c.Request.Context(), event.PurgeFilter{All: req.All, StartMs: req.Start, EndMs: req.End})
	if err != nil {
		response.Fail(c, 6000, err.Error())
		return
	}
	response.OK(c, gin.H{"deleted": n})
}

// PurgeAlarms POST /api/v1/alarms/purge 删除报警记录（全量或时间范围，事件保留）。
func (h *EventHandler) PurgeAlarms(c *gin.Context) {
	var req purgeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	n, err := h.svc.PurgeAlarms(c.Request.Context(), event.PurgeFilter{All: req.All, StartMs: req.Start, EndMs: req.End})
	if err != nil {
		response.Fail(c, 6000, err.Error())
		return
	}
	response.OK(c, gin.H{"deleted": n})
}

func parseEventFilter(c *gin.Context) event.Filter {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	count, _ := strconv.Atoi(c.DefaultQuery("count", "20"))
	deviceID, _ := strconv.ParseInt(c.Query("deviceId"), 10, 64)
	channelID, _ := strconv.ParseInt(c.Query("channelId"), 10, 64)
	start, _ := strconv.ParseInt(c.Query("start"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end"), 10, 64)
	return event.Filter{
		Page: page, Count: count,
		DeviceID: deviceID, ChannelID: channelID,
		EventType: c.Query("eventType"),
		Severity:  c.Query("severity"),
		Status:    c.Query("status"),
		StartMs:   start, EndMs: end,
		Order: c.Query("order"),
	}
}
