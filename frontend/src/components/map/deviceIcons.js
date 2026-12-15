// 电子地图设备图标规范与生成器（唯一来源，见 docs/zeroo-web-server设计契约.md §3-8）。
// 统一使用 72×52 画布：杆脚落在地面 y=48，OpenLayers 以杆脚中点作为地理锚点，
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
  single: 'single', single_lens: 'single', monocular: 'single', mono: 'single',
  dual: 'dual', dual_lens: 'dual', binocular: 'dual', two_lens: 'dual',
  camera: 'single', generic: 'single', other: 'single', '8': 'single',
  nvr: 'nvr', '9': 'nvr'
}

// 状态视觉（配色映射到设计令牌；cutout = 镜头/镂空，secondary = 立杆/支架）
const STATE_STYLES = {
  online: { fill: '#1A73E8', light: '#7CC0FF', shade: '#0C4FA8', secondary: '#6FA8F5', shadow: '#0B3A78', glass: '#0B2F65', glassHighlight: '#8FD8FF', cutout: '#FFFFFF', glow: true, glowColor: 'rgba(26,115,232,0.65)', glowBlur: 2, opacity: 1 },
  offline: { fill: '#9AA0A6', light: '#D4D9DE', shade: '#686E76', secondary: '#B8BEC5', shadow: '#6D747D', glass: '#4B525C', glassHighlight: '#E8EDF2', cutout: '#FFFFFF', glow: false, opacity: 0.95 },
  selected: { fill: '#0B84FF', light: '#9BDAFF', shade: '#0062D6', secondary: '#8FC2FF', shadow: '#064C9E', glass: '#062B61', glassHighlight: '#B5ECFF', cutout: '#FFFFFF', glow: true, glowColor: 'rgba(11,132,255,0.95)', glowBlur: 3.4, opacity: 1 },
  offline_selected: { fill: '#94A3B8', light: '#D0D9E4', shade: '#65758A', secondary: '#B7C2D0', shadow: '#64748B', glass: '#3F4F63', glassHighlight: '#E1EBF5', cutout: '#FFFFFF', glow: true, glowColor: 'rgba(148,163,184,0.7)', glowBlur: 2.6, opacity: 1 }
}

const ICON_WIDTH = 72
const ICON_HEIGHT = 52
const GROUND_Y = 48

// 立杆、底座与地面投影：底座底边严格落在 GROUND_Y，保证状态切换零位移。
function poleBase(style, cx = 36, { shadowWidth = 12, top = 12, baseWidth = 10 } = {}) {
  const { fill, light, shade, secondary, shadow } = style
  return {
    shadow: `<ellipse cx="${cx}" cy="47.1" rx="${shadowWidth}" ry="2.2" fill="${shadow}" opacity="0.2"/>`,
    shape: `
      <rect x="${cx - 2.5}" y="${top}" width="5" height="${GROUND_Y - top}" rx="2.5" fill="${fill}"/>
      <rect x="${cx - 2.1}" y="${top + 1}" width="1.5" height="${GROUND_Y - top - 4}" rx="0.75" fill="${light}" opacity="0.9"/>
      <rect x="${cx + 0.8}" y="${top + 1}" width="1.5" height="${GROUND_Y - top - 4}" rx="0.75" fill="${shade}" opacity="0.75"/>
      <rect x="${cx - baseWidth / 2}" y="43.8" width="${baseWidth}" height="4.2" rx="2.1" fill="${secondary}"/>
      <rect x="${cx - baseWidth / 2 + 1.3}" y="43.8" width="${baseWidth - 2.6}" height="1.2" rx="0.6" fill="${light}" opacity="0.75"/>`
  }
}

function remoteWaves(style, y = 6) {
  const { fill } = style
  return `
    <path d="M11 ${y + 2} C8.5 ${y + 4} 8.5 ${y + 8} 11 ${y + 10}" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none"/>
    <path d="M7.5 ${y} C3.5 ${y + 3.5} 3.5 ${y + 9} 7.5 ${y + 12.5}" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none"/>
    <path d="M61 ${y + 2} C63.5 ${y + 4} 63.5 ${y + 8} 61 ${y + 10}" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none"/>
    <path d="M64.5 ${y} C68.5 ${y + 3.5} 68.5 ${y + 9} 64.5 ${y + 12.5}" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none"/>`
}

