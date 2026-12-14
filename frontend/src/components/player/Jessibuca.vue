<template>
  <div
    ref="container"
    class="jessibuca-container"
    style="width:100%;height:100%;margin:0 auto;position:relative;"
    @dblclick="fullscreenSwich"
    @mouseenter="showBar = true"
    @mouseleave="showBar = false"
  >
    <div
      class="buttons-box"
      v-if="showButton === undefined || showButton"
      :style="{ opacity: showBar ? 1 : 0, pointerEvents: showBar ? 'auto' : 'none' }"
    >
      <i v-if="!playing" class="el-icon-video-play jbtn" @click.stop="playBtnClick" />
      <i v-else class="el-icon-video-pause jbtn" @click.stop="pause" />
      <i class="el-icon-switch-button jbtn" @click.stop="stop" />
      <i
        :class="muted ? 'el-icon-turn-off-microphone' : 'el-icon-microphone'"
        class="jbtn"
        title="静音/取消静音"
        @click.stop="toggleMute"
      />
      <span class="jdivider" />
      <span class="jbtn-text">{{ kBps }} kb/s</span>
      <i class="el-icon-refresh-right jbtn" @click.stop="playBtnClick" />
      <i class="el-icon-full-screen jbtn" @click.stop="fullscreenSwich" />
    </div>
  </div>
</template>

<script>
// 端口自旧平台 views/common/jessibuca.vue（Jessibuca 单引擎）。
// 保留其成熟的自愈看门狗、MSE 缓冲与 GB 起流慢重连逻辑；仅去掉 PTZ 拖拽（web 纯播放）。
import { sameStream } from '@/utils/playerUrl'

const jessibucaPlayer = {}

