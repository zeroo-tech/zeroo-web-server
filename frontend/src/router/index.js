import Vue from 'vue'
import VueRouter from 'vue-router'
import store from '@/store'
import Layout from '@/layout'
import Login from '@/views/Login.vue'
import PlaceholderPage from '@/views/PlaceholderPage.vue'
import Devices from '@/views/devices/index.vue'
import Events from '@/views/events/index.vue'
import Alarm from '@/views/alarm/index.vue'
import Dict from '@/views/dict/index.vue'
import GBConfig from '@/views/gbConfig/index.vue'
import MediaServer from '@/views/mediaServer/index.vue'
import StorageNode from '@/views/storageNode/index.vue'
import MediaSession from '@/views/mediaSession/index.vue'
import RecordPlan from '@/views/recordPlan/index.vue'
import RecordPlanConfig from '@/views/recordPlan/RecordPlanConfig.vue'
import CloudRecord from '@/views/cloudRecord/index.vue'
import Infra from '@/views/infra/index.vue'
import MapView from '@/views/map/index.vue'
import Region from '@/views/region/index.vue'
import Group from '@/views/group/index.vue'
import UserList from '@/views/user/index.vue'
import RoleList from '@/views/role/index.vue'
import AccessToken from '@/views/accessToken/index.vue'
import AgentList from '@/views/agents/index.vue'
import { primaryMenus } from '@/layout/menu'

Vue.use(VueRouter)

// 已实现页面组件映射（按 path）。未列出的菜单项 → PlaceholderPage。
const implemented = {
  '/devices': Devices,
  '/agents': AgentList,
  '/events': Events,
  '/alarm': Alarm,
  '/map': MapView,
  '/dict': Dict,
  '/gbConfig': GBConfig,
  '/mediaServer': MediaServer,
  '/mediaSession': MediaSession,
  '/storageNode': StorageNode,
  '/recordPlan': RecordPlan,
  '/cloudRecord': CloudRecord,
  '/infra': Infra,
  '/region': Region,
  '/group': Group,
  '/user': UserList,
  '/role': RoleList,
  '/accessToken': AccessToken
}

// 由菜单规范自动生成业务子路由（二级菜单项 = 一个页面）。
function buildMenuRoutes() {
  const routes = []
  primaryMenus.forEach((primary) => {
    (primary.children || []).forEach((child) => {
      const component = implemented[child.path] || PlaceholderPage
      routes.push({
        path: child.path.replace(/^\//, ''),
        name: child.path.replace(/[^a-zA-Z0-9]/g, '_'),
        component,
        meta: { title: child.title, group: primary.title }
      })
    })
  })
  return routes
}

const routes = [
  { path: '/login', name: 'Login', component: Login, meta: { public: true, title: '登录' } },
  {
    // 刷新页签用的空跳板
    path: '/redirect/:path(.*)',
    component: Layout,
    hidden: true,
    children: [
      {
        path: '',
        component: {
          beforeCreate() {
            const { params, query } = this.$route
            const path = params.path
            this.$router.replace({ path: '/' + path, query })
          },
          render: (h) => h()
        }
      }
    ]
  },
  {
    path: '/',
    component: Layout,
    redirect: '/devices',
    children: buildMenuRoutes().concat([
      // 录像计划配置（独立详情页，非菜单项）：从 /recordPlan 行内"计划配置"进入。
      {
        path: 'recordPlan/config/:deviceId',
        name: 'RecordPlanConfig',
        component: RecordPlanConfig,
        meta: { title: '录像计划配置', group: '存储管理' }
      }
    ])
  },
  { path: '*', redirect: '/devices' }
]

const router = new VueRouter({
  mode: 'history',
  routes
})

router.beforeEach((to, from, next) => {
  const isLogin = store.getters.isLogin
  if (to.meta.public) {
    if (to.path === '/login' && isLogin) return next('/devices')
    return next()
  }
  if (!isLogin) {
    return next({ path: '/login', query: { redirect: to.fullPath } })
  }
  next()
})

export default router
