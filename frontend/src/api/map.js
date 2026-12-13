import request from '@/utils/request'

// 电子地图配置（默认中心点/缩放）：{ config: { centerLng, centerLat, zoom } }
export function getMapConfig() {
  return request.get('/map/config')
}

// 保存默认中心点/缩放
export function saveMapConfig(data) {
  return request.put('/map/config', data)
}
