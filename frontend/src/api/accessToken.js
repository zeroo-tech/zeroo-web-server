import request from '@/utils/request'

// 接入密钥列表（Token 已掩码）
export function listAccessTokens(params) {
  return request.get('/access-tokens', { params })
}

// 新建（Token 留空自动生成；返回完整 Token，仅此一次）
export function createAccessToken(data) {
  return request.post('/access-tokens', data)
}

// 编辑（名称 / 备注 / 启用）
export function updateAccessToken(id, data) {
  return request.put(`/access-tokens/${id}`, data)
}

// 启用 / 停用
export function setAccessTokenEnabled(id, enabled) {
  return request.put(`/access-tokens/${id}/enabled`, { enabled })
}

// 重置 Token（返回新 Token，仅此一次）
export function resetAccessToken(id) {
  return request.post(`/access-tokens/${id}/reset`)
}

// 删除
export function deleteAccessToken(id) {
  return request.delete(`/access-tokens/${id}`)
}
