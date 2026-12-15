import request from '@/utils/request'

// 媒体节点列表（ZMF 自注册，type = media/all）
export function listMediaServers() {
  return request.get('/media-servers')
}

// 媒体节点改名
export function renameMediaServer(id, name) {
  return request.put(`/media-servers/${id}`, { name })
}

// 媒体节点删除（仅离线节点，用于清理脏数据）
export function deleteMediaServer(id) {
  return request.delete(`/media-servers/${id}`)
}

// 存储节点列表（ZMF 自注册，type = storage/all）
export function listStorageNodes() {
  return request.get('/storage-nodes')
}

// 存储节点改名
export function renameStorageNode(id, name) {
  return request.put(`/storage-nodes/${id}`, { name })
}

// 存储节点删除（仅离线节点，用于清理脏数据）
export function deleteStorageNode(id) {
  return request.delete(`/storage-nodes/${id}`)
}

// 活动媒体会话（排障用）
export function listMediaSessions() {
  return request.get('/media-sessions')
}
