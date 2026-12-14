<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="代理与插件" />
      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item label="代理">
          <el-select v-model="agentId" style="width: 200px" clearable placeholder="全部" @change="loadPlugins">
            <el-option v-for="a in agents" :key="a.agentId" :label="a.hostname || a.agentId" :value="a.agentId">
              <span>{{ a.hostname || a.agentId }}</span>
              <span class="opt-sub">{{ a.ip || a.endpoint }}</span>
            </el-option>
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadAll">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="plugins" size="small" header-row-class-name="table-header" border>
        <el-table-column prop="name" label="插件" min-width="160" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.name || row.pluginId }}</template>
        </el-table-column>
        <el-table-column prop="vendor" label="厂商" width="120" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.vendor || '—' }}</template>
        </el-table-column>
        <el-table-column prop="version" label="版本" width="90" />
        <el-table-column label="协议" min-width="150" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ (row.protocols || []).join('、') || '—' }}</template>
        </el-table-column>
        <el-table-column label="所属代理" width="150" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ agentLabel(row.agentId) }}</template>
        </el-table-column>
        <el-table-column label="运行状态" width="110" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="mini" :type="stateTag(row)">{{ stateText(row) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="最近心跳" width="170">
          <template v-slot:default="{ row }">{{ formatMs(row.lastSeen) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template v-slot:default="{ row }">
            <el-button
              v-if="row.desiredState !== 'enabled'"
              type="text" size="small" icon="el-icon-video-play"
              @click="act(row, 'enable')"
            >启用</el-button>
            <el-button
              v-else
              type="text" size="small" icon="el-icon-video-pause"
              title="仅禁用该插件实例（内嵌形态即关闭其进程内服务），不影响代理进程"
              @click="act(row, 'disable')"
            >禁用</el-button>
            <el-button
              type="text" size="small" icon="el-icon-refresh"
              title="仅重启该插件实例（内嵌形态即在代理进程内重建），不会重启代理"
              @click="act(row, 'restart')"
            >重启</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div v-if="!loading && !plugins.length" class="empty">
        暂无插件。请在代理宿主机的插件目录放置插件（含 plugin.yaml）后，由 agent 自动发现并上报。
      </div>
    </div>
  </div>
</template>

<script>
import { listAgents, listPlugins, setPluginState } from '@/api/agent'

export default {
  name: 'AgentList',
  data() {
    return {
      loading: false,
      agents: [],
      plugins: [],
      agentId: ''
    }
  },
  mounted() {
    this.loadAll()
  },
  methods: {
    loadAll() {
      this.loading = true
      listAgents()
        .then((data) => { this.agents = (data && data.list) || [] })
        .catch(() => {})
        .finally(() => this.loadPlugins())
    },
    loadPlugins() {
      this.loading = true
      listPlugins(this.agentId || 'all')
        .then((data) => { this.plugins = (data && data.list) || [] })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    agentLabel(agentId) {
      const a = this.agents.find((x) => x.agentId === agentId)
      return a ? (a.hostname || a.agentId) : (agentId || '—')
    },
    stateText(row) {
      if (row.actualState === 'running') return '运行中'
      if (row.actualState === 'error') return '异常'
      if (row.desiredState !== 'enabled') return '已停止'
      return row.online ? '在线' : '离线'
    },
    stateTag(row) {
      if (row.actualState === 'running') return 'success'
      if (row.actualState === 'error') return 'danger'
      return 'info'
    },
    formatMs(ms) {
      if (!ms) return '—'
      const d = new Date(ms)
      const p = (n) => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    },
    act(row, action) {
      const label = { enable: '启用', disable: '禁用', restart: '重启' }[action] || action
      const run = () => {
        setPluginState(row.agentId, row.pluginId, action)
          .then(() => {
            this.$message.success(`已${label}插件「${row.name || row.pluginId}」`)
            setTimeout(this.loadPlugins, 800)
          })
          .catch(() => {})
      }
      if (action === 'disable' || action === 'restart') {
        this.$confirm(`确定${label}插件「${row.name || row.pluginId}」？`, `${label}插件`, { type: 'warning' })
          .then(run)
          .catch(() => {})
      } else {
        run()
      }
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.toolbar {
  margin-bottom: $space2;
}
.opt-sub {
  float: right;
  color: $textHint;
  font-size: $fontSizeXs;
  margin-left: $space3;
}
.empty {
  padding: $space5 0;
  text-align: center;
  color: $textHint;
  font-size: $fontSizeSm;
}
</style>
