<template>
  <div class="app-container">
    <div class="app-card">
      <page-header :title="headerTitle" back @back="back" />

      <div v-loading="loading">
        <div class="row">
          <label class="row-label">录制模式</label>
          <el-radio-group v-model="cfg.mode" size="small" class="opt-group">
            <el-radio :label="0">连续录制（全时段）</el-radio>
            <el-radio :label="1">按时段</el-radio>
          </el-radio-group>
        </div>
        <div class="row">
          <label class="row-label">录制格式</label>
          <el-radio-group v-model="cfg.recordFormat" size="small" class="opt-group">
            <el-radio :label="1">PS</el-radio>
            <el-radio :label="2">MP4</el-radio>
            <el-radio :label="3">fMP4</el-radio>
          </el-radio-group>
        </div>
        <div class="row">
          <label class="row-label">保留天数</label>
          <el-input-number v-model="cfg.retentionDays" :min="1" :max="3650" size="small" />
        </div>
        <div class="row">
          <label class="row-label">时区</label>
          <el-input v-model="cfg.timeZone" size="small" style="width: 200px" />
        </div>
      </div>

      <div v-show="cfg.mode === 1" class="schedule-block">
        <div class="sec-title">录像时段（多段重复选中会合并；跨零点自动拆分）</div>
        <ScheduleGrid :schedules="schedules" @change="onScheduleChange" />
      </div>

      <!-- 写操作统一放表单底部操作栏（见 docs §4.10），不放页头右上角 -->
      <div class="form-actions">
        <el-button type="primary" size="small" :loading="saving" @click="save">保存</el-button>
      </div>
    </div>
  </div>
</template>

<script>
import ScheduleGrid from '@/components/ScheduleGrid.vue'
import { getRecordPlanConfig, saveRecordPlanConfig } from '@/api/record'

export default {
  name: 'RecordPlanConfig',
  components: { ScheduleGrid },
  data() {
    return {
      deviceId: 0,
      deviceName: '',
      loading: false,
      saving: false,
      cfg: { mode: 0, timeZone: 'Asia/Shanghai', retentionDays: 7, recordFormat: 1 },
      schedules: []
    }
  },
  computed: {
    headerTitle() {
      return '录像计划配置' + (this.deviceName ? ' · ' + this.deviceName : '')
    }
  },
  mounted() {
    this.deviceId = +this.$route.params.deviceId
    this.deviceName = this.$route.query.name || ''
    this.load()
  },
  methods: {
    back() { this.$router.push('/recordPlan') },
    load() {
      this.loading = true
      getRecordPlanConfig(this.deviceId)
        .then((d) => {
          if (!d) return
          this.cfg = {
            mode: d.mode ? 1 : 0,
            timeZone: d.timeZone || 'Asia/Shanghai',
            retentionDays: d.retentionDays || 7,
            recordFormat: d.recordFormat || 1
          }
          this.schedules = d.schedules || []
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    onScheduleChange(list) { this.schedules = list },
    save() {
      this.saving = true
      const payload = {
        mode: this.cfg.mode,
        timeZone: this.cfg.timeZone,
        retentionDays: this.cfg.retentionDays,
        recordFormat: this.cfg.recordFormat,
        schedules: this.cfg.mode === 1 ? this.schedules : []
      }
      saveRecordPlanConfig(this.deviceId, payload)
        .then((d) => {
          this.$message.success((d && d.message) || '已保存')
          this.back()
        })
        .catch(() => {})
        .finally(() => { this.saving = false })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.row {
  display: flex;
  align-items: center;
  margin-bottom: $space3;
}
.row .row-label {
  width: 80px;
  flex: none;
  color: $textSub;
}
/* 两组单选的选项统一列宽：组内选项等宽、组间列起点一致，排布才整齐 */
.opt-group {
  display: flex;
  align-items: center;
}
.opt-group ::v-deep .el-radio {
  flex: 0 0 150px;
  margin-right: 0;
  white-space: nowrap;
}
.opt-group ::v-deep .el-radio__label { padding-left: 8px; }
.schedule-block {
  margin-top: $space2;
  padding-top: $space4;
  border-top: 1px solid $borderColor;
}
.sec-title {
  font-weight: 600;
  color: $textMain;
  margin-bottom: $space3;
}
</style>
