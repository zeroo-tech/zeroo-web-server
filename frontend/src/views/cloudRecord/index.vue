<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="云端录像" :back="fromPlan" @back="backToPlan" />

      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-button :disabled="!channelId" @click="purge('channel')">删除本通道录像</el-button>
          <el-button type="danger" plain :disabled="!deviceId" @click="purge('device')">删除本设备录像</el-button>
        </el-form-item>
      </el-form>

      <div class="body">
        <!-- 左侧：设备 / 通道树（懒加载，可搜索） -->
        <div class="aside">
          <el-input
            v-model="filterText"
            size="small"
            clearable
            prefix-icon="el-icon-search"
            placeholder="设备 / 通道"
            class="tree-search"
          />
          <el-tree
            ref="tree"
            lazy
            :load="loadNode"
            :props="treeProps"
            node-key="key"
            highlight-current
            :filter-node-method="filterNode"
            class="dev-tree"
            @node-click="onNodeClick"
          />
          <div v-if="!treeLoaded" class="tree-empty">加载设备中…</div>
        </div>

        <!-- 右侧：选择摘要 + 日期 + 时间轴 + 片段列表 -->
        <div class="main">
          <div class="filters">
            <div v-if="channelId" class="selection">
              <span class="sel-dev">{{ currentDeviceName }}</span>
              <i class="el-icon-arrow-right sep" />
              <span class="sel-ch">{{ currentChannelName }}</span>
            </div>
            <el-date-picker v-model="date" type="date" size="small" value-format="yyyy-MM-dd"
                            placeholder="选择日期" style="width: 150px" @change="loadSegs" />
            <el-button-group>
              <el-button size="small" :type="quick === 'today' ? 'primary' : ''" @click="setQuick('today')">今天</el-button>
              <el-button size="small" :type="quick === 'yesterday' ? 'primary' : ''" @click="setQuick('yesterday')">昨天</el-button>
              <el-button size="small" :type="quick === 'before' ? 'primary' : ''" @click="setQuick('before')">前天</el-button>
            </el-button-group>
          </div>

          <template v-if="channelId">
            <div v-loading="loading" class="timeline-wrap">
              <div class="tl-ruler">
                <span v-for="h in hourTicks" :key="h" class="tl-tick" :style="{ left: (h / 24 * 100) + '%' }">{{ h }}:00</span>
              </div>
              <div class="tl-track">
                <el-tooltip v-for="seg in segs" :key="seg.id" placement="top"
                            :content="segTip(seg)">
                  <div class="tl-block" :style="blockStyle(seg)" />
                </el-tooltip>
              </div>
            </div>

            <el-table v-if="segs.length" :data="segs" size="small" border class="seg-table">
              <el-table-column type="index" label="#" width="50" align="center" />
              <el-table-column label="时间范围" min-width="220">
                <template v-slot:default="{ row }">
                  {{ fmtClock(row.startMs) }} – {{ fmtClock(row.endMs) }}
                  <el-tag v-if="row.status === 1" size="mini" type="success" effect="plain" style="margin-left:6px">录制中</el-tag>
                </template>
              </el-table-column>
              <el-table-column label="时长" width="110" align="center">
                <template v-slot:default="{ row }">{{ fmtDur(row.durationMs || (row.endMs - row.startMs)) }}</template>
              </el-table-column>
              <el-table-column label="大小" width="110" align="center">
                <template v-slot:default="{ row }">{{ fmtSize(row.sizeBytes) }}</template>
              </el-table-column>
              <el-table-column label="操作" width="130" fixed="right">
                <template v-slot:default="{ row }">
                  <el-button type="text" size="small" class="btn-danger" @click="del(row)">删除</el-button>
                </template>
              </el-table-column>
            </el-table>
            <div v-else-if="queryed && !loading" class="no-seg">该通道当天没有云端录像</div>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>

<script>
import { listDevices, listDeviceChannels } from '@/api/device'
import { listCloudRecords, deleteCloudRecord, purgeCloudRecords } from '@/api/record'

const DAY_MS = 24 * 3600 * 1000

