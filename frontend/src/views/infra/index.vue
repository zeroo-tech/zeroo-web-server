<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="基础设施" />

      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-button icon="el-icon-refresh-right" @click="refreshAll">刷新全部</el-button>
        </el-form-item>
      </el-form>

      <el-alert
        v-if="restartRequired"
        type="warning"
        :closable="false"
        show-icon
        title="MySQL / Redis 配置已保存，重启服务后生效"
        class="restart-alert"
      />

      <!-- 总览：4 个依赖一眼看清状态与地址 -->
      <div class="overview">
        <div
          v-for="c in overview"
          :key="c.key"
          class="ov-card"
          :class="{ active: tab === c.key }"
          @click="tab = c.key"
        >
          <div class="ov-top">
            <span class="ov-name">{{ c.name }}</span>
            <span class="badge" :class="c.status.level">{{ c.status.text }}</span>
          </div>
          <div class="ov-desc" :title="c.desc">{{ c.desc || '—' }}</div>
        </div>
      </div>

      <el-tabs v-model="tab" class="infra-tabs">
        <!-- ===== MySQL ===== -->
        <el-tab-pane label="MySQL" name="mysql">
          <div class="status-banner" :class="myStatus.level">
            <div class="sb-main">
              <span class="badge" :class="myStatus.level">{{ myStatus.text }}</span>
              <span v-if="myDesc" class="sb-desc">{{ myDesc }}</span>
              <span v-if="myStatus.detail" class="sb-detail" :title="myStatus.detail">{{ myStatus.detail }}</span>
            </div>
            <el-button size="mini" icon="el-icon-refresh" :loading="dbLoading" @click="loadDatabase">刷新</el-button>
          </div>
          <el-form
            v-loading="dbLoading"
            :model="myForm"
            label-width="130px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <div class="group-title">连接</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="主机" required>
                  <el-input v-model="myForm.host" placeholder="如 127.0.0.1" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="端口" required>
                  <el-input-number v-model="myForm.port" :min="1" :max="65535" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="用户名" required>
                  <el-input v-model="myForm.user" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="密码">
                  <el-input v-model="myForm.password" type="password" show-password placeholder="留空则不修改" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="数据库" required>
                  <el-input v-model="myForm.database" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-form-item label-width="0" class="actions">
              <el-button type="primary" :loading="mySaving" @click="saveMySQL">保存</el-button>
              <el-button @click="loadDatabase">重置</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <!-- ===== Redis ===== -->
        <el-tab-pane label="Redis" name="redis">
          <div class="status-banner" :class="rdStatus.level">
            <div class="sb-main">
              <span class="badge" :class="rdStatus.level">{{ rdStatus.text }}</span>
              <span v-if="rdDesc" class="sb-desc">{{ rdDesc }}</span>
              <span v-if="rdStatus.detail" class="sb-detail" :title="rdStatus.detail">{{ rdStatus.detail }}</span>
            </div>
            <el-button size="mini" icon="el-icon-refresh" :loading="dbLoading" @click="loadDatabase">刷新</el-button>
          </div>
          <el-form
            v-loading="dbLoading"
            :model="rdForm"
            label-width="130px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <div class="group-title">连接</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="主机" required>
                  <el-input v-model="rdForm.host" placeholder="如 127.0.0.1" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="端口" required>
                  <el-input-number v-model="rdForm.port" :min="1" :max="65535" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="密码">
                  <el-input v-model="rdForm.password" type="password" show-password placeholder="留空则不修改" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-form-item label-width="0" class="actions">
              <el-button type="primary" :loading="rdSaving" @click="saveRedis">保存</el-button>
              <el-button @click="loadDatabase">重置</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <!-- ===== 对象存储 ===== -->
        <el-tab-pane label="对象存储" name="objectStore">
          <div class="status-banner" :class="osStatus.level">
            <div class="sb-main">
              <span class="badge" :class="osStatus.level">{{ osStatus.text }}</span>
              <span v-if="osStatus.desc" class="sb-desc">{{ osStatus.desc }}</span>
              <span v-if="osStatus.detail" class="sb-detail" :title="osStatus.detail">{{ osStatus.detail }}</span>
            </div>
            <div class="sb-actions">
              <el-button size="mini" icon="el-icon-connection" :loading="osChecking" @click="recheckOS">连通性检查</el-button>
            </div>
          </div>
          <el-form
            v-loading="osLoading"
            :model="osForm"
            label-width="130px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <div class="group-title">连接</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="启用">
                  <el-switch v-model="osForm.enabled" @change="refreshOSStatus" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="HTTPS">
                  <el-switch v-model="osForm.useSSL" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="Endpoint">
                  <el-input v-model="osForm.endpoint" placeholder="如 192.168.1.10:9000" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="存储桶 Bucket">
                  <el-input v-model="osForm.bucket" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="AccessKey">
                  <el-input v-model="osForm.accessKey" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="SecretKey">
                  <el-input v-model="osForm.secretKey" type="password" show-password placeholder="留空则不修改" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="公网前缀">
                  <el-input v-model="osForm.publicBase" placeholder="可选，用于拼接直链" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-form-item label-width="0" class="actions">
              <el-button type="primary" :loading="osSaving" @click="saveOS">保存</el-button>
              <el-button @click="loadOS">重置</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <!-- ===== MQTT ===== -->
        <el-tab-pane label="MQTT" name="mqtt">
          <div class="status-banner" :class="mqttStatus.level">
            <div class="sb-main">
              <span class="badge" :class="mqttStatus.level">{{ mqttStatus.text }}</span>
              <span v-if="mqttStatus.desc" class="sb-desc">{{ mqttStatus.desc }}</span>
              <span v-if="mqttStatus.detail" class="sb-detail" :title="mqttStatus.detail">{{ mqttStatus.detail }}</span>
            </div>
            <div class="sb-actions">
              <el-button size="mini" icon="el-icon-connection" :loading="mqttChecking" @click="recheckMQTT">连通性检查</el-button>
            </div>
          </div>
          <el-form
            v-loading="mqttLoading"
            :model="mqttForm"
            label-width="130px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <div class="group-title">连接</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="启用">
                  <el-switch v-model="mqttForm.enabled" @change="refreshMQTTStatus" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-form-item label="Broker 地址">
              <el-input v-model="mqttForm.broker" placeholder="tcp://192.168.1.10:1883 或 ssl://..." />
            </el-form-item>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="用户名">
                  <el-input v-model="mqttForm.username" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="密码">
                  <el-input v-model="mqttForm.password" type="password" show-password placeholder="留空则不修改" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="Topic 前缀">
                  <el-input v-model="mqttForm.topicPrefix" placeholder="zws/events" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-form-item label-width="0" class="actions">
              <el-button type="primary" :loading="mqttSaving" @click="saveMQTT">保存</el-button>
              <el-button @click="loadMQTT">重置</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>

