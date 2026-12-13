<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="用户列表" />
      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-input
            v-model="query"
            style="width: 200px"
            placeholder="用户名 / 昵称"
            prefix-icon="el-icon-search"
            clearable
            @keyup.enter.native="reload"
            @clear="reload"
          />
        </el-form-item>
        <el-form-item>
          <el-select v-model="roleId" style="width: 150px" clearable placeholder="全部角色" @change="reload">
            <el-option v-for="r in roles" :key="r.id" :label="r.name" :value="r.id" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-select v-model="status" style="width: 120px" clearable placeholder="全部状态" @change="reload">
            <el-option label="启用" value="enabled" />
            <el-option label="禁用" value="disabled" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="el-icon-search" :loading="loading" @click="reload">查询</el-button>
          <el-button icon="el-icon-plus" @click="openAdd">添加用户</el-button>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadList">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" border empty-text="暂无用户">
        <el-table-column prop="username" label="用户名" min-width="140" />
        <el-table-column label="昵称" min-width="140">
          <template v-slot:default="{ row }">{{ row.nickname || '—' }}</template>
        </el-table-column>
        <el-table-column label="角色" min-width="120">
          <template v-slot:default="{ row }">{{ row.roleName || '—' }}</template>
        </el-table-column>
        <el-table-column label="状态" width="100" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="mini" :type="row.enabled ? 'success' : 'info'" effect="plain">
              {{ row.enabled ? '启用' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="最后登录" width="170">
          <template v-slot:default="{ row }">{{ row.lastLogin || '—' }}</template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="openEdit(row)">编辑</el-button>
            <el-button type="text" size="small" @click="openPwd(row)">重置密码</el-button>
            <el-tooltip v-if="row.id === 1" content="内置管理员不可删除" placement="top">
              <el-button type="text" size="small" class="danger-text" disabled>删除</el-button>
            </el-tooltip>
            <el-button v-else type="text" size="small" class="danger-text" @click="remove(row)">删除</el-button>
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
      :title="form.id ? '编辑用户' : '添加用户'"
      :visible.sync="dialogVisible"
      width="480px"
      :close-on-click-modal="false"
      @closed="resetForm"
    >
      <el-form :model="form" label-width="90px" size="small" @submit.native.prevent>
        <el-form-item label="用户名" required>
          <el-input v-model="form.username" :disabled="!!form.id" maxlength="32" placeholder="3-32 位字母、数字或 . _ -" />
        </el-form-item>
        <el-form-item v-if="!form.id" label="初始密码" required>
          <el-input v-model="form.password" type="password" show-password placeholder="至少 6 位" />
        </el-form-item>
        <el-form-item label="昵称">
          <el-input v-model="form.nickname" maxlength="64" />
        </el-form-item>
        <el-form-item label="角色" required>
          <el-select v-model="form.roleId" style="width: 100%" placeholder="请选择角色">
            <el-option v-for="r in roles" :key="r.id" :label="r.name" :value="r.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" :disabled="form.id === 1" />
        </el-form-item>
      </el-form>
      <span slot="footer">
        <el-button size="small" @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" size="small" :loading="saving" @click="save">保存</el-button>
      </span>
    </el-dialog>

    <el-dialog title="重置密码" :visible.sync="pwdVisible" width="420px" :close-on-click-modal="false" @closed="resetPwdForm">
      <el-form :model="pwdForm" label-width="90px" size="small" @submit.native.prevent>
        <el-form-item label="用户">
          <span>{{ pwdForm.username }}</span>
        </el-form-item>
        <el-form-item label="新密码" required>
          <el-input v-model="pwdForm.password" type="password" show-password placeholder="至少 6 位" />
        </el-form-item>
        <el-form-item label="确认密码" required>
          <el-input v-model="pwdForm.confirm" type="password" show-password />
        </el-form-item>
      </el-form>
      <span slot="footer">
        <el-button size="small" @click="pwdVisible = false">取消</el-button>
        <el-button type="primary" size="small" :loading="pwdSaving" @click="savePwd">保存</el-button>
      </span>
    </el-dialog>
  </div>
</template>

<script>
import { listUsers, createUser, updateUser, resetUserPassword, deleteUser } from '@/api/user'
import { listRoles } from '@/api/role'

function emptyForm() {
  return { id: null, username: '', password: '', nickname: '', roleId: null, enabled: true }
}

export default {
  name: 'UserList',
  data() {
    return {
      loading: false,
      list: [],
      total: 0,
      page: 1,
      count: 15,
      query: '',
      roleId: '',
      status: '',
      roles: [],
      dialogVisible: false,
      saving: false,
      form: emptyForm(),
      pwdVisible: false,
      pwdSaving: false,
      pwdForm: { id: null, username: '', password: '', confirm: '' }
    }
  },
  mounted() {
    this.loadRoles()
    this.loadList()
  },
  methods: {
    loadRoles() {
      listRoles()
        .then((d) => { this.roles = (d && d.list) || [] })
        .catch(() => {})
    },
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
      listUsers({
        page: this.page,
        count: this.count,
        query: this.query || undefined,
        roleId: this.roleId || undefined,
        status: this.status || undefined
      })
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
        username: row.username,
        password: '',
        nickname: row.nickname || '',
        roleId: row.roleId,
        enabled: !!row.enabled
      }
      this.dialogVisible = true
    },
    resetForm() {
      this.form = emptyForm()
    },
    save() {
      const f = this.form
      if (!f.id) {
        if (!(f.username || '').trim()) { this.$message.warning('请填写用户名'); return }
        if (!f.password || f.password.length < 6) { this.$message.warning('初始密码至少 6 位'); return }
      }
      if (!f.roleId) { this.$message.warning('请选择角色'); return }
      this.saving = true
      const req = f.id
        ? updateUser(f.id, { nickname: f.nickname, roleId: f.roleId, enabled: f.enabled })
        : createUser({
          username: f.username.trim(),
          password: f.password,
          nickname: f.nickname,
          roleId: f.roleId,
          enabled: f.enabled
        })
      req
        .then(() => {
          this.dialogVisible = false
          this.$message.success('已保存')
          this.loadList()
          this.loadRoles()
        })
        .catch(() => {})
        .finally(() => { this.saving = false })
    },
    openPwd(row) {
      this.pwdForm = { id: row.id, username: row.username, password: '', confirm: '' }
      this.pwdVisible = true
    },
    resetPwdForm() {
      this.pwdForm = { id: null, username: '', password: '', confirm: '' }
    },
    savePwd() {
      const f = this.pwdForm
      if (!f.password || f.password.length < 6) { this.$message.warning('新密码至少 6 位'); return }
      if (f.password !== f.confirm) { this.$message.warning('两次输入的密码不一致'); return }
      this.pwdSaving = true
      resetUserPassword(f.id, f.password)
        .then(() => {
          this.pwdVisible = false
          this.$message.success('密码已重置')
        })
        .catch(() => {})
        .finally(() => { this.pwdSaving = false })
    },
    remove(row) {
      this.$confirm(`确定删除用户「${row.username}」？`, '删除用户', {
        type: 'warning',
        confirmButtonText: '删除'
      })
        .then(() => deleteUser(row.id))
        .then(() => {
          this.$message.success('已删除')
          this.loadList()
          this.loadRoles()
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
.danger-text {
  color: $brandRed;
}
</style>
