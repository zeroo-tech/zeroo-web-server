<template>
  <el-drawer
    :title="'编辑设备 · ' + (form.name || '')"
    :visible.sync="innerVisible"
    size="720px"
    :destroy-on-close="true"
    @close="reset"
  >
    <div v-loading="loading" class="drawer-body">
      <div class="sec-card">
        <div class="sec-title"><span class="bar" />基本信息</div>
        <el-form :model="form" label-width="100px" size="small">
          <el-form-item label="设备名称" required>
            <el-input v-model="form.name" maxlength="64" show-word-limit />
          </el-form-item>
          <el-form-item label="设备类型">
            <el-select v-model="form.deviceType" clearable placeholder="请选择" style="width: 100%">
              <el-option v-for="it in dicts.device_type" :key="it.value" :label="it.label" :value="it.value" />
            </el-select>
          </el-form-item>
          <el-form-item label="存储类型">
            <el-select v-model="form.storageKind" style="width: 100%">
              <el-option label="云端存储" value="cloud" />
              <el-option label="设备本地存储" value="device" />
            </el-select>
            <span class="hint">NVR 默认设备本地；加入云端录像后由系统统一切换为云端</span>
          </el-form-item>
          <el-form-item label="厂商">
            <el-select v-model="form.manufacturer" clearable placeholder="请选择" style="width: 100%">
              <el-option v-for="it in dicts.manufacturer" :key="it.value" :label="it.label" :value="it.value" />
            </el-select>
          </el-form-item>
          <el-form-item label="型号">
            <el-input v-model="form.model" />
          </el-form-item>
          <el-form-item label="序列号">
            <el-input v-model="form.serialNumber" />
          </el-form-item>
          <el-form-item label="启用">
            <el-switch v-model="form.enabled" />
          </el-form-item>
        </el-form>
      </div>

      <div class="sec-card">
        <div class="sec-title"><span class="bar" />接入信息（只读）</div>
        <el-form label-width="100px" size="small">
          <el-form-item label="协议">
            <el-tag size="small">{{ protocolLabel }}</el-tag>
          </el-form-item>
          <el-form-item label="编号/地址">
            <el-input :value="bindingText" disabled />
          </el-form-item>
        </el-form>
      </div>

      <div class="sec-card">
        <div class="sec-title"><span class="bar" />扩展信息</div>
        <el-form :model="form" label-width="100px" size="small">
          <el-form-item label="安装位置">
            <el-input v-model="form.address" placeholder="如 安徽省合肥市xx路与xx交口" />
          </el-form-item>
          <el-form-item label="经度">
            <el-input v-model="form.longitude" type="number" placeholder="如 117.227239" />
          </el-form-item>
          <el-form-item label="纬度">
            <el-input v-model="form.latitude" type="number" placeholder="如 31.820586" />
          </el-form-item>
          <el-form-item label="坐标系">
            <el-select v-model="form.geoCoordSys" clearable placeholder="请选择" style="width: 100%">
              <el-option v-for="it in dicts.coordinate_system" :key="it.value" :label="it.label" :value="it.value" />
            </el-select>
          </el-form-item>
          <el-form-item label="地图选点">
            <el-button size="mini" icon="el-icon-location-outline" @click="openMapPick">在地图上选点</el-button>
            <span class="hint">点选后按 WGS84 回填经纬度</span>
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="form.remark" />
          </el-form-item>
          <el-form-item label="标签">
            <el-input v-model="form.tags" placeholder="逗号分隔" />
          </el-form-item>
        </el-form>
      </div>

      <div class="sec-card">
        <div class="sec-title"><span class="bar" />通道概览</div>
        <el-table :data="channels" size="small" border empty-text="该设备暂未同步到通道">
          <el-table-column prop="name" label="通道名称" min-width="150" show-overflow-tooltip />
          <el-table-column label="通道类型" width="110">
            <template v-slot:default="{ row }">{{ channelTypeMap[row.channelType] || row.channelType || '—' }}</template>
          </el-table-column>
          <el-table-column prop="kind" label="种类" width="110" />
          <el-table-column prop="status" label="状态" width="80" />
          <el-table-column v-if="protocol === 'gb28181'" label="国标编号" min-width="140" show-overflow-tooltip>
            <template v-slot:default="{ row }">{{ row.gbCode || '—' }}</template>
          </el-table-column>
        </el-table>
        <p class="hint block">通道名称/类型/方位的编辑在设备列表「通道」页进行。</p>
      </div>
    </div>

    <div class="drawer-footer">
      <el-button size="small" @click="innerVisible = false">取消</el-button>
      <el-button type="primary" size="small" :loading="saving" @click="save">保存</el-button>
    </div>

    <map-picker :visible.sync="mapVisible" :center="mapCenter" @pick="onMapPick" />
  </el-drawer>
</template>

<script>
import { getDevice, updateDevice, listDeviceChannels } from '@/api/device'
import { getDictItems } from '@/utils/dict'
import MapPicker from '@/components/map/MapPicker.vue'

const KIND_LABELS = {
  video_sensor: '视频',
  audio_input: '音频输入',
  alarm_input: '报警输入',
  metadata_source: '元数据'
}

