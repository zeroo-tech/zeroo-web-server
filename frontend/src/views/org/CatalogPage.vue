<template>
  <div class="app-container catalog-page">
    <page-header :title="title" />
    <div class="catalog-grid">
      <!-- 左：目录树 -->
      <div class="app-card tree-card">
        <div class="tree-head">
          <span class="tree-title">目录树</span>
          <el-button type="text" icon="el-icon-plus" @click="openCreate(null)">新建根节点</el-button>
        </div>
        <div class="tree-actions">
          <el-button class="act" size="mini" icon="el-icon-plus" :disabled="!current" @click="openCreate(current)">新建子节点</el-button>
          <el-button class="act" size="mini" icon="el-icon-edit" :disabled="!current" @click="openEdit(current)">编辑</el-button>
          <el-button class="act" size="mini" icon="el-icon-rank" :disabled="!current" @click="openMove">移动</el-button>
          <el-button class="act" size="mini" icon="el-icon-delete" type="danger" plain :disabled="!current" @click="removeCurrent">删除</el-button>
        </div>
        <div v-if="isRegion" class="tree-actions is-three">
          <el-button class="act" size="mini" plain icon="el-icon-magic-stick" @click="openBuild">一键建树</el-button>
          <el-button class="act" size="mini" plain icon="el-icon-s-operation" @click="openMapping">编码映射</el-button>
          <el-button class="act" size="mini" plain icon="el-icon-view" @click="openPreview">目录预览</el-button>
        </div>
        <div class="tree-body">
          <el-tree
            ref="tree"
            :key="treeKey"
            class="org-tree"
            node-key="id"
            lazy
            highlight-current
            :load="loadNode"
            :props="treeProps"
            :expand-on-click-node="false"
            @node-click="onNodeClick"
          >
            <span slot-scope="{ data }" class="tree-node">
              <span class="node-name">{{ data.name }}</span>
              <span class="node-code" :title="data.code">{{ data.code }}</span>
              <span v-if="data.deviceCount" class="node-count">{{ data.deviceCount }}</span>
            </span>
          </el-tree>
        </div>
      </div>

      <!-- 右：节点下设备 -->
      <div class="app-card content-card">
        <div class="content-head">
          <el-breadcrumb separator="/">
            <el-breadcrumb-item v-for="p in path" :key="p.id">{{ p.name }}</el-breadcrumb-item>
            <el-breadcrumb-item v-if="!current">未选择节点</el-breadcrumb-item>
          </el-breadcrumb>
          <div class="content-ops">
            <el-input
              v-model="query"
              style="width: 180px"
              placeholder="名称 / 国标编号"
              prefix-icon="el-icon-search"
              clearable
              @keyup.enter.native="reloadDevices"
              @clear="reloadDevices"
            />
            <el-select v-model="protocol" style="width: 110px" clearable placeholder="协议" @change="reloadDevices">
              <el-option label="GB28181" value="gb28181" />
              <el-option label="ONVIF" value="onvif" />
            </el-select>
            <el-select v-model="status" style="width: 100px" clearable placeholder="状态" @change="reloadDevices">
              <el-option label="在线" value="online" />
              <el-option label="离线" value="offline" />
            </el-select>
            <el-button type="primary" icon="el-icon-plus" :disabled="!current || isBusinessRoot" :title="isBusinessRoot ? '业务分组根节点（215）不能直接挂载设备，请在子节点（216 虚拟组织）下挂载' : ''" @click="openPicker">添加设备</el-button>
            <el-button type="danger" plain icon="el-icon-remove-outline" :disabled="!current || selection.length === 0" @click="unmountSelected">移除设备</el-button>
            <el-button icon="el-icon-refresh-right" circle @click="loadDevices" />
          </div>
        </div>

        <el-table
          v-loading="devLoading"
          :data="devices"
          size="small"
          border
          :empty-text="current ? '该节点暂无设备，点击右上角添加' : '请选择左侧节点'"
          @selection-change="onSelect"
        >
          <el-table-column type="selection" width="48" />
          <el-table-column prop="name" label="设备名称" min-width="160" show-overflow-tooltip />
          <el-table-column label="厂商" width="110">
            <template v-slot:default="{ row }">{{ manufacturerMap[row.manufacturer] || row.manufacturer || '—' }}</template>
          </el-table-column>
          <el-table-column label="协议" width="110">
            <template v-slot:default="{ row }">{{ protocolLabel(row.protocol) }}</template>
          </el-table-column>
          <el-table-column label="设备类型" width="120">
            <template v-slot:default="{ row }">{{ deviceTypeMap[row.deviceType] || row.deviceType || '—' }}</template>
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
        </el-table>

        <el-pagination
          style="margin-top: 12px; text-align: right"
          :current-page="page"
          :page-size="count"
          :page-sizes="[10, 15, 20, 50]"
          layout="total, sizes, prev, pager, next"
          :total="devTotal"
          @size-change="onSizeChange"
          @current-change="onPageChange"
        />
      </div>
    </div>

    <!-- 节点新增/编辑 -->
    <el-dialog :title="nodeDialog.title" :visible.sync="nodeDialog.visible" :width="isRegion || !useGroupBuilder ? '420px' : '700px'" append-to-body :destroy-on-close="true">
      <el-form :model="nodeDialog.form" label-width="90px" size="small">
        <!-- 区划：新建时按国标层级选下级编码，自动拼出 2/4/6 位区划码或 6+2 位基层单位码 -->
        <el-form-item v-if="isRegion && nodeDialog.mode === 'create' && regionCompose.mode !== 'manual'" :label="composeLabel">
          <el-select
            v-if="regionCompose.mode === 'unit'"
            v-model="regionCompose.pick"
            filterable
            placeholder="选择基层单位序号（已建显示名称）"
            style="width: 100%"
            @change="onUnitPick"
          >
            <el-option
              v-for="u in unitCodes"
              :key="u"
              :label="u + '　' + (regionCompose.unitUsed[u] ? regionCompose.unitUsed[u] : '未使用')"
              :value="u"
              :disabled="!!regionCompose.unitUsed[u]"
            />
          </el-select>
          <el-select
            v-else
            v-model="regionCompose.pick"
            filterable
            clearable
            placeholder="按编码升序，选择下级区划"
            style="width: 100%"
            @change="onCivilPick"
          >
            <el-option v-for="o in regionCompose.options" :key="o.code" :label="o.code + '　' + o.name" :value="o.code" />
          </el-select>
        </el-form-item>
        <el-form-item :label="isRegion ? '区划编码' : '国标节点编码'" :required="isRegion">
          <el-input v-if="isRegion || !useGroupBuilder" v-model="nodeDialog.form.code" maxlength="20" :placeholder="isRegion ? '由上方选择自动填入，或手动输入（2/4/6/8 位）' : '20 位国标节点码（历史内部码沿用）'" />
          <gb-code-builder
            v-else
            v-model="nodeDialog.form.code"
            :scene="nodeDialog.form.parentId ? 'virtual' : 'business'"
            :platform-code="platformCode"
            :allow-auto-seq="nodeDialog.mode === 'create'"
          />
        </el-form-item>
        <el-form-item label="名称" required>
          <el-input v-model="nodeDialog.form.name" maxlength="64" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="nodeDialog.form.sort" :min="0" :max="99999" controls-position="right" />
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button size="small" @click="nodeDialog.visible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="nodeDialog.saving" @click="submitNode">保存</el-button>
      </div>
    </el-dialog>

    <!-- 一键建树（仅区划） -->
    <el-dialog v-if="isRegion" title="按区划编码一键建树" :visible.sync="build.visible" width="460px" append-to-body @open="loadProvinces">
      <el-alert type="info" :closable="false" style="margin-bottom: 12px"
        title="选择到需要的层级后确认，系统会自动补齐上级区划节点（已存在的跳过）。" />
      <el-form label-width="90px" size="small">
        <el-form-item label="省/直辖市">
          <el-select v-model="build.prov" filterable placeholder="请选择" style="width: 100%" @change="onProvChange">
            <el-option v-for="p in build.provs" :key="p.code" :label="p.name" :value="p.code" />
          </el-select>
        </el-form-item>
        <el-form-item label="市/地区">
          <el-select v-model="build.city" filterable clearable placeholder="可选" style="width: 100%" @change="onCityChange">
            <el-option v-for="c in build.cities" :key="c.code" :label="c.name" :value="c.code" />
          </el-select>
        </el-form-item>
        <el-form-item label="区/县">
          <el-select v-model="build.dist" filterable clearable placeholder="可选" style="width: 100%">
            <el-option v-for="d in build.dists" :key="d.code" :label="d.name" :value="d.code" />
          </el-select>
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button size="small" @click="build.visible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="build.loading" @click="confirmBuild">确定建树</el-button>
      </div>
    </el-dialog>

    <!-- 区划编码映射（仅区划） -->
    <el-dialog v-if="isRegion" title="区划节点对外编码映射" :visible.sync="mapping.visible" width="640px" append-to-body @open="loadMappings">
      <el-alert type="info" :closable="false" style="margin-bottom: 12px"
        title="仅在平台配置开启「目录带区划」时生效：区划按 216 虚拟组织节点码派生进目录，此处可覆盖；对外国标码须为 20 位且类型编码（11-13 位）为 216。" />
      <el-form :inline="true" size="mini">
        <el-form-item label="区划编码">
          <el-input v-model="mapping.form.regionCode" placeholder="如 340203" style="width: 140px" />
        </el-form-item>
        <el-form-item label="对外国标码">
          <el-input v-model="mapping.form.gbCode" placeholder="20 位数字（类型 216）" maxlength="20" style="width: 220px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" size="mini" :loading="mapping.saving" @click="saveMapping">保存</el-button>
        </el-form-item>
      </el-form>
      <el-table v-loading="mapping.loading" :data="mapping.list" size="small" border height="320" empty-text="暂无映射">
        <el-table-column prop="code" label="区划编码" width="150" />
        <el-table-column prop="name" label="区划名称" min-width="150" show-overflow-tooltip />
        <el-table-column prop="gbCode" label="对外国标码" min-width="200" />
        <el-table-column label="操作" width="80" align="center">
          <template v-slot:default="{ row }">
            <el-button type="text" icon="el-icon-delete" style="color: #EA4335" @click="removeMapping(row)" />
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>

    <!-- 移动节点（选新上级；编码不随移动改变） -->
    <el-dialog title="移动节点" :visible.sync="move.visible" width="440px" append-to-body>
      <el-alert type="info" :closable="false" style="margin-bottom: 12px"
        title="选择新的上级节点。编码即身份，移动后不会自动改变；不能移到自身或下级。" />
      <div class="move-root">
        <el-button size="mini" :type="move.picked && move.parentId === null ? 'primary' : ''" @click="pickRoot">
          移到根级
        </el-button>
      </div>
      <div class="move-tree">
        <el-tree
          :key="move.treeKey"
          lazy
          node-key="id"
          highlight-current
          :load="loadMoveNode"
          :props="moveProps"
          :expand-on-click-node="false"
          @node-click="onMovePick"
        >
          <span slot-scope="{ data }" class="tree-node">
            <span class="node-name">{{ data.name }}</span>
            <span class="node-code">{{ data.code }}</span>
          </span>
        </el-tree>
      </div>
      <div slot="footer">
        <el-button size="small" @click="move.visible = false">取消</el-button>
        <el-button size="small" type="primary" :disabled="!move.picked" :loading="move.saving" @click="submitMove">确定移动</el-button>
      </div>
    </el-dialog>

    <!-- 国标目录预览（仅区划） -->
    <el-dialog v-if="isRegion" title="国标目录预览" :visible.sync="preview.visible" width="860px" append-to-body @open="loadPreview">
      <el-alert type="info" :closable="false" style="margin-bottom: 12px"
        title="按国标目录结构展示：业务分组用 20 位 215/216 节点码；区划为挂载组织，默认不作为目录节点，只展示原始区划码（开启「目录带区划」后区划按 216 节点码派生）；区划下挂载的通道携带区划码作为 CivilCode。" />
      <el-table v-loading="preview.loading" :data="preview.list" size="small" border height="420" empty-text="暂无目录数据">
        <el-table-column label="类型" width="90" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="mini" effect="plain" :type="previewTypeTag(row.itemType)">{{ previewTypeLabel(row.itemType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="name" label="名称" min-width="150" show-overflow-tooltip />
        <el-table-column label="国标编号" min-width="190" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.deviceId || '—' }}</template>
        </el-table-column>
        <el-table-column label="上级编号" min-width="190" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.parentId || '—' }}</template>
        </el-table-column>
        <el-table-column label="区划码" width="110">
          <template v-slot:default="{ row }">{{ row.civilCode || '—' }}</template>
        </el-table-column>
        <el-table-column label="业务分组根" width="190" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.businessGroup || '—' }}</template>
        </el-table-column>
      </el-table>
    </el-dialog>

    <device-select-dialog :visible.sync="picker.visible" :exclude-ids="mountedIds" @confirm="onPicked" />
  </div>
