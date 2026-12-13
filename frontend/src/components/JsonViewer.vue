<template>
  <div class="json-viewer">
    <div class="json-viewer__bar">
      <span class="json-viewer__badge">{{ parsed ? 'JSON' : '原文' }}</span>
      <el-button
        class="json-viewer__copy"
        type="text"
        size="mini"
        icon="el-icon-document-copy"
        @click="copy"
      >复制</el-button>
    </div>
    <pre v-if="formatted" class="json-viewer__body" :style="{ minHeight, maxHeight }">{{ formatted }}</pre>
    <pre v-else class="json-viewer__body is-empty" :style="{ minHeight, maxHeight }">—</pre>
  </div>
</template>

<script>
/**
 * JSON 格式化查看器（只读）：合法 JSON 缩进美化，非法内容按原文展示；右上角一键复制。
 * 字符串值若是内嵌 XML（如海康 alertXml）或内嵌 JSON，会自动展开成多行缩进，
 * 不再把整段报文压成一行转义文本。
 * 排障信息（原始报文 / 目标框）统一用它，禁止页面里再手写 <pre> 条。
 */
export default {
  name: 'JsonViewer',
  props: {
    // 原始字符串（可能是 JSON，也可能是 XML/纯文本）
    value: { type: String, default: '' },
    minHeight: { type: String, default: '240px' },
    maxHeight: { type: String, default: '520px' }
  },
  data() {
    return { parsed: false }
  },
  computed: {
    formatted() {
      const raw = (this.value || '').trim()
      if (!raw) return ''
      try {
        return formatJson(JSON.parse(raw), 0)
      } catch (e) {
        // 顶层不是 JSON：能认出 XML 就展开，否则原样
        return looksLikeXml(raw) ? prettyXml(raw) : raw
      }
    }
  },
  watch: {
    value: {
      immediate: true,
      handler(v) {
        const raw = (v || '').trim()
        this.parsed = false
        if (!raw) return
        try {
          JSON.parse(raw)
          this.parsed = true
        } catch (e) {
          this.parsed = false
        }
      }
    }
  },
  methods: {
    copy() {
      const text = this.formatted
      if (!text) return
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(
          () => this.$message.success('已复制'),
          () => this.fallbackCopy(text)
        )
      } else {
        this.fallbackCopy(text)
      }
    },
    fallbackCopy(text) {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      try {
        document.execCommand('copy')
        this.$message.success('已复制')
      } catch (e) {
        this.$message.warning('复制失败，请手动选择复制')
      }
      document.body.removeChild(ta)
    }
  }
}

const pad = (n) => '  '.repeat(n)

function looksLikeXml(s) {
  return /^<[a-zA-Z!?/]/.test(s.trim())
}

// JSON 值格式化：对象/数组缩进换行；字符串里的 XML / JSON 自动展开
function formatJson(v, depth) {
  if (Array.isArray(v)) {
    if (!v.length) return '[]'
    return '[\n' + v.map((x) => pad(depth + 1) + formatJson(x, depth + 1)).join(',\n') + '\n' + pad(depth) + ']'
  }
  if (v && typeof v === 'object') {
    const keys = Object.keys(v)
    if (!keys.length) return '{}'
    return '{\n' +
      keys.map((k) => pad(depth + 1) + JSON.stringify(k) + ': ' + formatJson(v[k], depth + 1)).join(',\n') +
      '\n' + pad(depth) + '}'
  }
  if (typeof v === 'string') return formatString(v, depth)
  return JSON.stringify(v)
}

// 字符串值：内嵌 XML / JSON 展开成多行（保持可读，非严格 JSON 文本）
function formatString(s, depth) {
  const raw = s.trim()
  if (raw && looksLikeXml(raw) && raw.indexOf('</') > 0) {
    return quoteBlock(prettyXml(raw), depth)
  }
  if (raw && (raw[0] === '{' || raw[0] === '[')) {
    try {
      return formatJson(JSON.parse(raw), depth)
    } catch (e) { /* 不是 JSON，按普通字符串处理 */ }
  }
  return JSON.stringify(s)
}

// 把多行块放进字符串引号里：首行接引号，后续行按缩进对齐
function quoteBlock(block, depth) {
  const lines = block.split('\n')
  const cont = pad(depth + 2)
  return '"' + lines[0] + (lines.length > 1 ? '\n' + lines.slice(1).map((l) => (l ? cont + l : l)).join('\n') : '') + '"'
}

// 轻量 XML 美化：按标签缩进，叶子标签 <tag>text</tag> 保持一行
function prettyXml(xml) {
  const src = xml.replace(/<!--[\s\S]*?-->/g, '').replace(/\r\n?/g, '\n')
  const tokens = src.split(/(<[^>]*>)/).filter((t) => t !== '')
  const out = []
  let depth = 0
  for (let i = 0; i < tokens.length; i++) {
    const t = tokens[i]
    const tag = t.trim()
    if (!tag) continue // 标签间空白
    if (/^<\?/.test(tag) || /^<!/.test(tag)) {
      out.push(pad(depth) + tag)
    } else if (/^<\//.test(tag)) {
      depth = Math.max(0, depth - 1)
      out.push(pad(depth) + tag)
    } else if (/^<[^>]*\/>$/.test(tag)) {
      out.push(pad(depth) + tag)
    } else if (/^</.test(tag)) {
      // 叶子：<tag>text</tag> 合并一行
      const next = tokens[i + 1]
      const after = tokens[i + 2]
      if (
        next !== undefined && next.trim() !== '' && !/^\s*</.test(next) &&
        after !== undefined && /^<\//.test(after.trim())
      ) {
        out.push(pad(depth) + tag + next.trim() + after.trim())
        i += 2
        continue
      }
      out.push(pad(depth) + tag)
      depth++
    } else {
      out.push(pad(depth) + tag)
    }
  }
  return out.join('\n')
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.json-viewer {
  position: relative;
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  background: $pageBg;
  overflow: hidden;
}
.json-viewer__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 2px $space2 2px $space3;
  border-bottom: 1px solid $borderColor;
  background: $surface;
}
.json-viewer__badge {
  font-size: $fontSizeXs;
  color: $textHint;
  letter-spacing: 0.5px;
}
.json-viewer__copy { padding: 0; }
.json-viewer__body {
  margin: 0;
  padding: $space3;
  overflow: auto;
  font-family: Consolas, Monaco, 'Courier New', monospace;
  font-size: $fontSizeXs;
  line-height: 1.6;
  color: $textMain;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  &.is-empty { color: $textDisabled; }
}
</style>
