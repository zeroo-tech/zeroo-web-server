<template>
  <div ref="container" class="h265web-container">
    <div :id="boxId" ref="box" class="h265web-box" />
    <div v-if="showButton" class="buttons-box" :style="{ opacity: showBar ? 1 : 0, pointerEvents: showBar ? 'auto' : 'none' }">
      <i v-if="!playing" class="el-icon-video-play jbtn" @click.stop="resume" />
      <i v-else class="el-icon-video-pause jbtn" @click.stop="pause" />
      <i
        :class="muted ? 'el-icon-turn-off-microphone' : 'el-icon-microphone'"
        class="jbtn"
        title="静音/取消静音"
        @click.stop="toggleMute"
      />
      <i class="el-icon-full-screen jbtn" @click.stop="fullscreenSwich" />
    </div>
  </div>
</template>

<script>
// H265 播放引擎（独立模块，仅封装 numberwolf/h265web.js 的 WASM 软解）。
// 与 Jessibuca 引擎完全解耦：不互相 import，仅实现同一「播放引擎组件契约」——
//   props : videoUrl / showButton / vodDuration
//   events: playStatusChange(bool) / playTimeChange(ms) / vodEnd
// 由 PlayerDialog 按编码编排选用；本组件不感知上层是谁调用。
import { loadH265Web } from './h265webLoader'
import { sameStream } from '@/utils/playerUrl'

// h265web.js 免费版 token（作者示例）；仅用于内部有限路数播放，非商用分发。
const H265WEB_TOKEN = 'base64:QXV0aG9yOmNoYW5neWFubG9uZ3xudW1iZXJ3b2xmLEdpdGh1YjpodHRwczovL2dpdGh1Yi5jb20vbnVtYmVyd29sZixFbWFpbDpwb3JzY2hlZ3QyM0Bmb3htYWlsLmNvbSxRUTo1MzEzNjU4NzIsSG9tZVBhZ2U6aHR0cDovL3h2aWRlby52aWRlbyxEaXNjb3JkOm51bWJlcndvbGYjODY5NCx3ZWNoYXI6bnVtYmVyd29sZjExLEJlaWppbmcsV29ya0luOkJhaWR1'