<script>
import {
  getDatabaseOverview, saveMySQLConfig, saveRedisConfig,
  getObjectStoreConfig, saveObjectStoreConfig, checkObjectStore,
  getMQTTConfig, saveMQTTConfig, checkMQTT
} from '@/api/infra'

function emptyMySQL() {
  return {
    host: '', port: 3306, user: '', password: '', database: ''
  }
}

function emptyRedis() {
  return { host: '', port: 6379, password: '' }
}

function emptyOS() {
  return {
    enabled: false, endpoint: '', bucket: '',
    accessKey: '', secretKey: '', useSSL: false, publicBase: ''
  }
}

function emptyMQTT() {
  return {
    enabled: false, broker: '', username: '', password: '',
    topicPrefix: 'zws/events'
  }
}

function statusOf(st, offlineText) {
  if (st && st.online) return { level: 'online', text: '在线', desc: '', detail: '' }
  const err = ((st && st.error) || '').trim()
  if (!err) return { level: 'muted', text: offlineText, desc: '', detail: '' }
  if (err === '未配置' || err === '未初始化') return { level: 'muted', text: err, desc: '', detail: '' }
  if (err.indexOf('重启后生效') >= 0) {
    return { level: 'warning', text: '待重启生效', desc: '', detail: '配置已保存，待重启服务后生效' }
  }
  return { level: 'offline', text: offlineText, desc: '', detail: err }
}

