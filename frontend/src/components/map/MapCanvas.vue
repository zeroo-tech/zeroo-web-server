<template>
  <div class="map-canvas-wrap">
    <div ref="mapEl" class="map-canvas" />

    <!-- 悬浮信息卡：点位上方浮出，移开消失 -->
    <div v-if="hovered" class="map-tip" :style="tipStyle">
      <div class="mt-name">{{ hovered.name || '未命名设备' }}</div>
      <div class="mt-row"><span>编号</span>{{ hovered.gbCode || '—' }}</div>
      <div class="mt-row"><span>类型</span>{{ typeLabels[hovered.deviceType] || hovered.deviceType || '—' }}</div>
      <div class="mt-row"><span>通道</span>{{ hovered.channelCount }}</div>
      <div class="mt-row"><span>状态</span>{{ hovered.online ? '在线' : '离线' }}</div>
      <div class="mt-hint">点击查看实时画面</div>
    </div>
  </div>
</template>

<script>
/**
 * 可复用电子地图画布模块（OpenLayers）。
 * - 纯展示与交互：按设备打点、悬浮信息卡、点击点位抛出 marker-click；
 * - 不做业务取流/页面布局，页面按需组合工具栏、树、图例；
 * - 与 MapPicker 共用 olMapBase（高德 XYZ / WGS84→GCJ02）。
 */
import Map from 'ol/Map'
import View from 'ol/View'
import { defaults as defaultControls } from 'ol/control'
import TileLayer from 'ol/layer/Tile'
import XYZ from 'ol/source/XYZ'
import VectorLayer from 'ol/layer/Vector'
import VectorSource from 'ol/source/Vector'
import Feature from 'ol/Feature'
import Point from 'ol/geom/Point'
import Style from 'ol/style/Style'
import Icon from 'ol/style/Icon'
import Fill from 'ol/style/Fill'
import Stroke from 'ol/style/Stroke'
import Text from 'ol/style/Text'
import { fromLonLat, toLonLat } from 'ol/proj'
import { DEFAULT_CENTER, GAODE_TILES, wgs84ToGcj02 } from './olMapBase'
import { iconSrc, ICON_ANCHOR } from './deviceIcons'