function gunShape(style) {
  const { fill, light, shade, secondary, glass, glassHighlight, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 36, { shadowWidth: 14, top: 8.6, baseWidth: 13 })
  return {
    shadow,
    shape: `${pole}
      <!-- L 型长横臂：枪机悬挂在横臂外侧，与立杆保留明显间距 -->
      <rect x="10" y="8.2" width="28.5" height="5" rx="2.5" fill="${fill}"/>
      <rect x="12" y="8.2" width="24.5" height="1.5" rx="0.75" fill="${light}" opacity="0.9"/>
      <rect x="12" y="11.7" width="24.5" height="1.1" rx="0.55" fill="${shade}" opacity="0.75"/>
      <circle cx="36" cy="10.7" r="3" fill="${fill}"/>
      <circle cx="35" cy="9.8" r="0.8" fill="${light}" opacity="0.85"/>
      <rect x="17.2" y="12.8" width="4.4" height="6" rx="2" fill="${fill}"/>
      <rect x="19.4" y="13.5" width="1.7" height="5" rx="0.85" fill="${shade}" opacity="0.7"/>
      <path d="M9.5 17.5 H23.5 A4 4 0 0 1 27.5 21.5 V26 A4 4 0 0 1 23.5 30 H9.5 L5.8 27.3 V20.2 Z" fill="${fill}"/>
      <rect x="9.8" y="17.5" width="14.3" height="3.3" rx="1.65" fill="${light}" opacity="0.9"/>
      <rect x="8.5" y="27" width="16.5" height="2.7" rx="1.35" fill="${shade}" opacity="0.8"/>
      <rect x="9.5" y="14.8" width="16.5" height="3.2" rx="1.6" fill="${fill}"/>
      <rect x="11" y="14.8" width="13.5" height="1.1" rx="0.55" fill="${light}" opacity="0.8"/>
      <circle cx="9.8" cy="23.7" r="4.4" fill="${cutout}"/>
      <circle cx="9.8" cy="23.7" r="3.25" fill="${glass}"/>
      <circle cx="9.8" cy="23.7" r="2.15" fill="none" stroke="${secondary}" stroke-width="0.75" opacity="0.9"/>
      <circle cx="8.55" cy="22.4" r="1" fill="${glassHighlight}"/>
      <circle cx="23.7" cy="22" r="1.2" fill="${cutout}"/>`
  }
}

function singleShape(style) {
  const { fill, light, shade, secondary, glass, glassHighlight, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 36, { shadowWidth: 15, top: 7.8, baseWidth: 13 })
  return {
    shadow,
    shape: `${pole}
      <!-- T 型长横臂：单目摄像头悬挂在横臂外侧 -->
      <rect x="8" y="7.5" width="56" height="5" rx="2.5" fill="${fill}"/>
      <rect x="10" y="7.5" width="50.5" height="1.5" rx="0.75" fill="${light}" opacity="0.9"/>
      <rect x="10" y="11" width="50.5" height="1.1" rx="0.55" fill="${shade}" opacity="0.75"/>
      <circle cx="36" cy="10" r="3" fill="${fill}"/>
      <circle cx="35" cy="9.1" r="0.8" fill="${light}" opacity="0.85"/>
      <rect x="50" y="12.3" width="4.4" height="6" rx="2" fill="${fill}"/>
      <rect x="52.2" y="13" width="1.7" height="5" rx="0.85" fill="${shade}" opacity="0.7"/>
      <path d="M48 17.5 H59 A4 4 0 0 1 63 21.5 V26 A4 4 0 0 1 59 30 H48 A3.5 3.5 0 0 1 44.5 26.5 V21 A3.5 3.5 0 0 1 48 17.5 Z" fill="${fill}"/>
      <rect x="47.8" y="17.5" width="14.2" height="3.3" rx="1.65" fill="${light}" opacity="0.9"/>
      <rect x="47" y="27" width="15.5" height="2.7" rx="1.35" fill="${shade}" opacity="0.8"/>
      <path d="M59.2 15.3 H62.7 L66 18.6 V27.2 L62.7 30.5 H59.2 Z" fill="${fill}"/>
      <path d="M60 16.4 H62.1 L64.8 19.1 V20.4 H60 Z" fill="${light}" opacity="0.85"/>
      <circle cx="62.2" cy="22.8" r="4.3" fill="${cutout}"/>
      <circle cx="62.2" cy="22.8" r="3.15" fill="${glass}"/>
      <circle cx="62.2" cy="22.8" r="2.05" fill="none" stroke="${secondary}" stroke-width="0.75" opacity="0.9"/>
      <circle cx="61" cy="21.55" r="0.98" fill="${glassHighlight}"/>
      <circle cx="51" cy="21.5" r="1.2" fill="${cutout}"/>`
  }
}

