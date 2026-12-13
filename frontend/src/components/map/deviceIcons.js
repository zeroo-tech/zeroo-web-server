// 电子地图设备图标规范与生成器（唯一来源，见 docs/zws本体模型.md §3-8）。
// 移植自设计规范 HTML：9 类设备图形 × 4 种状态，统一底边中点锚点（图形底边对齐 y=36），状态切换零位移。
// 说明：规范 HTML 为深色预览，「在线」为白色；本项目底图为高德浅色，故用设计令牌把主体色调为
//      在线=深蓝、选中=品牌蓝、离线=灰，图形/四态/锚点完全一致。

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

// 状态视觉（配色映射到设计令牌；cutout = 镜头/镂空）
const STATE_STYLES = {
  online: { fill: '#2B3A55', cutout: '#FFFFFF', glow: false, opacity: 1 },
  offline: { fill: '#9AA0A6', cutout: '#FFFFFF', glow: false, opacity: 0.95 },
  selected: { fill: '#1A73E8', cutout: '#FFFFFF', glow: true, glowColor: 'rgba(26,115,232,0.85)', opacity: 1 },
  offline_selected: { fill: '#94A3B8', cutout: '#FFFFFF', glow: true, glowColor: 'rgba(148,163,184,0.7)', opacity: 1 }
}

// 各类图形（48×40 画布，panorama 56×40；图形底边严格落于 y=36）
function buildDeviceShape(type, style) {
  const { fill, cutout } = style
  const remoteWaves = `
    <path d="M13.5 11.5 C11.5 13.5 11.5 16.5 13.5 18.5 M11 9.5 C8 12.5 8 17.5 11 20.5" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none" />
    <path d="M34.5 11.5 C36.5 13.5 36.5 16.5 34.5 18.5 M37 9.5 C40 12.5 40 17.5 37 20.5" stroke="${fill}" stroke-width="1.8" stroke-linecap="round" fill="none" />`

  switch (type) {
    case 'gun':
      return `
        <path d="M11 16 L32 16 L30 25 L11 25 Z" fill="${fill}" />
        <polygon points="33,17.5 38,15.5 38,25.5 33,23.5" fill="${fill}" />
        <path d="M16 25 L20 25 L17 36 L13 36 Z" fill="${fill}" />
        <rect x="11" y="34.5" width="9" height="1.5" rx="0.75" fill="${fill}" />`
    case 'dome':
      return `
        <path d="M11 22 C11 14.5 16.8 10 24 10 C31.2 10 37 14.5 37 22 Z" fill="${fill}" />
        <path d="M13 24 L35 24 C34.2 31.2 29.8 36 24 36 C18.2 36 13.8 31.2 13 24 Z" fill="${fill}" />
        <circle cx="24" cy="29.5" r="3.4" fill="${cutout}" />
        <circle cx="24" cy="29.5" r="1.5" fill="${fill}" />`
    case 'ptz':
      return `
        <rect x="14" y="10" width="20" height="5" rx="1.5" fill="${fill}" />
        <rect x="15.5" y="16.5" width="17" height="6" rx="1" fill="${fill}" />
        <path d="M16 24 L32 24 C32 31 28.6 36 24 36 C19.4 36 16 31 16 24 Z" fill="${fill}" />
        <circle cx="24" cy="29.5" r="3.6" fill="${cutout}" />
        <circle cx="24" cy="29.5" r="1.6" fill="${fill}" />`
    case 'gun_remote':
      return `
        ${remoteWaves}
        <rect x="16" y="16" width="5" height="3" rx="1" fill="${fill}" />
        <rect x="14" y="20" width="20" height="16" rx="3" fill="${fill}" />
        <circle cx="24" cy="28" r="4.2" fill="${cutout}" />
        <circle cx="24" cy="28" r="2" fill="${fill}" />
        <circle cx="30" cy="23.5" r="1.2" fill="${cutout}" />`
    case 'dome_remote':
      return `
        ${remoteWaves}
        <path d="M13 36 C13 23.5 17.8 18 24 18 C30.2 18 35 23.5 35 36 Z" fill="${fill}" />
        <circle cx="24" cy="28.5" r="4.2" fill="${cutout}" />
        <circle cx="24" cy="28.5" r="1.8" fill="${fill}" />`
    case 'panorama':
      return `
        <rect x="3" y="20" width="50" height="16" rx="8" fill="${fill}" />
        <circle cx="11.5" cy="28" r="3.1" fill="${cutout}" /><circle cx="11.5" cy="28" r="1.3" fill="${fill}" />
        <circle cx="19.2" cy="28" r="3.1" fill="${cutout}" /><circle cx="19.2" cy="28" r="1.3" fill="${fill}" />
        <circle cx="28" cy="28" r="4.2" fill="${cutout}" /><circle cx="28" cy="28" r="1.9" fill="${fill}" />
        <circle cx="36.8" cy="28" r="3.1" fill="${cutout}" /><circle cx="36.8" cy="28" r="1.3" fill="${fill}" />
        <circle cx="44.5" cy="28" r="3.1" fill="${cutout}" /><circle cx="44.5" cy="28" r="1.3" fill="${fill}" />`
    case 'multi_split':
      return `
        <rect x="13" y="14" width="10" height="10" rx="1.5" fill="${fill}" />
        <rect x="25" y="14" width="10" height="10" rx="1.5" fill="${fill}" />
        <rect x="13" y="26" width="10" height="10" rx="1.5" fill="${fill}" />
        <rect x="25" y="26" width="10" height="10" rx="1.5" fill="${fill}" />`
    case 'nvr':
      return `
        <rect x="11" y="15" width="26" height="14" rx="2.5" fill="${fill}" />
        <rect x="14" y="31" width="20" height="5" rx="1" fill="${fill}" />
        <circle cx="16" cy="21.5" r="1.9" fill="${cutout}" />
        <rect x="20" y="19.7" width="8" height="1.5" rx="0.75" fill="${cutout}" />
        <rect x="20" y="23" width="8" height="1.5" rx="0.75" fill="${cutout}" />
        <circle cx="32.5" cy="21.5" r="1.1" fill="${cutout}" />
        <rect x="17" y="33.1" width="14" height="1.4" rx="0.7" fill="${cutout}" />`
    case 'camera':
    default:
      return `
        <path d="M18 16 L20.5 13 L27.5 13 L30 16 L34 16 C35.6 16 37 17.4 37 19 L37 33 C37 34.6 35.6 36 34 36 L14 36 C12.4 36 11 34.6 11 33 L11 19 C11 17.4 12.4 16 14 16 Z" fill="${fill}" />
        <circle cx="24" cy="26" r="5.5" fill="${cutout}" />
        <circle cx="24" cy="26" r="2.6" fill="${fill}" />
        <circle cx="32.5" cy="20" r="1.2" fill="${cutout}" />`
  }
}

