<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="设备接入" />
      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-input
            v-model="query"
            style="width: 200px"
            placeholder="名称 / 国标编号"
            prefix-icon="el-icon-search"
            clearable
            @keyup.enter.native="reload"
            @clear="reload"
          />
        </el-form-item>
        <el-form-item label="协议">
          <el-select v-model="protocol" style="width: 130px" clearable placeholder="全部" @change="reload">
            <el-option label="GB28181" value="gb28181" />
            <el-option label="ONVIF" value="onvif" />
            <el-option v-if="pluginAccess" label="插件" value="plugin" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="status" style="width: 110px" clearable placeholder="全部" @change="reload">
            <el-option label="在线" value="online" />
            <el-option label="离线" value="offline" />
          </el-select>
        </el-form-item>
        <el-form-item label="设备类型">
          <el-select v-model="deviceType" style="width: 140px" clearable placeholder="全部" @change="reload">
            <el-option v-for="it in deviceTypeOptions" :key="it.value" :label="it.label" :value="it.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="el-icon-plus" @click="wizardVisible = true">添加设备</el-button>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadList">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" header-row-class-name="table-header" border>
        <el-table-column prop="name" label="设备名称" min-width="150" show-overflow-tooltip />
        <el-table-column label="厂商" width="100">
          <template v-slot:default="{ row }">{{ manufacturerMap[row.manufacturer] || row.manufacturer || '—' }}</template>
        </el-table-column>
        <el-table-column prop="model" label="型号" width="120" show-overflow-tooltip />
        <el-table-column label="设备类型" width="110">
          <template v-slot:default="{ row }">{{ deviceTypeMap[row.deviceType] || row.deviceType || '—' }}</template>
        </el-table-column>
        <el-table-column label="协议" width="110">
          <template v-slot:default="{ row }">
            <span class="proto">
              <i class="proto-dot" :class="row.protocol" />{{ protocolLabel(row.protocol) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="addressText" label="接入标识" min-width="150" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.addressText || '—' }}</template>
        </el-table-column>
        <el-table-column label="状态" width="90" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="mini" :type="row.online ? 'success' : 'info'">{{ row.online ? '在线' : '离线' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="channelCount" label="通道数" width="80" align="center" />
        <el-table-column label="最近心跳" width="170">
          <template v-slot:default="{ row }">{{ formatMs(row.lastSeen) }}</template>
        </el-table-column>
        <el-table-column label="订阅" min-width="230">
          <template v-slot:default="{ row }">
            <template v-if="row.protocol === 'gb28181'">
              <el-checkbox
                v-for="k in gbSubKinds"
                :key="k.kind"
                :value="subEnabled(row, k.kind)"
                :disabled="!row.online"
                class="sub-chk"
                @change="(v) => toggleSub(row, k.kind, v)"
              >{{ k.label }}</el-checkbox>
            </template>
            <el-checkbox
              v-else-if="row.protocol === 'onvif' || row.protocol === 'plugin'"
              :value="subEnabled(row, 'event')"
              :disabled="!row.online"
              class="sub-chk"
              @change="(v) => toggleSub(row, 'event', v)"
            >事件</el-checkbox>
            <span v-else class="muted">—</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template v-slot:default="{ row }">
            <el-button
              v-if="row.protocol"
              type="text"
              size="small"
              icon="el-icon-refresh"
              :disabled="row.protocol === 'gb28181' && !row.online"
              :loading="row.syncing"
              @click="handleSync(row)"
            >同步</el-button>
            <el-button type="text" size="small" icon="el-icon-video-camera" @click="$emit('open-channels', row)">通道</el-button>
            <el-button type="text" size="small" icon="el-icon-edit" @click="openEdit(row)">编辑</el-button>
            <el-button type="text" size="small" class="danger-text" icon="el-icon-delete" @click="handleDelete(row)">删除</el-button>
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

    <add-device-wizard :visible.sync="wizardVisible" @success="loadList" />
    <device-edit-drawer :visible.sync="editVisible" :device-id="editId" @success="loadList" />
  </div>
</template>

<script>
import { listDevices, deleteDevice, syncDevice, listSubscriptions, setSubscription } from '@/api/device'
import { getDictItems } from '@/utils/dict'
import AddDeviceWizard from './AddDeviceWizard.vue'
import DeviceEditDrawer from './DeviceEditDrawer.vue'

export default {
  name: 'DeviceList',
  components: { AddDeviceWizard, DeviceEditDrawer },
  data() {
    return {
      loading: false,
      list: [],
      total: 0,
      page: 1,
      count: 15,
      query: '',
      protocol: '',
      status: '',
      deviceType: '',
      deviceTypeOptions: [],
      deviceTypeMap: {},
      manufacturerMap: {},
      wizardVisible: false,
      editVisible: false,
      editId: null,
      gbSubKinds: [
        { kind: 'catalog', label: '目录' },
        { kind: 'mobile_position', label: '位置' },
        { kind: 'alarm', label: '报警' }
      ]
    }
  },
  computed: {
    pluginAccess() {
      return this.$store.getters.pluginAccess
    }
  },
  mounted() {
    getDictItems('device_type').then((items) => {      this.deviceTypeOptions = items
      const map = {}
      items.forEach((it) => { map[it.value] = it.label })
      this.deviceTypeMap = map
    })
    getDictItems('manufacturer').then((items) => {
      const map = {}
      items.forEach((it) => { map[it.value] = it.label })
      this.manufacturerMap = map
    })
    this.loadList()
  },
  methods: {
    protocolLabel(p) {
      return { gb28181: 'GB28181', onvif: 'ONVIF', plugin: '插件' }[p] || '—'
    },
    addressText(device, binding) {
      if (!binding) return ''
      if (binding.protocol === 'gb28181') return device.gbCode || binding.externalId
      if (binding.protocol === 'plugin') return binding.externalId || binding.endpoint
      return binding.endpoint || binding.externalId
    },
    reload() {
      this.page = 1
      this.loadList()
    },
    onSizeChange(val) {
      this.count = val
      this.reload()
    },
    loadList() {
      this.loading = true
      listDevices({
        page: this.page,
        count: this.count,
        query: this.query || undefined,
        protocol: this.protocol || undefined,
        status: this.status || undefined,
        deviceType: this.deviceType || undefined
      })
        .then((data) => {
          const rows = (data && data.list) || []
          this.list = rows.map((s) => {
            const d = s.device || {}
            const b = s.binding || null
            return {
              id: d.id,
              internalCode: d.internalCode,
              name: d.name,
              manufacturer: d.manufacturer,
              model: d.model,
              deviceType: d.deviceType,
              online: !!d.online,
              enabled: !!d.enabled,
              status: d.status,
              lastSeen: b && b.lastSeen ? b.lastSeen : 0,
              protocol: b && b.protocol,
              addressText: this.addressText(d, b),
              channelCount: s.channelCount || 0,
              subs: {}
            }
          })
          this.total = (data && data.total) || 0
          this.loadSubscriptions()
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    formatMs(ms) {
      if (!ms) return '—'
      const d = new Date(ms)
      const p = (n) => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    },
    subEnabled(row, kind) {
      const s = row.subs && row.subs[kind]
      return !!(s && s.enabled)
    },
    loadSubscriptions() {
      this.list.forEach((row) => {
        if (!row.protocol) return
        listSubscriptions(row.id)
          .then((data) => {
            const map = {}
            ;((data && data.list) || []).forEach((s) => { map[s.kind] = s })
            this.$set(row, 'subs', map)
          })
          .catch(() => {})
      })
    },
    toggleSub(row, kind, checked) {
      setSubscription(row.id, kind, checked)
        .then(() => {
          this.$set(row.subs, kind, { kind, enabled: checked, status: checked ? 'active' : 'ended' })
          this.$message.success(checked ? '已开启订阅' : '已关闭订阅')
        })
        .catch(() => {})
    },
    handleSync(row) {
      this.$set(row, 'syncing', true)
      syncDevice(row.id)
        .then(() => {
          this.$message.success(row.protocol === 'onvif' ? '已同步设备通道' : '已发起目录同步')
          this.loadList()
        })
        .catch(() => {})
        .finally(() => this.$set(row, 'syncing', false))
    },
    openEdit(row) {
      this.editId = row.id
      this.editVisible = true
    },
    handleDelete(row) {
      this.$confirm(`确定删除设备「${row.name}」？其下的通道与接入绑定会一并删除。`, '删除设备', {
        type: 'warning',
        confirmButtonText: '删除'
      })
        .then(() => deleteDevice(row.id))
        .then(() => {
          this.$message.success('已删除')
          this.loadList()
        })
        .catch(() => {})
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
.proto {
  display: inline-flex;
  align-items: center;
  color: $textMain;
}
.proto-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-right: 7px;
  background: $textHint;
}
.proto-dot.gb28181 { background: $brandBlue; }
.proto-dot.onvif { background: $brandGreen; }
.proto-dot.plugin { background: $brandYellow; }
.danger-text {
  color: $brandRed;
}
.sub-chk {
  margin-right: $space3;
}
.muted {
  color: $textHint;
}
</style>