function pad(n) { return String(n).padStart(2, '0') }
function todayStr(offset = 0) {
  const d = new Date()
  d.setDate(d.getDate() + offset)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export default {
  name: 'CloudRecord',
  data() {
    return {
      treeProps: { label: 'label', isLeaf: 'leaf' },
      treeLoaded: false,
      filterText: '',
      devices: [],
      deviceId: null,
      channelId: null,
      currentDeviceName: '',
      currentChannelName: '',
      date: todayStr(0),
      quick: 'today',
      segs: [],
      playBase: '',
      channelKey: '',
      loading: false,
      queryed: false,
      hourTicks: [0, 6, 12, 18, 24]
    }
  },
  computed: {
    // 从「录制计划」行内「查看录像」钻取进入时显示页头返回，菜单直接进入时不显示。
    fromPlan() {
      return this.$route.query.from === 'recordPlan'
    },
    dayStartMs() {
      const [y, m, d] = this.date.split('-').map(Number)
      return new Date(y, m - 1, d, 0, 0, 0, 0).getTime()
    }
  },
  watch: {
    filterText(v) {
      if (this.$refs.tree) this.$refs.tree.filter(v)
    }
  },
  mounted() {
    // 跳转参数 ?deviceId=N：树加载完后自动定位到该设备的第一个视频通道；
    // 无参数时默认展开第一个设备并选中其第一个视频通道，用户再自行切换。
    const qId = this.$route.query.deviceId ? Number(this.$route.query.deviceId) : null
    this.pendingDeviceId = qId || null
  },
  methods: {
    backToPlan() { this.$router.push('/recordPlan') },
    // 树懒加载：level 0 返回设备，设备节点展开时加载其视频通道
    loadNode(node, resolve) {
      if (node.level === 0) {
        listDevices({ page: 1, count: 1000 })
          .then((data) => {
            this.devices = ((data && data.list) || []).map((s) => s.device || {}).filter((d) => d.id)
            resolve(this.devices.map((d) => this.deviceNode(d)))
          })
          .catch(() => resolve([]))
          .finally(() => {
            this.treeLoaded = true
            this.$nextTick(() => {
              if (!this.applyPendingDevice()) this.applyDefaultSelection()
            })
          })
        return
      }
      if (node.data.nodeType === 'device') {
        listDeviceChannels(node.data.id, { page: 1, count: 1000 })
          .then((data) => {
            const rows = (data && data.list) || []
            const chans = rows
              .map((r) => r.channel || {})
              .filter((c) => c.id && c.kind === 'video_sensor')
              .map((c) => ({
                key: 'ch-' + c.id,
                id: c.id,
                label: c.name || ('通道#' + c.id),
                nodeType: 'channel',
                leaf: true,
                deviceId: node.data.id,
                deviceName: node.data.label
              }))
            resolve(chans)
          })
          .catch(() => resolve([]))
        return
      }
      resolve([])
    },
    deviceNode(d) {
      return {
        key: 'dev-' + d.id,
        id: d.id,
        label: d.name || d.internalCode || ('设备#' + d.id),
        nodeType: 'device',
        leaf: false
      }
    },
    // 外部跳转指定设备：展开设备并选中第一个视频通道；返回是否已选中
    applyPendingDevice() {
      const id = this.pendingDeviceId
      this.pendingDeviceId = null
      if (!id || !this.$refs.tree) return false
      const dev = this.devices.find((d) => d.id === id)
      if (!dev) return false
      const node = this.$refs.tree.getNode('dev-' + id)
      if (!node) return false
      node.expand(() => {
        const first = (node.childNodes || [])
          .map((n) => n.data)
          .find((d) => d.nodeType === 'channel')
        if (first) {
          this.$refs.tree.setCurrentKey(first.key)
          this.onNodeClick(first)
        } else {
          // 目标设备下没有视频通道：退回默认选择，避免右侧空白
          this.applyDefaultSelection()
        }
      })
      return true
    },
    // 无跳转参数时的默认态：展开第一个设备，选中其第一个视频通道
    applyDefaultSelection() {
      const tree = this.$refs.tree
      if (!tree || !this.devices.length) return
      const node = tree.getNode('dev-' + this.devices[0].id)
      if (!node) return
      node.expand(() => {
        const first = (node.childNodes || [])
          .map((n) => n.data)
          .find((d) => d.nodeType === 'channel')
        if (first) {
          tree.setCurrentKey(first.key)
          this.onNodeClick(first)
        }
      })
    },
    onNodeClick(data) {
      if (!data || data.nodeType !== 'channel') return
      this.deviceId = data.deviceId
      this.channelId = data.id
      this.currentDeviceName = data.deviceName || ''
      this.currentChannelName = data.label || ''
      this.segs = []
      this.queryed = false
      this.loadSegs()
    },
    filterNode(value, data) {
      if (!value) return true
      return (data.label || '').indexOf(value) >= 0
    },
    setQuick(k) {
      this.quick = k
      this.date = todayStr(k === 'today' ? 0 : k === 'yesterday' ? -1 : -2)
      this.loadSegs()
    },
    loadSegs() {
      if (!this.channelId || !this.date) return
      this.loading = true
      this.queryed = false
      listCloudRecords(this.channelId, this.dayStartMs, this.dayStartMs + DAY_MS)
        .then((d) => {
          this.segs = (d && d.segments) || []
          this.playBase = (d && d.playBase) || ''
          this.channelKey = (d && d.channelKey) || ''
          this.queryed = true
        })
        .catch(() => { this.segs = []; this.queryed = true })
        .finally(() => { this.loading = false })
    },
    blockStyle(seg) {
      const start = Math.max(seg.startMs - this.dayStartMs, 0)
      const end = Math.min(seg.endMs - this.dayStartMs, DAY_MS)
      const left = Math.max(0, (start / DAY_MS) * 100)
      const width = Math.max(0.2, ((end - start) / DAY_MS) * 100)
      return { left: left + '%', width: width + '%' }
    },
    del(row) {
      this.$confirm('删除后不可恢复，确定删除该录像片段吗？', '删除确认', {
        type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消'
      }).then(() => {
        return deleteCloudRecord(row.id)
          .then(() => { this.$message.success('已删除'); this.loadSegs() })
          .catch((e) => { this.$message.error((e && e.message) || '删除失败') })
      }).catch(() => {})
    },
    purge(scope) {
      const byChannel = scope === 'channel'
      const tip = byChannel
        ? `将删除【${this.currentDeviceName} / ${this.currentChannelName}】的全部云端录像（所有日期），不可恢复！`
        : `将删除【${this.currentDeviceName}】下所有通道的全部云端录像（所有日期），不可恢复！`
      this.$confirm(tip, '批量删除确认', {
        type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消', confirmButtonClass: 'el-button--danger'
      }).then(() => {
        const params = byChannel ? { channelId: this.channelId } : { deviceId: this.deviceId }
        return purgeCloudRecords(params)
          .then((d) => {
            this.$message.success(`已删除 ${(d && d.deleted) || 0} 条录像片段`)
            this.loadSegs()
          })
          .catch((e) => { this.$message.error((e && e.message) || '删除失败') })
      }).catch(() => {})
    },
    segTip(seg) {
      return `${this.fmtClock(seg.startMs)} – ${this.fmtClock(seg.endMs)}（${this.fmtDur(seg.durationMs || (seg.endMs - seg.startMs))}）`
    },
    fmtClock(ms) {
      const d = new Date(Number(ms))
      return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
    },
    fmtDur(ms) {
      const s = Math.round((ms || 0) / 1000)
      const h = Math.floor(s / 3600)
      const m = Math.floor((s % 3600) / 60)
      const sec = s % 60
      return h > 0 ? `${h}时${pad(m)}分` : `${m}分${pad(sec)}秒`
    },
    fmtSize(b) {
      if (!b) return '—'
      const mb = b / (1024 * 1024)
      return mb >= 1024 ? (mb / 1024).toFixed(2) + ' GB' : mb.toFixed(1) + ' MB'
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.body {
  display: flex;
  gap: $space4;
  align-items: flex-start;
}

// ---- 左侧设备/通道树 ----
.aside {
  flex: none;
  width: 250px;
  padding-right: $space3;
  border-right: 1px solid $borderColor;
  position: relative;
}
.tree-search { margin-bottom: $space2; }
.dev-tree {
  max-height: 560px;
  overflow-y: auto;
  &::v-deep .el-tree-node__content {
    height: 32px;
    border-radius: $radiusSm;
  }
  &::v-deep .el-tree-node.is-current > .el-tree-node__content {
    background: $activeBg;
    color: $brandBlue;
  }
}
.tree-empty {
  position: absolute;
  top: 66px;
  left: 0;
  right: $space3;
  text-align: center;
  font-size: $fontSizeXs;
  color: $textHint;
  pointer-events: none;
}

// ---- 右侧内容 ----
.main { flex: 1; min-width: 0; }
.filters { display: flex; align-items: center; gap: $space2; margin-bottom: $space4; flex-wrap: wrap; }
.selection {
  display: flex;
  align-items: center;
  gap: $space1;
  min-width: 0;
  margin-right: $space2;
  font-size: $fontSizeSm;
  .sel-dev { color: $textSub; white-space: nowrap; }
  .sep { color: $textHint; font-size: 12px; flex: none; }
  .sel-ch { color: $textMain; font-weight: 500; white-space: nowrap; }
}
.timeline-wrap { padding: $space2 0; }
.tl-ruler { position: relative; height: 18px; }
.tl-tick {
  position: absolute; top: 0; transform: translateX(-50%);
  font-size: 11px; color: $textHint; font-variant-numeric: tabular-nums;
}
.tl-track {
  position: relative; height: 40px; border-radius: $radiusSm;
  background: $pageBg; border: 1px solid $borderColor; overflow: hidden;
}
.tl-block {
  position: absolute; top: 6px; bottom: 6px; border-radius: 3px;
  background: $brandBlue; opacity: 0.85; cursor: pointer; transition: opacity 0.15s;
  &:hover { opacity: 1; }
}
.seg-table { margin-top: $space4; }
.no-seg {
  padding: $space6 0;
  text-align: center;
  color: $textHint;
  font-size: $fontSizeSm;
}
.btn-danger { color: $danger; }
.btn-danger:hover, .btn-danger:focus { color: $danger; opacity: 0.8; }
</style>
