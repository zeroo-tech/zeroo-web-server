/**
 * 双列侧栏菜单规范（一级 = 能力域，二级 = 业务页）。
 *
 * - 一级不含 path，仅作分组；点击一级默认跳到其首个二级页。
 * - 二级 path 必须与 vue-router 路由一致；未实现的路由先登记为「规划」，
 *   在实际落地对应功能时再挂 component（当前统一指向 PlaceholderPage）。
 * - id = 权限码，后续接入 RDAC 时按此过滤（见 utils/permission）。
 *
 * 能力域映射（对应 CLAUDE.md 业务切片）：
 * - app     应用：地图 / 报警 / 事件
 * - access  A 接入：设备 / 国标
 * - media   E 媒体：媒体节点 / 会话
 * - storage E 存储：基础设施 / 录制计划 / 云端录像
 * - org     C 目录：行政区划 / 业务分组
 * - ops     G 运维：接入鉴权 / 数据字典
 * - user    G 用户：用户 / 角色
 *
 * 已移除（不再迁回）：分屏监控 /live、插件管理 /plugins、资源监控 /dashboard、
 * 历史日志、实时日志、系统配置一级（数据字典并入运维）。
 */
export const primaryMenus = [
  {
    id: 'app',
    title: '应用管理',
    icon: 'el-icon-monitor',
    children: [
      { title: '电子地图', path: '/map', icon: 'el-icon-location' },
      { title: '报警管理', path: '/alarm', icon: 'el-icon-bell' },
      { title: '事件中心', path: '/events', icon: 'el-icon-document' }
    ]
  },
  {
    id: 'access',
    title: '接入管理',
    icon: 'el-icon-connection',
    children: [
      { title: '设备接入', path: '/devices', icon: 'el-icon-cpu' },
      { title: '国标配置', path: '/gbConfig', icon: 'el-icon-set-up' },
      { title: '插件管理', path: '/agents', icon: 'el-icon-connection', requiresPluginAccess: true }
    ]
  },
  {
    id: 'media',
    title: '媒体管理',
    icon: 'el-icon-video-play',
    children: [
      { title: '媒体节点', path: '/mediaServer', icon: 'el-icon-s-platform' },
      { title: '媒体会话', path: '/mediaSession', icon: 'el-icon-s-data' }
    ]
  },
  {
    id: 'storage',
    title: '存储管理',
    icon: 'el-icon-folder-opened',
    children: [
      { title: '基础设施', path: '/infra', icon: 'el-icon-s-cooperation' },
      { title: '存储节点', path: '/storageNode', icon: 'el-icon-coin' },
      { title: '录制计划', path: '/recordPlan', icon: 'el-icon-alarm-clock' },
      { title: '云端录像', path: '/cloudRecord', icon: 'el-icon-cloudy' }
    ]
  },
  {
    id: 'org',
    title: '组织管理',
    icon: 'el-icon-office-building',
    children: [
      { title: '行政区划', path: '/region', icon: 'el-icon-map-location' },
      { title: '业务分组', path: '/group', icon: 'el-icon-menu' }
    ]
  },
  {
    id: 'ops',
    title: '运维管理',
    icon: 'el-icon-s-tools',
    children: [
      { title: '接入鉴权', path: '/accessToken', icon: 'el-icon-key' },
      { title: '数据字典', path: '/dict', icon: 'el-icon-collection' }
    ]
  },
  {
    id: 'user',
    title: '用户管理',
    icon: 'el-icon-user',
    children: [
      { title: '用户列表', path: '/user', icon: 'el-icon-user-solid' },
      { title: '角色管理', path: '/role', icon: 'el-icon-s-check' }
    ]
  }
]

export function findPrimaryByPath(routePath) {
  const path = (routePath || '').split('?')[0]
  for (const item of primaryMenus) {
    if (item.path && (path === item.path || path.startsWith(item.path + '/'))) {
      return item
    }
    if (item.children) {
      const hit = item.children.find((c) => path === c.path || path.startsWith(c.path + '/'))
      if (hit) return item
    }
  }
  return primaryMenus[0]
}

export function findSecondaryByPath(primary, routePath) {
  if (!primary || !primary.children) return null
  const path = (routePath || '').split('?')[0]
  return primary.children.find((c) => path === c.path || path.startsWith(c.path + '/')) || primary.children[0]
}
