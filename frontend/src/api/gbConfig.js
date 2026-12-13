import request from '@/utils/request'

// 读取国标 SIP 配置
export function getGBConfig() {
  return request.get('/gb-config')
}

// 保存国标 SIP 配置（密码留空=不修改）
export function saveGBConfig(data) {
  return request.put('/gb-config', data)
}
