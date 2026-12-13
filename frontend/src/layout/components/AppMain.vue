<template>
  <section class="app-main">
    <transition name="fade-transform" mode="out-in">
      <KeepAlive :include="cachedViews">
        <router-view :key="key" />
      </KeepAlive>
    </transition>
    <!-- 全局唯一播放器宿主：所有页面经 this.$player 调起 -->
    <player-host />
  </section>
</template>

<script>
import PlayerHost from '@/components/player/PlayerHost.vue'

export default {
  name: 'AppMain',
  components: { PlayerHost },
  computed: {
    key() {
      return this.$route.path
    },
    cachedViews() {
      return this.$store.state.tagsView.cachedViews
    }
  }
}
</script>

<style scoped>
.app-main {
  min-height: calc(100vh - 90px);
  width: 100%;
  position: relative;
  overflow: hidden;
  background: #f8f9fa;
}
.fixed-header + .app-main {
  padding-top: 50px;
}
</style>
