<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="录制计划" />

      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-input v-model="keyword" style="width: 220px" clearable placeholder="搜索设备名称 / 编号"
                    prefix-icon="el-icon-search" />
        </el-form-item>
        <el-form-item>
          <el-select v-model="stateFilter" style="width: 140px">
            <el-option label="全部状态" value="" />
            <el-option label="录制中" value="recording" />
            <el-option label="已停止" value="stopped" />
            <el-option label="未添加" value="not_added" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button v-if="selection.length" type="primary"
                     @click="batchEnable">批量开启</el-button>
          <el-button v-if="selection.length"
                     @click="batchDisable">批量停止</el-button>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="load">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table ref="table" v-loading="loading" :data="filtered" size="small" border
                row-key="deviceId" @selection-change="onSelection" @expand-change="onExpand"
                empty-text="暂无设备，请先在「设备接入」添加设备">
        <el-table-column type="expand">
          <template v-slot:default="{ row }">
            <div class="expand-box">
              <div v-if="!row._channels" class="muted">加载中…</div>
              <div v-else-if="!row._channels.length" class="muted">该设备暂无视频通道</div>
              <!-- 紧凑详情行：单一 CSS grid，表头与单元格共用同一列模板，杜绝嵌套 el-table 表头/表体错位 -->
              <div v-else class="ch-grid">
                <div class="ch-row ch-head">
                  <span>通道</span>
                  <span>流标识</span>
                  <span class="c">通道在线</span>
                  <span class="c">录像状态</span>
                </div>
                <div v-for="c in row._channels" :key="c.id" class="ch-row">
                  <span class="ellipsis" :title="c.channelName">{{ c.channelName || '—' }}</span>
                  <span class="ellipsis mono" :title="c.channelKey">{{ c.channelKey || '—' }}</span>
                  <span class="c">
                    <el-tag size="mini" :type="c.online ? 'success' : 'info'" effect="plain">
                      {{ c.online ? '在线' : '离线' }}
                    </el-tag>
                  </span>
                  <span class="c">
                    <el-tag size="mini" :type="recTagType(c.recState)" effect="plain">
                      {{ recText(c.recState) }}
                    </el-tag>
                  </span>
                </div>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column type="selection" width="56" align="center" />
        <!-- 唯一弹性列：设备名称（承接剩余宽度，其余列定宽） -->
        <el-table-column prop="deviceName" label="设备名称" min-width="180" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.deviceName || '未命名设备' }}</template>
        </el-table-column>
        <el-table-column prop="gbCode" label="设备编号" width="200" show-overflow-tooltip />
        <el-table-column label="在线" width="90" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="small" :type="row.online ? 'success' : 'info'" effect="plain">
              {{ row.online ? '在线' : '离线' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="channelCount" label="通道数" width="80" align="center" />
        <el-table-column label="录像状态" width="150" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="small" :type="stateTagType(row.state)" effect="plain">
              {{ stateText(row) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template v-slot:default="{ row }">
            <el-button v-if="!row.added" type="text" size="small"
                       :loading="row._busy" @click="enable(row)">开启录制</el-button>
            <template v-else>
              <el-button type="text" size="small" @click="viewRecords(row)">查看录像</el-button>
              <el-button type="text" size="small" :loading="row._busy" @click="disable(row)">停止录制</el-button>
            </template>
            <el-button type="text" size="small" @click="configPlan(row)">计划配置</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>

<script>
import { listRecordDevices, getDeviceRecordChannels, enableDeviceRecord, disableDeviceRecord } from '@/api/record'

export default {
  name: 'RecordPlan',
  data() {
    return { loading: false, list: [], keyword: '', stateFilter: '', selection: [] }
  },
  computed: {
    filtered() {
      const kw = (this.keyword || '').trim().toLowerCase()
      return this.list.filter((r) => {
        if (this.stateFilter && r.state !== this.stateFilter) return false
        if (!kw) return true
        return (r.deviceName || '').toLowerCase().includes(kw) || (r.gbCode || '').toLowerCase().includes(kw)
      })
    }
  },
  mounted() {
    this.load()
  },
  methods: {
    load() {
      this.loading = true
      listRecordDevices()
        .then((d) => {
          const rows = (d && d.list) || []
          // 保留已展开行的通道缓存，避免刷新后收起丢数据。
          const cache = {}
          this.list.forEach((r) => { if (r._channels) cache[r.deviceId] = r._channels })
          this.list = rows.map((r) => ({ ...r, _channels: cache[r.deviceId] || null, _busy: false }))
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    onSelection(s) { this.selection = s },
    onExpand(row, expanded) {
      if (expanded && !row._channels) this.loadChannels(row)
    },
    loadChannels(row) {
      getDeviceRecordChannels(row.deviceId)
        .then((d) => { this.$set(row, '_channels', (d && d.list) || []) })
        .catch(() => { this.$set(row, '_channels', []) })
    },
    enable(row) {
      this.$set(row, '_busy', true)
      enableDeviceRecord(row.deviceId)
        .then((d) => {
          this.$message.success((d && d.message) || '已开启录制')
          this.load()
        })
        .catch(() => {})
        .finally(() => { this.$set(row, '_busy', false) })
    },
    disable(row) {
      this.$confirm(`确定停止「${row.deviceName}」的连续录制？`, '停止录制', { type: 'warning' })
        .then(() => {
          this.$set(row, '_busy', true)
          return disableDeviceRecord(row.deviceId).catch(() => {})
        })
        .then((d) => { if (d) { this.$message.success((d && d.message) || '已停止录制'); this.load() } })
        .finally(() => { this.$set(row, '_busy', false) })
    },
    batchEnable() {
      this.runBatch(enableDeviceRecord, '开启')
    },
    batchDisable() {
      this.runBatch(disableDeviceRecord, '停止')
    },
    runBatch(fn, verb) {
      const targets = this.selection.filter((r) => (verb === '开启' ? !r.added : r.added))
      if (!targets.length) { this.$message.info('没有需要' + verb + '的设备'); return }
      this.$confirm(`确定批量${verb} ${targets.length} 台设备的录制？`, `批量${verb}`, { type: 'warning' })
        .then(() => Promise.all(targets.map((r) => fn(r.deviceId).catch(() => null))))
        .then(() => { this.$message.success(verb + '完成'); this.load() })
        .catch(() => {})
    },
    viewRecords(row) {
      this.$router.push({ path: '/cloudRecord', query: { deviceId: row.deviceId, from: 'recordPlan' } })
    },
    configPlan(row) {
      this.$router.push({ path: `/recordPlan/config/${row.deviceId}`, query: { name: row.deviceName } })
    },
    stateText(row) {
      if (row.state === 'not_added') return '未添加'
      if (row.state === 'recording') return `录制中 ${row.recordingCount}/${row.channelCount}`
      return '已停止'
    },
    stateTagType(state) {
      if (state === 'recording') return 'success'
      if (state === 'stopped') return 'warning'
      return 'info'
    },
    recText(s) {
      return s === 1 ? '录制中' : s === 2 ? '异常' : '未录制'
    },
    recTagType(s) {
      return s === 1 ? 'success' : s === 2 ? 'danger' : 'info'
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.expand-box { padding: $space2 $space5; background: $pageBg; }
.muted { color: $textHint; font-size: 13px; padding: $space2 0; }
// 展开行紧凑表：表头与数据行共用同一 grid 列模板（220 / 弹性 / 100 / 110），天然对齐
.ch-grid {
  border: 1px solid $borderColor;
  border-radius: $radiusSm;
  background: $surface;
  font-size: 13px;
}
.ch-row {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr) 100px 110px;
  align-items: center;
  border-bottom: 1px solid $borderColor;
  &:last-child { border-bottom: 0; }
  > span { padding: 6px 10px; min-width: 0; }
}
.ch-head {
  color: $textSub;
  font-weight: 600;
  background: $pageBg;
}
.c { text-align: center; }
.ellipsis { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mono { font-family: Consolas, Monaco, monospace; font-size: 12px; color: $textSub; }
</style>
