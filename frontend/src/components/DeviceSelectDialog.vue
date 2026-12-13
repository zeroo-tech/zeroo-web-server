<template>
  <el-dialog
    title="选择设备"
    :visible.sync="innerVisible"
    width="720px"
    top="8vh"
    append-to-body
    @open="onOpen"
  >
    <el-form :inline="true" size="small" @submit.native.prevent>
      <el-form-item>
        <el-input
          v-model="query"
          style="width: 220px"
          placeholder="名称 / 国标编号"
          prefix-icon="el-icon-search"
          clearable
          @keyup.enter.native="reload"
          @clear="reload"
        />
      </el-form-item>
      <el-form-item label="协议">
        <el-select v-model="protocol" style="width: 120px" clearable placeholder="全部" @change="reload">
          <el-option label="GB28181" value="gb28181" />
          <el-option label="ONVIF" value="onvif" />
        </el-select>
      </el-form-item>
      <el-form-item label="状态">
        <el-select v-model="status" style="width: 110px" clearable placeholder="全部" @change="reload">
          <el-option label="在线" value="online" />
          <el-option label="离线" value="offline" />
        </el-select>
      </el-form-item>
    </el-form>

    <el-table
      ref="table"
      v-loading="loading"
      :data="list"
      size="small"
      border
      height="360"
      empty-text="暂无设备"
      @row-click="onRowClick"
      @selection-change="onSelect"
    >
      <el-table-column type="selection" width="48" :selectable="selectable" />
      <el-table-column label="设备名称" prop="name" min-width="160" show-overflow-tooltip />
      <el-table-column label="厂商" width="110">
        <template v-slot:default="{ row }">{{ manufacturerMap[row.manufacturer] || row.manufacturer || '—' }}</template>
      </el-table-column>
      <el-table-column label="协议" width="110">
        <template v-slot:default="{ row }">{{ protocolLabel(row.protocol) }}</template>
      </el-table-column>
      <el-table-column label="状态" width="90" align="center">
        <template v-slot:default="{ row }">
          <el-tag size="mini" :type="row.online ? 'success' : 'info'">{{ row.online ? '在线' : '离线' }}</el-tag>
        </template>
      </el-table-column>
    </el-table>

    <el-pagination
      style="margin-top: 12px; text-align: right"
      :current-page="page"
      :page-size="count"
      :page-sizes="[10, 15, 20, 50]"
      layout="total, sizes, prev, pager, next"
      :total="total"
      @size-change="onSizeChange"
      @current-change="onPageChange"
    />

    <div slot="footer">
      <span class="picked">已选 {{ selected.length }} 台</span>
      <el-button size="small" @click="innerVisible = false">取消</el-button>
      <el-button size="small" type="primary" :disabled="selected.length === 0" @click="confirm">确定挂载</el-button>
    </div>
  </el-dialog>
</template>

<script>
import { listDevices } from '@/api/device'
import { getDictMap } from '@/utils/dict'

export default {
  name: 'DeviceSelectDialog',
  props: {
    visible: { type: Boolean, default: false },
    // 已挂载的设备 id，已被排除（禁用勾选）。
    excludeIds: { type: Array, default: () => [] }
  },
  data() {
    return {
      loading: false,
      list: [],
      total: 0,
      page: 1,
      count: 10,
      query: '',
      protocol: '',
      status: '',
      selected: [],
      manufacturerMap: {}
    }
  },
  computed: {
    innerVisible: {
      get() { return this.visible },
      set(v) { this.$emit('update:visible', v) }
    },
    excludeSet() {
      return new Set((this.excludeIds || []).map((x) => Number(x)))
    }
  },
  methods: {
    onOpen() {
      this.page = 1
      this.query = ''
      this.protocol = ''
      this.status = ''
      this.selected = []
      if (!this.manufacturerMap || Object.keys(this.manufacturerMap).length === 0) {
        getDictMap('manufacturer').then((map) => { this.manufacturerMap = map || {} })
      }
      this.loadList()
    },
    protocolLabel(p) {
      return { gb28181: 'GB28181', onvif: 'ONVIF', plugin: '插件' }[p] || '—'
    },
    selectable(row) {
      return !this.excludeSet.has(Number(row.id))
    },
    onRowClick(row) {
      if (!this.selectable(row)) return
      this.$refs.table && this.$refs.table.toggleRowSelection(row)
    },
    onSelect(rows) {
      this.selected = rows
    },
    reload() {
      this.page = 1
      this.loadList()
    },
    onSizeChange(val) {
      this.count = val
      this.reload()
    },
    onPageChange(val) {
      this.page = val
      this.loadList()
    },
    loadList() {
      this.loading = true
      listDevices({
        page: this.page,
        count: this.count,
        query: this.query || undefined,
        protocol: this.protocol || undefined,
        status: this.status || undefined
      })
        .then((data) => {
          const rows = (data && data.list) || []
          this.list = rows.map((s) => {
            const d = s.device || {}
            const b = s.binding || null
            return {
              id: d.id,
              name: d.name,
              manufacturer: d.manufacturer,
              protocol: b && b.protocol,
              online: !!d.online
            }
          })
          this.total = (data && data.total) || 0
          this.selected = []
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    confirm() {
      if (this.selected.length === 0) return
      this.$emit('confirm', this.selected.slice())
      this.innerVisible = false
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.picked { margin-right: $space3; color: $textSub; font-size: $fontSizeXs; }
</style>
