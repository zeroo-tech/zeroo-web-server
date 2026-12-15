<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="存储节点" />

      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="load">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" border>
        <!-- 唯一弹性列：节点名称（承接剩余宽度，其余列定宽） -->
        <el-table-column label="节点名称" min-width="180">
          <template v-slot:default="{ row }">
            <el-input v-model="row.name" size="mini" maxlength="128" />
          </template>
        </el-table-column>
        <el-table-column prop="nodeId" label="节点标识" min-width="170" show-overflow-tooltip />
        <el-table-column label="类型" width="90" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="small" effect="plain" :type="typeTag(row.type)">{{ typeLabel(row.type) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="ip" label="IP" width="140" show-overflow-tooltip />
        <el-table-column prop="httpPort" label="HTTP 端口" width="95" align="center" />
        <el-table-column prop="rtspPort" label="回放 RTSP 端口" width="115" align="center" />
        <el-table-column label="容量(已用/总)" width="135" align="center">
          <template v-slot:default="{ row }">{{ row.usedGb }} / {{ row.capacityGb }} GB</template>
        </el-table-column>
        <el-table-column label="槽位(空闲/总)" width="130" align="center">
          <template v-slot:default="{ row }">{{ row.freeSlots }} / {{ row.slots }}</template>
        </el-table-column>
        <el-table-column label="状态" width="90" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="small" :type="row.online ? 'success' : 'info'" effect="plain">
              {{ row.online ? '在线' : '离线' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="最近心跳" width="170">
          <template v-slot:default="{ row }">{{ fmtTime(row.lastHb) }}</template>
        </el-table-column>
        <el-table-column prop="version" label="版本" width="95" show-overflow-tooltip />
        <el-table-column label="操作" width="130" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="saveName(row)">保存</el-button>
            <el-button type="text" size="small" class="btn-danger" :disabled="row.online"
                       :title="row.online ? '在线节点不可删除，请先停止服务' : ''"
                       @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>

<script>
import { listStorageNodes, renameStorageNode, deleteStorageNode } from '@/api/media'

export default {
  name: 'StorageNode',
  data() {
    return { loading: false, list: [] }
  },
  mounted() {
    this.load()
  },
  methods: {
    typeLabel(t) {
      return t === 'all' ? '流媒体+存储' : '存储'
    },
    typeTag(t) {
      return t === 'all' ? 'warning' : ''
    },
    fmtTime(ms) {
      if (!ms) return '—'
      const d = new Date(Number(ms))
      const p = (n) => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    },
    load() {
      this.loading = true
      listStorageNodes()
        .then((d) => { this.list = (d && d.list) || [] })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    saveName(row) {
      if (!(row.name || '').trim()) {
        this.$message.warning('节点名称不能为空')
        return
      }
      renameStorageNode(row.id, row.name.trim())
        .then(() => this.$message.success('已保存'))
        .catch(() => {})
    },
    remove(row) {
      if (row.online) return
      this.$confirm(`删除后该节点将从列表移除（不可恢复），其名下云端录像记录将一并删除，确认删除「${row.name || row.nodeId}」吗？`, '删除节点', {
        type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消'
      }).then(() => {
        return deleteStorageNode(row.id)
          .then(() => { this.$message.success('已删除'); this.load() })
          .catch((e) => { this.$message.error((e && e.message) || '删除失败') })
      }).catch(() => {})
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.btn-danger { color: $danger; }
.btn-danger:hover, .btn-danger:focus { color: $danger; opacity: 0.8; }
.btn-danger.is-disabled, .btn-danger.is-disabled:hover { color: #c0c4cc; opacity: 1; }
</style>
