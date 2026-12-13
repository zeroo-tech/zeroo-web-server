<template>
  <div
    class="dual-sidebar"
    :class="{ 'is-collapse': isCollapse, 'has-secondary': showSecondary }"
    :style="sidebarStyle"
  >
    <div class="primary-rail">
      <div class="brand" @click="goHome">
        <span v-if="!isCollapse" class="brand-text">zws</span>
        <span v-else class="brand-dot">z</span>
      </div>
      <el-scrollbar class="primary-scroll">
        <div
          v-for="item in menus"
          :key="item.id"
          class="primary-item"
          :class="{ active: activePrimary && activePrimary.id === item.id }"
          :title="item.title"
          @click="onPrimaryClick(item)"
        >
          <i :class="[item.icon, 'primary-icon']" />
          <span v-if="!isCollapse" class="primary-label">{{ item.title }}</span>
        </div>
      </el-scrollbar>
    </div>

    <div v-show="showSecondary" class="secondary-panel">
      <div class="secondary-header">
        <span class="secondary-title">{{ activePrimary ? activePrimary.title : '' }}</span>
      </div>
      <el-scrollbar class="secondary-scroll">
        <router-link
          v-for="child in secondaryItems"
          :key="child.path"
          :to="child.path"
          class="secondary-item"
          :class="{ active: isSecondaryActive(child.path) }"
        >
          <span class="icon-wrap">
            <i :class="[child.icon, 'secondary-icon']" />
          </span>
          <span class="secondary-label">{{ child.title }}</span>
        </router-link>
      </el-scrollbar>
    </div>

    <div
      v-if="showSecondary && !isCollapse"
      class="resize-handle"
      title="拖动调整宽度"
      @mousedown="startResize"
    />
  </div>
</template>

<script>
import { primaryMenus, findPrimaryByPath } from '@/layout/menu'
import { filterMenusByPerm } from '@/utils/permission'

