<template>
  <div class="app-container">
    <div class="app-card">
      <el-empty :description="`「${title}」功能尚未实现`">
        <p class="hint">该页面已在菜单规范中登记，接入对应业务功能后即可使用。</p>
      </el-empty>
    </div>
  </div>
</template>

<script>
export default {
  name: 'PlaceholderPage',
  computed: {
    title() {
      return (this.$route.meta && this.$route.meta.title) || '该功能'
    }
  }
}
</script>

<style scoped>
.hint {
  color: #80868b;
  font-size: 13px;
}
</style>
