import request from '@/utils/request'

// 服务端能力位（决定是否显示插件/代理等商业模块入口）。
export function getCapabilities() {
  return request.get('/server/capabilities')
}
