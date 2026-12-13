<template>
  <div class="schedule-grid" @mouseleave="onMouseUp">
    <div class="sg-head">
      <div class="sg-day-label"></div>
      <div class="sg-hours">
        <span v-for="h in hourTicks" :key="h" class="sg-hour" :style="{ left: hourLeft(h) }">{{ pad(h) }}</span>
      </div>
    </div>
    <div v-for="(row, di) in weekRows" :key="di" class="sg-row">
      <div class="sg-day-label">{{ dayNames[di] }}</div>
      <div
        class="sg-track"
        :ref="'track' + di"
        @mousedown.prevent="onMouseDown(di, $event)"
        @mousemove="onMouseMove(di, $event)"
        @mouseup="onMouseUp"
      >
        <div
          v-for="(iv, ii) in row"
          :key="ii"
          class="sg-block"
          :style="blockStyle(iv)"
        ></div>
        <div v-if="drag && drag.day === di" class="sg-selecting" :style="selectingStyle(di)"></div>
      </div>
    </div>
    <div class="sg-foot">
      <span class="muted">按住拖动选择时间段；点选已有块可清除该段</span>
      <el-button size="mini" @click="clearAll">清空</el-button>
    </div>
  </div>
</template>

<script>
// 一天 1440 分钟，网格按 15 分钟吸附（96 格）。
const SNAP = 15
const DAY = 1440

export default {
  name: 'ScheduleGrid',
  props: {
    // 时段列表：[{daysOfWeek:'0,1,2', startMin, endMin}] —— 与后端契约一致
    schedules: { type: Array, default: () => [] }
  },
  data() {
    return { drag: null }
  },
  computed: {
    dayNames() { return ['周日', '周一', '周二', '周三', '周四', '周五', '周六'] },
    hourTicks() { return [0, 3, 6, 9, 12, 15, 18, 21, 24] },
    // 展开成 7 行（每天一组区间），便于网格渲染与拖拽。
    weekRows() {
      const rows = Array.from({ length: 7 }, () => [])
      for (const s of this.schedules) {
        const days = (s.daysOfWeek || '').trim() === '' ? [0, 1, 2, 3, 4, 5, 6] : s.daysOfWeek.split(',').map((x) => +x)
        for (const d of days) {
          if (d < 0 || d > 6) continue
          // 跨零点：拆成 [start,1440) 与 [0,end)
          if (s.startMin < s.endMin) rows[d].push({ a: s.startMin, b: s.endMin })
          else { rows[d].push({ a: s.startMin, b: DAY }); rows[d].push({ a: 0, b: s.endMin }) }
        }
      }
      return rows
    }
  },
  methods: {
    pad(n) { return n < 10 ? '0' + n : '' + n },
    hourLeft(h) { return (h / 24) * 100 + '%' },
    blockStyle(iv) {
      const left = (iv.a / DAY) * 100
      const width = ((iv.b - iv.a) / DAY) * 100
      return { left: left + '%', width: width + '%' }
    },
    minuteAt(di, ev) {
      const el = this.$refs['track' + di][0] || this.$refs['track' + di]
      const rect = el.getBoundingClientRect()
      const ratio = Math.min(1, Math.max(0, (ev.clientX - rect.left) / rect.width))
      let m = Math.round((ratio * DAY) / SNAP) * SNAP
      return Math.min(DAY, Math.max(0, m))
    },
    onMouseDown(di, ev) {
      const m = this.minuteAt(di, ev)
      // 点选已存在的块 -> 删除该段（从所有天里移除对应区间）
      const hit = this.weekRows[di].find((iv) => m >= iv.a && m < iv.b)
      if (hit) {
        this.removeInterval(di, hit)
        return
      }
      this.drag = { day: di, start: m, end: m }
    },
    onMouseMove(di, ev) {
      if (!this.drag || this.drag.day !== di) return
      this.drag.end = this.minuteAt(di, ev)
    },
    onMouseUp() {
      if (!this.drag) return
      const { day, start, end } = this.drag
      this.drag = null
      let a = Math.min(start, end)
      let b = Math.max(start, end)
      if (b - a < SNAP) b = Math.min(DAY, a + SNAP) // 单击视作一格
      if (b <= a) return
      this.addInterval(day, a, b)
    },
    selectingStyle(di) {
      if (!this.drag || this.drag.day !== di) return {}
      const a = Math.min(this.drag.start, this.drag.end)
      const b = Math.max(this.drag.start, this.drag.end)
      return { left: (a / DAY) * 100 + '%', width: ((b - a) / DAY) * 100 + '%' }
    },
    // 把某天的 [a,b) 合并进全局 schedules（用于存储的部分）。这里直接重建 schedules。
    addInterval(day, a, b) {
      const cur = this.schedulesToDayMap()
      cur[day] = mergeRanges(cur[day].concat([{ a, b }]))
      this.emitFromDayMap(cur)
    },
    removeInterval(day, hit) {
      const cur = this.schedulesToDayMap()
      cur[day] = subtractRange(cur[day], hit.a, hit.b)
      this.emitFromDayMap(cur)
    },
    schedulesToDayMap() {
      const map = Array.from({ length: 7 }, () => [])
      this.weekRows.forEach((list, d) => { map[d] = list.map((iv) => ({ a: iv.a, b: iv.b })) })
      return map
    },
    // 关键：按"完全相同的天集合"聚合区间，产出契约格式 {daysOfWeek, startMin, endMin}
    emitFromDayMap(dayMap) {
      const groupKey = (ranges) => ranges.map((r) => r.a + '-' + r.b).sort().join('|')
      const buckets = new Map() // key -> {days:[], ranges}
      dayMap.forEach((ranges, d) => {
        if (!ranges.length) return
        const k = groupKey(ranges)
        if (!buckets.has(k)) buckets.set(k, { days: [], ranges })
        buckets.get(k).days.push(d)
      })
      const out = []
      for (const { days, ranges } of buckets.values()) {
        const daysOfWeek = days.length === 7 ? '' : days.sort((x, y) => x - y).join(',')
        for (const r of ranges) {
          // 触达 1440 或 0 的边界区间单独产出；跨零点由后端归一逻辑再合
          out.push({ daysOfWeek, startMin: r.a, endMin: r.b })
        }
      }
      this.$emit('change', out)
    },
    clearAll() { this.$emit('change', []) }
  }
}

