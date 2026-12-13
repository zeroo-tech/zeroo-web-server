import Vue from 'vue'
import ElementUI from 'element-ui'
import 'element-ui/lib/theme-chalk/index.css'
import '@/styles/index.scss'

import App from './App.vue'
import router from './router'
import store from './store'
import playerPlugin from '@/components/player'
import PageHeader from '@/components/PageHeader.vue'
import JsonViewer from '@/components/JsonViewer.vue'

Vue.use(ElementUI)
// 全局 web 播放器模块：任意页面 this.$player.open(...) / openUrl(...)
Vue.use(playerPlugin)
// 全局页头组件：一级页 <page-header title="…">，子页面加 back + @back（见 docs §4）
Vue.component('PageHeader', PageHeader)
// 全局 JSON 查看器：排障原始报文/目标框统一格式化展示（见 docs §7）
Vue.component('JsonViewer', JsonViewer)
Vue.config.productionTip = false

new Vue({
  router,
  store,
  render: (h) => h(App)
}).$mount('#app')
