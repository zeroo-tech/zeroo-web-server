<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="事件中心" />
      <el-form :inline="true" size="small" class="toolbar">
        <el-form-item label="事件类型">
          <el-select v-model="filter.eventType" clearable placeholder="全部" style="width: 150px" @change="reload">
            <el-option v-for="t in types" :key="t.code" :label="t.name" :value="t.code" />
          </el-select>
        </el-form-item>
        <el-form-item label="级别">
          <el-select v-model="filter.severity" clearable placeholder="全部" style="width: 110px" @change="reload">
            <el-option v-for="s in severities" :key="s.value" :label="s.label" :value="s.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="设备">
          <el-select
            v-model="filter.deviceId"
            clearable filterable placeholder="全部"
            style="width: 170px"
            @change="onDeviceChange"
          >
            <el-option v-for="d in devices" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="通道">
          <el-select
            v-model="filter.channelId"
            clearable filterable placeholder="全部"
            style="width: 170px"
            :disabled="!filter.deviceId"
            @change="reload"
          >
            <el-option v-for="c in channels" :key="c.id" :label="c.name" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="时间">
          <el-date-picker
            v-model="range"
            type="datetimerange"
            value-format="timestamp"
            range-separator="至"
            start-placeholder="开始"
            end-placeholder="结束"
            style="width: 330px"
            @change="reload"
          />
        </el-form-item>
        <el-form-item label="排序">
          <el-radio-group v-model="order" size="small" @change="reload">
            <el-radio-button label="desc">最新在前</el-radio-button>
            <el-radio-button label="asc">最早在前</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadList">刷新</el-button>
          <el-button type="danger" plain icon="el-icon-delete" @click="openPurge">删除记录</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" empty-text="暂无事件">
        <el-table-column label="发生时间" width="165">
          <template v-slot:default="{ row }">{{ formatMs(row.occurredAt) }}</template>
        </el-table-column>
        <!-- 唯一弹性列：设备名（承接剩余宽度，其余列定宽） -->
        <el-table-column label="设备" min-width="150" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.deviceName || '—' }}</template>
        </el-table-column>
        <el-table-column label="通道" width="160" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.channelName || '—' }}</template>
        </el-table-column>
        <el-table-column label="事件类型" width="130">
          <template v-slot:default="{ row }">{{ typeName(row.eventType) }}</template>
        </el-table-column>
        <el-table-column label="级别" width="90" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="mini" :type="severityTag(row.severity)">{{ severityLabel(row.severity) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="图片" width="110" align="center">
          <template v-slot:default="{ row }">
            <el-image
              v-if="row.imageUrl"
              class="thumb"
              :src="row.imageUrl"
              :preview-src-list="[row.imageUrl]"
              fit="cover"
            />
            <span v-else class="no-image">无图</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="110" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="openDetail(row)">详情</el-button>
            <el-button type="text" size="small" @click="replay(row)">回放</el-button>
          </template>
        </el-table-column>
      </el-table>

      <el-pagination
        class="pager"
        layout="total, sizes, prev, pager, next"
        :total="total"
        :page-size="count"
        :current-page.sync="page"
        :page-sizes="[10, 15, 20, 50]"
        @current-change="loadList"
        @size-change="onSizeChange"
      />
    </div>

    <!-- 事件详情（排障信息进折叠区） -->
    <el-drawer title="事件详情" :visible.sync="detailVisible" size="520px" append-to-body>
      <div v-if="detail" class="detail">
        <el-descriptions :column="1" size="small" border>
          <el-descriptions-item label="事件类型">{{ typeName(detail.eventType) }}</el-descriptions-item>
          <el-descriptions-item label="级别">
            <el-tag size="mini" :type="severityTag(detail.severity)">{{ severityLabel(detail.severity) }}</el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="设备">{{ detail.deviceName || '—' }}</el-descriptions-item>
          <el-descriptions-item label="通道">{{ detail.channelName || '—' }}</el-descriptions-item>
          <el-descriptions-item label="发生时间">{{ formatMs(detail.occurredAt) }}</el-descriptions-item>
          <el-descriptions-item label="接收时间">{{ formatMs(detail.receivedAt) }}</el-descriptions-item>
        </el-descriptions>
        <div class="detail-image">
          <el-image
            v-if="detail.imageUrl"
            :src="detail.imageUrl"
            :preview-src-list="[detail.imageUrl]"
            fit="contain"
            class="big-image"
          />
          <el-empty v-else description="无事件图片" :image-size="80" />
        </div>
        <div class="detail-actions">
          <el-button size="small" type="primary" plain icon="el-icon-video-play" @click="replay(detail)">回放</el-button>
        </div>
        <el-collapse class="detail-collapse">
          <el-collapse-item title="排障信息（原始报文 / 目标框）" name="debug">
            <div class="debug-block">
              <div class="debug-label">目标框</div>
              <json-viewer :value="detail.bboxJson" min-height="120px" max-height="240px" />
              <div class="debug-label">原始报文</div>
              <json-viewer :value="rawJson" min-height="320px" max-height="560px" />
            </div>
          </el-collapse-item>
        </el-collapse>
      </div>
    </el-drawer>

    <!-- 删除记录：按时间段 / 全部清空 -->
    <el-dialog title="删除事件记录" :visible.sync="purgeVisible" width="440px" append-to-body>
      <el-radio-group v-model="purgeForm.scope" size="small">
        <el-radio label="range">按时间段删除</el-radio>
        <el-radio label="all">全部清空</el-radio>
      </el-radio-group>
      <div v-if="purgeForm.scope === 'range'" class="purge-range">
        <el-date-picker
          v-model="purgeForm.range"
          type="datetimerange"
          value-format="timestamp"
          range-separator="至"
          start-placeholder="开始时间"
          end-placeholder="结束时间"
          style="width: 100%"
        />
      </div>
      <el-alert
        class="purge-tip"
        type="warning"
        :closable="false"
        title="删除后不可恢复；关联事件的报警记录会一并删除。"
      />
      <div slot="footer">
        <el-button size="small" @click="purgeVisible = false">取消</el-button>
        <el-button type="danger" size="small" :loading="purging" @click="submitPurge">确认删除</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { listEvents, listEventTypes, getEvent, getEventPlayback, purgeEvents } from '@/api/event'
import { listDevices, listDeviceChannels } from '@/api/device'

export default {
  name: 'Events',
  data() {
    return {
      loading: false, list: [], total: 0, page: 1, count: 15,
      range: null,
      order: 'desc',
      filter: { eventType: '', severity: '', deviceId: null, channelId: null },
      types: [],
      devices: [],
      channels: [],
      severities: [
        { value: 'critical', label: '紧急' },
        { value: 'major', label: '重要' },
        { value: 'warning', label: '警告' },
        { value: 'info', label: '提示' }
      ],
      detailVisible: false,
      detail: null,
      rawJson: '',
      purgeVisible: false,
      purging: false,
      purgeForm: { scope: 'range', range: null }
    }
  },
  mounted() {
    listEventTypes().then((d) => { this.types = (d && d.list) || [] }).catch(() => {})
    listDevices({ page: 1, count: 1000 })
      .then((d) => {
        const rows = (d && d.list) || []
        this.devices = rows.map((r) => (r.device || r)).filter((x) => x && x.id)
      })
      .catch(() => {})
    this.loadList()
  },
  methods: {
    reload() { this.page = 1; this.loadList() },
    onSizeChange(v) { this.count = v; this.reload() },
    onDeviceChange(id) {
      this.filter.channelId = null
      this.channels = []
      if (id) {
        // 接口返回 [{channel, ext, profiles}]，取 channel 拍平；count 上限 200（服务端 >200 会回落默认值）
        listDeviceChannels(id, { page: 1, count: 200 })
          .then((d) => {
            const rows = (d && d.list) || []
            this.channels = rows.map((x) => x.channel || x).filter((c) => c && c.id)
          })
          .catch(() => {})
      }
      this.reload()
    },
    typeName(code) {
      const t = this.types.find((x) => x.code === code)
      return t ? t.name : (code || '—')
    },
    severityLabel(s) { return { critical: '紧急', major: '重要', warning: '警告', info: '提示' }[s] || (s || '—') },
    severityTag(s) { return { critical: 'danger', major: 'warning', warning: 'warning', info: 'info' }[s] || 'info' },
    formatMs(ms) {
      if (!ms) return '—'
      const d = new Date(ms)
      const p = (n) => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    },
    loadList() {
      this.loading = true
      const params = {
        page: this.page, count: this.count,
        order: this.order,
        eventType: this.filter.eventType || undefined,
        severity: this.filter.severity || undefined,
        deviceId: this.filter.deviceId || undefined,
        channelId: this.filter.channelId || undefined
      }
      if (this.range && this.range.length === 2) {
        params.start = this.range[0]
        params.end = this.range[1]
      }
      listEvents(params)
        .then((d) => { this.list = (d && d.list) || []; this.total = (d && d.total) || 0 })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    openDetail(row) {
      this.detail = { ...row }
      this.rawJson = ''
      this.detailVisible = true
      getEvent(row.id)
        .then((d) => {
          if (d && d.event) this.detail = d.event
          this.rawJson = (d && d.rawJson) || ''
        })
        .catch(() => {})
    },
    replay(row) {
      getEventPlayback(row.id)
        .then((d) => {
          if (d && d.supported && d.url) {
            this.$player.openUrl(d.url, `事件回放 · ${row.deviceName || ''} ${row.channelName || ''}`, {
              startMs: d.startMs || 0,
              endMs: d.endMs || (d.startMs || 0) + (d.durationMs || 0),
              durationMs: d.durationMs || 0,
              eventMs: row.occurredAt || 0,
              truncated: !!d.truncated
            })
          } else {
            this.$message.warning((d && d.reason) || '该事件暂无可用录像')
          }
        })
        .catch(() => {})
    },
    openPurge() {
      this.purgeForm = { scope: 'range', range: null }
      this.purgeVisible = true
    },
    submitPurge() {
      const all = this.purgeForm.scope === 'all'
      const range = this.purgeForm.range
      if (!all && (!range || range.length !== 2)) {
        this.$message.warning('请选择时间范围')
        return
      }
      this.purging = true
      purgeEvents(all ? { all: true } : { start: range[0], end: range[1] })
        .then((d) => {
          this.$message.success(`已删除 ${(d && d.deleted) || 0} 条事件`)
          this.purgeVisible = false
          this.reload()
        })
        .catch(() => {})
        .finally(() => { this.purging = false })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.toolbar { margin-bottom: $space2; }
.pager { margin-top: $space4; text-align: right; }
.thumb { width: 72px; height: 40px; border-radius: 4px; cursor: zoom-in; }
.no-image { color: #c0c4cc; font-size: 12px; }
.detail { padding: 0 20px 20px; }
.detail-image { margin-top: $space4; }
.big-image { width: 100%; max-height: 300px; border-radius: 8px; }
.detail-actions { margin-top: $space3; }
.detail-collapse { margin-top: $space4; }
.debug-block { padding-bottom: $space2; }
.debug-label { font-size: 12px; color: #909399; margin: 8px 0 4px; }
.purge-range { margin-top: $space3; }
.purge-tip { margin-top: $space3; }
</style>
