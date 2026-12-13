<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="接入鉴权" />
      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-button type="primary" icon="el-icon-plus" @click="openAdd">添加接入密钥</el-button>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadList">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" border empty-text="暂无接入密钥">
        <el-table-column prop="name" label="名称" min-width="160" show-overflow-tooltip />
        <el-table-column label="Token" min-width="200">
          <template v-slot:default="{ row }">
            <span class="token-mask">{{ row.token }}</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="mini" :type="row.enabled ? 'success' : 'info'" effect="plain">
              {{ row.enabled ? '启用' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="200" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.remark || '—' }}</template>
        </el-table-column>
        <el-table-column label="操作" width="240" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="toggle(row)">
              {{ row.enabled ? '停用' : '启用' }}
            </el-button>
            <el-button type="text" size="small" @click="reset(row)">重置</el-button>
            <el-button type="text" size="small" @click="openEdit(row)">编辑</el-button>
            <el-button type="text" size="small" class="danger-text" @click="remove(row)">删除</el-button>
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

    <el-dialog
      :title="form.id ? '编辑接入密钥' : '添加接入密钥'"
      :visible.sync="dialogVisible"
      width="480px"
      :close-on-click-modal="false"
      @closed="resetForm"
    >
      <el-form :model="form" label-width="90px" size="small" @submit.native.prevent>
        <el-form-item label="名称" required>
          <el-input v-model="form.name" maxlength="128" placeholder="如：南门摄像头供应商" />
        </el-form-item>
        <el-form-item v-if="!form.id" label="Token">
          <el-input v-model="form.token" maxlength="128" placeholder="留空自动生成 32 位随机串" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" maxlength="255" />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
      </el-form>
      <span slot="footer">
        <el-button size="small" @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" size="small" :loading="saving" @click="save">保存</el-button>
      </span>
    </el-dialog>

    <el-dialog title="Token（仅显示这一次）" :visible.sync="tokenVisible" width="500px" :close-on-click-modal="false">
      <p class="token-tip">请立即复制并妥善保管，关闭后无法再次查看原文。</p>
      <div class="token-box">{{ tokenText }}</div>
      <span slot="footer">
        <el-button size="small" @click="tokenVisible = false">关闭</el-button>
        <el-button type="primary" size="small" icon="el-icon-document-copy" @click="copyToken">复制</el-button>
      </span>
    </el-dialog>
  </div>
</template>

<script>
import {
  listAccessTokens, createAccessToken, updateAccessToken,
  setAccessTokenEnabled, resetAccessToken, deleteAccessToken
} from '@/api/accessToken'

function emptyForm() {
  return { id: null, name: '', token: '', remark: '', enabled: true }
}

export default {
  name: 'AccessToken',
  data() {
    return {
      loading: false,
      list: [],
      total: 0,
      page: 1,
      count: 15,
      dialogVisible: false,
      saving: false,
      form: emptyForm(),
      tokenVisible: false,
      tokenText: ''
    }
  },
  mounted() {
    this.loadList()
  },
  methods: {
    reload() {
      this.page = 1
      this.loadList()
    },
    onSizeChange(v) {
      this.count = v
      this.reload()
    },
    loadList() {
      this.loading = true
      listAccessTokens({ page: this.page, count: this.count })
        .then((d) => {
          this.list = (d && d.list) || []
          this.total = (d && d.total) || 0
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    openAdd() {
      this.form = emptyForm()
      this.dialogVisible = true
    },
    openEdit(row) {
      this.form = {
        id: row.id,
        name: row.name,
        token: '',
        remark: row.remark || '',
        enabled: !!row.enabled
      }
      this.dialogVisible = true
    },
    resetForm() {
      this.form = emptyForm()
    },
    save() {
      const f = this.form
      if (!(f.name || '').trim()) { this.$message.warning('请填写名称'); return }
      this.saving = true
      const req = f.id
        ? updateAccessToken(f.id, { name: f.name.trim(), remark: f.remark, enabled: f.enabled })
        : createAccessToken({ name: f.name.trim(), token: f.token, remark: f.remark, enabled: f.enabled })
      req
        .then((row) => {
          this.dialogVisible = false
          this.$message.success('已保存')
          if (!f.id && row && row.token) this.showToken(row.token)
          this.loadList()
        })
        .catch(() => {})
        .finally(() => { this.saving = false })
    },
    toggle(row) {
      const next = !row.enabled
      setAccessTokenEnabled(row.id, next)
        .then(() => {
          this.$message.success(next ? '已启用' : '已停用')
          this.loadList()
        })
        .catch(() => {})
    },
    reset(row) {
      this.$confirm(`重置后「${row.name}」的旧 Token 立即失效，确定？`, '重置 Token', {
        type: 'warning',
        confirmButtonText: '重置'
      })
        .then(() => resetAccessToken(row.id))
        .then((d) => {
          this.loadList()
          if (d && d.token) this.showToken(d.token)
        })
        .catch(() => {})
    },
    remove(row) {
      this.$confirm(`确定删除接入密钥「${row.name}」？携带该 Token 的请求将被拒绝。`, '删除接入密钥', {
        type: 'warning',
        confirmButtonText: '删除'
      })
        .then(() => deleteAccessToken(row.id))
        .then(() => {
          this.$message.success('已删除')
          this.loadList()
        })
        .catch(() => {})
    },
    showToken(token) {
      this.tokenText = token
      this.tokenVisible = true
    },
    copyToken() {
      const clipboard = navigator.clipboard
      if (!clipboard || !clipboard.writeText) {
        this.$message.warning('当前浏览器不支持自动复制，请手动选择复制')
        return
      }
      clipboard.writeText(this.tokenText)
        .then(() => this.$message.success('已复制'))
        .catch(() => this.$message.warning('复制失败，请手动选择复制'))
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
.token-mask {
  font-family: Consolas, Menlo, monospace;
  color: $textSub;
}
.token-tip {
  margin: 0 0 $space3;
  color: $textHint;
  font-size: $fontSizeXs;
}
.token-box {
  padding: $space3;
  border: 1px solid $borderColor;
  border-radius: $radiusSm;
  background: $pageBg;
  font-family: Consolas, Menlo, monospace;
  font-size: $fontSizeSm;
  color: $textMain;
  word-break: break-all;
  user-select: all;
}
.danger-text {
  color: $brandRed;
}
</style>
