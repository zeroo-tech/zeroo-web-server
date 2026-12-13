<template>
  <div class="app-container">
    <div class="app-card dashboard-welcome">
      <h2 class="title">欢迎使用 zws-web-base</h2>
      <p class="sub">当前已完成登录与整体框架（双列侧栏 / 页签 / 顶栏 / 视觉规范）。</p>
      <el-divider />
      <p class="sub">从左侧菜单进入各业务域。尚未实现的功能显示为占位页，逐一接入。</p>
    </div>
  </div>
</template>

<script>
export default {
  name: 'Dashboard'
}
</script>

<style scoped>
@import '@/styles/variables.scss';

.title {
  color: $textMain;
  font-size: 20px;
}
.sub {
  color: $textSub;
  font-size: 14px;
  margin: 8px 0;
}
</style>
