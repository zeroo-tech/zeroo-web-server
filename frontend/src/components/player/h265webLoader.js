// H265 播放内核（numberwolf/h265web.js）按需加载器。
// 仅在第一次需要播放 H265 视频时才注入内核脚本与 WASM，正常 H264 播放（Jessibuca）
// 不加载、不受影响。本模块只依赖全局 window.new265webjs，与其它播放器引擎零耦合。
let loaderPromise = null

function loadScript(src) {
  return new Promise((resolve, reject) => {
    const s = document.createElement('script')
    s.src = src
    s.async = false
    s.onload = () => resolve()
    s.onerror = () => reject(new Error('加载 H265 播放内核失败：' + src))
    document.head.appendChild(s)
  })
}

// 幂等：并发调用共享同一个 Promise；失败则清空缓存以便下次重试。
export function loadH265Web() {
  if (window.new265webjs) return Promise.resolve()
  if (loaderPromise) return loaderPromise
  const base = '/static/js/h265web/'
  // 加载顺序与 h265web.js 官方示例一致：先播放器主脚本，再 Missile(WASM) 解码模块。
  // missile.js 通过脚本所在目录相对定位 missile-v20221120.wasm，故三者须同目录。
  loaderPromise = loadScript(base + 'h265webjs-v20221106.js')
    .then(() => loadScript(base + 'missile.js'))
    .then(() => {
      if (typeof window.new265webjs !== 'function') {
        throw new Error('H265 播放内核未就绪')
      }
    })
    .catch((e) => {
      loaderPromise = null
      throw e
    })
  return loaderPromise
}