// 生成某设备类型某状态的图标
export function getDeviceIcon(rawType, { online = true, selected = false } = {}) {
  const type = DICT_TYPE_MAP[String(rawType || '').toLowerCase()] || 'camera'
  const stateKey = selected ? (online ? 'selected' : 'offline_selected') : (online ? 'online' : 'offline')
  const style = STATE_STYLES[stateKey]
  const width = type === 'panorama' ? 56 : 48
  const height = 40 // 底部留辉光余量；图形底边在 y=36
  const filterId = `glow_${type}_${stateKey}`
  const defs = style.glow
    ? `<defs><filter id="${filterId}" x="-30%" y="-30%" width="160%" height="160%"><feDropShadow dx="0" dy="0" stdDeviation="2.6" flood-color="${style.glowColor}" /></filter></defs>`
    : ''
  const groupAttr = style.glow ? `filter="url(#${filterId})"` : ''
  const shape = buildDeviceShape(type, style)
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" style="opacity:${style.opacity};overflow:visible;">${defs}<g ${groupAttr}>${shape}</g></svg>`
  return {
    type,
    state: stateKey,
    svg,
    dataUrl: 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg),
    width,
    height,
    // OpenLayers 使用分数锚点：图形底边 y=36 / 画布高 40
    anchor: [0.5, 36 / height]
  }
}

// —— 地图页便捷封装 ——
// OpenLayers Icon 用分数锚点；本套图形底边对齐 y=36（画布高 40）→ [0.5, 0.9]
export const ICON_ANCHOR = [0.5, 36 / 40]

export function iconSrc(deviceType, online, selected) {
  return getDeviceIcon(deviceType, { online: !!online, selected: !!selected }).dataUrl
}

export { DICT_TYPE_MAP, STATE_STYLES }
