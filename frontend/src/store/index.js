import Vue from 'vue'
import Vuex from 'vuex'
import app from './modules/app'
import settings from './modules/settings'
import tagsView from './modules/tagsView'

Vue.use(Vuex)

const TOKEN_KEY = 'zws_token'
const USER_KEY = 'zws_user'

function readUser() {
  try {
    return JSON.parse(localStorage.getItem(USER_KEY)) || null
  } catch (e) {
    return null
  }
}

export default new Vuex.Store({
  modules: {
    app,
    settings,
    tagsView
  },
  state: {
    token: localStorage.getItem(TOKEN_KEY) || '',
    user: readUser(),
    // 服务端能力位（登录后由 Layout 拉取 /server/capabilities 填充）。
    capability: { pluginAccess: false }
  },
  getters: {
    isLogin: (state) => !!state.token,
    pluginAccess: (state) => !!(state.capability && state.capability.pluginAccess)
  },
  mutations: {
    setAuth(state, { token, user }) {
      state.token = token
      state.user = user
      localStorage.setItem(TOKEN_KEY, token)
      localStorage.setItem(USER_KEY, JSON.stringify(user))
    },
    setCapability(state, cap) {
      state.capability = { pluginAccess: false, ...(cap || {}) }
    },
    clearAuth(state) {
      state.token = ''
      state.user = null
      state.capability = { pluginAccess: false }
      localStorage.removeItem(TOKEN_KEY)
      localStorage.removeItem(USER_KEY)
    }
  },
  actions: {
    logout({ commit }) {
      commit('clearAuth')
    }
  }
})