export default {
  name: 'Sidebar',
  data() {
    return {
      activePrimary: null,
      resizing: false
    }
  },
  computed: {
    sidebar() {
      return this.$store.state.app.sidebar
    },
    menus() {
      const user = this.$store.state.user
      const base = filterMenusByPerm(primaryMenus, user ? user.perms : null)
      const pluginAccess = this.$store.getters.pluginAccess
      return base
        .map((m) => {
          if (!Array.isArray(m.children)) return m
          const children = m.children.filter((c) => !c.requiresPluginAccess || pluginAccess)
          return { ...m, children }
        })
        .filter((m) => !Array.isArray(m.children) || m.children.length > 0)
    },
    isCollapse() {
      return !this.sidebar.opened
    },
    showSecondary() {
      return (
        !this.isCollapse &&
        this.activePrimary &&
        Array.isArray(this.activePrimary.children) &&
        this.activePrimary.children.length > 0
      )
    },
    secondaryItems() {
      return (this.activePrimary && this.activePrimary.children) || []
    },
    activeSecondaryPath() {
      const current = this.$route.path
      let matched = ''
      this.secondaryItems.forEach((item) => {
        if (!item.path) return
        const isMatch = current === item.path || current.startsWith(item.path + '/')
        if (isMatch && item.path.length > matched.length) matched = item.path
      })
      return matched
    },
    primaryWidth() {
      return this.isCollapse ? 64 : 84
    },
    secondaryWidth() {
      return this.showSecondary ? this.sidebar.secondaryWidth || 176 : 0
    },
    totalWidth() {
      return this.primaryWidth + this.secondaryWidth
    },
    sidebarStyle() {
      return {
        width: this.totalWidth + 'px',
        '--primary-width': this.primaryWidth + 'px',
        '--secondary-width': this.secondaryWidth + 'px'
      }
    }
  },
  watch: {
    $route: {
      immediate: true,
      handler(route) {
        this.syncActive(route.path)
      }
    },
    totalWidth(val) {
      this.$store.dispatch('app/setSidebarWidth', val)
    },
    showSecondary() {
      this.$store.dispatch('app/setSidebarWidth', this.totalWidth)
    }
  },
  beforeDestroy() {
    this.stopResize()
  },
  methods: {
    syncActive(path) {
      const hit = findPrimaryByPath(path)
      this.activePrimary = this.menus.find((m) => m.id === (hit && hit.id)) || this.menus[0] || null
      this.$store.dispatch('app/setSidebarWidth', this.totalWidth)
    },
    goHome() {
      const first = this.menus && this.menus[0]
      if (!first) return
      const path = first.path || (first.children && first.children[0] && first.children[0].path)
      if (path) this.$router.push(path)
    },
    isSecondaryActive(path) {
      return path === this.activeSecondaryPath
    },
    onPrimaryClick(item) {
      this.activePrimary = item
      if (item.path) {
        if (this.$route.path !== item.path) this.$router.push(item.path)
        return
      }
      if (item.children && item.children.length) {
        const first = item.children[0]
        const alreadyIn = item.children.some(
          (c) => this.$route.path === c.path || this.$route.path.startsWith(c.path + '/')
        )
        if (!alreadyIn) this.$router.push(first.path)
      }
    },
    startResize(e) {
      this.resizing = true
      const startX = e.clientX
      const startW = this.sidebar.secondaryWidth || 176
      const onMove = (ev) => {
        const next = Math.min(280, Math.max(140, startW + (ev.clientX - startX)))
        this.$store.dispatch('app/setSecondaryWidth', next)
      }
      const onUp = () => {
        this.stopResize()
        document.removeEventListener('mousemove', onMove)
        document.removeEventListener('mouseup', onUp)
      }
      document.addEventListener('mousemove', onMove)
      document.addEventListener('mouseup', onUp)
    },
    stopResize() {
      this.resizing = false
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.dual-sidebar {
  display: flex;
  height: 100%;
  position: relative;
  background: $surface;
  box-shadow: 2px 0 8px rgba(60, 64, 67, 0.06);
  overflow: hidden;
  user-select: none;
}

.primary-rail {
  width: var(--primary-width, #{$primaryRailWidth});
  flex-shrink: 0;
  background: $surface;
  border-right: 1px solid $borderColor;
  display: flex;
  flex-direction: column;
  color: $textSub;
}

.brand {
  height: 56px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  border-bottom: 1px solid $borderColor;
  flex-shrink: 0;

  .brand-text {
    font-size: 15px;
    font-weight: 700;
    letter-spacing: 1px;
    color: $brandBlue;
  }

  .brand-dot {
    font-size: 18px;
    font-weight: 700;
    color: $brandBlue;
  }
}

.primary-scroll {
  flex: 1;
  height: 0;

  ::v-deep .el-scrollbar__wrap {
    overflow-x: hidden;
  }
}

.primary-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  min-height: 64px;
  padding: 10px 6px;
  cursor: pointer;
  color: $textSub;
  transition: background 0.2s, color 0.2s;

  &:hover {
    background: $menuHover;
    color: $textMain;
  }

  &.active {
    background: $activeBg;
    color: $brandBlue;
    box-shadow: inset 3px 0 0 $brandBlue;
  }

  .primary-icon {
    font-size: 22px;
    width: 22px;
    height: 22px;
    line-height: 22px;
  }

  .primary-label {
    font-size: $fontSizeSm;
    line-height: 1.2;
    text-align: center;
    max-width: 72px;
  }
}

.secondary-panel {
  width: var(--secondary-width, #{$secondaryPanelWidth});
  flex-shrink: 0;
  background: $pageBg;
  border-right: 1px solid $borderColor;
  display: flex;
  flex-direction: column;
}

.secondary-header {
  height: 56px;
  display: flex;
  align-items: center;
  padding: 0 $space4;
  border-bottom: 1px solid $borderColor;
  flex-shrink: 0;

  .secondary-title {
    font-size: $fontSizeSm;
    font-weight: 600;
    color: $textMain;
  }
}

.secondary-scroll {
  flex: 1;
  height: 0;
  padding: $space2 0;

  ::v-deep .el-scrollbar__wrap {
    overflow-x: hidden;
  }
}

.secondary-item {
  display: flex !important;
  flex-direction: row;
  align-items: center;
  justify-content: flex-start;
  gap: $space3;
  box-sizing: border-box;
  height: 44px;
  min-height: 44px;
  margin: 4px 10px;
  padding: 0 10px 0 8px;
  border-radius: $radiusMd;
  color: $textSub;
  font-size: $fontSizeSm;
  font-weight: 400;
  line-height: 44px;
  background: transparent;
  transition: background 0.15s ease, color 0.15s ease;

  &:hover {
    background: $menuHover;
    color: $textMain;

    .icon-wrap {
      color: $textMain;
    }
  }

  &.active {
    background: $activeBg;
    color: $brandBlue;

    .icon-wrap,
    .secondary-label,
    .secondary-icon {
      color: inherit;
    }
  }

  .icon-wrap {
    width: 28px;
    height: 28px;
    border-radius: 7px;
    background: transparent;
    color: $textSub;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 28px;
    transition: color 0.15s ease;
  }

  .secondary-icon {
    font-size: 16px;
    width: 16px;
    height: 16px;
    line-height: 16px;
  }

  .secondary-label {
    flex: 1;
    min-width: 0;
    height: 44px;
    line-height: 44px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-align: left;
  }
}

.resize-handle {
  position: absolute;
  top: 0;
  right: 0;
  width: 4px;
  height: 100%;
  cursor: col-resize;
  z-index: 2;

  &:hover,
  &:active {
    background: rgba(26, 115, 232, 0.35);
  }
}

.is-collapse {
  .primary-item {
    min-height: 52px;
    padding: 8px 4px;
  }
}
</style>
