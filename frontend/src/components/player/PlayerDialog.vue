<template>
  <el-dialog
    :visible="visible"
    :width="width"
    top="6vh"
    custom-class="zws-player-dialog"
    append-to-body
    :close-on-click-modal="false"
    :destroy-on-close="true"
    @update:visible="$emit('update:visible', $event)"
    @opened="onDialogOpened"
    @closed="onDialogClosed"
  >
    <div slot="title" class="zpd-header" @mousedown="onHeaderMouseDown">
      <span class="zpd-live" :class="{ 'is-idle': !playing }">
        <i class="zpd-dot" />
        <span class="zpd-live-label">{{ liveLabel }}</span>
      </span>
      <span class="zpd-name">{{ channel.name || (isVod ? '录像回放' : '实时预览') }}</span>
      <span class="zpd-clock">{{ clock }}</span>
    </div>

    <div class="zpd-body">
      <div class="zpd-stage" :class="{ 'is-live': firstFrame }">
        <!-- 浅色加载态：只保留动画，出画前不露深色/黑帧 -->
        <transition name="zpd-fade">
          <div v-if="loading" class="zpd-loading">
            <div class="zpd-ring">
              <i class="el-icon-video-camera" />
            </div>
            <div class="zpd-bars"><span /><span /><span /></div>
          </div>
        </transition>
        <div v-if="!loading && error" class="zpd-error-card">
          <div class="zpd-error-icon"><i class="el-icon-warning-outline" /></div>
          <div class="zpd-error-title">暂时无法播放</div>
          <div class="zpd-error-msg">{{ error }}</div>
          <el-button size="small" type="primary" icon="el-icon-refresh-right" @click="start">重新连接</el-button>
        </div>
        <!-- 片段播完：点播以“流结束”收尾，展示重播入口而不是错误态 -->
        <transition name="zpd-fade">
          <div v-if="vodEnded" class="zpd-vod-ended">
            <span class="zpd-vod-ended-text"><i class="el-icon-success" /> 回放结束</span>
            <el-button size="mini" icon="el-icon-refresh-left" @click="replayVod">重新播放</el-button>
          </div>
        </transition>
        <!-- 播放引擎按编码编排：默认 Jessibuca（MSE 硬解，H264）。引擎遇到 H265 时发 needH265，
             这里无感切换到 H265Player（WASM 软解）重播同一地址；对外弹窗形态/交互不变。 -->
        <component
          ref="player"
          :is="engineComp"
          :video-url="streamUrl"
          :show-button="true"
          :vod-duration="vodDurationSec"
          @playStatusChange="onPlayStatus"
          @playTimeChange="onFrame"
          @vodEnd="onVodEnd"
          @needH265="onNeedH265"
          @needH265Failed="onH265Failed"
        />
      </div>

      <!-- 回放时间刻度条：窗口 [事件前10s, 事件后10s]，事件时刻有标记，点击重定位 -->
      <div v-if="isVodClip" class="zpd-timeline">
        <div class="zpd-tl-head">
          <span class="zpd-tl-now">{{ playheadLabel }}</span>
          <span class="zpd-tl-meta">{{ startLabel }} ~ {{ endLabel }} · 共 {{ durLabel }}</span>
        </div>
        <div class="zpd-tl-track" @click="onTimelineClick">
          <div class="zpd-tl-fill" :style="{ width: progressPct + '%' }" />
          <div v-if="eventPct !== null" class="zpd-tl-event" :style="{ left: eventPct + '%' }">
            <i class="zpd-tl-event-dot" />
          </div>
          <i class="zpd-tl-thumb" :style="{ left: progressPct + '%' }" />
        </div>
        <div class="zpd-tl-foot">
          <span>{{ startLabel }}</span>
          <span v-if="clip && clip.truncated" class="zpd-tl-warn">
            <i class="el-icon-warning-outline" /> 事件临近片段边界，窗口已截断
          </span>
          <span v-else-if="eventLabel" class="zpd-tl-ev">事件 {{ eventLabel }}</span>
          <span>{{ endLabel }}</span>
        </div>
      </div>
    </div>
  </el-dialog>
</template>