function dualShape(style) {
  const { fill, light, shade, secondary, glass, glassHighlight, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 36, { shadowWidth: 15, top: 7.8, baseWidth: 13 })
  const lens = (cy) => `<circle cx="63.7" cy="${cy}" r="3.25" fill="${cutout}"/>
    <circle cx="63.7" cy="${cy}" r="2.4" fill="${glass}"/>
    <circle cx="63.7" cy="${cy}" r="1.55" fill="none" stroke="${secondary}" stroke-width="0.65" opacity="0.9"/>
    <circle cx="62.85" cy="${cy - 0.9}" r="0.75" fill="${glassHighlight}"/>`
  return {
    shadow,
    shape: `${pole}
      <!-- T 型长横臂：双目摄像头悬挂在横臂外侧 -->
      <rect x="8" y="7.5" width="56" height="5" rx="2.5" fill="${fill}"/>
      <rect x="10" y="7.5" width="50.5" height="1.5" rx="0.75" fill="${light}" opacity="0.9"/>
      <rect x="10" y="11" width="50.5" height="1.1" rx="0.55" fill="${shade}" opacity="0.75"/>
      <circle cx="36" cy="10" r="3" fill="${fill}"/>
      <circle cx="35" cy="9.1" r="0.8" fill="${light}" opacity="0.85"/>
      <rect x="50" y="12.3" width="4.4" height="4.5" rx="2" fill="${fill}"/>
      <rect x="44" y="14.8" width="18" height="17.5" rx="4" fill="${fill}"/>
      <rect x="44.5" y="14.8" width="16.5" height="3.3" rx="1.65" fill="${light}" opacity="0.9"/>
      <rect x="44.5" y="29.1" width="16.5" height="2.6" rx="1.3" fill="${shade}" opacity="0.8"/>
      <path d="M61.5 13.5 H64.5 L68 17 V31 L64.5 34.5 H61.5 Z" fill="${fill}"/>
      <path d="M62.2 14.8 H64 L66.6 17.4 V19 H62.2 Z" fill="${light}" opacity="0.85"/>
      <rect x="62" y="23.3" width="4.2" height="1.1" rx="0.55" fill="${shade}" opacity="0.75"/>
      ${lens(19.1)}${lens(27.1)}
      <circle cx="52" cy="24" r="1.1" fill="${cutout}"/>`
  }
}

function domeShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 36, { shadowWidth: 12, top: 29, baseWidth: 10 })
  return {
    shadow,
    shape: `${pole}
      <rect x="30.8" y="28.6" width="10.4" height="3.4" rx="1.7" fill="${secondary}"/>
      <rect x="25.5" y="10.5" width="21" height="7.2" rx="2.6" fill="${fill}"/>
      <path d="M26.4 18.8 H45.6 C44.7 26.1 40.8 30.4 36 30.4 C31.2 30.4 27.3 26.1 26.4 18.8 Z" fill="${fill}"/>
      <circle cx="36" cy="24.9" r="3.8" fill="${cutout}"/>
      <circle cx="36" cy="24.9" r="1.75" fill="${fill}"/>
      <circle cx="42.2" cy="15.2" r="1" fill="${cutout}"/>`
  }
}

