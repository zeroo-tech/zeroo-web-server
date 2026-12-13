<template>
  <div class="page-header">
    <!-- 子页面（钻取进入）带返回箭头；一级菜单页只显示标题 -->
    <el-page-header v-if="back" class="page-header-back" :content="title" @back="$emit('back')" />
    <span v-else class="page-header-title">{{ title }}</span>
    <!-- 只读标识（协议标签、状态徽标等）；页头不放任何操作按钮 -->
    <slot name="extra" />
  </div>
</template>

<script>
// 页面页头：全站唯一页头组件，只表达"我在哪"，不承载操作。
// 见 docs/zws本体模型.md §4.10：
// - 一级菜单页：<page-header title="媒体节点" />；
// - 子页面（从列表钻取、非菜单项）：加 back 并监听 @back，标题写「子页名称 · 父对象」；
// - 操作按钮一律不进页头：列表操作放正文顶部工具栏，表单保存放底部操作栏。
export default {
  name: 'PageHeader',
  props: {
    title: { type: String, default: '' },
    back: { type: Boolean, default: false }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.page-header {
  display: flex;
  align-items: center;
  gap: $space3;
  margin-bottom: $space3;
}
.page-header-title {
  font-size: 15px;
  font-weight: 600;
  color: $textMain;
}
// 返回箭头与标题统一为"返回 + 子页名称"的页头样式（与《通道列表》一致）
.page-header-back ::v-deep .el-page-header__content {
  font-size: 15px;
  font-weight: 600;
  color: $textMain;
}
</style>
