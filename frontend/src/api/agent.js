import request from '@/utils/request'

// 代理宿主列表
export function listAgents() {
  return request.get('/agents')
}

// 插件列表（agentId 为空或 'all' 表示全部）
export function listPlugins(agentId) {
  return request.get(`/agents/${agentId || 'all'}/plugins`)
}

// 插件启停/重启：action ∈ enable | disable | restart
export function setPluginState(agentId, pluginId, action) {
  return request.post(`/agents/${agentId}/plugins/${pluginId}/${action}`)
}
