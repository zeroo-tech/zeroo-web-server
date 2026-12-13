package gbsip

import "github.com/zero-pipe/gb28181-go/session"

// GB28181 设备侧录像检索（RecordInfo，GB/T 28181-2016 §A.2.6.7）。
// 平台向设备查询指定通道、指定时间段内的录像文件列表，供设备本地存储回放使用。

// RecordItem 一个录像文件条目（RecordList/Item）。
type RecordItem struct {
	DeviceID   string
	Name       string
	FilePath   string
	FileSize   string
	StartTime  string // 设备返回的设备本地时间，形如 2024-01-01T10:00:00 或带空格
	EndTime    string
	Secrecy    int
	Type       string // time / alarm / manual
	RecorderID string
}

// RecordInfo 一次 RecordInfo 查询的聚合应答（分片应答由协议库自动合并）。
type RecordInfo struct {
	DeviceID  string
	ChannelID string
	SN        string
	SumNum    int
	Count     int
	Items     []RecordItem
}

// SendRecordInfoQuery 向设备发起录像检索，返回 SN 与结果通道。
// 超时/取消由调用方控制（select ctx.Done/超时后调用 CancelRecordQuery）。
func (m *Manager) SendRecordInfoQuery(deviceID, channelID, startTime, endTime string) (string, <-chan *RecordInfo, error) {
	p, err := m.peer(deviceID)
	if err != nil {
		return "", nil, err
	}
	sn, ch := m.srv.SendRecordInfoQuery(p, channelID, startTime, endTime)
	out := make(chan *RecordInfo, 1)
	go func() {
		defer close(out)
		info, ok := <-ch
		if !ok || info == nil {
			return
		}
		out <- toRecordInfo(info)
	}()
	return sn, out, nil
}

// CancelRecordQuery 取消挂起的录像检索。
func (m *Manager) CancelRecordQuery(sn string) { m.srv.CancelRecordQuery(sn) }

func toRecordInfo(info *session.RecordInfo) *RecordInfo {
	out := &RecordInfo{
		DeviceID: info.DeviceID, ChannelID: info.ChannelID, SN: info.SN,
		SumNum: info.SumNum, Count: info.Count,
	}
	for _, it := range info.RecordList {
		out.Items = append(out.Items, RecordItem{
			DeviceID: it.DeviceID, Name: it.Name, FilePath: it.FilePath, FileSize: it.FileSize,
			StartTime: it.StartTime, EndTime: it.EndTime, Secrecy: it.Secrecy,
			Type: it.Type, RecorderID: it.RecorderID,
		})
	}
	return out
}