</template>

<script>
import {
  listChildren, createNode, updateNode, deleteNode, moveNode,
  listNodeDevices, mountDevices, unmountDevices,
  buildFromCivilCode, civilChildren, listMappings, upsertMapping, deleteMapping,
  previewCatalog
} from '@/api/catalog'
import { getDictMap } from '@/utils/dict'
import { getGBConfig } from '@/api/gbConfig'
import DeviceSelectDialog from '@/components/DeviceSelectDialog.vue'
import GbCodeBuilder from '@/components/GbCodeBuilder.vue'

export default {
  name: 'CatalogPage',
  components: { DeviceSelectDialog, GbCodeBuilder },
  props: {
    kind: { type: String, default: 'region' } // region | group
  },
  data() {
    return {
      treeKey: 0,
      treeProps: { label: 'name', isLeaf: (data) => !data.hasChildren },
      current: null,
      nodeMap: {},
      path: [],
      devices: [],
      devTotal: 0,
      page: 1,
      count: 15,
      query: '',
      protocol: '',
      status: '',
      selection: [],
      mountedIds: [],
      devLoading: false,
      manufacturerMap: {},
      deviceTypeMap: {},
      nodeDialog: { visible: false, title: '', saving: false, mode: 'create', form: { code: '', name: '', sort: 0, parentId: null } },
      regionCompose: { mode: 'manual', pick: '', parentCode: '', options: [], unitUsed: {} },
      unitCodes: Array.from({ length: 99 }, (_, i) => String(i + 1).padStart(2, '0')),
      build: { visible: false, loading: false, prov: '', city: '', dist: '', provs: [], cities: [], dists: [] },
      mapping: { visible: false, loading: false, saving: false, list: [], form: { regionCode: '', gbCode: '' } },
      move: { visible: false, saving: false, treeKey: 0, picked: false, parentId: null },
      preview: { visible: false, loading: false, list: [] },
      picker: { visible: false },
      platformCode: ''
    }
  },
  computed: {
    isRegion() { return this.kind === 'region' },
    title() { return this.isRegion ? '行政区划' : '业务分组' },
    // 分组节点编码是否用国标编码生成器：新建一律用；编辑仅标准 20 位码用（历史内部码沿用输入框）。
    useGroupBuilder() {
      if (this.isRegion) return false
      if (this.nodeDialog.mode === 'create') return true
      return /^\d{20}$/.test(this.nodeDialog.form.code || '')
    },
    // 业务分组根节点（215）不能直接挂设备（R13）。
    isBusinessRoot() {
      if (this.kind !== 'group' || !this.current) return false
      const code = String(this.current.code || '')
      return /^\d{20}$/.test(code) && code.slice(10, 13) === '215'
    },
    composeLabel() {
      return { province: '省级区划', city: '市级区划', district: '区/县', unit: '基层单位' }[this.regionCompose.mode] || ''
    },
    // 移动树：当前节点不可选（后端另防环）。
    moveProps() {
      const curID = this.current ? this.current.id : null
      return { label: 'name', isLeaf: (data) => !data.hasChildren, disabled: (data) => data.id === curID }
    }
  },
  mounted() {
    getDictMap('manufacturer').then((m) => { this.manufacturerMap = m || {} })
    getDictMap('device_type').then((m) => { this.deviceTypeMap = m || {} })
    getGBConfig().then((c) => { this.platformCode = (c && c.deviceId) || '' }).catch(() => {})
  },
  methods: {
    protocolLabel(p) {
      return { gb28181: 'GB28181', onvif: 'ONVIF', plugin: '插件' }[p] || '—'
    },
    formatMs(ms) {
      if (!ms) return '—'
      const d = new Date(ms)
      const p = (n) => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    },
    // ---- 树 ----
    loadNode(node, resolve) {
      const parentId = node.level === 0 ? undefined : node.data.id
      listChildren(this.kind, { parentId })
        .then((data) => {
          const list = (data && data.list) || []
          list.forEach((n) => { this.$set(this.nodeMap, n.id, { id: n.id, name: n.name, code: n.code, parentId: n.parentId, deviceCount: n.deviceCount }) })
          resolve(list)
        })
        .catch(() => resolve([]))
    },
    onNodeClick(data, node) {
      // 有下级且未展开时，点击节点即展开（只展开不折叠，避免查看设备时把子级收起）。
      if (node && !node.isLeaf && !node.expanded) {
        node.expand()
      }
      this.current = data
      this.path = this.buildPath(data)
      this.page = 1
      this.loadDevices()
    },
    buildPath(node) {
      const path = []
      let cur = node
      let guard = 0
      while (cur && guard < 100) {
        path.unshift({ id: cur.id, name: cur.name })
        cur = cur.parentId != null ? this.nodeMap[cur.parentId] : null
        guard++
      }
      return path
    },
    reloadTree() {
      this.treeKey++
      this.current = null
      this.path = []
      this.devices = []
      this.devTotal = 0
    },
    // ---- 节点增删改 ----
    openCreate(parent) {
      this.nodeDialog = {
        visible: true,
        title: parent ? `新建${parent.name}的下级节点` : `新建${this.title}根节点`,
        saving: false,
        mode: 'create',
        form: { code: '', name: '', sort: 0, parentId: parent ? parent.id : null }
      }
      this.setupRegionCompose(parent)
    },
    // 按上级编码长度决定「下一步选哪一级」：根→省、2位→市、4位→区县、6位→基层单位。
    setupRegionCompose(parent) {
      this.regionCompose = { mode: 'manual', pick: '', parentCode: '', options: [], unitUsed: {} }
      if (!this.isRegion) return
      const pcode = (parent && parent.code ? String(parent.code) : '').trim()
      let mode = 'manual'
      if (!parent) {
        mode = 'province'
      } else if (pcode.length === 2) {
        mode = 'city'
      } else if (pcode.length === 4) {
        mode = 'district'
      } else if (pcode.length === 6) {
        mode = 'unit'
      }
      this.regionCompose.mode = mode
      this.regionCompose.parentCode = pcode
      if (mode === 'province' || mode === 'city' || mode === 'district') {
        this.loadCivilOptions(parent ? pcode : '')
      } else if (mode === 'unit' && parent) {
        this.loadUnitUsed(parent.id, pcode)
      }
    },
    // 拉取该上级下已建的基层单位，序号→名称（已用序号置灰，未用显示未使用）。
    loadUnitUsed(parentId, parentCode) {
      listChildren('region', { parentId })
        .then((data) => {
          const used = {}
          ;((data && data.list) || []).forEach((n) => {
            const code = String(n.code || '')
            if (parentCode && code.length === parentCode.length + 2 && code.startsWith(parentCode)) {
              used[code.slice(-2)] = n.name
            }
          })
          this.regionCompose.unitUsed = used
        })
        .catch(() => { this.regionCompose.unitUsed = {} })
    },
    loadCivilOptions(parentCode) {
      civilChildren(parentCode)
        .then((data) => { this.regionCompose.options = (data && data.list) || [] })
        .catch(() => { this.regionCompose.options = [] })
    },
    // 选中上级区划：编码=该区划码，名称自动带出（可改）。
    onCivilPick(code) {
      const item = (this.regionCompose.options || []).find((o) => o.code === code)
      if (code) this.nodeDialog.form.code = code
      if (item && item.name) this.nodeDialog.form.name = item.name
    },
    // 选中基层单位 2 位序号：编码=上级 6 位区划码 + 序号（如 34020301），名称需自行填写。
    onUnitPick(unit) {
      if (unit) this.nodeDialog.form.code = (this.regionCompose.parentCode || '') + unit
    },
    openEdit(node) {
      if (!node) return
      this.nodeDialog = {
        visible: true,
        title: '编辑节点',
        saving: false,
        mode: 'edit',
        form: { code: node.code, name: node.name, sort: node.sort || 0, parentId: node.parentId, id: node.id }
      }
    },
    submitNode() {
      const f = this.nodeDialog.form
      const code = (f.code || '').trim()
      if (!(f.name || '').trim()) { this.$message.warning('请输入名称'); return }
      if (this.isRegion) {
        if (!code) { this.$message.warning('请输入区划编码'); return }
      } else if (code && !/^\d{20}$/.test(code)) {
        this.$message.warning('国标节点编码必须为 20 位数字（留空自动生成）'); return
      }
      this.nodeDialog.saving = true
      const payload = { parentId: f.parentId, code, name: f.name.trim(), sort: Number(f.sort) || 0 }
      const req = this.nodeDialog.mode === 'create'
        ? createNode(this.kind, payload)
        : updateNode(this.kind, f.id, payload)
      req.then(() => {
        this.$message.success('已保存')
        this.nodeDialog.visible = false
        this.reloadTree()
      }).catch(() => {}).finally(() => { this.nodeDialog.saving = false })
    },
    removeCurrent() {
      if (!this.current) return
      this.$confirm(
        `确定删除「${this.current.name}」？其下级节点会一并删除；仅解除设备挂载，不会删除设备本身。`,
        '删除节点',
        { type: 'warning', confirmButtonText: '删除' }
      ).then(() => deleteNode(this.kind, this.current.id))
        .then(() => { this.$message.success('已删除'); this.reloadTree() })
        .catch(() => {})
    },
    // ---- 移动节点 ----
    openMove() {
      if (!this.current) return
      this.move = { visible: true, saving: false, treeKey: Date.now(), picked: false, parentId: null }
    },
    loadMoveNode(node, resolve) {
      const parentId = node.level === 0 ? undefined : node.data.id
      listChildren(this.kind, { parentId })
        .then((data) => {
          const curID = this.current ? this.current.id : null
          const list = ((data && data.list) || []).filter((n) => n.id !== curID)
          resolve(list)
        })
        .catch(() => resolve([]))
    },
    onMovePick(data) {
      if (this.current && data.id === this.current.id) return
      this.move.parentId = data.id
      this.move.picked = true
    },
    pickRoot() {
      this.move.parentId = null
      this.move.picked = true
    },
    submitMove() {
      if (!this.current || !this.move.picked) return
      this.move.saving = true
      moveNode(this.kind, this.current.id, this.move.parentId)
        .then(() => {
          this.$message.success('已移动')
          this.move.visible = false
          this.reloadTree()
        })
        .catch(() => {}).finally(() => { this.move.saving = false })
    },
    // ---- 国标目录预览 ----
    openPreview() {
      this.preview.visible = true
    },
    loadPreview() {
      this.preview.loading = true
      previewCatalog()
        .then((data) => { this.preview.list = (data && data.list) || [] })
        .catch(() => {})
        .finally(() => { this.preview.loading = false })
    },
    previewTypeLabel(t) {
      return { region: '区划', group: '分组', channel: '通道' }[t] || t
    },
    previewTypeTag(t) {
      return { region: '', group: 'success', channel: 'warning' }[t] || ''
    },
    // ---- 设备挂载 ----
    reloadDevices() {
      this.page = 1
      this.loadDevices()
    },
    onSizeChange(val) { this.count = val; this.reloadDevices() },
    onPageChange(val) { this.page = val; this.loadDevices() },
    onSelect(rows) { this.selection = rows },
    loadDevices() {
      if (!this.current) { this.devices = []; this.devTotal = 0; this.selection = []; return }
      this.devLoading = true
      listNodeDevices(this.kind, this.current.id, {
        page: this.page,
        count: this.count,
        query: this.query || undefined,
        protocol: this.protocol || undefined,
        status: this.status || undefined
      })
        .then((data) => {
          this.devices = (data && data.list) || []
          this.devTotal = (data && data.total) || 0
          this.selection = []
        })
        .catch(() => {})
        .finally(() => { this.devLoading = false })
    },
    openPicker() {
      if (!this.current) return
      if (this.isBusinessRoot) {
        this.$message.warning('业务分组根节点（215）不能直接挂载设备，请在其下的虚拟组织（216）节点挂载')
        return
      }
      // 取该节点已挂载设备 id 用于禁用勾选（最多 200）。
      listNodeDevices(this.kind, this.current.id, { page: 1, count: 200 })
        .then((data) => { this.mountedIds = ((data && data.list) || []).map((d) => d.id) })
        .catch(() => { this.mountedIds = [] })
        .finally(() => { this.picker.visible = true })
    },
    onPicked(rows) {
      if (!this.current || !rows || rows.length === 0) return
      const ids = rows.map((r) => r.id)
      mountDevices(this.kind, this.current.id, ids)
        .then(() => {
          this.$message.success(`已挂载 ${ids.length} 台设备`)
          if (this.current) this.current.deviceCount = (this.current.deviceCount || 0) + ids.length
          this.loadDevices()
        })
        .catch(() => {})
    },
    unmountSelected() {
      if (!this.current || this.selection.length === 0) return
      const ids = this.selection.map((r) => r.id)
      const names = this.selection.map((r) => r.name).join('、')
      this.$confirm(`确定将 ${names} 从「${this.current.name}」移除？仅解除挂载，不会删除设备。`, '移除设备', { type: 'warning' })
        .then(() => unmountDevices(this.kind, this.current.id, ids))
        .then(() => {
          this.$message.success('已移除')
          if (this.current) this.current.deviceCount = Math.max(0, (this.current.deviceCount || 0) - ids.length)
          this.loadDevices()
        })
        .catch(() => {})
    },
    // ---- 一键建树（区划） ----
    openBuild() {
      this.build.prov = ''
      this.build.city = ''
      this.build.dist = ''
      this.build.cities = []
      this.build.dists = []
      this.build.visible = true
    },
    loadProvinces() {
      civilChildren('').then((data) => { this.build.provs = (data && data.list) || [] }).catch(() => {})
    },
    onProvChange(code) {
      this.build.city = ''
      this.build.dist = ''
      this.build.dists = []
      civilChildren(code).then((data) => { this.build.cities = (data && data.list) || [] }).catch(() => {})
    },
    onCityChange(code) {
      this.build.dist = ''
      civilChildren(code).then((data) => { this.build.dists = (data && data.list) || [] }).catch(() => {})
    },
    confirmBuild() {
      const code = this.build.dist || this.build.city || this.build.prov
      if (!code) { this.$message.warning('请至少选择省级'); return }
      this.build.loading = true
      buildFromCivilCode(code)
        .then((data) => {
          const created = (data && data.created) || 0
          this.$message.success(created > 0 ? `已创建 ${created} 个区划节点` : '区划节点已存在')
          this.build.visible = false
          this.reloadTree()
        })
        .catch(() => {}).finally(() => { this.build.loading = false })
    },
    // ---- 编码映射（区划） ----
    openMapping() { this.mapping.visible = true },
    loadMappings() {
      this.mapping.loading = true
      listMappings()
        .then((data) => { this.mapping.list = (data && data.list) || [] })
        .catch(() => {})
        .finally(() => { this.mapping.loading = false })
    },
    saveMapping() {
      const f = this.mapping.form
      if (!(f.regionCode || '').trim() || !(f.gbCode || '').trim()) { this.$message.warning('请填写区划编码与对外国标码'); return }
      this.mapping.saving = true
      upsertMapping({ regionCode: f.regionCode.trim(), gbCode: f.gbCode.trim() })
        .then(() => {
          this.$message.success('已保存')
          this.mapping.form = { regionCode: '', gbCode: '' }
          this.loadMappings()
        })
        .catch(() => {}).finally(() => { this.mapping.saving = false })
    },
    removeMapping(row) {
      this.$confirm(`确定删除区划「${row.name || row.code}」的对外编码映射？`, '删除映射', { type: 'warning' })
        .then(() => deleteMapping(row.regionId))
        .then(() => { this.$message.success('已删除'); this.loadMappings() })
        .catch(() => {})
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.catalog-page {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 160px);
}
.catalog-grid {
  display: grid;
  grid-template-columns: 340px 1fr;
  gap: $space3;
  flex: 1;
  min-height: 0;
}
.tree-card {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: $space3;
}
.tree-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: $space2;
  .tree-title { font-weight: 600; color: $textMain; }
}
.tree-actions {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: $space2;
  margin-bottom: $space2;
  &.is-three {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .act {
    width: 100%;
    margin-left: 0 !important;
    padding-left: 0;
    padding-right: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}
.tree-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  border-top: 1px solid $borderColor;
  padding-top: $space2;
}
.tree-node {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  .node-name { flex: 1; color: $textMain; }
  .node-code {
    color: $textHint;
    font-size: $fontSizeXs;
    max-width: 150px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .node-count {
    min-width: 20px;
    padding: 0 6px;
    height: 18px;
    line-height: 18px;
    text-align: center;
    border-radius: 9px;
    background: $activeBg;
    color: $brandBlue;
    font-size: $fontSizeXs;
  }
}
.content-card {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: $space3;
}
.content-head {
  display: flex;
  flex-direction: column;
  gap: $space2;
  margin-bottom: $space2;
}
.content-ops {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: $space2;
}
.move-root {
  margin-bottom: $space2;
}
.move-tree {
  max-height: 320px;
  overflow: auto;
  border: 1px solid $borderColor;
  border-radius: 6px;
  padding: $space1;
}
</style>
