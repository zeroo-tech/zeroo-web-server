<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="媒体会话" />

      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="load">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" border empty-text="当前没有活动会话">
        <el-table-column label="设备 / 通道" min-width="220">
          <template v-slot:default="{ row }">
            <div class="dc">
              <span class="dev">{{ row.deviceName || '—' }}</span>
              <span class="ch">{{ row.channelName || '—' }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="流标识" min-width="220" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.app }}/{{ row.stream }}</template>
        </el-table-column>
        <el-table-column label="媒体节点" min-width="170" show-overflow-tooltip>
          <template v-slot:default="{ row }">
            {{ row.mediaServerName || '—' }}<span class="hint">（{{ row.nodeIp }}:{{ row.httpPort }}）</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100" align="center">
          <template v-slot:default="{ row }">
            <el-tag v-if="row.recording" size="small" type="warning" effect="plain">录制中</el-tag>
            <el-tag v-else size="small" type="success" effect="plain">{{ row.state === 'live' ? '直播中' : row.state }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="开始时间" width="170">
          <template v-slot:default="{ row }">{{ fmtTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column label="媒体地址" min-width="340">
          <template v-slot:default="{ row }">
            <div v-if="row.urls" class="urls">
              <div v-for="p in protocols" :key="p.key" class="url-line">
                <span class="proto">{{ p.label }}</span>
                <span v-if="row.urls[p.key]" class="url" :title="row.urls[p.key]">{{ row.urls[p.key] }}</span>
                <span v-else class="url none">不支持</span>
                <el-button
                  type="text"
                  size="mini"
                  icon="el-icon-document-copy"
                  class="copy-btn"
                  @click="copyUrl(row.urls[p.key])"
                />
              </div>
            </div>
            <span v-else>—</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="play(row)">播放</el-button>
            <el-dropdown trigger="click" @command="(p) => copyUrl(row.urls && row.urls[p])">
              <el-button type="text" size="small">复制地址</el-button>
              <el-dropdown-menu slot="dropdown">
                <el-dropdown-item v-for="p in protocols" :key="p.key" :command="p.key">{{ p.label }}</el-dropdown-item>
              </el-dropdown-menu>
            </el-dropdown>
            <el-button type="text" size="small" class="danger stop-btn" :disabled="row.recording" @click="stop(row)">停止</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>

<script>
import { listMediaSessions } from '@/api/media'
import { stopLive } from '@/api/channel'

export default {
  name: 'MediaSession',
  data() {
    return {
      loading: false,
      list: [],
      // 与后端 playURLs 的 urls 键一致；顺序即展示顺序（label 统一小写）
      protocols: [
        { key: 'flv', label: 'http-flv' },
        { key: 'ws', label: 'ws-flv' },
        { key: 'hls', label: 'hls' },
        { key: 'rtsp', label: 'rtsp' },
        { key: 'whep', label: 'webrtc' }
      ]
    }
  },
  mounted() {
    this.load()
  },
  methods: {
    fmtTime(ms) {
      if (!ms) return '—'
      const d = new Date(Number(ms))
      const p = (n) => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    },
    load() {
      this.loading = true
      listMediaSessions()
        .then((d) => { this.list = (d && d.list) || [] })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    play(row) {
      this.$player.open({ id: row.channelId, name: row.channelName || '' })
    },
    copyUrl(url) {
      if (!url) return
      if (navigator.clipboard) {
        navigator.clipboard.writeText(url).then(() => this.$message.success('已复制')).catch(() => {})
      } else {
        this.$message.info(url)
      }
    },
    stop(row) {
      stopLive(row.channelId)
        .then(() => { this.$message.success('已停止'); this.load() })
        .catch(() => {})
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.dc { display: flex; flex-direction: column; gap: 2px; }
.dc .dev { color: $textMain; }
.dc .ch { color: $textSub; font-size: 12px; }
.hint { color: $textHint; font-size: 12px; }
.danger { color: $brandRed; }
.rec-tag { margin-left: $space1; }
.urls { display: flex; flex-direction: column; gap: 2px; }
.url-line { display: flex; align-items: center; gap: $space2; min-height: 22px; }
.url-line .proto {
  flex: none;
  box-sizing: border-box;
  width: 58px;
  height: 18px;
  line-height: 18px;
  text-align: center;
  font-family: Consolas, Monaco, monospace;
  font-size: 11px;
  color: $textSub;
  background: $hoverBg;
  border-radius: $radiusSm;
}
.url-line .url {
  flex: 1;
  min-width: 0;
  font-family: Consolas, Monaco, monospace;
  font-size: 12px;
  color: $textMain;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.url-line .url.none { color: $textHint; font-family: inherit; }
.url-line .copy-btn { flex: none; padding: 0; }
.stop-btn { margin-left: $space2; }
</style>
