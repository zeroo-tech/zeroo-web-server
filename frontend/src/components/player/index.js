// web 播放器独立模块入口：任意页面通过 this.$player.open(...) 调起统一播放弹窗。
//
// 设计：
//   - 状态用 Vue.observable 全局单例，PlayerHost 在布局层挂载一次；
//   - 页面不再各自 import PlayerDialog / 维护 visible、channel，入口收敛为 2 个方法；
//   - 直播：open({ id, name, role })；点播/回放：openUrl(url, title)。
import Vue from 'vue'

const state = Vue.observable({
  visible: false,
  channel: {},
  directUrl: '',
  // 回放片段元信息（事件/报警回放用）：{ startMs, endMs, durationMs, eventMs, truncated }
  // 用于播放器下方时间刻度条与事件时刻标记；直播为 null。
  clip: null
})

export const playerState = state

const player = {
  /** 打开实时预览（channel: { id, name, role? }）。 */
  open(channel = {}) {
    state.channel = { ...channel }
    state.directUrl = ''
    state.clip = null
    state.visible = true
  },
  /** 打开点播/回放直连地址（如云端录像 HTTP-FLV 片段）；clip 为回放窗口元信息。 */
  openUrl(url, name = '', clip = null) {
    state.channel = { name }
    state.directUrl = url || ''
    state.clip = clip || null
    state.visible = true
  },
  /** 关闭播放器（已打开的直播流由弹窗关闭逻辑释放）。 */
  close() {
    state.visible = false
  }
}

export default {
  install(V) {
    V.prototype.$player = player
  }
}