function ptzShape(style) {
  const { fill, light, shade, secondary, glass, glassHighlight, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 36, { shadowWidth: 15, top: 8.6, baseWidth: 13 })
  return {
    shadow,
    shape: `${pole}
      <!-- 球机通过外侧吊架悬挂，与立杆分离 -->
      <rect x="34" y="8.2" width="23" height="5" rx="2.5" fill="${fill}"/>
      <rect x="36" y="8.2" width="19" height="1.5" rx="0.75" fill="${light}" opacity="0.9"/>
      <rect x="36" y="11.7" width="19" height="1.1" rx="0.55" fill="${shade}" opacity="0.75"/>
      <circle cx="36" cy="10.7" r="3" fill="${fill}"/>
      <circle cx="35" cy="9.8" r="0.8" fill="${light}" opacity="0.85"/>
      <rect x="50.2" y="12.8" width="4.4" height="5.8" rx="2" fill="${fill}"/>
      <rect x="52.4" y="13.5" width="1.7" height="4.8" rx="0.85" fill="${shade}" opacity="0.7"/>
      <rect x="42" y="17.2" width="20" height="6.2" rx="3" fill="${fill}"/>
      <rect x="44" y="17.2" width="16" height="1.6" rx="0.8" fill="${light}" opacity="0.9"/>
      <path d="M44 23 H60 C60.8 29.2 57.2 35 52 35 C46.8 35 43.2 29.2 44 23 Z" fill="${fill}"/>
      <path d="M45.2 23.5 H49.5 C49 28.2 50.8 31.8 53.5 33.7 C48.2 33.4 44.8 29 45.2 23.5 Z" fill="${light}" opacity="0.38"/>
      <circle cx="52" cy="29.4" r="4.2" fill="${cutout}"/>
      <circle cx="52" cy="29.4" r="3.1" fill="${glass}"/>
      <circle cx="52" cy="29.4" r="2" fill="none" stroke="${secondary}" stroke-width="0.75" opacity="0.9"/>
      <circle cx="50.9" cy="28.2" r="0.95" fill="${glassHighlight}"/>
      <circle cx="58" cy="20.5" r="1" fill="${cutout}"/>`
  }
}

function panoramaShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 36, { shadowWidth: 15, top: 24, baseWidth: 10 })
  const lens = (cx, r) => `<circle cx="${cx}" cy="20" r="${r}" fill="${cutout}"/><circle cx="${cx}" cy="20" r="${r * 0.43}" fill="${fill}"/>`
  return {
    shadow,
    shape: `${pole}
      <rect x="30.7" y="23" width="10.6" height="3.5" rx="1.7" fill="${secondary}"/>
      <rect x="12" y="11.5" width="48" height="17" rx="8.5" fill="${fill}"/>
      ${lens(19.5, 2.7)}${lens(27.8, 2.7)}${lens(36, 3.8)}${lens(44.2, 2.7)}${lens(52.5, 2.7)}`
  }
}

function multiSplitShape(style) {
  const { fill, secondary, cutout } = style
  const { shadow, shape: pole } = poleBase(style, 36, { shadowWidth: 13, top: 35.5, baseWidth: 18 })
  return {
    shadow,
    shape: `${pole}
      <rect x="17" y="9.5" width="38" height="27.5" rx="3.2" fill="${fill}"/>
      <rect x="20.5" y="13" width="13.5" height="8" rx="1.5" fill="${cutout}"/>
      <rect x="38" y="13" width="13.5" height="8" rx="1.5" fill="${cutout}"/>
      <rect x="20.5" y="24.5" width="13.5" height="8" rx="1.5" fill="${cutout}"/>
      <rect x="38" y="24.5" width="13.5" height="8" rx="1.5" fill="${cutout}"/>
      <rect x="33.8" y="36.5" width="4.4" height="7.5" rx="1.4" fill="${secondary}"/>`
  }
}

