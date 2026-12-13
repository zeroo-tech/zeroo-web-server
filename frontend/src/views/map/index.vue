<template>
  <div class="map-page">
    <!-- 左侧：行政区划 / 业务分组 树（点设备定位到地图） -->
    <aside class="map-side">
      <el-tabs v-model="tab" class="side-tabs">
        <el-tab-pane label="行政区划" name="region">
          <el-tree :key="'r'" lazy :load="loadRegionNode" :props="treeProps" node-key="id"
                   highlight-current @node-click="onTreeClick">
            <template slot-scope="{ data }">
              <span class="tn">
                <i :class="data.isDevice ? 'el-icon-video-camera' : 'el-icon-folder'" />
                <span class="tn-name">{{ data.name }}</span>
                <i v-if="data.isDevice && data.online === false" class="tn-off">离线</i>
              </span>
            </template>
          </el-tree>
        </el-tab-pane>
        <el-tab-pane label="业务分组" name="group">
          <el-tree :key="'g'" lazy :load="loadGroupNode" :props="treeProps" node-key="id"
                   highlight-current @node-click="onTreeClick">
            <template slot-scope="{ data }">
              <span class="tn">
                <i :class="data.isDevice ? 'el-icon-video-camera' : 'el-icon-folder'" />
                <span class="tn-name">{{ data.name }}</span>
                <i v-if="data.isDevice && data.online === false" class="tn-off">离线</i>
              </span>
            </template>
          </el-tree>
        </el-tab-pane>
      </el-tabs>
    </aside>

    <!-- 右侧：地图（可复用 MapCanvas 模块） -->
    <div class="map-main">
      <map-canvas
        ref="canvas"
        :devices="filtered"
        :selected-id="selected ? selected.deviceId : null"
        :type-labels="deviceTypeMap"
        @marker-click="onMarkerClick"
      />

      <div class="map-toolbar">
        <el-input v-model="keyword" size="small" clearable placeholder="搜索设备名称 / 编号"
                  prefix-icon="el-icon-search" style="width: 200px" />
        <el-checkbox v-model="onlyOnline" class="tb-check">只看在线</el-checkbox>
        <el-button size="small" icon="el-icon-refresh-right" :loading="loading" @click="load">刷新</el-button>
        <el-button size="small" icon="el-icon-location-outline" @click="saveCenter">设为默认中心</el-button>
        <span class="tb-count">已定位 {{ list.length }} 台 · 显示 {{ filtered.length }} 台</span>
      </div>

      <div class="map-legend">
        <span><i class="dot on" />在线</span>
        <span><i class="dot off" />离线</span>
      </div>
    </div>
  </div>
</template>

<script>
/**
 * 电子地图页：左侧目录树 + 右侧可复用 MapCanvas（components/map）。
 * 点击点位 → 取该设备视频通道 → 调起全局播放器 this.$player.open（components/player）。
 */
import { listDeviceLocations, listDeviceChannels } from '@/api/device'
import { listChildren, listNodeDevices } from '@/api/catalog'
import { getMapConfig, saveMapConfig } from '@/api/map'
import { getDictItems } from '@/utils/dict'
import MapCanvas from '@/components/map/MapCanvas.vue'