export default {
  name: 'Infra',
  data() {
    return {
      tab: 'mysql',
      restartRequired: false,
      dbLoading: false,

      myForm: emptyMySQL(),
      mySaving: false,
      myStatus: { level: 'muted', text: '—', desc: '', detail: '' },

      rdForm: emptyRedis(),
      rdSaving: false,
      rdStatus: { level: 'muted', text: '—', desc: '', detail: '' },

      osLoading: false,
      osSaving: false,
      osChecking: false,
      osForm: emptyOS(),
      osStatus: { level: 'muted', text: '—', desc: '', detail: '' },

      mqttLoading: false,
      mqttSaving: false,
      mqttChecking: false,
      mqttForm: emptyMQTT(),
      mqttStatus: { level: 'muted', text: '—', desc: '', detail: '' }
    }
  },
  computed: {
    myDesc() {
      const f = this.myForm
      if (!f.host) return ''
      return `${f.host}:${f.port}${f.database ? ' · ' + f.database : ''}`
    },
    rdDesc() {
      const f = this.rdForm
      if (!f.host) return ''
      return `${f.host}:${f.port}`
    },
    osDesc() {
      const f = this.osForm
      if (!f.enabled) return '未启用'
      return f.endpoint || ''
    },
    mqttDesc() {
      const f = this.mqttForm
      if (!f.enabled) return '未启用'
      return f.broker || ''
    },
    overview() {
      return [
        { key: 'mysql', name: 'MySQL', status: this.myStatus, desc: this.myDesc },
        { key: 'redis', name: 'Redis', status: this.rdStatus, desc: this.rdDesc },
        { key: 'objectStore', name: '对象存储', status: this.osStatus, desc: this.osDesc },
        { key: 'mqtt', name: 'MQTT', status: this.mqttStatus, desc: this.mqttDesc }
      ]
    }
  },
  mounted() {
    this.refreshAll()
  },
  methods: {
    refreshAll() {
      this.loadDatabase()
      this.loadOS()
      this.loadMQTT()
    },
    loadDatabase() {
      this.dbLoading = true
      getDatabaseOverview()
        .then((d) => {
          const data = d || {}
          this.restartRequired = !!data.restartRequired
          const my = data.mysql || {}
          this.myForm = {
            host: my.host || '',
            port: my.port || 3306,
            user: my.user || '',
            password: '',
            database: my.database || ''
          }
          this.myStatus = statusOf(my.status, '离线')
          const rd = data.redis || {}
          this.rdForm = {
            host: rd.host || '',
            port: rd.port || 6379,
            password: ''
          }
          this.rdStatus = statusOf(rd.status, '离线')
        })
        .catch(() => {})
        .finally(() => { this.dbLoading = false })
    },
    saveMySQL() {
      const f = this.myForm
      if (!(f.host || '').trim()) { this.$message.warning('请填写主机'); return }
      if (!f.port) { this.$message.warning('请填写端口'); return }
      if (!(f.user || '').trim()) { this.$message.warning('请填写用户名'); return }
      if (!(f.database || '').trim()) { this.$message.warning('请填写数据库'); return }
      this.mySaving = true
      saveMySQLConfig(f)
        .then(() => {
          this.$message.success('已保存，重启服务后生效')
          this.loadDatabase()
        })
        .catch(() => {})
        .finally(() => { this.mySaving = false })
    },
    saveRedis() {
      const f = this.rdForm
      if (!(f.host || '').trim()) { this.$message.warning('请填写主机'); return }
      if (!f.port) { this.$message.warning('请填写端口'); return }
      this.rdSaving = true
      saveRedisConfig(f)
        .then(() => {
          this.$message.success('已保存，重启服务后生效')
          this.loadDatabase()
        })
        .catch(() => {})
        .finally(() => { this.rdSaving = false })
    },
    loadOS() {
      this.osLoading = true
      getObjectStoreConfig()
        .then((d) => {
          const c = d || {}
          this.osForm = {
            enabled: !!c.enabled,
            endpoint: c.endpoint || '',
            bucket: c.bucket || '',
            accessKey: c.accessKey || '',
            secretKey: '',
            useSSL: !!c.useSSL,
            publicBase: c.publicBase || ''
          }
          return this.refreshOSStatus()
        })
        .catch(() => {})
        .finally(() => { this.osLoading = false })
    },
    refreshOSStatus() {
      if (!this.osForm.enabled) {
        this.osStatus = { level: 'muted', text: '未启用', desc: this.osForm.endpoint, detail: '' }
        return Promise.resolve()
      }
      return checkObjectStore()
        .then((r) => {
          const v = r || {}
          this.osStatus = v.ok
            ? { level: 'online', text: '可达', desc: v.address, detail: '' }
            : { level: 'offline', text: '不可达', desc: this.osForm.endpoint, detail: v.error || '未知原因' }
        })
        .catch(() => {})
    },
    recheckOS() {
      this.osChecking = true
      this.refreshOSStatus().finally(() => { this.osChecking = false })
    },
    saveOS() {
      const f = this.osForm
      if (f.enabled) {
        if (!(f.endpoint || '').trim()) { this.$message.warning('请填写 Endpoint'); return }
        if (!(f.bucket || '').trim()) { this.$message.warning('请填写存储桶 Bucket'); return }
        if (!(f.accessKey || '').trim()) { this.$message.warning('请填写 AccessKey'); return }
      }
      this.osSaving = true
      saveObjectStoreConfig(f)
        .then(() => {
          this.$message.success('已保存')
          this.loadOS()
        })
        .catch(() => {})
        .finally(() => { this.osSaving = false })
    },
    loadMQTT() {
      this.mqttLoading = true
      getMQTTConfig()
        .then((d) => {
          const c = d || {}
          this.mqttForm = {
            enabled: !!c.enabled,
            broker: c.broker || '',
            username: c.username || '',
            password: '',
            topicPrefix: c.topicPrefix || 'zws/events'
          }
          return this.refreshMQTTStatus()
        })
        .catch(() => {})
        .finally(() => { this.mqttLoading = false })
    },
    refreshMQTTStatus() {
      if (!this.mqttForm.enabled) {
        this.mqttStatus = { level: 'muted', text: '未启用', desc: this.mqttForm.broker, detail: '' }
        return Promise.resolve()
      }
      return checkMQTT()
        .then((r) => {
          const v = r || {}
          this.mqttStatus = v.ok
            ? { level: 'online', text: '可达', desc: v.address, detail: '' }
            : { level: 'offline', text: '不可达', desc: this.mqttForm.broker, detail: v.error || '未知原因' }
        })
        .catch(() => {})
    },
    recheckMQTT() {
      this.mqttChecking = true
      this.refreshMQTTStatus().finally(() => { this.mqttChecking = false })
    },
    saveMQTT() {
      const f = this.mqttForm
      if (f.enabled && !(f.broker || '').trim()) { this.$message.warning('请填写 Broker 地址'); return }
      this.mqttSaving = true
      saveMQTTConfig(f)
        .then(() => {
          this.$message.success('已保存')
          this.loadMQTT()
        })
        .catch(() => {})
        .finally(() => { this.mqttSaving = false })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.restart-alert {
  margin-bottom: $space3;
}

// ---- 总览卡片 ----
.overview {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: $space3;
  margin-bottom: $space4;
}
.ov-card {
  padding: $space2 $space3;
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  background: $surface;
  cursor: pointer;
  transition: border-color 0.15s, box-shadow 0.15s;
  &:hover { border-color: $borderStrong; }
  &.active {
    border-color: $brandBlue;
    box-shadow: $shadowSm;
  }
  .ov-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: $space2;
    margin-bottom: $space1;
  }
  .ov-name { font-size: $fontSizeSm; font-weight: 600; color: $textMain; }
  .ov-desc {
    font-size: $fontSizeXs;
    color: $textHint;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
}

// ---- 状态徽标（总览卡片 / 状态横幅共用） ----
.badge {
  display: inline-flex;
  align-items: center;
  gap: $space1;
  flex: none;
  height: 20px;
  padding: 0 $space2;
  border-radius: 10px;
  font-size: $fontSizeXs;
  line-height: 20px;
  white-space: nowrap;
  &::before {
    content: '';
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: currentColor;
  }
  &.online { color: #1E8E3E; background: rgba(52, 168, 83, 0.12); }
  &.offline { color: #C5221F; background: rgba(234, 67, 53, 0.10); }
  &.warning { color: #B06000; background: rgba(251, 188, 4, 0.18); }
  &.muted { color: $textHint; background: $hoverBg; }
}

// ---- Tab 内状态横幅 ----
.status-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: $space3;
  padding: $space2 $space3;
  margin-bottom: $space4;
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  background: $pageBg;
  &.online { background: rgba(52, 168, 83, 0.06); border-color: rgba(52, 168, 83, 0.25); }
  &.offline { background: rgba(234, 67, 53, 0.05); border-color: rgba(234, 67, 53, 0.22); }
  &.warning { background: rgba(251, 188, 4, 0.10); border-color: rgba(251, 188, 4, 0.35); }
  .sb-main {
    display: flex;
    align-items: center;
    gap: $space2;
    flex: 1;
    min-width: 0;
  }
  .sb-desc {
    font-family: Consolas, Monaco, monospace;
    font-size: $fontSizeXs;
    color: $textSub;
    white-space: nowrap;
  }
  .sb-detail {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: $fontSizeXs;
    color: $textHint;
  }
  .sb-actions { flex: none; }
}

.infra-tabs {
  &::v-deep .el-tabs__header { margin-bottom: $space4; }
  &::v-deep .el-tabs__item { font-weight: 500; }
}
.config-form {
  max-width: 760px;
}
.group-title {
  margin: $space2 0 $space3;
  padding-bottom: $space1;
  border-bottom: 1px solid $borderColor;
  color: $textSub;
  font-size: $fontSizeXs;
  font-weight: 600;
}
.num-input {
  width: 100%;
}
.actions {
  margin-top: $space4;
}
</style>
