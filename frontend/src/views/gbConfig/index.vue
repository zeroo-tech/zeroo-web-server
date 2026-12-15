<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="国标配置" />
      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="配置保存后需重启服务生效。"
        class="tip"
      />
      <el-form v-loading="loading" :model="form" label-width="140px" size="small" style="max-width: 720px">
        <el-form-item label="本机对外 IP">
          <el-input v-model="form.ip" placeholder="如 192.168.1.10（设备可达的地址）" />
        </el-form-item>
        <el-form-item label="SIP 端口" required>
          <el-input-number v-model="form.port" :min="1" :max="65535" controls-position="right" style="width: 180px" />
        </el-form-item>
        <el-form-item label="国标域" required>
          <el-input v-model="form.domain" placeholder="如 3402000000" />
        </el-form-item>
        <el-form-item label="平台国标编号" required>
          <gb-code-builder v-model="form.deviceId" scene="platform" />
        </el-form-item>
        <el-form-item label="注册密码">
          <el-input v-model="form.password" type="password" show-password placeholder="留空则不修改" />
        </el-form-item>
        <el-form-item label="SIP 传输">
          <el-radio-group v-model="form.transport">
            <el-radio-button label="UDP">UDP</el-radio-button>
            <el-radio-button label="TCP">TCP</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="RTP 传输">
          <el-radio-group v-model="form.streamMode">
            <el-radio-button label="UDP">UDP</el-radio-button>
            <el-radio-button label="TCP">TCP</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="订阅告警">
          <el-switch v-model="form.alarm" />
        </el-form-item>
        <el-form-item label="预注册">
          <el-switch v-model="form.requirePreRegister" />
        </el-form-item>
        <el-form-item label="自动按区划挂载">
          <el-switch v-model="form.autoMountCatalog" />
          <span class="field-hint">管「通道归属」：设备上报目录时，用通道自带的区划码自动建区划节点并把通道挂上去；关闭则需在区划页手工挂载（即时生效，不用重启）</span>
        </el-form-item>
        <el-form-item label="目录带区划">
          <el-switch v-model="form.catalogWithRegion" />
          <span class="field-hint">管「对外目录」：开启后区划按 216 虚拟组织码成为目录节点（区划码补 8 位 + 平台行业/网络 + 000000），通道上级编号指向区划；关闭（默认）时区划只显示在「区划码」列，通道上级编号 = 平台编号</span>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="saving" @click="save">保存</el-button>
          <el-button @click="load">重置</el-button>
        </el-form-item>
      </el-form>
    </div>
  </div>
</template>

<script>
import { getGBConfig, saveGBConfig } from '@/api/gbConfig'
import GbCodeBuilder from '@/components/GbCodeBuilder.vue'

export default {
  name: 'GBConfig',
  components: { GbCodeBuilder },
  data() {
    return {
      loading: false,
      saving: false,
      form: {
        ip: '', port: 5060, domain: '', deviceId: '', password: '',
        transport: 'UDP', streamMode: 'UDP', alarm: false, requirePreRegister: true,
        autoMountCatalog: false, catalogWithRegion: false
      }
    }
  },
  mounted() {
    this.load()
  },
  methods: {
    load() {
      this.loading = true
      getGBConfig()
        .then((d) => {
          const c = d || {}
          this.form = {
            ip: c.ip || '',
            port: c.port || 5060,
            domain: c.domain || '',
            deviceId: c.deviceId || '',
            password: '',
            transport: c.transport || 'UDP',
            streamMode: c.streamMode || 'UDP',
            alarm: !!c.alarm,
            requirePreRegister: c.requirePreRegister !== false,
            autoMountCatalog: !!c.autoMountCatalog,
            catalogWithRegion: !!c.catalogWithRegion
          }
        })
        .finally(() => { this.loading = false })
    },
    save() {
      const deviceId = (this.form.deviceId || '').trim()
      if (!deviceId) {
        this.$message.warning('请填写平台国标编号')
        return
      }
      if (!/^\d{20}$/.test(deviceId)) {
        this.$message.warning('平台国标编号必须为 20 位数字')
        return
      }
      this.form.deviceId = deviceId
      this.saving = true
      saveGBConfig(this.form)
        .then(() => this.$message.success('已保存，重启服务后生效'))
        .finally(() => { this.saving = false })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.tip { margin-bottom: $space4; }
.field-hint { margin-left: $space2; color: $textHint; font-size: $fontSizeXs; }
</style>
