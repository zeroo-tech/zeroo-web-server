import { listDictItems } from '@/api/dict'

// 字典项缓存：同一类型只拉一次（前端多处下拉共用）。
const cache = {}

/**
 * 取字典项列表 [{value,label,...}]。
 * @param {string} type 字典类型码
 * @param {boolean} enabledOnly 仅启用项
 */
export function getDictItems(type, enabledOnly = true) {
  const key = `${type}:${enabledOnly ? 1 : 0}`
  if (!cache[key]) {
    cache[key] = listDictItems(type, enabledOnly)
      .then((data) => (data && data.list) || [])
      .catch(() => {
        delete cache[key]
        return []
      })
  }
  return cache[key]
}

// 取 { value: label } 映射。
export async function getDictMap(type, enabledOnly = true) {
  const items = await getDictItems(type, enabledOnly)
  const map = {}
  ;(items || []).forEach((it) => { map[it.value] = it.label })
  return map
}
