import request from '@/utils/request'

// 国标编码字典：行业 / 网络 / 各场景类型编码（编码生成器用）
export function getGBCodeDicts() {
  return request.get('/gbcode/dicts')
}
