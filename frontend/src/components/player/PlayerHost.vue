<template>
  <PlayerDialog :visible.sync="state.visible" :channel="state.channel" :direct-url="state.directUrl" :clip="state.clip" />
</template>

<script>
import PlayerDialog from './PlayerDialog.vue'
import { playerState } from './index'

// 全局唯一的播放器宿主：挂在布局层，所有页面经 this.$player 调起。
export default {
  name: 'PlayerHost',
  components: { PlayerDialog },
  data() {
    return { state: playerState }
  }
}
</script>
