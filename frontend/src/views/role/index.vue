<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="角色管理" />
      <el-form :inline="true" size="small" class="toolbar" @submit.native.prevent>
        <el-form-item>
          <el-button type="primary" icon="el-icon-plus" @click="openAdd">添加角色</el-button>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadList">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" border empty-text="暂无角色">
        <el-table-column label="角色名称" min-width="160">
          <template v-slot:default="{ row }">
            {{ row.name }}
            <el-tag v-if="row.builtin" size="mini" effect="plain" class="builtin-tag">系统</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="菜单权限" min-width="380">
          <template v-slot:default="{ row }">
            <template v-if="row.menus && row.menus.length === menuOptions.length">
              <el-tag size="mini" effect="plain">全部</el-tag>
            </template>
            <template v-else-if="row.menus && row.menus.length">
              <el-tag v-for="code in row.menus" :key="code" size="mini" effect="plain" class="menu-tag">
                {{ menuTitle(code) }}
              </el-tag>
            </template>
            <span v-else class="muted">无</span>
          </template>
        </el-table-column>
        <el-table-column prop="userCount" label="用户数" width="100" align="center" />
        <el-table-column label="操作" width="140" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="openEdit(row)">编辑</el-button>
            <el-tooltip v-if="row.builtin" content="内置管理员角色不可删除" placement="top">
              <el-button type="text" size="small" class="danger-text" disabled>删除</el-button>
            </el-tooltip>
            <el-button v-else type="text" size="small" class="danger-text" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog
      :title="form.id ? '编辑角色' : '添加角色'"
      :visible.sync="dialogVisible"
      width="480px"
      :close-on-click-modal="false"
      @closed="resetForm"
    >
      <el-form :model="form" label-width="90px" size="small" @submit.native.prevent>
        <el-form-item label="角色名称" required>
          <el-input v-model="form.name" maxlength="50" placeholder="请输入角色名称" />
        </el-form-item>
        <el-form-item label="菜单权限">
          <el-checkbox
            v-model="checkAll"
            :indeterminate="indeterminate"
            :disabled="form.builtin"
            @change="onCheckAll"
          >全选</el-checkbox>
          <el-checkbox-group v-model="form.codes" :disabled="form.builtin" class="menu-group" @change="onCodesChange">
            <el-checkbox v-for="m in menuOptions" :key="m.code" :label="m.code" class="menu-check">
              {{ m.title }}
            </el-checkbox>
          </el-checkbox-group>
          <div v-if="form.builtin" class="builtin-tip">内置管理员角色固定拥有全部菜单权限</div>
        </el-form-item>
      </el-form>
      <span slot="footer">
        <el-button size="small" @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" size="small" :loading="saving" @click="save">保存</el-button>
      </span>
    </el-dialog>
  </div>
</template>

<script>
import { listRoles, listRoleMenus, createRole, updateRole, deleteRole } from '@/api/role'

function emptyForm() {
  return { id: null, name: '', codes: [], builtin: false }
}

export default {
  name: 'RoleList',
  data() {
    return {
      loading: false,
      list: [],
      menuOptions: [],
      dialogVisible: false,
      saving: false,
      form: emptyForm(),
      checkAll: false,
      indeterminate: false
    }
  },
  mounted() {
    this.loadMenus()
    this.loadList()
  },
  methods: {
    loadMenus() {
      listRoleMenus()
        .then((d) => { this.menuOptions = (d && d.list) || [] })
        .catch(() => {})
    },
    loadList() {
      this.loading = true
      listRoles()
        .then((d) => { this.list = (d && d.list) || [] })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    menuTitle(code) {
      const hit = this.menuOptions.find((m) => m.code === code)
      return hit ? hit.title : code
    },
    openAdd() {
      this.form = emptyForm()
      this.onCodesChange([])
      this.dialogVisible = true
    },
    openEdit(row) {
      this.form = {
        id: row.id,
        name: row.name,
        codes: (row.menus || []).slice(),
        builtin: !!row.builtin
      }
      this.onCodesChange(this.form.codes)
      this.dialogVisible = true
    },
    resetForm() {
      this.form = emptyForm()
      this.checkAll = false
      this.indeterminate = false
    },
    onCheckAll(val) {
      this.form.codes = val ? this.menuOptions.map((m) => m.code) : []
      this.indeterminate = false
    },
    onCodesChange(val) {
      const total = this.menuOptions.length
      this.checkAll = total > 0 && val.length === total
      this.indeterminate = val.length > 0 && val.length < total
    },
    save() {
      const f = this.form
      if (!(f.name || '').trim()) { this.$message.warning('请填写角色名称'); return }
      this.saving = true
      const body = { name: f.name.trim(), codes: f.codes }
      const req = f.id ? updateRole(f.id, body) : createRole(body)
      req
        .then(() => {
          this.dialogVisible = false
          this.$message.success('已保存')
          this.loadList()
        })
        .catch(() => {})
        .finally(() => { this.saving = false })
    },
    remove(row) {
      this.$confirm(
        row.userCount > 0
          ? `角色「${row.name}」仍有 ${row.userCount} 个用户，需先调整用户角色。确定尝试删除？`
          : `确定删除角色「${row.name}」？`,
        '删除角色',
        { type: 'warning', confirmButtonText: '删除' }
      )
        .then(() => deleteRole(row.id))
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
.builtin-tag {
  margin-left: $space2;
}
.menu-tag {
  margin: 2px $space1 2px 0;
}
.muted {
  color: $textHint;
}
.menu-group {
  display: block;
  margin-top: $space2;
}
.menu-check {
  display: block;
  margin: $space1 0;
}
.builtin-tip {
  margin-top: $space1;
  color: $textHint;
  font-size: $fontSizeXs;
}
.danger-text {
  color: $brandRed;
}
</style>