<script>
import Jessibuca from './Jessibuca.vue'
import H265Player from './H265Player.vue'
import { startLive, stopLive, heartbeatLive } from '@/api/channel'
import { sameStream } from '@/utils/playerUrl'

function pad(n) { return String(n).padStart(2, '0') }
function localClock() {
  const d = new Date()
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}
function fmtClock(ms) {
  if (!ms || ms <= 0) return '--:--:--'
  const d = new Date(ms)
  const now = new Date()
  const date = `${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
  // 当天只显示时间，跨天才补日期，刻度条保持紧凑。
  return now.toDateString() === d.toDateString() ? time : `${date} ${time}`
}
function fmtDur(ms) {
  const s = Math.max(0, Math.round(ms / 1000))
  const m = Math.floor(s / 60)
  const r = s % 60
  return m > 0 ? `${m}分${pad(r)}秒` : `${r}秒`
}
function clamp(v, lo, hi) { return Math.min(Math.max(v, lo), hi) }

// 实时预览统一走 HTTP-FLV（MSE 原生解码）。实测同一条流 HTTP-FLV 稳定满帧(15fps)，
// 而 ZMS 的 WS-FLV 输出只发连接瞬间的缓存 GOP 后即断流（zmedia-server 的 ws 侧 bug），
// 导致浏览器画面每 ~10 秒(心跳重连)才跳一帧。故只保留 HTTP-FLV；WS-FLV 已下线。
// 点播/回放（云端录像，ZCS）另行处理，不在此处。
function pickLiveUrl(urls) {
  return (urls && urls.flv) || ''
}

export default {
  name: 'PlayerDialog',
  components: { Jessibuca, H265Player },
  props: {
    visible: { type: Boolean, default: false },
    // channel: { id, name, role? }；role 为 ONVIF 码流（main/sub/third），缺省主码流
    channel: { type: Object, default: () => ({}) },
    // directUrl 非空时进入点播模式：直接播放该 FLV 地址，不做 live start/stop。
    directUrl: { type: String, default: '' },
    // clip 回放窗口元信息（事件/报警回放）：{ startMs, endMs, durationMs, eventMs, truncated }
    clip: { type: Object, default: null },
    // 默认尺寸按 16:9 舞台反推，比旧版（1000px）缩约 1/4 面积
    width: { type: String, default: '880px' }
  },
  data() {
    return {
      loading: false,
      error: '',
      // 当前播放引擎：'jessibuca'（默认，H264）/ 'h265'（H265 视频，WASM 软解）。
      // 由引擎检测到 H265 后经 needH265 事件切换；每次起播/关闭都复位。
      engine: 'jessibuca',
      streamUrl: '',
      playing: false,
      awaitingFirstFrame: false,
      // 首帧是否真的已渲染：出画前保持浅色加载态，避免"加载态→黑帧→画面"的闪烁。
      firstFrame: false,
      startTimer: null,
      firstFrameTimer: null,
      clock: localClock(),
      clockTimer: null,
      hbTimer: null,
      // ===== 回放（VOD 片段）状态 =====
      // 本次起播在窗口内的偏移（时间刻度条 seek 后 > 0）
      playBaseMs: 0,
      // 本次起播已播放的时长（由 Jessibuca 的累计 media 时长得出）
      clipPosMs: 0,
      // 原始片段地址（窗口起点），用于“重新播放”
      clipOriginUrl: '',
      vodEnded: false
    }
  },
  computed: {
    // 引擎组件按 engine 选择；两者实现同一 props/events 契约，弹窗其余逻辑无需区分。
    engineComp() { return this.engine === 'h265' ? 'H265Player' : 'Jessibuca' },
    isVod() { return !!this.directUrl },
    // 带完整窗口元信息的点播片段（事件/报警回放）：启用时间刻度条与播完收尾。
    isVodClip() {
      const c = this.clip
      return !!(this.isVod && c && c.endMs > c.startMs)
    },
    vodDurationMs() {
      const c = this.clip
      if (!c) return 0
      if (c.endMs > c.startMs) return c.endMs - c.startMs
      return c.durationMs || 0
    },
    // 交给播放器引擎的“本次剩余时长”（从头播放 = 整窗；seek 后 = 窗口余量）
    vodDurationSec() {
      if (!this.isVodClip) return 0
      return Math.max(1, Math.round((this.vodDurationMs - this.playBaseMs) / 1000))
    },
    progressPct() {
      if (!this.vodDurationMs) return 0
      const pos = this.playBaseMs + this.clipPosMs
      return clamp((pos / this.vodDurationMs) * 100, 0, 100)
    },
    eventPct() {
      const c = this.clip
      if (!this.isVodClip || !c.eventMs || !this.vodDurationMs) return null
      return clamp(((c.eventMs - c.startMs) / this.vodDurationMs) * 100, 0, 100)
    },
    playheadMs() {
      const c = this.clip
      if (!this.isVodClip) return 0
      return c.startMs + clamp(this.playBaseMs + this.clipPosMs, 0, this.vodDurationMs)
    },
    playheadLabel() { return this.isVodClip ? fmtClock(this.playheadMs) : '' },
    startLabel() { return this.clip ? fmtClock(this.clip.startMs) : '' },
    endLabel() { return this.clip ? fmtClock(this.clip.endMs) : '' },
    durLabel() { return fmtDur(this.vodDurationMs) },
    eventLabel() { return this.clip && this.clip.eventMs ? fmtClock(this.clip.eventMs) : '' },
    liveLabel() {
      if (this.isVod) return this.playing ? 'VOD' : 'IDLE'
      return this.playing ? 'LIVE' : 'IDLE'
    }
  },
  watch: {
    visible(v) {
      if (v) {
        this.startClock()
        this.start()
      } else {
        this.stopClock()
        // 关闭时立刻回收直播会话并复位状态。不再依赖 el-dialog 的 @closed：
        // 关→开 频繁切换时关闭动画会被打断，@closed 不会触发，会导致旧的 live/stop
        // 漏发、旧 streamUrl/firstFrame 残留到下一次打开（起流失败/转圈的主因之一）。
        this.teardown()
      }
    },
    // 播放器作为全局模块后，允许在弹窗已打开时切换通道（如从地图换设备）。
    // 先释放旧直播会话，再起新流；首次打开由 visible watcher 负责，避免双起流。
    channel: {
      handler(next, prev) {
        if (!this.visible || this.isVod) return
        const active = this.loading || this.playing || !!this.streamUrl
        if (!active) return
        const nid = next && next.id
        if (!nid || !prev) return
        // visible watcher（同一 tick 先执行）已经为当前通道起过流：非“弹窗内切换”，不重复起流。
        if (nid === this._startedChannelId) return
        if (prev.id) stopLive(prev.id, { role: prev.role || '' }).catch(() => {})
        this.start()
      },
      deep: true
    },
    directUrl(val) {
      // 点播模式切换片段：清空再赋值，确保即使新旧地址相同也触发 Jessibuca 重播。
      // 同一片段仅签名参数变化不算换片段，避免重复起播白屏。
      if (this.visible && this.isVod && val) {
        if (sameStream(val, this._vodStartedFor)) return
        this.clipOriginUrl = val
        this.playVodUrl(val, 0)
      }
    }
  },
  created() {
    // 非响应式的生命周期跟踪：当前已起流的通道 id、是否持有活动 live 会话。
    this._startedChannelId = null
    this._liveActive = false
    // 当前已起播的点播窗口地址（去重 @visible 与 directUrl watcher 的双重起播）
    this._vodStartedFor = ''
    // 拖拽状态（标题栏拖动弹窗，位置仅当次打开有效）
    this._dialogEl = null
    this._dragOffset = { x: 0, y: 0 }
    this._dragState = null
  },
  beforeDestroy() {
    this.stopClock()
    this.stopHeartbeat()
    this.clearStartTimeout()
    this.clearFirstFrameTimer()
    this.stopDrag()
    this.teardown()
  },
  methods: {
    startClock() {
      this.stopClock()
      this.clock = localClock()
      this.clockTimer = setInterval(() => { this.clock = localClock() }, 1000)
    },
    stopClock() {
      if (this.clockTimer) {
        clearInterval(this.clockTimer)
        this.clockTimer = null
      }
    },
    // 观看者心跳：20s 一次续租；返回的最新地址变化（媒体节点切换）则自动切播；
    // 会话丢失（如服务重启）时重新 start 重建。
    startHeartbeat() {
      this.stopHeartbeat()
      this.hbTimer = setInterval(() => this.heartbeat(), 20000)
    },
    stopHeartbeat() {
      if (this.hbTimer) {
        clearInterval(this.hbTimer)
        this.hbTimer = null
      }
    },
    heartbeat() {
      if (this.isVod || !this.visible || !this.channel || !this.channel.id) return
      heartbeatLive(this.channel.id, { role: this.channel.role || '' })
        .then((res) => {
          const url = pickLiveUrl(res && res.urls)
          if (!url) return
          // 签名后每次心跳的 token/exp 都不同，但仍是同一路流：只更新保存的地址
          // （供后续重连使用），不重启播放，避免每 20s 白屏一次。真正换了媒体节点/
          // 路径才走下面的切播流程。
          if (sameStream(url, this.streamUrl)) {
            if (url !== this.streamUrl) {
              console.debug('[player] 心跳签名刷新（同一路流，不重建）:', url)
              this.streamUrl = url
            }
            return
          }
          console.warn('[player] 心跳判定换流，重建播放:', this.streamUrl, '->', url)
          this.streamUrl = url
          this.loading = true
          this.awaitingFirstFrame = true
          this.firstFrame = false
          this.clearFirstFrameTimer()
          this.armStartTimeout()
        })
        .catch(() => {
          // 会话已不在（服务重启/被回收）：重新取流。
          if (this.visible && !this.isVod) this.start()
        })
    },
    start() {
      // 点播模式：直接播放给定地址（窗口起点）。
      if (this.isVod) {
        this.clipOriginUrl = this.directUrl
        this.playVodUrl(this.directUrl, 0)
        return
      }
      if (!this.channel || !this.channel.id) return
      this._startedChannelId = this.channel.id
      this._liveActive = true
      this.engine = 'jessibuca'
      this.error = ''
      this.streamUrl = ''
      this.loading = true
      this.playing = false
      this.awaitingFirstFrame = true
      this.firstFrame = false
      this.clearFirstFrameTimer()
      this.armStartTimeout()
      startLive(this.channel.id, { role: this.channel.role || '' })
        .then((res) => {
          const url = pickLiveUrl(res && res.urls)
          if (!url) throw new Error('上游未返回播放地址')
          this.streamUrl = url
          // 保持加载态直到首帧出画（onPlayStatus），避免"地址已拿到但还没画面"的空白期。
          this.startHeartbeat()
        })
        .catch((e) => {
          this._liveActive = false
          this.clearStartTimeout()
          this.awaitingFirstFrame = false
          this.loading = false
          this.error = (e && e.message) || '拉流失败'
        })
    },
    // 起播点播片段：url 为服务端片段地址，baseMs 为本次起播在回放窗口内的偏移。
    // 每次强制带一个 cache-bust 参数，保证“重播/同秒 seek”也会重建播放引擎。
    playVodUrl(url, baseMs) {
      if (!url) return
      this._vodStartedFor = url
      this.engine = 'jessibuca'
      this.error = ''
      this.playing = false
      this.loading = true
      this.awaitingFirstFrame = true
      this.firstFrame = false
      this.playBaseMs = baseMs || 0
      this.clipPosMs = 0
      this.vodEnded = false
      this.clearFirstFrameTimer()
      this.armStartTimeout()
      this.streamUrl = ''
      this.$nextTick(() => { this.streamUrl = this.cacheBust(url) })
    },
    cacheBust(url) {
      try {
        const u = new URL(url, window.location.href)
        u.searchParams.set('_r', String(Date.now()))
        return u.toString()
      } catch (e) { return url }
    },
    // 时间刻度条点击：窗口内重定位（同一片段内改 start 秒，服务端按关键帧对齐起播）。
    onTimelineClick(e) {
      if (!this.isVodClip || !this.clipOriginUrl) return
      const rect = e.currentTarget.getBoundingClientRect()
      const frac = clamp((e.clientX - rect.left) / Math.max(1, rect.width), 0, 0.995)
      this.seekTo(Math.floor(frac * this.vodDurationMs))
    },
    seekTo(targetMs) {
      const url = this.vodUrlAt(targetMs)
      if (!url) return
      this.playVodUrl(url, clamp(targetMs, 0, Math.max(0, this.vodDurationMs - 1000)))
    },
    // 以窗口起点地址为模板，替换 start 秒得到目标位置地址（end 保持窗口终点）。
    vodUrlAt(targetMs) {
      try {
        const u = new URL(this.clipOriginUrl, window.location.href)
        const s = parseInt(u.searchParams.get('start') || '0', 10)
        const e = parseInt(u.searchParams.get('end') || '0', 10)
        const span = Math.max(1, e - s)
        let ns = s + Math.floor(Math.max(0, targetMs) / 1000)
        if (ns >= e) ns = e - 1
        if (ns <= s) return this.clipOriginUrl
        u.searchParams.set('start', String(ns))
        return u.toString()
      } catch (err) { return this.clipOriginUrl }
    },
    onVodEnd() {
      this.vodEnded = true
      this.clipPosMs = Math.max(0, this.vodDurationMs - this.playBaseMs)
    },
    replayVod() {
      if (!this.clipOriginUrl) return
      this.playVodUrl(this.clipOriginUrl, 0)
    },
    // 起流看护：长时间未出画则给出可重试的提示，而不是无限转圈。
    armStartTimeout() {
      this.clearStartTimeout()
      this.startTimer = setTimeout(() => {
        this.startTimer = null
        if (!this.visible || !this.awaitingFirstFrame) return
        this.awaitingFirstFrame = false
        this.firstFrame = false
        this.clearFirstFrameTimer()
        this.loading = false
        this.error = '设备暂未响应当前无画面，请重试'
      }, 25000)
    },
    clearStartTimeout() {
      if (this.startTimer) {
        clearTimeout(this.startTimer)
        this.startTimer = null
      }
    },
    clearFirstFrameTimer() {
      if (this.firstFrameTimer) {
        clearTimeout(this.firstFrameTimer)
        this.firstFrameTimer = null
      }
    },
    // 首帧已渲染：淡出加载态并切深色舞台。此时画面已在，不会闪黑。
    revealFrame() {
      this.clearFirstFrameTimer()
      this.firstFrame = true
      this.loading = false
    },
    onFrame(ms) {
      if (this.isVodClip) {
        this.clipPosMs = clamp(ms, 0, Math.max(0, this.vodDurationMs - this.playBaseMs))
      }
      if (!this.firstFrame && this.playing) this.revealFrame()
    },
    onPlayStatus(playing) {
      this.playing = playing
      if (playing) {
        this.awaitingFirstFrame = false
        this.clearStartTimeout()
        this.error = ''
        if (this.firstFrame) {
          this.loading = false
        } else {
          // 正常由首帧 timeUpdate 收尾；兜底 1.2s，避免个别流不出时间戳时一直转圈。
          this.clearFirstFrameTimer()
          this.firstFrameTimer = setTimeout(() => {
            if (this.playing && !this.firstFrame) this.revealFrame()
          }, 1200)
        }
      } else if (!this.awaitingFirstFrame) {
        // 用户主动暂停/停止：退出加载态；重建引擎过程中的 pause 不算（仍在等首帧）。
        this.loading = false
      }
    },
    // 引擎已判定当前视频为 H265（浏览器 MSE/WebCodecs 解不了）：切换到底层 H265 软解引擎，
    // 用相同地址重播。保持加载态，等新引擎首帧出画（onFrame/onPlayStatus）再淡入。
    onNeedH265() {
      if (this.engine === 'h265') return
      this.engine = 'h265'
    },
    onH265Failed(msg) {
      this.awaitingFirstFrame = false
      this.loading = false
      this.error = msg || 'H265 视频播放失败'
    },
    // ===== 拖动：按住标题栏移动弹窗，松开停住（位置仅当次打开有效，关闭后复位居中） =====
    onDialogOpened() {
      // 弹窗 append-to-body 且 destroy-on-close：每次打开重新抓取外壳并复位偏移。
      this._dialogEl = document.querySelector('.zws-player-dialog')
      this._dragOffset = { x: 0, y: 0 }
      if (this._dialogEl) this._dialogEl.style.transform = ''
    },
    onDialogClosed() {
      this.stopDrag()
      this._dialogEl = null
      this._dragOffset = { x: 0, y: 0 }
    },
    onHeaderMouseDown(e) {
      if (e.button !== 0) return
      // 关闭按钮等可点击元素不启动拖拽
      if (e.target.closest && e.target.closest('.el-dialog__headerbtn')) return
      const dlg = this._dialogEl
      if (!dlg) return
      e.preventDefault()
      const base = this._dragOffset
      this._dragState = { startX: e.clientX, startY: e.clientY, baseX: base.x, baseY: base.y, rect: dlg.getBoundingClientRect() }
      document.addEventListener('mousemove', this.onDragMove, true)
      document.addEventListener('mouseup', this.stopDrag, true)
      document.body.classList.add('zpd-dragging')
    },
    onDragMove(e) {
      const st = this._dragState
      const dlg = this._dialogEl
      if (!st || !dlg) return
      const { rect } = st
      // 约束在视口内：左右至少留 120px 可见，顶部不高于 8px，底部标题栏保持可见
      const minX = -(rect.left + rect.width - 120)
      const maxX = window.innerWidth - 120 - rect.left
      const minY = -(rect.top - 8)
      const maxY = window.innerHeight - 56 - rect.top
      const clamp = (v, lo, hi) => Math.min(Math.max(v, lo), hi)
      const x = clamp(st.baseX + (e.clientX - st.startX), minX, maxX)
      const y = clamp(st.baseY + (e.clientY - st.startY), minY, maxY)
      this._dragOffset = { x, y }
      dlg.style.transform = `translate(${x}px, ${y}px)`
    },
    stopDrag() {
      if (this._dragState) this._dragState = null
      document.removeEventListener('mousemove', this.onDragMove, true)
      document.removeEventListener('mouseup', this.stopDrag, true)
      document.body.classList.remove('zpd-dragging')
    },
    // 关闭/销毁时统一回收：发 live/stop 释放观看者引用（幂等，仅当持有时），复位状态。
    teardown() {
      this.clearStartTimeout()
      this.clearFirstFrameTimer()
      this.awaitingFirstFrame = false
      this.firstFrame = false
      this.stopHeartbeat()
      if (!this.isVod && this._liveActive && this.channel && this.channel.id) {
        stopLive(this.channel.id, { role: this.channel.role || '' }).catch(() => {})
      }
      this._liveActive = false
      this._startedChannelId = null
      this.engine = 'jessibuca'
      this.streamUrl = ''
      this.playing = false
      this.loading = false
      this.playBaseMs = 0
      this.clipPosMs = 0
      this.vodEnded = false
      this.clipOriginUrl = ''
      this._vodStartedFor = ''
    }
  }
}
</script>

<!-- 非 scoped：el-dialog 挂到 body，需全局命名空间覆盖弹窗外壳 -->
<style lang="scss">
@import '@/styles/variables.scss';

.zws-player-dialog {
  background: $playerDialogBg !important;
  border-radius: 16px !important;
  overflow: hidden;
  border: 1px solid $playerDialogBorder;
  box-shadow: $playerShadow !important;
  margin-bottom: 0 !important;
  max-width: 92vw;

  .el-dialog__header {
    padding: 14px 20px;
    background: linear-gradient(180deg, $playerHeaderFrom 0%, $playerHeaderTo 100%);
    border-bottom: 1px solid $playerDialogBorder;
    box-shadow: $playerInset;
  }
  .el-dialog__headerbtn {
    top: 14px;
    right: 14px;
    width: 30px;
    height: 30px;
    border-radius: 8px;
    transition: background 0.15s;
    .el-dialog__close { color: $playerDialogMuted; font-size: 18px; }
    &:hover { background: $playerBtnHover; }
  }
  .el-dialog__body {
    padding: 0 !important;
    background: $playerDialogBg;
  }

  .zpd-header {
    display: flex;
    align-items: center;
    gap: 12px;
    padding-right: 40px;
    color: $playerDialogText;
    cursor: move; // 按住标题栏拖动弹窗
  }
  .zpd-live {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 24px;
    padding: 0 10px;
    border-radius: 999px;
    background: $playerLiveSoft;
    flex: none;
    .zpd-dot {
      width: 7px; height: 7px; border-radius: 50%;
      background: $playerLive;
      box-shadow: 0 0 0 3px $playerLiveRing;
      animation: zpd-pulse 1.6s ease-in-out infinite;
    }
    .zpd-live-label {
      font-size: 11px; color: $playerLive; font-weight: 800;
      letter-spacing: 0.08em; line-height: 1;
    }
    &.is-idle {
      background: $playerIdleSoft;
      .zpd-dot { background: $playerIdle; box-shadow: none; animation: none; }
      .zpd-live-label { color: $playerIdle; }
    }
  }
  .zpd-name {
    font-size: 16px; font-weight: 700; color: $playerDialogText;
    max-width: 520px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .zpd-clock {
    margin-left: auto; flex: none;
    font-size: 13px; font-weight: 600; color: $playerDialogMuted;
    font-variant-numeric: tabular-nums; letter-spacing: 0.02em;
  }

  .zpd-body { padding: 14px; }

  // 回放时间刻度条（黑白灰，与平台一致）
  .zpd-timeline {
    margin-top: 12px;
    padding: 10px 12px 8px;
    border-radius: 10px;
    background: $playerDialogBg;
    border: 1px solid $playerDialogBorder;
    box-shadow: $playerInset;
    user-select: none;
  }
  .zpd-tl-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: 8px;
  }
  .zpd-tl-now {
    font-size: 13px; font-weight: 700; color: $playerDialogText;
    font-variant-numeric: tabular-nums; letter-spacing: 0.02em;
  }
  .zpd-tl-meta {
    font-size: 12px; color: $playerDialogMuted;
    font-variant-numeric: tabular-nums;
  }
  .zpd-tl-track {
    position: relative;
    height: 8px;
    border-radius: 999px;
    background: $playerTrackBg;
    cursor: pointer;
    overflow: visible;
    &:hover .zpd-tl-thumb { transform: translate(-50%, -50%) scale(1.15); }
  }
  .zpd-tl-fill {
    position: absolute;
    left: 0; top: 0; bottom: 0;
    border-radius: 999px;
    background: $playerTrackFill;
    transition: width 0.25s linear;
  }
  .zpd-tl-thumb {
    position: absolute;
    top: 50%;
    width: 14px; height: 14px;
    border-radius: 50%;
    background: $playerTrackFill;
    border: 2px solid $surface;
    box-shadow: 0 1px 4px rgba(32, 33, 36, 0.35);
    transform: translate(-50%, -50%);
    transition: left 0.25s linear, transform 0.15s ease;
    pointer-events: none;
  }
  .zpd-tl-event {
    position: absolute;
    top: -3px; bottom: -3px;
    width: 2px;
    background: $playerErrorText;
    border-radius: 1px;
    transform: translateX(-50%);
    pointer-events: none;
  }
  .zpd-tl-event-dot {
    position: absolute;
    top: -4px; left: 50%;
    width: 6px; height: 6px;
    border-radius: 50%;
    background: $playerErrorText;
    transform: translateX(-50%);
  }
  .zpd-tl-foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-top: 6px;
    font-size: 11px;
    color: $playerDialogMuted;
    font-variant-numeric: tabular-nums;
  }
  .zpd-tl-warn { color: $playerErrorHint; display: inline-flex; align-items: center; gap: 4px; }
  .zpd-tl-ev { color: $playerDialogMuted; }

  // 片段播完提示（舞台内浮层）
  .zpd-vod-ended {
    position: absolute;
    left: 50%; bottom: 18px;
    transform: translateX(-50%);
    z-index: 3;
    display: flex; align-items: center; gap: 12px;
    padding: 8px 14px;
    border-radius: 10px;
    background: $playerCtrlBg;
    border: 1px solid $playerCtrlBorder;
    backdrop-filter: blur(10px);
    -webkit-backdrop-filter: blur(10px);
    line-height: 1.4;
    .zpd-vod-ended-text {
      display: inline-flex; align-items: center; gap: 6px;
      font-size: 13px; font-weight: 600; color: $playerCtrlText;
    }
  }

  .zpd-stage {
    position: relative;
    width: 100%;
    aspect-ratio: 16 / 9;
    border-radius: 12px;
    overflow: hidden;
    background: $playerStageIdleBg;
    border: 1px solid $playerStageIdleBorder;
    box-shadow: $playerStageShadow;
    line-height: 0;
    transition: background 0.3s ease, border-color 0.3s ease;
    &.is-live {
      background: $playerStageLiveBg;
      border-color: transparent;
    }
  }
  .zpd-stage .jessibuca-container { border-radius: 12px; }

  // 首帧出现前隐藏视频层：加载动画下方不露黑帧，出画时再淡入。
  .zpd-stage video,
  .zpd-stage canvas {
    opacity: 1;
    transition: opacity 0.18s ease;
  }
  .zpd-stage:not(.is-live) video,
  .zpd-stage:not(.is-live) canvas {
    opacity: 0;
  }

  // 浅色加载态：只有品牌色旋转环 + 呼吸条，不出现任何文字
  .zpd-loading {
    position: absolute; inset: 0; z-index: 2;
    display: flex; flex-direction: column;
    align-items: center; justify-content: center;
    gap: 14px;
    background: transparent;
    line-height: 1.5;
    .zpd-ring {
      position: relative;
      width: 58px; height: 58px;
      display: flex; align-items: center; justify-content: center;
      border-radius: 50%;
      color: $playerRing;
      font-size: 24px;
      background: $surface;
      box-shadow: 0 10px 28px $playerRingSoft, inset 0 0 0 1px rgba(32, 33, 36, 0.06);
      &::before {
        content: '';
        position: absolute; inset: -5px;
        border-radius: 50%;
        background: conic-gradient($playerRing 0deg, rgba(32, 33, 36, 0.05) 120deg, rgba(32, 33, 36, 0) 240deg);
        mask: radial-gradient(farthest-side, transparent calc(100% - 3px), #000 calc(100% - 2px));
        -webkit-mask: radial-gradient(farthest-side, transparent calc(100% - 3px), #000 calc(100% - 2px));
        animation: zpd-spin 1.1s linear infinite;
      }
    }
    .zpd-bars {
      display: flex; gap: 5px;
      span {
        width: 22px; height: 4px; border-radius: 2px;
        background: $playerRing; opacity: 0.25;
        animation: zpd-bar 1.2s ease-in-out infinite;
        &:nth-child(2) { animation-delay: 0.15s; }
        &:nth-child(3) { animation-delay: 0.3s; }
      }
    }
  }

  // 浅色错误卡片：保留重试入口
  .zpd-error-card {
    position: absolute; inset: 0; z-index: 2;
    display: flex; flex-direction: column;
    align-items: center; justify-content: center;
    gap: 8px;
    background: $playerStageIdleBg;
    line-height: 1.5;
    .zpd-error-icon {
      width: 52px; height: 52px; border-radius: 50%;
      display: flex; align-items: center; justify-content: center;
      font-size: 24px; color: $playerErrorText;
      background: $playerErrorSoft;
    }
    .zpd-error-title { font-size: 15px; font-weight: 600; color: $playerLoadingText; }
    .zpd-error-msg {
      max-width: 70%; text-align: center;
      font-size: 12px; color: $playerErrorHint;
    }
    .el-button { margin-top: 6px; }
  }
}

// 加载态淡出，避免与首帧画面之间出现硬切
.zpd-fade-enter-active,
.zpd-fade-leave-active {
  transition: opacity 0.22s ease;
}
.zpd-fade-enter,
.zpd-fade-leave-to {
  opacity: 0;
}

@keyframes zpd-spin {
  to { transform: rotate(360deg); }
}
@keyframes zpd-bar {
  0%, 100% { opacity: 0.25; transform: scaleX(0.7); }
  50% { opacity: 0.9; transform: scaleX(1); }
}

@keyframes zpd-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.45; }
}

// 拖拽中：全局禁用文本选择，光标保持 move（弹窗挂在 body，需全局样式）
body.zpd-dragging {
  user-select: none;
  cursor: move;
}
</style>
