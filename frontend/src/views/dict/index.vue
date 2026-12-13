<template>
  <div class="app-container">
    <div class="app-card">
      <page-header title="数据字典" />
      <el-row :gutter="16">
        <el-col :span="6">
          <div class="pane-head">
            <span class="pane-title">字典类型</span>
            <el-button type="text" icon="el-icon-plus" @click="openTypeDialog()">新增</el-button>
          </div>
          <ul class="type-list" v-loading="typeLoading">
            <li
              v-for="t in types"
              :key="t.code"
              :class="{ active: t.code === selectedCode }"
              @click="selectType(t.code)"
            >
              <div class="type-main">
                <span class="type-name">{{ t.name }}</span>
                <span class="type-code">{{ t.code }}</span>
              </div>
              <span class="type-ops">
                <i class="el-icon-edit" @click.stop="openTypeDialog(t)" />
                <i v-if="!t.builtin" class="el-icon-delete" @click.stop="removeType(t)" />
              </span>
            </li>
          </ul>
        </el-col>

        <el-col :span="18">
          <div class="pane-head">
            <span class="pane-title">{{ currentType ? currentType.name : '字典项' }}</span>
            <el-button v-if="selectedCode" type="text" icon="el-icon-plus" @click="openItemDialog()">新增字典项</el-button>
          </div>
          <el-table v-loading="itemLoading" :data="items" size="small" border empty-text="请选择左侧类型">
            <el-table-column prop="value" label="值" min-width="140" />
            <el-table-column prop="label" label="显示名" min-width="140" />
            <el-table-column prop="sort" label="排序" width="80" align="center" />
            <el-table-column label="启用" width="80" align="center">
              <template v-slot:default="{ row }">
                <el-tag size="mini" :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="remark" label="备注" min-width="150" show-overflow-tooltip />
            <el-table-column label="操作" width="140" fixed="right">
              <template v-slot:default="{ row }">
                <el-button type="text" size="small" @click="openItemDialog(row)">编辑</el-button>
                <el-button v-if="!row.builtin" type="text" size="small" class="danger" @click="removeItem(row)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-col>
      </el-row>
    </div>

    <el-dialog :title="typeForm.id ? '编辑类型' : '新增类型'" :visible.sync="typeVisible" width="460px" append-to-body>
      <el-form :model="typeForm" label-width="80px" size="small">
        <el-form-item label="类型码" required>
          <el-input v-model="typeForm.code" :disabled="!!typeForm.id" placeholder="如 device_type" />
        </el-form-item>
        <el-form-item label="名称">
          <el-input v-model="typeForm.name" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input v-model.number="typeForm.sort" type="number" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="typeForm.remark" />
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button size="small" @click="typeVisible = false">取消</el-button>
        <el-button type="primary" size="small" @click="saveType">保存</el-button>
      </div>
    </el-dialog>

    <el-dialog :title="itemForm.id ? '编辑字典项' : '新增字典项'" :visible.sync="itemVisible" width="460px" append-to-body>
      <el-form :model="itemForm" label-width="80px" size="small">
        <el-form-item label="值" required>
          <el-input v-model="itemForm.value" :disabled="!!itemForm.id" placeholder="存库值" />
        </el-form-item>
        <el-form-item label="显示名">
          <el-input v-model="itemForm.label" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input v-model.number="itemForm.sort" type="number" />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="itemForm.enabled" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="itemForm.remark" />
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button size="small" @click="itemVisible = false">取消</el-button>
        <el-button type="primary" size="small" @click="saveItem">保存</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import {
  listDictTypes, createDictType, updateDictType, deleteDictType,
  listDictItems, createDictItem, updateDictItem, deleteDictItem
} from '@/api/dict'

export default {
  name: 'Dict',
  data() {
    return {
      types: [],
      selectedCode: '',
      items: [],
      typeLoading: false,
      itemLoading: false,
      typeVisible: false,
      itemVisible: false,
      typeForm: { id: null, code: '', name: '', sort: 0, remark: '' },
      itemForm: { id: null, value: '', label: '', sort: 0, enabled: true, remark: '' }
    }
  },
  computed: {
    currentType() {
      return this.types.find((t) => t.code === this.selectedCode) || null
    }
  },
  mounted() {
    this.loadTypes()
  },
  methods: {
    loadTypes() {
      this.typeLoading = true
      listDictTypes()
        .then((d) => {
          this.types = (d && d.list) || []
          if (!this.selectedCode && this.types.length) this.selectType(this.types[0].code)
        })
        .catch(() => {})
        .finally(() => { this.typeLoading = false })
    },
    selectType(code) {
      this.selectedCode = code
      this.loadItems()
    },
    loadItems() {
      if (!this.selectedCode) { this.items = []; return }
      this.itemLoading = true
      listDictItems(this.selectedCode, false)
        .then((d) => { this.items = (d && d.list) || [] })
        .catch(() => {})
        .finally(() => { this.itemLoading = false })
    },
    openTypeDialog(t) {
      this.typeForm = t
        ? { id: t.id, code: t.code, name: t.name, sort: t.sort, remark: t.remark }
        : { id: null, code: '', name: '', sort: 0, remark: '' }
      this.typeVisible = true
    },
    saveType() {
      if (!this.typeForm.code) { this.$message.warning('请输入类型码'); return }
      const req = this.typeForm.id
        ? updateDictType(this.typeForm.id, this.typeForm)
        : createDictType(this.typeForm)
      req.then(() => {
        this.$message.success('已保存')
        this.typeVisible = false
        this.loadTypes()
      }).catch(() => {})
    },
    removeType(t) {
      this.$confirm(`确定删除字典类型「${t.name}」及其所有项？`, '提示', { type: 'warning' })
        .then(() => deleteDictType(t.id))
        .then(() => { this.$message.success('已删除'); if (this.selectedCode === t.code) this.selectedCode = ''; this.loadTypes() })
        .catch(() => {})
    },
    openItemDialog(row) {
      this.itemForm = row
        ? { id: row.id, value: row.value, label: row.label, sort: row.sort, enabled: row.enabled, remark: row.remark }
        : { id: null, value: '', label: '', sort: 0, enabled: true, remark: '' }
      this.itemVisible = true
    },
    saveItem() {
      if (!this.itemForm.value) { this.$message.warning('请输入值'); return }
      const payload = { ...this.itemForm, typeCode: this.selectedCode }
      const req = this.itemForm.id
        ? updateDictItem(this.itemForm.id, payload)
        : createDictItem(payload)
      req.then(() => {
        this.$message.success('已保存')
        this.itemVisible = false
        this.loadItems()
      }).catch(() => {})
    },
    removeItem(row) {
      this.$confirm(`确定删除「${row.label}」？`, '提示', { type: 'warning' })
        .then(() => deleteDictItem(row.id))
        .then(() => { this.$message.success('已删除'); this.loadItems() })
        .catch(() => {})
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.pane-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: $space3;
}
.pane-title {
  font-weight: 600;
  color: $textMain;
}
.type-list {
  list-style: none;
  margin: 0;
  padding: 0;
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  overflow: hidden;
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 10px 12px;
    cursor: pointer;
    border-bottom: 1px solid $borderColor;
    &:last-child { border-bottom: none; }
    &:hover { background: $hoverBg; }
    &.active { background: $activeBg; }
  }
  .type-main { display: flex; flex-direction: column; }
  .type-name { color: $textMain; font-size: 13px; }
  .type-code { color: $textHint; font-size: 12px; }
  .type-ops i {
    color: $textHint;
    margin-left: $space2;
    &:hover { color: $brandBlue; }
  }
}
.danger { color: $brandRed; }
</style>
