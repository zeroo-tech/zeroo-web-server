<template>
  <el-dialog
    :title="dialogTitle"
    :visible.sync="innerVisible"
    width="600px"
    top="8vh"
    :close-on-click-modal="false"
    append-to-body
    @close="reset"
  >
    <div class="steps">
      <span :class="{ on: step === 1 }">1. 选择协议</span>
      <span :class="{ on: step === 2 }">2. 填写参数</span>
    </div>

    <!-- 第 1 步：协议 + 基础信息 -->
    <div v-if="step === 1">
      <div class="mode-cards">
        <div class="mode-card" :class="{ selected: protocol === 'gb28181' }" @click="protocol = 'gb28181'">
          <i class="mode-ico el-icon-connection" />
          <h4>GB28181</h4>
          <p class="mode-desc">设备主动注册到本平台</p>
        </div>
        <div class="mode-card" :class="{ selected: protocol === 'onvif' }" @click="protocol = 'onvif'">
          <i class="mode-ico el-icon-link" />
          <h4>ONVIF</h4>
          <p class="mode-desc">平台主动连接设备</p>
        </div>
        <div v-if="pluginAccess" class="mode-card" :class="{ selected: protocol === 'plugin' }" @click="protocol = 'plugin'">
          <i class="mode-ico el-icon-connection" />
          <h4>插件</h4>
          <p class="mode-desc">经代理插件的私有协议接入</p>
        </div>
      </div>

      <el-form :model="form" label-width="90px" size="small" class="base-form">
        <el-form-item label="设备名称" required>
          <el-input v-model="form.name" maxlength="64" show-word-limit placeholder="平台内唯一名称" />
        </el-form-item>
        <el-form-item label="厂商">
          <el-select v-model="form.manufacturer" clearable placeholder="不限 / 未知" style="width: 100%">
            <el-option v-for="it in dicts.manufacturer" :key="it.value" :label="it.label" :value="it.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="设备类型">
          <el-select v-model="form.deviceType" clearable placeholder="不强制" style="width: 100%">
            <el-option v-for="it in dicts.device_type" :key="it.value" :label="it.label" :value="it.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="存储类型">
          <el-select v-model="form.storageKind" style="width: 100%">
            <el-option label="云端存储" value="cloud" />
            <el-option label="设备本地存储" value="device" />
          </el-select>
          <span class="hint">NVR 默认设备本地；加入云端录像后统一切换为云端</span>
        </el-form-item>
      </el-form>
    </div>

    <!-- 第 2 步：GB28181 -->
    <div v-else-if="protocol === 'gb28181'">
      <el-alert
        type="info"
        :closable="false"
        class="tip"
        :title="'设备名称：' + (form.name || '—') + '；设备编号须与摄像机 GB28181 编码一致。'"
      />
      <el-form :model="gb" label-width="100px" size="small">
        <el-form-item label="国标编号" required>
          <gb-code-builder v-model="gb.deviceId" scene="device" :platform-code="platformCode" />
        </el-form-item>
        <el-form-item label="注册密码">
          <el-input v-model="gb.password" type="password" show-password placeholder="可空则用平台默认" />
        </el-form-item>
        <el-form-item label="字符集">
          <el-select v-model="gb.charset" style="width: 100%">
            <el-option label="GB2312" value="GB2312" />
            <el-option label="UTF-8" value="UTF-8" />
          </el-select>
        </el-form-item>
        <el-form-item label="流媒体节点">
          <el-select v-model="gb.mediaServerId" style="width: 100%" disabled>
            <el-option label="自动负载最小（批次5接入）" value="auto" />
          </el-select>
        </el-form-item>
      </el-form>
    </div>

    <!-- 第 2 步：插件（私有协议，经代理插件接入） -->
    <div v-else-if="protocol === 'plugin'">
      <el-alert :closable="false" class="tip" type="info" :title="'设备名称：' + (form.name || '—')" />
      <el-form :model="pluginForm" label-width="100px" size="small">
        <el-form-item label="插件" required>
          <el-select v-model="pluginForm.pluginId" placeholder="选择在线插件" style="width: 100%" :loading="pluginsLoading">
            <el-option v-for="p in onlinePlugins" :key="p.pluginId" :label="(p.name || p.pluginId) + ' · ' + (p.vendor || '')" :value="p.pluginId" />
          </el-select>
          <span v-if="!pluginsLoading && !onlinePlugins.length" class="hint">暂无在线插件，请先到「插件管理」启用插件</span>
        </el-form-item>
        <el-form-item label="IP" required>
          <el-input v-model="pluginForm.ip" placeholder="192.168.1.100" />
        </el-form-item>
        <el-form-item label="端口">
          <el-input v-model.number="pluginForm.port" placeholder="SDK 服务端口，海康默认 8000" />
        </el-form-item>
        <el-form-item label="用户名">
          <el-input v-model="pluginForm.username" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="pluginForm.password" type="password" show-password />
        </el-form-item>
      </el-form>
    </div>

    <!-- 第 2 步：ONVIF -->
    <div v-else>
      <el-alert type="info" :closable="false" class="tip" :title="'设备名称：' + (form.name || '—')" />
      <el-form :model="onvif" label-width="90px" size="small">
        <el-form-item label="IP" required>
          <el-input v-model="onvif.ip" placeholder="192.168.1.100" />
        </el-form-item>
        <el-form-item label="端口" required>
          <el-input v-model.number="onvif.port" />
        </el-form-item>
        <el-form-item label="用户名">
          <el-input v-model="onvif.username" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="onvif.password" type="password" show-password />
        </el-form-item>
      </el-form>
    </div>

    <div slot="footer">
      <el-button v-if="step === 2" size="small" @click="step = 1">上一步</el-button>
      <el-button size="small" @click="innerVisible = false">取消</el-button>
      <el-button v-if="step === 1" type="primary" size="small" @click="goNext">下一步</el-button>
      <el-button v-else type="primary" size="small" :loading="submitting" @click="submit">确认添加</el-button>
    </div>
  </el-dialog>
