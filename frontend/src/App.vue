<template>
  <div id="app">
    <router-view />
  </div>
</template>

<script>
import { profile } from '@/api/auth'

export default {
  name: 'App',
  created() {
    // 有登录态时刷新一次用户资料（角色/权限码可能已被管理员调整）。
    const token = this.$store.state.token
    if (!token) return
    profile()
      .then((u) => {
        if (u) this.$store.commit('setAuth', { token, user: u })
      })
      .catch(() => {})
  }
}
</script>

<style>
html, body, #app {
  margin: 0;
  height: 100%;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif;
}
</style>
