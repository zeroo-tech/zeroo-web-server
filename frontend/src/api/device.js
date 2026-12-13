import request from '@/utils/request'

// 设备列表
export function listDevices(params) {
  return request.get('/devices', { params })
}

// 设备详情（主表 + 扩展 + 绑定）
export function getDevice(id) {
  return request.get(`/devices/${id}`)
}

// 添加设备
export function createDevice(data) {
  return request.post('/devices', data)
}

// 编辑设备
export function updateDevice(id, data) {
  return request.put(`/devices/${id}`, data)
}

// 删除设备
export function deleteDevice(id) {
  return request.delete(`/devices/${id}`)
}

// 某设备的通道列表
export function listDeviceChannels(id, params) {
  return request.get(`/devices/${id}/channels`, { params })
}

// 触发目录同步（GB28181）
export function syncDevice(id) {
  return request.post(`/devices/${id}/sync`)
}

// 设备订阅状态
export function listSubscriptions(id) {
  return request.get(`/devices/${id}/subscriptions`)
}

// 开启/关闭订阅
export function setSubscription(id, kind, enabled) {
  return request.put(`/devices/${id}/subscriptions/${kind}`, { enabled })
}

// 电子地图打点（有经纬度的设备）
export function listDeviceLocations() {
  return request.get('/map/devices')
}
