<template>
  <div>
    <device-list v-show="!channelCtx" @open-channels="openChannels" />
    <channel-panel v-if="channelCtx" :device="channelCtx" @back="channelCtx = null" />
  </div>
</template>

<script>
import DeviceList from './DeviceList.vue'
import ChannelPanel from './ChannelPanel.vue'

export default {
  name: 'Devices',
  components: { DeviceList, ChannelPanel },
  data() {
    return {
      channelCtx: null
    }
  },
  methods: {
    openChannels(row) {
      this.channelCtx = { id: row.id, name: row.name, protocol: row.protocol }
    }
  }
}
</script>
