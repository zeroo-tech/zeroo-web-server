<template>
  <el-dialog
    title="地图选点"
    width="70%"
    top="6vh"
    :visible.sync="innerVisible"
    :close-on-click-modal="false"
    append-to-body
    destroy-on-close
    @opened="onOpened"
    @closed="destroyMap"
  >
    <div class="map-wrap">
      <div ref="mapEl" class="map-canvas" />
      <div class="map-tip">在地图上点击选择位置（坐标按 WGS84 回填）</div>
    </div>
    <div class="pick-bar">
      当前坐标：
      <template v-if="picked">
        经度 <b>{{ picked[0].toFixed(6) }}</b> · 纬度 <b>{{ picked[1].toFixed(6) }}</b>
      </template>
      <span v-else>尚未选择</span>
    </div>
    <div slot="footer">
      <el-button size="small" @click="innerVisible = false">取消</el-button>
      <el-button size="small" type="primary" :disabled="!picked" @click="confirm">确定</el-button>
    </div>
  </el-dialog>
</template>

<script>
/**
 * 独立地图选点模块（OpenLayers）。
 * 用法：<map-picker :visible.sync="show" :center="[lon,lat]" @pick="onPick" />
 * - center：可选初始中心（WGS84 [经度, 纬度]）。
 * - pickUrl 可传 tileUrl 覆盖瓦片源（默认 OSM）；天地图/自建 XYZ 传模板地址即可。
 * 后续 /map 电子地图页复用同一模块，禁止各页各写地图。
 */
import Map from 'ol/Map'
import View from 'ol/View'
import TileLayer from 'ol/layer/Tile'
import XYZ from 'ol/source/XYZ'
import VectorLayer from 'ol/layer/Vector'
import VectorSource from 'ol/source/Vector'
import Feature from 'ol/Feature'
import Point from 'ol/geom/Point'
import Style from 'ol/style/Style'
import CircleStyle from 'ol/style/Circle'
import Stroke from 'ol/style/Stroke'
import Fill from 'ol/style/Fill'
import { fromLonLat, toLonLat } from 'ol/proj'
import { DEFAULT_CENTER as SHARED_CENTER, GAODE_TILES, wgs84ToGcj02, gcj02ToWgs84 } from './olMapBase'

export default {
  name: 'MapPicker',
  props: {
    visible: { type: Boolean, default: false },
    center: { type: Array, default: null },
    tileUrl: { type: String, default: '' },
    zoom: { type: Number, default: 15 }
  },
  data() {
    return {
      picked: null,
      map: null,
      markerSource: null
    }
  },
  computed: {
    innerVisible: {
      get() { return this.visible },
      set(v) { this.$emit('update:visible', v) }
    }
  },
  methods: {
    onOpened() {
      this.picked = null
      this.$nextTick(() => this.initMap())
    },
    initMap() {
      if (!this.$refs.mapEl) return
      const source = this.tileUrl
        ? new XYZ({ url: this.tileUrl, crossOrigin: 'anonymous' })
        : new XYZ({ urls: GAODE_TILES, crossOrigin: 'anonymous' })

      this.markerSource = new VectorSource()
      const markerLayer = new VectorLayer({
        source: this.markerSource,
        style: new Style({
          image: new CircleStyle({
            radius: 7,
            fill: new Fill({ color: '#1A73E8' }),
            stroke: new Stroke({ color: '#FFFFFF', width: 2 })
          })
        })
      })

      const hasCenter = Array.isArray(this.center) && this.center.length === 2 &&
        this.center[0] != null && this.center[1] != null
      const wgsCenter = hasCenter ? this.center : SHARED_CENTER
      const gcjCenter = wgs84ToGcj02(wgsCenter[0], wgsCenter[1])

      this.map = new Map({
        target: this.$refs.mapEl,
        layers: [new TileLayer({ source }), markerLayer],
        view: new View({
          center: fromLonLat(gcjCenter),
          zoom: hasCenter ? this.zoom : 12
        })
      })

      if (hasCenter) this.setMarker(gcjCenter)

      this.map.on('singleclick', (evt) => {
        const gcj = toLonLat(evt.coordinate) // 底图为 GCJ02
        this.picked = gcj02ToWgs84(gcj[0], gcj[1]) // 存 WGS84
        this.setMarker(gcj)
      })
      setTimeout(() => this.map && this.map.updateSize(), 50)
    },
    setMarker(lonlat) {
      if (!this.markerSource) return
      this.markerSource.clear()
      this.markerSource.addFeature(new Feature({ geometry: new Point(fromLonLat(lonlat)) }))
    },
    destroyMap() {
      if (this.map) {
        this.map.setTarget(null)
        this.map = null
      }
      this.markerSource = null
      this.picked = null
    },
    confirm() {
      if (this.picked) this.$emit('pick', this.picked.slice())
      this.innerVisible = false
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.map-wrap {
  position: relative;
  height: 60vh;
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  overflow: hidden;
}
.map-canvas {
  width: 100%;
  height: 100%;
}
/* 与电子地图页一致：缩放控件放右下，避免与左上/右上提示条重叠 */
.map-wrap ::v-deep .ol-zoom {
  top: auto;
  left: auto;
  right: 12px;
  bottom: 40px;
}
.map-tip {
  position: absolute;
  right: 12px;
  top: 12px;
  z-index: 10;
  background: rgba(0, 0, 0, 0.6);
  color: $surface;
  font-size: 12px;
  padding: 4px 10px;
  border-radius: $radiusSm;
}
.pick-bar {
  margin-top: 10px;
  font-size: 13px;
  color: $textSub;
}
</style>
