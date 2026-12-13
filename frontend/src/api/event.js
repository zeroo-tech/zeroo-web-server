import request from '@/utils/request'

// 事件列表
export function listEvents(params) {
  return request.get('/events', { params })
}

// 事件详情（含图片/原始报文）
export function getEvent(id) {
  return request.get(`/events/${id}`)
}

// 事件回放（按通道+事件时刻，返回 {supported,url,startMs,durationMs,reason}）
// POST：会打开 ZCS 回放源/ZMS 回放会话，属有副作用操作
export function getEventPlayback(id) {
  return request.post(`/events/${id}/playback`)
}

// 删除事件记录：{ all: true } 全量清空；否则 { start, end }（unix ms）
export function purgeEvents(data) {
  return request.post('/events/purge', data)
}

// 报警列表
export function listAlarms(params) {
  return request.get('/alarms', { params })
}

// 报警详情（含关联事件的原始报文）
export function getAlarm(id) {
  return request.get(`/alarms/${id}`)
}

// 报警回放（按通道+报警时刻）
export function getAlarmPlayback(id) {
  return request.post(`/alarms/${id}/playback`)
}

// 删除报警记录：{ all: true } 或 { start, end }
export function purgeAlarms(data) {
  return request.post('/alarms/purge', data)
}

// 事件类型
export function listEventTypes() {
  return request.get('/event-types')
}

// 报警处置（处置人由后端按登录态写入）
export function disposeAlarm(id, data) {
  return request.put(`/alarms/${id}/disposal`, data)
}
