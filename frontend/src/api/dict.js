import request from '@/utils/request'

// 数据字典项（只读）。type: device_type / channel_type / coordinate_system / manufacturer
export function listDictItems(type, enabledOnly = true) {
  return request.get('/dict/items', { params: { type, enabled: enabledOnly ? 1 : 0 } })
}

// 字典类型 CRUD
export function listDictTypes() {
  return request.get('/dict/types')
}
export function createDictType(data) {
  return request.post('/dict/types', data)
}
export function updateDictType(id, data) {
  return request.put(`/dict/types/${id}`, data)
}
export function deleteDictType(id) {
  return request.delete(`/dict/types/${id}`)
}

// 字典项 CRUD
export function createDictItem(data) {
  return request.post('/dict/items', data)
}
export function updateDictItem(id, data) {
  return request.put(`/dict/items/${id}`, data)
}
export function deleteDictItem(id) {
  return request.delete(`/dict/items/${id}`)
}