export default {
  name: 'H265Player',
  props: {
    videoUrl: { type: String, default: '' },
    showButton: { type: Boolean, default: true },
    // 片段总时长（秒）。仅用于上层时间刻度语义，引擎本身按服务器关流结束。
    vodDuration: { type: Number, default: 0 }
  },
  data() {
    return {
      playing: false,
      fullscreen: false,
      muted: false,
      showBar: true,
      boxId: 'h265web-box-' + Math.random().toString(36).slice(2)
    }
  },
  watch: {
    videoUrl(val) {
      if (!val) return
      // 同一路流的签名刷新不重建引擎（否则每次心跳闪白）；真正换流才重播。
      if (sameStream(val, this._curUrl)) return
      if (val !== this._curUrl) this.play(val)
    }
  },
  mounted() {
    if (this.videoUrl) this.$nextTick(() => this.videoUrl && this.play(this.videoUrl))
    if (typeof ResizeObserver !== 'undefined' && this.$refs.container) {
      this._ro = new ResizeObserver(() => this.scheduleResize())
      this._ro.observe(this.$refs.container)
    }
  },
  beforeDestroy() {
    this._isDestroyed = true
    if (this._ro) { this._ro.disconnect(); this._ro = null }
    clearTimeout(this._roTimer)
    clearTimeout(this._sizeWaitTimer)
    this.destroy()
  },
  methods: {
    play(url) {
      this.destroy()
      if (!url) return
      this._curUrl = url
      this._basePts = null
      loadH265Web()
        .then(() => this.createWhenSized(url))
        .catch((e) => {
          console.warn('[H265Player] 内核加载失败:', e && e.message)
          this.$emit('needH265Failed', (e && e.message) || 'H265 内核加载失败')
        })
    },
    // 容器尺寸稳定后再建引擎（弹窗打开动画期间容器可能为 0）。
    createWhenSized(url) {
      if (this._isDestroyed || this._curUrl !== url) return
      const el = this.$refs.container
      if (!el || el.clientWidth < 2 || el.clientHeight < 2) {
        clearTimeout(this._sizeWaitTimer)
        this._sizeWaitTimer = setTimeout(() => this.createWhenSized(url), 60)
        return
      }
      this.create(url)
    },
    create(url) {
      const el = this.$refs.container
      const w = Math.max(2, el.clientWidth)
      const h = Math.max(2, el.clientHeight)
      const isFlv = /\.flv(\?|$|#)/i.test(url)
      const inst = window.new265webjs(url, {
        player: this.boxId,
        width: w,
        height: h,
        token: H265WEB_TOKEN,
        type: isFlv ? 'flv' : undefined,
        // 音频尽力而为：h265web 内置 AAC / G711(A/U) 解码，能解就放；解不了的内核自动丢弃，
        // 不影响视频。音量由控制条麦克风按钮经 setVoice 控制（ignoreAudio:0 = 允许解音频）。
        extInfo: { ignoreAudio: 0, coreProbePart: 0.2, probeSize: 4096 }
      })
      this._player = inst
      inst.onReadyShowDone = () => {
        let ok = true
        try { if (typeof inst.play === 'function') ok = !!inst.play() } catch (e) { /* ignore */ }
        this.playing = ok
        this.applyVoice()
        this.$emit('playStatusChange', ok)
      }
      inst.onPlayTime = (pts) => {
        if (this._basePts == null) this._basePts = pts
        this.$emit('playTimeChange', Math.max(0, (pts - this._basePts) * 1000))
      }
      inst.onPlayFinish = () => {
        this.playing = false
        this.$emit('playStatusChange', false)
        this.$emit('vodEnd')
      }
      inst.onOpenFullScreen = () => { this.fullscreen = true }
      inst.onCloseFullScreen = () => { this.fullscreen = false }
      try { inst.do() } catch (e) { /* ignore */ }
    },
    resume() {
      if (this._player && this._player.play) {
        const ok = this._player.play()
        this.playing = !!ok
        this.applyVoice()
        this.$emit('playStatusChange', this.playing)
      }
    },
    // 静音/取消静音：setVoice(0/1)，视频不受影响。
    toggleMute() {
      this.muted = !this.muted
      this.applyVoice()
    },
    applyVoice() {
      const inst = this._player
      if (!inst || typeof inst.setVoice !== 'function') return
      try { inst.setVoice(this.muted ? 0 : 1) } catch (e) { /* ignore */ }
    },
    pause() {
      if (this._player && this._player.pause) this._player.pause()
      this.playing = false
      this.$emit('playStatusChange', false)
    },
    fullscreenSwich() {
      if (!this._player) return
      const isFull = document.fullscreenElement || document.webkitFullscreenElement
      try {
        if (isFull && this._player.closeFullScreen) this._player.closeFullScreen()
        else if (this._player.fullScreen) this._player.fullScreen()
      } catch (e) { /* ignore */ }
      this.fullscreen = !isFull
    },
    scheduleResize() {
      if (this._roTimer) return
      this._roTimer = setTimeout(() => {
        this._roTimer = null
        this.resize()
      }, 60)
    },
    resize() {
      const el = this.$refs.container
      const inst = this._player
      if (!el || !inst) return
      if (typeof inst.resize === 'function') {
        try { inst.resize(Math.max(2, el.clientWidth), Math.max(2, el.clientHeight)) } catch (e) { /* ignore */ }
      }
    },
    destroy() {
      if (this._player) {
        try { this._player.release() } catch (e) { /* ignore */ }
        this._player = null
      }
      this.playing = false
      this._curUrl = ''
    }
  }
}
</script>

<style scoped lang="scss">
@import '@/styles/variables.scss';

.h265web-container {
  position: relative;
  width: 100%;
  height: 100%;
  background: #000;
}
.h265web-box {
  width: 100%;
  height: 100%;
}
.h265web-box ::v-deep canvas {
  width: 100% !important;
  height: 100% !important;
  object-fit: contain;
}
/* 悬浮控制胶囊：与 Jessibuca 引擎视觉一致 */
.buttons-box {
  position: absolute;
  left: 50%;
  bottom: 14px;
  transform: translateX(-50%);
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 6px 10px;
  border-radius: 999px;
  background: $playerCtrlBg;
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
  box-shadow: $playerCtrlShadow;
  border: 1px solid $playerCtrlBorder;
  transition: opacity 0.25s ease;
  z-index: 10;
  user-select: none;
}
.jbtn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  color: $playerCtrlText;
  font-size: 16px;
  cursor: pointer;
  transition: background 0.15s, color 0.15s;
}
.jbtn:hover { background: $playerCtrlHover; color: $playerCtrlText; }
</style>