</template>

<script>
import { createDevice } from '@/api/device'
import { listPlugins } from '@/api/agent'
import { getGBConfig } from '@/api/gbConfig'
import { getDictItems } from '@/utils/dict'
import GbCodeBuilder from '@/components/GbCodeBuilder.vue'

export default {
  name: 'AddDeviceWizard',
  components: { GbCodeBuilder },
  props: {
    visible: { type: Boolean, default: false }
  },
  data() {
    return {
      step: 1,
      protocol: 'gb28181',
      submitting: false,
      form: { name: '', manufacturer: '', deviceType: '', storageKind: 'cloud' },
      gb: { deviceId: '', password: '', charset: 'GB2312', mediaServerId: 'auto' },
      onvif: { ip: '', port: 80, username: 'admin', password: '' },
      pluginForm: { pluginId: '', ip: '', port: 8000, username: 'admin', password: '' },
      plugins: [],
      pluginsLoading: false,
      platformCode: '',
      dicts: { manufacturer: [], device_type: [] }
    }
  },
  computed: {
    innerVisible: {
      get() { return this.visible },
      set(v) { this.$emit('update:visible', v) }
    },
    dialogTitle() {
      if (this.step === 1) return '添加设备'
      const label = { gb28181: 'GB28181', onvif: 'ONVIF', plugin: '插件' }[this.protocol] || ''
      return '添加设备 · ' + label
    },
    pluginAccess() {
      return this.$store.getters.pluginAccess
    },
    onlinePlugins() {
      return this.plugins.filter((p) => p.online)
    }
  },
  mounted() {
    getDictItems('manufacturer').then((items) => { this.dicts.manufacturer = items })
    getDictItems('device_type').then((items) => { this.dicts.device_type = items })
    getGBConfig().then((c) => { this.platformCode = (c && c.deviceId) || '' }).catch(() => {})
    this.loadPlugins()
  },
  watch: {
    // 选择 NVR 时默认设备本地存储，其它类型默认云端（用户仍可改）。
    'form.deviceType'(v) {
      this.form.storageKind = v === 'nvr' ? 'device' : 'cloud'
    },
    // 每次打开弹窗重新拉取，避免组件早于登录能力位挂载或插件后启动导致列表为空。
    innerVisible(v) {
      if (v) this.loadPlugins()
    },
    protocol(v) {
      if (v === 'plugin') this.loadPlugins()
    },
    // 登录后能力位异步到达：挂载时若还没有插件权限，到达后补拉一次。
    pluginAccess(v) {
      if (v) this.loadPlugins()
    }
  },
  methods: {
    loadPlugins() {
      if (!this.pluginAccess || this.pluginsLoading) return
      this.pluginsLoading = true
      listPlugins('all')
        .then((data) => { this.plugins = (data && data.list) || [] })
        .catch(() => {})
        .finally(() => { this.pluginsLoading = false })
    },
    goNext() {
      if (!(this.form.name || '').trim()) {
        this.$message.warning('请填写设备名称')
        return
      }
      this.step = 2
    },
    submit() {
      if (this.protocol === 'gb28181') {
        const id = (this.gb.deviceId || '').trim()
        if (!id) {
          this.$message.warning('请填写国标编号')
          return
        }
        if (!/^\d{20}$/.test(id)) {
          this.$message.warning('国标编号必须为 20 位数字')
          return
        }
      }
      if (this.protocol === 'onvif' && !(this.onvif.ip || '').trim()) {
        this.$message.warning('请填写设备 IP')
        return
      }
      if (this.protocol === 'plugin') {
        if (!this.pluginForm.pluginId) { this.$message.warning('请选择插件'); return }
        if (!(this.pluginForm.ip || '').trim()) { this.$message.warning('请填写设备 IP'); return }
      }
      const payload = {
        protocol: this.protocol,
        name: (this.form.name || '').trim(),
        manufacturer: this.form.manufacturer || '',
        deviceType: this.form.deviceType || '',
        storageKind: this.form.storageKind || 'cloud'
      }
      if (this.protocol === 'gb28181') {
        payload.gb = {
          deviceId: (this.gb.deviceId || '').trim(),
          password: this.gb.password || '',
          charset: this.gb.charset || 'GB2312'
        }
      } else if (this.protocol === 'plugin') {
        const port = Number(this.pluginForm.port) || 8000
        const ip = (this.pluginForm.ip || '').trim()
        payload.plugin = {
          pluginId: this.pluginForm.pluginId,
          deviceUid: `${ip}:${port}`,
          params: {
            ip,
            port,
            username: this.pluginForm.username || '',
            password: this.pluginForm.password || ''
          }
        }
      } else {
        payload.onvif = {
          ip: (this.onvif.ip || '').trim(),
          port: Number(this.onvif.port) || 80,
          username: this.onvif.username || '',
          password: this.onvif.password || ''
        }
      }
      this.submitting = true
      createDevice(payload)
        .then(() => {
          this.$message.success('设备已添加')
          this.innerVisible = false
          this.$emit('success')
        })
        .catch(() => {})
        .finally(() => { this.submitting = false })
    },
    reset() {
      this.step = 1
      this.protocol = 'gb28181'
      this.submitting = false
      this.form = { name: '', manufacturer: '', deviceType: '', storageKind: 'cloud' }
      this.gb = { deviceId: '', password: '', charset: 'GB2312', mediaServerId: 'auto' }
      this.onvif = { ip: '', port: 80, username: 'admin', password: '' }
      this.pluginForm = { pluginId: '', ip: '', port: 8000, username: 'admin', password: '' }
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.steps {
  display: flex;
  gap: $space2;
  margin-bottom: $space3;
  font-size: $fontSizeXs;
  color: $textSub;
  span {
    padding: 4px 10px;
    border-radius: 999px;
    background: $hoverBg;
  }
  span.on {
    background: $activeBg;
    color: $brandBlue;
    font-weight: 600;
  }
}
.mode-cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: $space3;
  margin-bottom: $space3;
}
.mode-card {
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  padding: 14px 12px;
  cursor: pointer;
  text-align: center;
  background: $surface;
  transition: 0.15s;
  &:hover { border-color: $activeBg; background: $pageBg; }
  &.selected {
    border-color: $brandBlue;
    background: $activeBg;
    box-shadow: 0 0 0 1px $brandBlue inset;
  }
  .mode-ico {
    display: block;
    font-size: 20px;
    color: $textDisabled;
    margin-bottom: 6px;
  }
  &.selected .mode-ico { color: $brandBlue; }
  h4 { font-size: $fontSizeBase; margin: 0; color: $textSub; }
  &.selected h4 { color: $brandBlue; }
  .mode-desc { color: $textHint; font-size: $fontSizeXs; margin: 4px 0 0; }
}
.base-form { margin-top: $space3; }
.tip { margin-bottom: $space3; }
.hint { color: $textHint; font-size: $fontSizeXs; margin-left: $space2; }
</style>