export default {
  name: 'DeviceEditDrawer',
  components: { MapPicker },
  props: {
    visible: { type: Boolean, default: false },
    deviceId: { type: [Number, String], default: null }
  },
  data() {
    return {
      loading: false,
      saving: false,
      protocol: '',
      bindingText: '',
      form: this.emptyForm(),
      channels: [],
      channelTypeMap: {},
      dicts: { device_type: [], manufacturer: [], coordinate_system: [] },
      mapVisible: false
    }
  },
  computed: {
    innerVisible: {
      get() { return this.visible },
      set(v) { this.$emit('update:visible', v) }
    },
    protocolLabel() {
      return { gb28181: 'GB28181', onvif: 'ONVIF', plugin: '插件' }[this.protocol] || '—'
    },
    mapCenter() {
      const lon = parseFloat(this.form.longitude)
      const lat = parseFloat(this.form.latitude)
      if (!isNaN(lon) && !isNaN(lat) && lon && lat) return [lon, lat]
      return null
    }
  },
  watch: {
    visible(v) {
      if (v && this.deviceId) {
        this.loadDicts()
        this.open()
      }
    }
  },
  methods: {
    emptyForm() {
      return {
        name: '', deviceType: '', storageKind: 'cloud', manufacturer: '', model: '', serialNumber: '', enabled: true,
        address: '', longitude: '', latitude: '', geoCoordSys: '', remark: '', tags: ''
      }
    },
    loadDicts() {
      getDictItems('device_type').then((items) => { this.dicts.device_type = items })
      getDictItems('manufacturer').then((items) => { this.dicts.manufacturer = items })
      getDictItems('coordinate_system').then((items) => { this.dicts.coordinate_system = items })
      getDictItems('channel_type').then((items) => {
        const map = {}
        items.forEach((it) => { map[it.value] = it.label })
        this.channelTypeMap = map
      })
    },
    open() {
      this.loading = true
      getDevice(this.deviceId)
        .then((data) => {
          const dev = (data && data.device) || {}
          const ext = (data && data.ext) || {}
          const b = (data && data.binding) || {}
          this.protocol = b.protocol || ''
          this.bindingText = b.protocol === 'gb28181'
            ? (dev.gbCode || b.externalId || '')
            : (b.endpoint || b.externalId || '')
          this.form = {
            name: dev.name || '',
            deviceType: dev.deviceType || '',
            storageKind: dev.storageKind || 'cloud',
            manufacturer: dev.manufacturer || '',
            model: dev.model || '',
            serialNumber: dev.serialNumber || '',
            enabled: dev.enabled !== false,
            address: ext.address || '',
            longitude: ext.longitude != null ? String(ext.longitude) : '',
            latitude: ext.latitude != null ? String(ext.latitude) : '',
            geoCoordSys: ext.geoCoordSys || '',
            remark: ext.remark || '',
            tags: ext.tags || ''
          }
          this.loadChannels()
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    loadChannels() {
      listDeviceChannels(this.deviceId, { page: 1, count: 100 })
        .then((data) => {
          const list = (data && data.list) || []
          this.channels = list.map((d) => {
            const c = d.channel || {}
            return {
              id: c.id,
              name: c.name,
              channelType: c.channelType,
              kind: KIND_LABELS[c.kind] || c.kind,
              status: c.status,
              gbCode: c.gbCode,
              externalKey: c.externalKey
            }
          })
        })
        .catch(() => {})
    },
    openMapPick() {
      this.mapVisible = true
    },
    onMapPick(lonlat) {
      this.form.longitude = lonlat[0].toFixed(6)
      this.form.latitude = lonlat[1].toFixed(6)
      this.form.geoCoordSys = 'WGS84'
    },
    num(v) {
      if (v === '' || v == null) return undefined
      const n = Number(v)
      return isNaN(n) ? undefined : n
    },
    save() {
      if (!(this.form.name || '').trim()) {
        this.$message.warning('设备名称不能为空')
        return
      }
      const f = this.form
      const patch = {
        name: f.name.trim(),
        deviceType: f.deviceType || '',
        storageKind: f.storageKind || 'cloud',
        manufacturer: f.manufacturer || '',
        model: f.model || '',
        serialNumber: f.serialNumber || '',
        enabled: !!f.enabled,
        address: f.address || '',
        geoCoordSys: f.geoCoordSys || '',
        remark: f.remark || '',
        tags: f.tags || ''
      }
      const lon = this.num(f.longitude)
      const lat = this.num(f.latitude)
      if (lon !== undefined) patch.longitude = lon
      if (lat !== undefined) patch.latitude = lat

      this.saving = true
      updateDevice(this.deviceId, patch)
        .then(() => {
          this.$message.success('已保存')
          this.innerVisible = false
          this.$emit('success')
        })
        .catch(() => {})
        .finally(() => { this.saving = false })
    },
    reset() {
      this.form = this.emptyForm()
      this.channels = []
      this.protocol = ''
      this.bindingText = ''
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.drawer-body {
  padding: $space4 $space5 80px;
  background: $pageBg;
  min-height: 100%;
}
.sec-card {
  background: $surface;
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  padding: $space4 $space4 $space1;
  margin-bottom: $space3;
}
.sec-title {
  display: flex;
  align-items: center;
  margin-bottom: $space3;
  font-size: $fontSizeBase;
  font-weight: 600;
  color: $textMain;
  .bar {
    width: 3px;
    height: 15px;
    background: $brandBlue;
    border-radius: 2px;
    margin-right: $space2;
  }
}
.hint {
  color: $textHint;
  font-size: $fontSizeXs;
  margin-left: $space2;
  &.block { display: block; margin: $space2 0 0; }
}
.drawer-footer {
  position: absolute;
  bottom: 0;
  left: 0;
  right: 0;
  padding: $space3 $space5;
  border-top: 1px solid $borderColor;
  text-align: right;
  background: $surface;
}
</style>