export default {
  name: 'Jessibuca',
  props: {
    videoUrl: { type: String, default: '' },
    showButton: { type: Boolean, default: true },
    height: { type: [String, Number], default: '' },
    // 回放片段总时长（秒）。>0 表示点播片段：播完即止，不做自愈重连（服务端在
    // 片段截止点会主动关闭连接，若仍按“卡死”自愈会变成无限重播）。
    vodDuration: { type: Number, default: 0 }
  },
  data() {
    return {
      playing: false,
      isNotMute: true,
      muted: false,
      fullscreen: false,
      loaded: false,
      speed: 0,
      performance: '',
      kBps: 0,
      videoInfo: null,
      playerTime: 0,
      localVideoUrl: this.videoUrl,
      showBar: true,
      err: '',
      autoReplayCount: 0,
      vodEnded: false
    }
  },
  watch: {
    videoUrl(val) {
      if (!val) return
      // 签名刷新（token/exp 变化）但仍是同一路流：只更新保存的地址供自愈重连使用，
      // 不重建引擎，避免每次心跳闪白。
      if (sameStream(val, this.localVideoUrl)) {
        this._healUrl = val
        this.localVideoUrl = val
        return
      }
      if (val !== this.localVideoUrl) {
        this.play(val)
      }
    }
  },
  mounted() {
    // 创建时若已带地址（如点播直连、重开弹窗），初始化后自动起播。
    // watch 只对「变化」触发，覆盖不到初始值，这里补上。
    if (this.videoUrl) {
      this.$nextTick(() => { if (this.videoUrl) this.play(this.videoUrl) })
    }
    // 容器尺寸变化（弹窗打开动画、宽高比布局、全屏切换、窗口缩放）时同步重算画面尺寸，
    // 解决画布在布局稳定前计算导致画面缩在角落的问题。
    if (typeof ResizeObserver !== 'undefined' && this.$refs.container) {
      this._ro = new ResizeObserver(() => this.scheduleResize())
      this._ro.observe(this.$refs.container)
    }
  },
  beforeDestroy() {
    this._isDestroyed = true
    if (this._ro) { this._ro.disconnect(); this._ro = null }
    if (this._roTimer) { clearTimeout(this._roTimer); this._roTimer = null }
    clearTimeout(this._sizeWaitTimer)
    this._sizeWaitTimer = null
    this._pendingPlayUrl = null
    this.clearFirstFrameWatchdog()
    this.stopStallWatchdog()
    this.stopBufferTrim()
    if (jessibucaPlayer[this._uid]) {
      jessibucaPlayer[this._uid].videoPTS = 0
      jessibucaPlayer[this._uid].destroy()
    }
    jessibucaPlayer[this._uid] = null
    this.playing = false
  },
  methods: {
    isLiveFlvUrl(url) {
      return !!url && /\.flv(\?|$|#)/i.test(url)
    },
    isVodClip() {
      return this.vodDuration > 0
    },
    // 已播放时长是否到达片段截止点前 toleranceMs 内。
    nearVodEnd(toleranceMs) {
      if (!this.isVodClip()) return false
      return this.playerTime >= this.vodDuration * 1000 - toleranceMs
    },
    // 点播片段播完：停引擎、退出看门狗，通知上层展示“回放结束/重播”。
    finishVod() {
      if (this.vodEnded) return
      this.vodEnded = true
      this.clearFirstFrameWatchdog()
      this.stopStallWatchdog()
      try {
        if (jessibucaPlayer[this._uid]) jessibucaPlayer[this._uid].pause()
      } catch (e) { /* ignore */ }
      this.playing = false
      this.$emit('playStatusChange', false)
      this.$emit('vodEnd')
    },
    create(url) {
      if (!this.$refs.container) {
        console.warn('Jessibuca -> container not ready')
        return
      }
      if (jessibucaPlayer[this._uid]) {
        jessibucaPlayer[this._uid].destroy()
        jessibucaPlayer[this._uid] = null
      }
      if (this.$refs.container.getAttribute('data-jessibuca')) {
        this.$refs.container.removeAttribute('data-jessibuca')
      }
      const isFlv = this.isLiveFlvUrl(url)
      // 传输统一走 HTTP-FLV（WS-FLV 真机验证效果差已弃用：ZMS 的 ws 输出只发连接瞬间缓存 GOP）；
      // 解码走 MSE 原生解码（useMSE:true）。
      // 音频尽力而为：能解就放（AAC），解不了（如 G711，本引擎无对应解码器）就静默丢弃、
      // 绝不影响视频。用户可经控制条麦克风按钮随时静音/取消静音。
      const options = {
        container: this.$refs.container,
        videoBuffer: isFlv ? 0.2 : 0,
        isResize: true,
        useMSE: true,
        text: '',
        controlAutoHide: false,
        debug: url.indexOf('jessibucaDebug=1') >= 0,
        hotKey: true,
        decoder: '/static/js/jessibuca/decoder.js',
        timeout: 15,
        recordType: 'mp4',
        isFlv: isFlv,
        vod: !isFlv,
        forceNoOffscreen: true,
        hasAudio: true,
        isNotMute: true,
        heartTimeout: 30,
        heartTimeoutReplay: false,
        heartTimeoutReplayTimes: 3,
        hiddenAutoPause: false,
        isFullResize: false,
        keepScreenOn: true,
        loadingText: '请稍等, 视频加载中......',
        loadingTimeout: 15,
        loadingTimeoutReplay: true,
        loadingTimeoutReplayTimes: 2,
        openWebglAlignment: false,
        operateBtns: { fullscreen: false, screenshot: false, play: false, audio: false, recorder: false },
        showBandwidth: false,
        supportDblclickFullscreen: false,
        useWebFullSreen: true
      }
      const player = new window.Jessibuca(options)
      jessibucaPlayer[this._uid] = player
      player.on('pause', () => {
        this.playing = false
        this.$emit('playStatusChange', false)
      })
      player.on('play', () => {
        this.clearFirstFrameWatchdog()
        this._healCount = 0
        this._lastFrameAt = Date.now()
        this.playing = true
        this.loaded = true
        this.$emit('playStatusChange', true)
        // 同步用户静音状态到新引擎（重建/换流后仍保持用户选择）。
        this.applyVolume()
        // 首帧出画后按容器实际尺寸重算一次；
        // 弹窗刚打开时容器可能还没布局好，首帧出画时补 resize，避免画面缩在左上角。
        try { player.resize() } catch (e) { /* ignore */ }
      })
      player.on('fullscreen', (msg) => { this.fullscreen = msg })
      player.on('performance', (p) => {
        this.performance = p === 2 ? '非常流畅' : (p === 1 ? '流畅' : '卡顿')
      })
      player.on('kBps', (k) => { this.kBps = Math.round(k); this.$emit('kbps', this.kBps) })
      player.on('error', (msg) => {
        console.warn('Jessibuca error:', msg)
        // 浏览器 MSE/WebCodecs 解不了 H265（Chrome 常见）：不当作错误，向上层发信号，
        // 由 PlayerDialog 换用 H265 专用引擎（WASM 软解）重播同一地址，实现“底层判断、无感切换”。
        if (/h265|hevc/i.test(String(msg || ''))) {
          this.$emit('needH265')
          return
        }
        // 点播片段：临近截止点的“连接关闭”按正常播完处理，不进错误态。
        if (this.isVodClip() && this.playing && this.nearVodEnd(3000)) {
          this.finishVod()
          return
        }
        this.err = String(msg || '')
      })
      player.on('timeUpdate', (videoPTS) => {
        this._lastFrameAt = Date.now()
        if (player.videoPTS) {
          this.playerTime += (videoPTS - player.videoPTS)
          this.$emit('playTimeChange', this.playerTime)
        }
        player.videoPTS = videoPTS
        if (this.isVodClip() && !this.vodEnded && this.nearVodEnd(300)) {
          this.finishVod()
        }
      })
      player.on('delayTimeout', () => {
        this.autoReplayCount += 1
        console.warn('[Jessibuca] delay timeout, auto replay #' + this.autoReplayCount)
      })
      player.on('loadingTimeout', () => {
        this.autoReplayCount += 1
        console.warn('[Jessibuca] loading timeout, auto replay #' + this.autoReplayCount)
      })
      this.startStallWatchdog(player)
    },
    startBufferTrim(player) {
      this.stopBufferTrim()
      const video = player && player.player && player.player.video && player.player.video.$videoElement
      if (!video || !video.buffered || typeof video.buffered.start !== 'function') return
      this._bufferTrimTimer = setInterval(() => {
        try {
          const buf = video.buffered
          if (!buf.length || video.currentTime < 6) return
          const keepFrom = video.currentTime - 5
          if (keepFrom > buf.start(0) + 0.5) {
            buf.length && player.player.mseDecoder && player.player.mseDecoder.removeBuffer &&
              player.player.mseDecoder.removeBuffer(buf.start(0), keepFrom)
          }
        } catch (e) { /* ignore */ }
      }, 3000)
    },
    stopBufferTrim() {
      if (this._bufferTrimTimer) {
        clearInterval(this._bufferTrimTimer)
        this._bufferTrimTimer = null
      }
    },
    startFirstFrameWatchdog() {
      this.clearFirstFrameWatchdog()
      this._firstFrameTimer = setTimeout(() => {
        this._firstFrameTimer = null
        if (this.playing) return
        this.healReconnect('first-frame-timeout')
      }, 8000)
    },
    clearFirstFrameWatchdog() {
      if (this._firstFrameTimer) {
        clearTimeout(this._firstFrameTimer)
        this._firstFrameTimer = null
      }
    },
    startStallWatchdog(player) {
      this.stopStallWatchdog()
      // 以真实 <video>.currentTime 是否推进判定是否卡死，而不是依赖 jessibuca 的 timeUpdate 事件
      //（MSE 下该事件不可靠，曾被误判为卡死导致 15 秒重建、画面中断）。阈值放宽到 20 秒。
      const getCt = () => {
        try {
          const el = player && player.player && player.player.video && player.player.video.$videoElement
          return el ? el.currentTime : null
        } catch (e) { return null }
      }
      this._lastCt = getCt()
      this._ctStuckSince = Date.now()
      this._stallTimer = setInterval(() => {
        if (!this.playing || this.vodEnded) return
        const now = Date.now()
        const ct = getCt()
        if (ct == null) {
          // 暂时拿不到 video 元素（引擎刚建/刚重建）：退回事件心跳兜底。
          if (this._lastFrameAt && now - this._lastFrameAt > 25000) this.healReconnect('stall')
          return
        }
        if (this._lastCt == null || ct > this._lastCt + 0.001) {
          this._lastCt = ct
          this._ctStuckSince = now
        } else if (now - this._ctStuckSince > 20000) {
          this._ctStuckSince = now
          // 点播片段在截止点附近停住 = 正常播完（服务端已关流），不上自愈。
          if (this.isVodClip() && this.nearVodEnd(5000)) {
            this.finishVod()
            return
          }
          // currentTime 连续 20 秒不前进 = 真正卡死，才重建。
          this.healReconnect('stall')
        } else if (this.isVodClip() && this.nearVodEnd(2000) &&
                   now - this._ctStuckSince > 2500) {
          // 已播到窗口末尾且画面不再前进：服务端关流后的正常收尾（时间戳可能
          // 差最后几百毫秒到不了终点），按播完处理，别等 20 秒卡死判定。
          this.finishVod()
        }
      }, 4000)
    },
    stopStallWatchdog() {
      if (this._stallTimer) {
        clearInterval(this._stallTimer)
        this._stallTimer = null
      }
    },
    healReconnect(reason) {
      if (this.vodEnded) return
      const url = this._healUrl || this.localVideoUrl
      if (!url) return
      this._healCount = (this._healCount || 0) + 1
      const MAX_HEAL = 6
      if (this._healCount > MAX_HEAL) {
        console.warn('[Jessibuca] 自愈重连达上限(' + MAX_HEAL + ')，放弃：' + reason)
        return
      }
      const delay = this._healCount <= 3 ? 400 : 1500
      console.warn('[Jessibuca] 起播失败(' + reason + ')，自动重连 #' + this._healCount + '，' + delay + 'ms 后重试')
      this.clearFirstFrameWatchdog()
      this.playing = false
      try {
        if (jessibucaPlayer[this._uid]) jessibucaPlayer[this._uid].destroy()
      } catch (e) { /* ignore */ }
      jessibucaPlayer[this._uid] = null
      const myToken = this._playToken || 0
      setTimeout(() => {
        if (this._isDestroyed) return
        if (myToken !== (this._playToken || 0)) return
        // 等待期间心跳可能刷新了签名（同一路流的新 token/exp）：用它重连，而不是
        // 按整串比较直接放弃；只有期间真正换了流才放弃本轮。
        const cur = this._healUrl || this.localVideoUrl
        if (!cur || !sameStream(cur, url)) return
        this.play(cur)
      }, delay)
    },
    playBtnClick() {
      this.play(this.videoUrl)
    },
    play(url) {
      if (!url) {
        console.warn('Jessibuca -> invalid url, skip play')
        return
      }
      const container = this.$refs.container
      if (container && (container.clientWidth < 2 || container.clientHeight < 2)) {
        this._pendingPlayUrl = url
        this._sizeWaitTries = (this._sizeWaitTries || 0) + 1
        if (this._sizeWaitTries > 40) {
          this._sizeWaitTries = 0
        } else {
          clearTimeout(this._sizeWaitTimer)
          this._sizeWaitTimer = setTimeout(() => this.play(this._pendingPlayUrl || url), 50)
          return
        }
      }
      this._sizeWaitTries = 0
      this._pendingPlayUrl = null

      // 每次起播（含重播/换片段）重置进度与结束态：playerTime 是相对本次会话的累计时长。
      this.playerTime = 0
      this.vodEnded = false
      this.err = ''
      const wasPlaying = this.playing
      if (this.playing) this.stop()
      this._healUrl = url
      if (this._lastPlayUrl !== url) {
        this._healCount = 0
        this._lastPlayUrl = url
      }
      this.localVideoUrl = url
      const isFlv = this.isLiveFlvUrl(url)
      // 切换播放地址（如播放器中直接换通道/换回放片段）时必须重建引擎：
      // 复用旧引擎再 play 新地址会出现"有数据无解码"的假死（readyState=1 永远 paused）。
      // 同一地址再次 play（如"重播/换到同一条流"）也重建，避免残留 MSE 状态。
      const existing = jessibucaPlayer[this._uid]
      const needRebuild = !!existing && (existing._zmsIsFlv !== isFlv || existing._zmsPlayUrl !== url || wasPlaying)
      const beginPlay = () => {
        if (this._isDestroyed) return
        if (!jessibucaPlayer[this._uid]) {
          this.create(url)
          const created = jessibucaPlayer[this._uid]
          if (!created) return
          created._zmsIsFlv = isFlv
          created._zmsPlayUrl = url
        }
        const myPlayer = jessibucaPlayer[this._uid]
        let started = false
        const start = () => {
          if (started) return
          // 期间若又切换到新地址，旧引擎的 load 回调不得再抢播。
          if (jessibucaPlayer[this._uid] !== myPlayer) return
          if (!myPlayer) return
          started = true
          myPlayer.play(url)
          this.startFirstFrameWatchdog()
          this.$nextTick(() => {
            try { if (typeof myPlayer.resize === 'function') myPlayer.resize() } catch (e) { /* ignore */ }
          })
        }
        const loaded = () => typeof myPlayer.hasLoaded === 'function' && myPlayer.hasLoaded()
        if (loaded()) {
          start()
        } else {
          myPlayer.on('load', start)
          // 引擎/解码器未就绪时轮询等待（最多 3s），不要抢跑：
          // 在 load 之前调用 play 会创建"有网络数据但无解码"的僵尸 MSE（一直黑屏，
          // 只能等 8s 首帧看门狗重连），这是电子地图等重页面偶发起播失败的主因。
          let tries = 30
          const waitLoaded = () => {
            if (started) return
            if (loaded() || tries <= 0) {
              start()
              return
            }
            tries--
            setTimeout(waitLoaded, 100)
          }
          setTimeout(waitLoaded, 100)
        }
      }
      if (needRebuild) {
        try { existing.destroy() } catch (e) { /* ignore */ }
        jessibucaPlayer[this._uid] = null
        // 旧实例 destroy 会异步摘除其 DOM；等一拍再建新引擎，避免新 video 被旧清理带走。
        const seq = (this._playSeq = (this._playSeq || 0) + 1)
        setTimeout(() => { if (seq === this._playSeq) beginPlay() }, 50)
      } else {
        this._playSeq = (this._playSeq || 0) + 1
        beginPlay()
      }
    },
    pause() {
      this._playToken = (this._playToken || 0) + 1
      if (jessibucaPlayer[this._uid]) jessibucaPlayer[this._uid].pause()
      this.clearFirstFrameWatchdog()
      this.playing = false
      this.err = ''
    },
    // 静音/取消静音：按引擎音量 API 切换，视频不受影响。
    toggleMute() {
      this.muted = !this.muted
      this.applyVolume()
    },
    applyVolume() {
      const p = jessibucaPlayer[this._uid]
      if (!p) return
      try {
        if (typeof p.setVolume === 'function') p.setVolume(this.muted ? 0 : 1)
        else if (this.muted) { if (typeof p.mute === 'function') p.mute() }
        else if (typeof p.cancelMute === 'function') p.cancelMute()
      } catch (e) { /* ignore */ }
    },
    stop() {
      this._playToken = (this._playToken || 0) + 1
      this.clearFirstFrameWatchdog()
      if (jessibucaPlayer[this._uid]) {
        jessibucaPlayer[this._uid].pause()
        jessibucaPlayer[this._uid].clearView()
      }
      this.playing = false
      this.err = ''
    },
    destroy() {
      this.clearFirstFrameWatchdog()
      this.stopStallWatchdog()
      if (jessibucaPlayer[this._uid]) jessibucaPlayer[this._uid].destroy()
      this.stopBufferTrim()
      jessibucaPlayer[this._uid] = null
      this.playing = false
      this.err = ''
    },
    fullscreenSwich() {
      const p = jessibucaPlayer[this._uid]
      if (!p) return
      const isFull = this.isFullscreen()
      p.setFullscreen(!isFull)
      this.fullscreen = !isFull
    },
    isFullscreen() {
      return document.fullscreenElement || document.msFullscreenElement ||
        document.mozFullScreenElement || document.webkitFullscreenElement || false
    },
    resize() {
      if (jessibucaPlayer[this._uid]) jessibucaPlayer[this._uid].resize()
    },
    // 容器尺寸变化后节流重算（合并短时间内的多次触发）。
    scheduleResize() {
      if (this._roTimer) return
      this._roTimer = setTimeout(() => {
        this._roTimer = null
        if (this._isDestroyed) return
        this.resize()
      }, 60)
    }
  }
}
</script>

<style scoped lang="scss">
@import '@/styles/variables.scss';

.jessibuca-container { position: relative; background: transparent; }

/* 悬浮玻璃胶囊控制条 */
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
.jbtn-text {
  color: $playerCtrlTextSub;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  padding: 0 6px;
  min-width: 58px;
  text-align: center;
}
.jdivider {
  width: 1px;
  height: 16px;
  background: $playerCtrlDivider;
  margin: 0 4px;
}

/* MSE 视频层：铺满容器并用 contain 保持宽高比（引擎会把 video 尺寸设成容器尺寸）。
   注意：canvas 不能设 width/height——jessibuca 保留画布原始帧尺寸，靠自己算 scale + left/top
   把画面缩放/居中到容器。若在这里强制 100%，会被二次缩放，表现为“画面只缩在左上角”。 */
.jessibuca-container ::v-deep video {
  object-fit: contain !important;
  width: 100% !important;
  height: 100% !important;
}

/* 隐藏 jessibuca 自带加载态（深色圆形转圈 + 文字）：加载/等待统一用外层 PlayerDialog 的浅色动画。
   引擎用内联 display:flex 显示它，这里用 !important 压掉，避免与浅色动画叠在一起。 */
.jessibuca-container ::v-deep .jessibuca-loading {
  display: none !important;
}
</style>