function nvrShape(style) {
  const { fill, secondary, cutout } = style
  return {
    shadow: `<ellipse cx="36" cy="47.1" rx="16" ry="2.2" fill="${style.shadow}" opacity="0.2"/>`,
    shape: `
      <rect x="18" y="15" width="36" height="20" rx="3" fill="${fill}"/>
      <rect x="22" y="34.5" width="28" height="10.2" rx="2.2" fill="${secondary}"/>
      <rect x="25" y="44.7" width="6" height="3.3" rx="1.2" fill="${secondary}"/>
      <rect x="41" y="44.7" width="6" height="3.3" rx="1.2" fill="${secondary}"/>
      <circle cx="24" cy="21.5" r="2" fill="${cutout}"/>
      <rect x="29" y="18.8" width="11" height="1.7" rx="0.85" fill="${cutout}"/>
      <rect x="29" y="22.2" width="11" height="1.7" rx="0.85" fill="${cutout}"/>
      <circle cx="47.2" cy="21.5" r="1.3" fill="${cutout}"/>
      <rect x="27" y="38.5" width="18" height="1.7" rx="0.85" fill="${cutout}"/>`
  }
}

function buildDeviceShape(type, style) {
  switch (type) {
    case 'gun':
      return gunShape(style)
    case 'gun_remote': {
      const base = gunShape(style)
      return { shadow: base.shadow, shape: `${remoteWaves(style, 1)}${base.shape}` }
    }
    case 'dome':
      return domeShape(style)
    case 'dome_remote': {
      const base = domeShape(style)
      return { shadow: base.shadow, shape: `${remoteWaves(style, 4)}${base.shape}` }
    }
    case 'ptz':
      return ptzShape(style)
    case 'panorama':
      return panoramaShape(style)
    case 'multi_split':
      return multiSplitShape(style)
    case 'nvr':
      return nvrShape(style)
    case 'single':
    case 'camera':
      return singleShape(style)
    case 'dual':
      return dualShape(style)
    default:
      return singleShape(style)
  }
}

// 生成某设备类型某状态的图标
export function getDeviceIcon(rawType, { online = true, selected = false } = {}) {
  const type = DICT_TYPE_MAP[String(rawType || '').toLowerCase()] || 'camera'
  const stateKey = selected ? (online ? 'selected' : 'offline_selected') : (online ? 'online' : 'offline')
  const style = STATE_STYLES[stateKey]
  const key = `${type}_${stateKey}`
  const haloId = `halo_${key}`
  const effectId = `effect_${key}`
  const effect = `
    <feDropShadow dx="0" dy="1.5" stdDeviation="1.1" flood-color="#14213D" flood-opacity="0.28"/>
    ${style.glow ? `<feDropShadow dx="0" dy="0" stdDeviation="${style.glowBlur || 2.6}" flood-color="${style.glowColor}"/>` : ''}`
  const defs = `<defs>
    <filter id="${haloId}" x="-35%" y="-35%" width="170%" height="170%" color-interpolation-filters="sRGB">
      <feMorphology in="SourceAlpha" operator="dilate" radius="1.8" result="expanded"/>
      <feFlood flood-color="#FFFFFF" result="white"/>
      <feComposite in="white" in2="expanded" operator="in" result="halo"/>
      <feMerge><feMergeNode in="halo"/><feMergeNode in="SourceGraphic"/></feMerge>
    </filter>
    <filter id="${effectId}" x="-35%" y="-35%" width="170%" height="170%" color-interpolation-filters="sRGB">${effect}</filter>
  </defs>`
  const { shadow, shape } = buildDeviceShape(type, style)
  const outlinedShape = `<g filter="url(#${haloId})">${shape}</g>`
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${ICON_WIDTH}" height="${ICON_HEIGHT}" viewBox="0 0 ${ICON_WIDTH} ${ICON_HEIGHT}" style="opacity:${style.opacity};overflow:visible;">${defs}${shadow}<g filter="url(#${effectId})">${outlinedShape}</g></svg>`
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