export default {
  name: 'MapCanvas',
  props: {
    // 设备列表：{ deviceId, name, gbCode, deviceType, online, longitude, latitude, channelCount }
    devices: { type: Array, default: () => [] },
    // 当前选中设备 id（高亮）
    selectedId: { type: [Number, String], default: null },
    // 设备类型字典（用于信息卡展示）
    typeLabels: { type: Object, default: () => ({}) },
    // 初始视图（lng/lat 为 GCJ02 展示坐标）
    center: { type: Array, default: () => DEFAULT_CENTER },
    zoom: { type: Number, default: 12 }
  },
  data() {
    return {
      map: null,
      vectorSource: null,
      vectorLayer: null,
      hovered: null,
      hoverPos: null
    }
  },
  computed: {
    tipStyle() {
      if (!this.hoverPos) return { display: 'none' }
      return { left: this.hoverPos.x + 'px', top: this.hoverPos.y + 'px' }
    }
  },
  watch: {
    devices() {
      this.renderMarkers()
    },
    selectedId() {
      this.applySelection()
    }
  },
  mounted() {
    this.$nextTick(() => this.initMap())
  },
  beforeDestroy() {
    if (this.map) { this.map.setTarget(null); this.map = null }
  },
  methods: {
    initMap() {
      if (!this.$refs.mapEl || this.map) return
      this.vectorSource = new VectorSource()
      this.vectorLayer = new VectorLayer({ source: this.vectorSource, style: this.featureStyle })
      this.map = new Map({
        target: this.$refs.mapEl,
        controls: defaultControls(),
        layers: [new TileLayer({ source: new XYZ({ urls: GAODE_TILES, crossOrigin: 'anonymous' }) }), this.vectorLayer],
        view: new View({ center: fromLonLat(wgs84ToGcj02(this.center[0], this.center[1])), zoom: this.zoom })
      })
      this.map.on('singleclick', (evt) => {
        let hit = null
        this.map.forEachFeatureAtPixel(evt.pixel, (f) => {
          if (f.get('device')) { hit = f.get('device'); return true }
          return false
        })
        if (hit) this.$emit('marker-click', hit)
      })
      this.map.on('pointermove', (evt) => {
        let hitDev = null
        this.map.forEachFeatureAtPixel(evt.pixel, (f) => {
          if (f.get('device')) { hitDev = f.get('device'); return true }
          return false
        })
        this.hovered = hitDev
        this.hoverPos = hitDev ? { x: evt.pixel[0], y: evt.pixel[1] } : null
        this.map.getTargetElement().style.cursor = hitDev ? 'pointer' : ''
      })
      this.renderMarkers()
      this.$nextTick(() => this.updateSize())
    },
    featureStyle(feature) {
      const online = feature.get('online')
      const selected = feature.get('selected')
      return new Style({
        image: new Icon({
          src: iconSrc(feature.get('deviceType'), online, selected),
          anchor: ICON_ANCHOR,
          scale: selected ? 1.05 : 0.92
        }),
        text: new Text({
          text: feature.get('name') || '',
          offsetY: selected ? 18 : 14,
          font: (selected ? '700 ' : '600 ') + '12px sans-serif',
          fill: new Fill({ color: selected ? '#1A73E8' : '#202124' }),
          stroke: new Stroke({ color: '#FFFFFF', width: 3 }),
          overflow: true
        })
      })
    },
    renderMarkers() {
      if (!this.vectorSource) return
      this.vectorSource.clear()
      const sel = this.selectedId
      const feats = (this.devices || [])
        .filter((d) => d.longitude != null && d.latitude != null)
        .map((d) => {
          const [glng, glat] = wgs84ToGcj02(d.longitude, d.latitude)
          const f = new Feature({ geometry: new Point(fromLonLat([glng, glat])) })
          f.set('device', d)
          f.set('online', !!d.online)
          f.set('name', d.name)
          f.set('deviceType', d.deviceType)
          f.set('selected', sel != null && d.deviceId === sel)
          return f
        })
      this.vectorSource.addFeatures(feats)
    },
    applySelection() {
      if (!this.vectorSource) return
      const sel = this.selectedId
      this.vectorSource.getFeatures().forEach((f) => {
        const d = f.get('device')
        f.set('selected', !!d && sel != null && d.deviceId === sel)
      })
      if (this.vectorLayer) this.vectorLayer.changed()
    },
    /** 定位到某设备（device 需带经纬度）。 */
    focus(dev, zoom = 16) {
      if (!this.map || !dev || dev.longitude == null) return
      const [glng, glat] = wgs84ToGcj02(dev.longitude, dev.latitude)
      this.map.getView().animate({ center: fromLonLat([glng, glat]), zoom, duration: 400 })
    },
    /** 自动缩放到全部标记范围。 */
    fitAll() {
      if (!this.map || !this.vectorSource) return
      if (!this.vectorSource.getFeatures().length) return
      this.map.getView().fit(this.vectorSource.getExtent(), { padding: [60, 60, 60, 60], maxZoom: 15, duration: 400 })
    },
    /** 设置视图中心（GCJ02 经纬度）与缩放。 */
    setView(center, zoom) {
      if (!this.map || !center) return
      this.map.getView().setCenter(fromLonLat([center[0], center[1]]))
      if (zoom) this.map.getView().setZoom(zoom)
    },
    /** 当前视图中心（GCJ02 经纬度，用于保存默认中心）。 */
    getCenter() {
      if (!this.map) return null
      return toLonLat(this.map.getView().getCenter())
    },
    getZoom() {
      return this.map ? Math.round(this.map.getView().getZoom()) : null
    },
    updateSize() {
      if (this.map) this.map.updateSize()
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.map-canvas-wrap {
  position: relative;
  width: 100%;
  height: 100%;
}
.map-canvas { width: 100%; height: 100%; }
.map-tip {
  position: absolute; z-index: 30;
  transform: translate(-50%, -100%);
  margin-top: -46px;
  min-width: 180px;
  max-width: 240px;
  padding: 10px 12px;
  background: rgba(255, 255, 255, 0.98);
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  box-shadow: $shadowMd;
  pointer-events: none;
  .mt-name { font-size: 14px; font-weight: 600; color: $textMain; margin-bottom: 6px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .mt-row {
    display: flex; gap: $space2; font-size: 12px; color: $textMain; margin: 3px 0;
    span { color: $textHint; flex: none; width: 32px; }
  }
  .mt-hint { margin-top: 6px; font-size: 11px; color: $brandBlue; }
}
</style>
