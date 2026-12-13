import request from '@/utils/request'

// 录制总览（按设备维度）：[{deviceId,deviceName,gbCode,online,channelCount,recordingCount,added,state}]
export function listRecordDevices() {
  return request.get('/record/plans')
}

// 某设备下通道录像状态（展开行用）
export function getDeviceRecordChannels(deviceId) {
  return request.get(`/record/plans/${deviceId}/channels`)
}

// 开启设备连续录制
export function enableDeviceRecord(deviceId) {
  return request.post(`/record/plans/${deviceId}/enable`)
}

// 停止设备连续录制
export function disableDeviceRecord(deviceId) {
  return request.post(`/record/plans/${deviceId}/disable`)
}

// 读取录像计划配置（含时段）：{deviceId,mode,timeZone,retentionDays,recordFormat,enabled,schedules:[{daysOfWeek,startMin,endMin}]}
export function getRecordPlanConfig(deviceId) {
  return request.get(`/record/plans/${deviceId}/schedule`)
}

// 保存录像计划配置（含时段，服务端做并集归一）
export function saveRecordPlanConfig(deviceId, data) {
  return request.put(`/record/plans/${deviceId}/schedule`, data)
}

// 某通道某段时间的云端录像片段：{channelId,channelKey,playBase,segments:[...]}
export function listCloudRecords(channelId, startMs, endMs) {
  return request.get('/cloud-records', { params: { channelId, start: startMs, end: endMs } })
}

// 删除云端录像片段（不可恢复）
export function deleteCloudRecord(id) {
  return request.delete(`/cloud-records/${id}`)
}

// 全量清空云端录像片段：传 channelId 清通道全部；只传 deviceId 清设备全部通道。
export function purgeCloudRecords({ deviceId, channelId } = {}) {
  return request.post('/cloud-records/purge', null, { params: { deviceId, channelId } })
}
