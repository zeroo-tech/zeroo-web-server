<template>
  <div class="app-container">
    <div class="app-card">
      <page-header :title="'通道列表 · ' + (device.name || '')" back @back="$emit('back')">
        <template #extra>
          <el-tag size="small" effect="plain">{{ protocolLabel }}</el-tag>
        </template>
      </page-header>

      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-input
            v-model="query"
            style="width: 220px"
            placeholder="通道名称 / 编码"
            prefix-icon="el-icon-search"
            clearable
            @keyup.enter.native="reload"
            @clear="reload"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="el-icon-search" :loading="loading" @click="reload">查询</el-button>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadList">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" border empty-text="该设备暂未同步到通道">
        <el-table-column label="通道号" width="80" align="center">
          <template v-slot:default="{ $index }">{{ (page - 1) * count + $index + 1 }}</template>
        </el-table-column>
        <el-table-column label="通道名称" min-width="180">
          <template v-slot:default="{ row }">
            <el-input v-model="row.name" size="mini" maxlength="64" />
          </template>
        </el-table-column>
        <el-table-column label="通道类型" width="150">
          <template v-slot:default="{ row }">
            <el-select v-model="row.channelType" size="mini" clearable placeholder="未设">
              <el-option v-for="it in channelTypeOptions" :key="it.value" :label="it.label" :value="it.value" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="监视方位" width="140">
          <template v-slot:default="{ row }">
            <el-select v-model="row.direction" size="mini" clearable placeholder="未设">
              <el-option v-for="o in directionOptions" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="种类" width="100">
          <template v-slot:default="{ row }">{{ KIND_LABELS[row.kind] || row.kind }}</template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="80" />
        <el-table-column label="编码" min-width="150" show-overflow-tooltip>
          <template v-slot:default="{ row }">
            <template v-if="device.protocol === 'onvif'">
              <el-select
                v-model="row.streamRole"
                size="mini"
                :placeholder="row.streamOptions.length ? '选择码流' : '未同步'"
                :disabled="!row.streamOptions.length"
              >
                <el-option v-for="o in row.streamOptions" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </template>
            <template v-else>{{ row.codeColumn || '—' }}</template>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="160" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="saveRow(row)">保存</el-button>
            <el-button
              v-if="row.kind === 'video_sensor'"
              type="text"
              size="small"
              @click="play(row)"
            >播放</el-button>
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
  </div>
</template>

<script>
import { listDeviceChannels } from '@/api/device'
import { updateChannel } from '@/api/channel'
import { getDictItems } from '@/utils/dict'

const KIND_LABELS = {
  video_sensor: '视频',
  audio_input: '音频输入',
  alarm_input: '报警输入',
  metadata_source: '元数据'
}

// ONVIF 码流角色（与后端 zws_stream_profile.role 一致）
const ROLE_LABELS = { main: '主码流', sub: '子码流', third: '第三码流' }
const ROLE_ORDER = ['main', 'sub', 'third']

// streamOptions 由通道码流生成下拉选项（主/子/第三码流，带分辨率）。
function streamOptionsOf(profiles) {
  const opts = (profiles || [])
    .filter((p) => p && ROLE_LABELS[p.role])
    .map((p) => ({
      value: p.role,
      label: p.resolution ? `${ROLE_LABELS[p.role]} · ${p.resolution}` : ROLE_LABELS[p.role]
    }))
  opts.sort((a, b) => ROLE_ORDER.indexOf(a.value) - ROLE_ORDER.indexOf(b.value))
  return opts
}

const DIRECTION_OPTIONS = [
  { value: 1, label: '东' }, { value: 2, label: '西' },
  { value: 3, label: '南' }, { value: 4, label: '北' },
  { value: 5, label: '东南' }, { value: 6, label: '东北' },
  { value: 7, label: '西南' }, { value: 8, label: '西北' },
  { value: 91, label: '左' }, { value: 92, label: '后' },
  { value: 93, label: '前' }, { value: 94, label: '右' },
  { value: 95, label: '左前' }, { value: 96, label: '右前' },
  { value: 97, label: '左后' }, { value: 98, label: '右后' }
]

export default {
  name: 'ChannelPanel',
  props: {
    device: { type: Object, default: () => ({}) }
  },
  data() {
    return {
      KIND_LABELS,
      directionOptions: DIRECTION_OPTIONS,
      loading: false,
      list: [],
      total: 0,
      page: 1,
      count: 15,
      query: '',
      channelTypeOptions: []
    }
  },
  computed: {
    protocolLabel() {
      return { gb28181: 'GB28181', onvif: 'ONVIF', plugin: '插件' }[this.device.protocol] || '—'
    }
  },
  watch: {
    device() {
      this.page = 1
      this.list = []
      this.loadList()
    }
  },
  mounted() {
    getDictItems('channel_type').then((items) => { this.channelTypeOptions = items })
    this.loadList()
  },
  methods: {
    reload() {
      this.page = 1
      this.loadList()
    },
    onSizeChange(v) {
      this.count = v
      this.reload()
    },
    loadList() {
      if (!this.device || !this.device.id) return
      this.loading = true
      listDeviceChannels(this.device.id, { page: this.page, count: this.count, query: this.query || undefined })
        .then((data) => {
          const rows = (data && data.list) || []
          this.list = rows.map((d) => {
            const c = d.channel || {}
            const ext = d.ext || {}
            const streamOptions = streamOptionsOf(d.profiles)
            return {
              id: c.id,
              name: c.name,
              channelType: c.channelType,
              kind: c.kind,
              status: c.status,
              gbCode: c.gbCode,
              externalKey: c.externalKey,
              codeColumn: c.gbCode || c.externalKey || '',
              direction: ext.direction || undefined,
              streamOptions,
              streamRole: (streamOptions.find((o) => o.value === 'main') || streamOptions[0] || {}).value || ''
            }
          })
          this.total = (data && data.total) || 0
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    saveRow(row) {
      if (!(row.name || '').trim()) {
        this.$message.warning('通道名称不能为空')
        return
      }
      updateChannel(row.id, {
        name: row.name.trim(),
        channelType: row.channelType || '',
        direction: row.direction == null ? 0 : Number(row.direction)
      })
        .then(() => this.$message.success('已保存'))
        .catch(() => {})
    },
    play(row) {
      // 全局播放器模块（components/player），与本页解耦。
      this.$player.open({ id: row.id, name: row.name || '', role: row.streamRole || '' })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.toolbar {
  margin-bottom: $space2;
}
.pager {
  margin-top: $space4;
  text-align: right;
}
</style>