// 合并重叠/相接区间
function mergeRanges(list) {
  const arr = list.filter((r) => r.b > r.a).sort((x, y) => x.a - y.a)
  const out = []
  for (const r of arr) {
    const last = out[out.length - 1]
    if (last && r.a <= last.b) last.b = Math.max(last.b, r.b)
    else out.push({ a: r.a, b: r.b })
  }
  return out
}

// 从区间集合中扣除 [a,b)
function subtractRange(list, a, b) {
  const out = []
  for (const r of list) {
    if (r.b <= a || r.a >= b) { out.push(r); continue }
    if (r.a < a) out.push({ a: r.a, b: a })
    if (r.b > b) out.push({ a: b, b: r.b })
  }
  return out
}
</script>

<style scoped>
.schedule-grid { user-select: none; font-size: 12px; }
.sg-head, .sg-row { display: flex; align-items: center; }
.sg-day-label { width: 52px; flex: none; color: #606266; }
.sg-hours { position: relative; flex: 1; height: 18px; }
.sg-hour { position: absolute; transform: translateX(-50%); color: #909399; }
.sg-track {
  position: relative; flex: 1; height: 26px; margin: 3px 0;
  background: #f5f7fa; border: 1px solid #ebeef5; border-radius: 4px; cursor: crosshair;
  overflow: hidden;
}
.sg-block { position: absolute; top: 0; bottom: 0; background: #409eff; opacity: 0.75; border-radius: 3px; }
.sg-selecting { position: absolute; top: 0; bottom: 0; background: #a0cfff; opacity: 0.7; }
.sg-foot { display: flex; align-items: center; justify-content: space-between; margin-top: 12px; }
.muted { color: #909399; }
</style>
