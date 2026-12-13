import request from '@/utils/request'

// 目录节点按 kind 走不同基路径：region 行政区划 / group 业务分组。
const base = (kind) => (kind === 'group' ? '/groups' : '/regions')

// 子节点（懒加载；parentId 为空取根级）
export function listChildren(kind, params) {
  return request.get(`${base(kind)}/children`, { params })
}

// 新建节点
export function createNode(kind, data) {
  return request.post(base(kind), data)
}

// 编辑节点
export function updateNode(kind, id, data) {
  return request.put(`${base(kind)}/${id}`, data)
}

// 删除节点（连同下级；仅解除挂载不动设备）
export function deleteNode(kind, id) {
  return request.delete(`${base(kind)}/${id}`)
}

// 移动节点到新的上级（parentId 为空表示移到根）
export function moveNode(kind, id, parentId) {
  return request.put(`${base(kind)}/${id}/parent`, { parentId })
}

// 国标目录预览（区划/业务分组/区划下挂载通道）
export function previewCatalog() {
  return request.get('/catalog/preview')
}

// 节点下设备分页
export function listNodeDevices(kind, id, params) {
  return request.get(`${base(kind)}/${id}/devices`, { params })
}

// 挂载设备到节点
export function mountDevices(kind, id, deviceIds) {
  return request.post(`${base(kind)}/${id}/devices`, { deviceIds })
}

// 从节点解除设备挂载
export function unmountDevices(kind, id, deviceIds) {
  return request.delete(`${base(kind)}/${id}/devices`, { data: { deviceIds } })
}

// ---- 仅 region ----

// 按区划编码一键建树（自动补齐上级）
export function buildFromCivilCode(code) {
  return request.post('/regions/from-civil-code', { code })
}

// 区划编码直接下级（一键建树三级联动）
export function civilChildren(parent) {
  return request.get('/regions/civil-codes', { params: { parent } })
}

// 区划→对外国标码映射
export function listMappings() {
  return request.get('/regions/code-mappings')
}

export function upsertMapping(data) {
  return request.put('/regions/code-mappings', data)
}

export function deleteMapping(regionId) {
  return request.delete(`/regions/code-mappings/${regionId}`)
}
