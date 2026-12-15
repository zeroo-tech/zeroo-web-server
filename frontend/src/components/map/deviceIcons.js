// 电子地图设备图标规范与生成器（唯一来源，见 docs/zeroo-web-server设计契约.md §3-8）。
// 统一使用 56×52 画布：杆脚落在地面 y=48，OpenLayers 以杆脚中点作为地理锚点，
// 图标会从地图坐标向上生长；四态只换色，不改变几何与锚点。

// 字典 device_type → 标准化图形 id
const DICT_TYPE_MAP = {
  bullet: 'gun', gun: 'gun', '1': 'gun',
  dome: 'dome', '2': 'dome',
  ptz: 'ptz', ball: 'ptz', '3': 'ptz',
  gun_remote: 'gun_remote', bullet_remote: 'gun_remote', remote_ptz: 'gun_remote', '4': 'gun_remote',
  dome_remote: 'dome_remote', remote_dome: 'dome_remote', '5': 'dome_remote',
  panorama: 'panorama', multi_panorama: 'panorama', '6': 'panorama',
  multi_split: 'multi_split', split: 'multi_split', '7': 'multi_split',
  nvr: 'nvr', '9': 'nvr',
  camera: 'camera', generic: 'camera', other: 'camera', '8': 'camera'
}

// 状态视觉（配色映射到设计令牌；cutout = 镜头/镂空，secondary = 立杆/支架）
const STATE_STYLES = {
  online: { fill: '#1A73E8', secondary: '#6FA8F5', shadow: '#1558B0', cutout: '#FFFFFF', glow: true, glowColor: 'rgba(26,115,232,0.65)', glowBlur: 2, opacity: 1 },
  offline: { fill: '#9AA0A6', secondary: '#B8BEC5', shadow: '#7E858D', cutout: '#FFFFFF', glow: false, opacity: 0.95 },
  selected: { fill: '#0B84FF', secondary: '#8FC2FF', shadow: '#0870DB', cutout: '#FFFFFF', glow: true, glowColor: 'rgba(11,132,255,0.95)', glowBlur: 3.4, opacity: 1 },
  offline_selected: { fill: '#94A3B8', secondary: '#B7C2D0', shadow: '#7F8EA3', cutout: '#FFFFFF', glow: true, glowColor: 'rgba(148,163,184,0.7)', glowBlur: 2.6, opacity: 1 }
}

const ICON_WIDTH = 56
const ICON_HEIGHT = 52
const GROUND_Y = 48

// 立杆、底座与地面投影：底座底边严格落在 GROUND_Y，保证状态切换零位移。
function poleBase(style, cx = 28, { shadowWidth = 12, top = 12, baseWidth = 10 } = {}) {
  const { secondary, shadow } = style
  return {
    shadow: `<ellipse cx="${cx}" cy="47.1" rx="${shadowWidth}" ry="2.2" fill="${shadow}" opacity="0.2"/>`,
    shape: `
      <rect x="${cx - 1.9}" y="${top}" width="3.8" height="${GROUND_Y - top}" rx="1.9" fill="${secondary}"/>
      <rect x="${cx - baseWidth / 2}" y="44.6" width="${baseWidth}" height="3.4" rx="1.7" fill="${secondary}"/>`
  }
}

function remoteWaves(style, y = 6) {
  const { fill } = style
  return `
    <path d="M13 ${y + 2} C10.5 ${y + 4} 10.5 ${y + 8} 13 ${y + 10}" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none"/>
    <path d="M9.5 ${y} C5.5 ${y + 3.5} 5.5 ${y + 9} 9.5 ${y + 12.5}" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none"/>
    <path d="M43 ${y + 2} C45.5 ${y + 4} 45.5 ${y + 8} 43 ${y + 10}" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none"/>
    <path d="M46.5 ${y} C50.5 ${y + 3.5} 50.5 ${y + 9} 46.5 ${y + 12.5}" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none"/>`
}

function gunShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 31, { shadowWidth: 11, top: 10.8, baseWidth: 9.6 })
  return {
    shadow,
    shape: `${pole}
      <!-- L 型横臂：横臂向左伸出，枪机悬吊在横臂下方 -->
      <rect x="14.5" y="10.5" width="18.4" height="3.6" rx="1.8" fill="${secondary}"/>
      <circle cx="31" cy="12.3" r="2.25" fill="${fill}"/>
      <rect x="18.1" y="13.5" width="3.2" height="4.6" rx="1.3" fill="${secondary}"/>
      <path d="M11 17.5 H26.4 A3 3 0 0 1 29.4 20.5 V23.7 A3 3 0 0 1 26.4 26.7 H11 L8.2 24.3 V20.2 Z" fill="${fill}"/>
      <rect x="11.2" y="15.6" width="15.6" height="2.5" rx="1.25" fill="${fill}"/>
      <circle cx="10.6" cy="22" r="2.45" fill="${cutout}"/>
      <circle cx="10.6" cy="22" r="1.15" fill="${fill}"/>
      <circle cx="24.8" cy="21.3" r="0.95" fill="${cutout}"/>`
  }
}

function cameraShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 26, { shadowWidth: 12, top: 8.8, baseWidth: 10 })
  return {
    shadow,
    shape: `${pole}
      <!-- T 型横臂：横臂左右伸出，摄像头悬挂在右侧 -->
      <rect x="13" y="8.6" width="26" height="3.6" rx="1.8" fill="${secondary}"/>
      <circle cx="26" cy="10.4" r="2.25" fill="${fill}"/>
      <rect x="36" y="11.8" width="3.2" height="4.9" rx="1.3" fill="${secondary}"/>
      <path d="M34 17.3 H46 A3 3 0 0 1 49 20.3 V23.3 A3 3 0 0 1 46 26.3 H34 A2.5 2.5 0 0 1 31.5 23.8 V19.8 A2.5 2.5 0 0 1 34 17.3 Z" fill="${fill}"/>
      <path d="M45.8 15.8 H48.8 L51.2 18.2 V25.4 L48.8 27.8 H45.8 Z" fill="${fill}"/>
      <circle cx="47.7" cy="21.8" r="2.35" fill="${cutout}"/>
      <circle cx="47.7" cy="21.8" r="1.1" fill="${fill}"/>
      <circle cx="37.2" cy="20.5" r="0.95" fill="${cutout}"/>`
  }
}

function domeShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 28, { shadowWidth: 12, top: 29, baseWidth: 10 })
  return {
    shadow,
    shape: `${pole}
      <rect x="22.8" y="28.6" width="10.4" height="3.4" rx="1.7" fill="${secondary}"/>
      <rect x="17.5" y="10.5" width="21" height="7.2" rx="2.6" fill="${fill}"/>
      <path d="M18.4 18.8 H37.6 C36.7 26.1 32.8 30.4 28 30.4 C23.2 30.4 19.3 26.1 18.4 18.8 Z" fill="${fill}"/>
      <circle cx="28" cy="24.9" r="3.8" fill="${cutout}"/>
      <circle cx="28" cy="24.9" r="1.75" fill="${fill}"/>
      <circle cx="34.2" cy="15.2" r="1" fill="${cutout}"/>`
  }
}

function ptzShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 28, { shadowWidth: 12, top: 31.5, baseWidth: 10 })
  return {
    shadow,
    shape: `${pole}
      <rect x="22.4" y="29.4" width="11.2" height="3.5" rx="1.7" fill="${secondary}"/>
      <rect x="18" y="7.8" width="20" height="6.4" rx="2.4" fill="${fill}"/>
      <rect x="22.8" y="14" width="10.4" height="4.8" rx="1.4" fill="${fill}"/>
      <path d="M20.2 18.5 H35.8 C36.8 25.4 33.1 31 28 31 C22.9 31 19.2 25.4 20.2 18.5 Z" fill="${fill}"/>
      <circle cx="28" cy="26.1" r="4.1" fill="${cutout}"/>
      <circle cx="28" cy="26.1" r="1.9" fill="${fill}"/>
      <circle cx="34.3" cy="12.1" r="1" fill="${cutout}"/>`
  }
}

function panoramaShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 28, { shadowWidth: 14, top: 24, baseWidth: 10 })
  const lens = (cx, r) => `<circle cx="${cx}" cy="20" r="${r}" fill="${cutout}"/><circle cx="${cx}" cy="20" r="${r * 0.43}" fill="${fill}"/>`
  return {
    shadow,
    shape: `${pole}
      <rect x="22.7" y="23" width="10.6" height="3.5" rx="1.7" fill="${secondary}"/>
      <rect x="4" y="11.5" width="48" height="17" rx="8.5" fill="${fill}"/>
      ${lens(11.5, 2.7)}${lens(19.8, 2.7)}${lens(28, 3.8)}${lens(36.2, 2.7)}${lens(44.5, 2.7)}`
  }
}

function multiSplitShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 28, { shadowWidth: 13, top: 35.5, baseWidth: 18 })
  return {
    shadow,
    shape: `${pole}
      <rect x="9" y="9.5" width="38" height="27.5" rx="3.2" fill="${fill}"/>
      <rect x="12.5" y="13" width="13.5" height="8" rx="1.5" fill="${cutout}"/>
      <rect x="30" y="13" width="13.5" height="8" rx="1.5" fill="${cutout}"/>
      <rect x="12.5" y="24.5" width="13.5" height="8" rx="1.5" fill="${cutout}"/>
      <rect x="30" y="24.5" width="13.5" height="8" rx="1.5" fill="${cutout}"/>
      <rect x="25.8" y="36.5" width="4.4" height="7.5" rx="1.4" fill="${secondary}"/>`
  }
}

function nvrShape(style) {
  const { fill, secondary, cutout } = style
  return {
    shadow: `<ellipse cx="28" cy="47.1" rx="16" ry="2.2" fill="${style.shadow}" opacity="0.2"/>`,
    shape: `
      <rect x="10" y="15" width="36" height="20" rx="3" fill="${fill}"/>
      <rect x="14" y="34.5" width="28" height="10.2" rx="2.2" fill="${secondary}"/>
      <rect x="17" y="44.7" width="6" height="3.3" rx="1.2" fill="${secondary}"/>
      <rect x="33" y="44.7" width="6" height="3.3" rx="1.2" fill="${secondary}"/>
      <circle cx="16" cy="21.5" r="2" fill="${cutout}"/>
      <rect x="21" y="18.8" width="11" height="1.7" rx="0.85" fill="${cutout}"/>
      <rect x="21" y="22.2" width="11" height="1.7" rx="0.85" fill="${cutout}"/>
      <circle cx="39.2" cy="21.5" r="1.3" fill="${cutout}"/>
      <rect x="19" y="38.5" width="18" height="1.7" rx="0.85" fill="${cutout}"/>`
  }
}

function buildDeviceShape(type, style) {
  switch (type) {
    case 'gun':
      return gunShape(style)
    case 'gun_remote': {
      const base = gunShape(style)
      return { shadow: base.shadow, shape: `${remoteWaves(style, 4)}${base.shape}` }
    }
    case 'dome':
      return domeShape(style)
    case 'dome_remote': {
      const base = domeShape(style)
      return { shadow: base.shadow, shape: `${remoteWaves(style, 8)}${base.shape}` }
    }
    case 'ptz':
      return ptzShape(style)
    case 'panorama':
      return panoramaShape(style)
    case 'multi_split':
      return multiSplitShape(style)
    case 'nvr':
      return nvrShape(style)
    case 'camera':
    default:
      return cameraShape(style)
  }
}

// 生成某设备类型某状态的图标
export function getDeviceIcon(rawType, { online = true, selected = false } = {}) {
  const type = DICT_TYPE_MAP[String(rawType || '').toLowerCase()] || 'camera'
  const stateKey = selected ? (online ? 'selected' : 'offline_selected') : (online ? 'online' : 'offline')
  const style = STATE_STYLES[stateKey]
  const filterId = `glow_${type}_${stateKey}`
  const defs = style.glow
    ? `<defs><filter id="${filterId}" x="-30%" y="-30%" width="160%" height="160%"><feDropShadow dx="0" dy="0" stdDeviation="${style.glowBlur || 2.6}" flood-color="${style.glowColor}"/></filter></defs>`
    : ''
  const groupAttr = style.glow ? `filter="url(#${filterId})"` : ''
  const { shadow, shape } = buildDeviceShape(type, style)
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${ICON_WIDTH}" height="${ICON_HEIGHT}" viewBox="0 0 ${ICON_WIDTH} ${ICON_HEIGHT}" style="opacity:${style.opacity};overflow:visible;">${defs}${shadow}<g ${groupAttr}>${shape}</g></svg>`
  return {
    type,
    state: stateKey,
    svg,
    dataUrl: 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg),
    width: ICON_WIDTH,
    height: ICON_HEIGHT,
    // OpenLayers 分数锚点：杆脚地面 y=48 / 画布高 52
    anchor: [0.5, GROUND_Y / ICON_HEIGHT]
  }
}

// 地图页便捷封装；锚点与 getDeviceIcon 返回值保持一致。
export const ICON_ANCHOR = [0.5, GROUND_Y / ICON_HEIGHT]

export function iconSrc(deviceType, online, selected) {
  return getDeviceIcon(deviceType, { online: !!online, selected: !!selected }).dataUrl
}

export { DICT_TYPE_MAP, STATE_STYLES, ICON_WIDTH, ICON_HEIGHT, GROUND_Y }
