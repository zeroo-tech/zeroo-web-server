// 播放地址「是否同一路流」判定。
//
// 背景：下发地址加防盗链签名后，每次取流/心跳返回的 token、exp 都是新值，
// 但指向的仍是同一路流。若按整串比较地址，播放器会误判为“换了流”，
// 每 20s 心跳就重建一次引擎，表现为周期性白屏/闪白。
// 桌面客户端（zeroo-client 的 sameStreamPath）已按同一思路修复；这里与它对齐：
// 只有 scheme/host/port/path 或业务参数（如点播的 start/end）变化才算换流。
//
// 易变参数：token/exp 为防盗链签名，每次取流都会刷新，不参与比较。
// 注意：_r（前端 cache-bust）故意不算易变——它正是用来强制重建播放引擎的
//（点播重播/同秒 seek），忽略它会导致重播被误判为“同一地址”而无效。
const VOLATILE_PARAMS = ['token', 'exp']

// streamKey 返回地址的“稳定身份”串（忽略易变参数，保留其余查询参数并排序）。
export function streamKey(raw) {
  if (!raw) return ''
  let u
  try {
    u = new URL(raw, window.location.href)
  } catch (e) {
    return raw
  }
  const kept = []
  u.searchParams.forEach((v, k) => {
    if (VOLATILE_PARAMS.indexOf(k) < 0) kept.push([k, v])
  })
  kept.sort((a, b) => (a[0] === b[0] ? (a[1] < b[1] ? -1 : a[1] > b[1] ? 1 : 0) : (a[0] < b[0] ? -1 : 1)))
  const qs = kept.map(([k, v]) => `${k}=${v}`).join('&')
  return `${u.protocol}//${u.host}${u.pathname}${qs ? '?' + qs : ''}`
}

// sameStream 两个地址是否指向同一路流（签名刷新不算换流）。
export function sameStream(a, b) {
  if (!a || !b) return a === b
  return streamKey(a) === streamKey(b)
}