export default {
  name: 'MapView',
  components: { MapCanvas },
  data() {
    return {
      list: [],
      keyword: '',
      onlyOnline: false,
      loading: false,
      selected: null,
      hasCenter: false,
      tab: 'region',
      deviceTypeMap: {},
      treeProps: { label: 'name', isLeaf: (d) => !!d.leaf }
    }
  },
  computed: {
    filtered() {
      const kw = (this.keyword || '').trim().toLowerCase()
      return this.list.filter((d) => {
        if (this.onlyOnline && !d.online) return false
        if (!kw) return true
        return (d.name || '').toLowerCase().includes(kw) || (d.gbCode || '').toLowerCase().includes(kw)
      })
    }
  },
  mounted() {
    getDictItems('device_type').then((items) => {
      const m = {}
      ;(items || []).forEach((it) => { m[it.value] = it.label })
      this.deviceTypeMap = m
    }).catch(() => {})
    this.$nextTick(() => {
      this.loadConfig()
    })
  },
  methods: {
    load() {
      this.loading = true
      listDeviceLocations()
        .then((d) => {
          this.list = (d && d.list) || []
          if (!this.hasCenter) this.$nextTick(() => this.$refs.canvas && this.$refs.canvas.fitAll())
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    loadConfig() {
      getMapConfig()
        .then((d) => {
          const cfg = d && d.config
          if (cfg && cfg.centerLng != null && cfg.centerLat != null) {
            this.hasCenter = true
            if (this.$refs.canvas) this.$refs.canvas.setView([cfg.centerLng, cfg.centerLat], cfg.zoom || 12)
          }
        })
        .catch(() => {})
        .finally(() => { this.load() })
    },
    saveCenter() {
      const c = this.$refs.canvas && this.$refs.canvas.getCenter()
      if (!c) return
      saveMapConfig({ centerLng: c[0], centerLat: c[1], zoom: this.$refs.canvas.getZoom() })
        .then(() => {
          this.hasCenter = true
          this.$message.success('已设为默认中心，下次进入将定位到此')
        })
        .catch(() => {})
    },
    focus(dev, zoom = 16) {
      if (this.$refs.canvas) this.$refs.canvas.focus(dev, zoom)
    },
    // ---- 树（懒加载） ----
    loadTree(kind, node, resolve) {
      const root = node.level === 0
      const parentId = root ? undefined : node.data.id
      const childrenP = listChildren(kind, parentId != null ? { parentId } : {})
      const devicesP = root ? Promise.resolve({ list: [] }) : listNodeDevices(kind, node.data.id, { page: 1, count: 500 })
      Promise.all([childrenP, devicesP])
        .then(([ch, dv]) => {
          const arr = ((ch && ch.list) || []).map((n) => ({
            id: n.id,
            name: n.name,
            isNode: true,
            leaf: !n.hasChildren && !(n.deviceCount > 0)
          }))
          if (!root) {
            ((dv && dv.list) || []).forEach((d) => {
              arr.push({ id: 'd' + d.id, name: d.name, isDevice: true, deviceId: d.id, online: d.online, leaf: true })
            })
          }
          resolve(arr)
        })
        .catch(() => resolve([]))
    },
    loadRegionNode(node, resolve) { this.loadTree('region', node, resolve) },
    loadGroupNode(node, resolve) { this.loadTree('group', node, resolve) },
    onTreeClick(data) {
      if (!data || !data.isDevice) return
      const dev = this.list.find((d) => d.deviceId === data.deviceId)
      if (!dev) { this.$message.info('该设备未配置经纬度'); return }
      this.selected = { ...dev }
      this.focus(dev)
    },
    onMarkerClick(dev) {
      this.selected = dev
      this.preview(dev)
    },
    preview(dev) {
      if (!dev || !dev.deviceId) return
      // 地图上同时展示在线/离线点位：离线设备直接提示，避免打开一个注定黑屏的播放器。
      if (dev.online === false) {
        this.$message.warning('设备离线，无法实时预览')
        return
      }
      listDeviceChannels(dev.deviceId, { page: 1, count: 100 })
        .then((d) => {
          const rows = (d && d.list) || []
          const videos = rows
            .map((r) => r.channel || {})
            .filter((c) => c.kind === 'video_sensor')
          // 多通道设备优先选在线通道（GB 目录里可能存在离线子通道）。
          const ch = videos.find((c) => c.online !== false) || videos[0]
          if (!ch) { this.$message.warning('该设备暂无可用视频通道'); return }
          this.$player.open({ id: ch.id, name: ch.name, role: 'main' })
        })
        .catch(() => {})
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.map-page {
  display: flex;
  height: calc(100vh - 130px);
  border-radius: $radiusLg;
  overflow: hidden;
  border: 1px solid $borderColor;
  background: $surface;
}
.map-side {
  width: 260px;
  flex: none;
  border-right: 1px solid $borderColor;
  background: $surface;
  overflow: auto;
  padding: 6px 10px 10px;
  .side-tabs { height: 100%; }
}
.map-main {
  position: relative;
  flex: 1;
  min-width: 0;
}

// 树节点
.tn {
  display: inline-flex; align-items: center; gap: 6px; font-size: 13px;
  .tn-name { color: $textMain; }
  .tn-off { font-style: normal; font-size: 11px; color: $textHint; }
  i { color: $textSub; }
}

.map-toolbar {
  position: absolute; right: 16px; top: 16px; z-index: 10;
  display: flex; align-items: center; gap: $space2;
  padding: 8px 12px;
  background: rgba(255, 255, 255, 0.95);
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  box-shadow: $shadowMd;
  backdrop-filter: blur(4px);
  .tb-check { margin-left: $space1; }
  .tb-count { font-size: 12px; color: $textSub; margin-left: $space2; }
}
.map-legend {
  position: absolute; left: 16px; bottom: 16px; z-index: 10;
  display: flex; gap: $space3;
  padding: 6px 12px;
  background: rgba(255, 255, 255, 0.95);
  border: 1px solid $borderColor;
  border-radius: $radiusSm;
  font-size: 12px; color: $textSub;
  span { display: inline-flex; align-items: center; gap: 6px; }
  .dot { width: 9px; height: 9px; border-radius: 50%; display: inline-block; }
  .dot.on { background: $brandGreen; }
  .dot.off { background: $textDisabled; }
}
</style>
