<template>
  <Teleport to="body">
    <Transition name="cp-fade">
      <div v-if="visible" class="cp-mask" @click.self="close">
        <div class="cp-box" role="dialog" aria-modal="true" :aria-label="isUser ? '插入用户卡片' : '插入文章卡片'">
          <header class="cp-head">
            <h3 class="cp-title">{{ isUser ? '插入用户卡片' : '插入文章卡片' }}</h3>
            <button type="button" class="cp-close" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <div class="cp-search">
            <FormInput
              v-model="keyword"
              type="search"
              :placeholder="isUser ? '搜索昵称或用户号' : '搜索文章标题'"
              @keyup.enter="searchNow" />
            <button type="button" class="btn btn-primary btn-sm" :disabled="loading" @click="searchNow">搜索</button>
          </div>

          <div class="cp-body">
            <div v-if="loading" class="cp-state"><span class="spinner" /> 搜索中...</div>
            <div v-else-if="!searched" class="cp-state is-empty">
              <i class="bi" :class="isUser ? 'bi-person-badge' : 'bi-file-earmark-text'" aria-hidden="true" />
              <span>{{ isUser ? '输入昵称，找到要插入的用户' : '输入标题，找到要插入的文章' }}</span>
            </div>
            <div v-else-if="!list.length" class="cp-state is-empty">
              <i class="bi bi-search" aria-hidden="true" />
              <span>没有找到匹配的结果</span>
              <small>换个关键词再试试</small>
            </div>
            <ul v-else class="cp-list">
              <li v-for="item in list" :key="item.id" class="cp-item">
                <img
                  v-if="isUser && item.avatar"
                  :src="fullUrl(item.avatar)"
                  class="cp-avatar"
                  alt=""
                  loading="lazy" />
                <i v-else class="bi cp-icon" :class="isUser ? 'bi-person-circle' : 'bi-file-earmark-text'" />
                <div class="cp-main">
                  <strong class="cp-name">
                    <template v-for="(part, idx) in highlightParts(titleOf(item))" :key="idx">
                      <mark v-if="part.hit" class="cp-hit">{{ part.text }}</mark>
                      <template v-else>{{ part.text }}</template>
                    </template>
                  </strong>
                  <small class="cp-desc">{{ descOf(item) }}</small>
                </div>
                <button type="button" class="btn btn-sm btn-primary" @click="choose(item)">插入</button>
              </li>
            </ul>
          </div>

          <footer class="cp-foot">
            <span class="cp-meta">{{ searched ? `找到 ${list.length} 条结果` : '点击「插入」后光标处会出现卡片' }}</span>
            <button type="button" class="btn btn-sm" @click="close">关闭</button>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
/**
 * 正文卡片选择器：按关键词搜索用户 / 文章，选中后把短代码交回编辑器。
 *
 * 搜索走 GET search/users 与 search/article（普通用户可用，不需要后台权限）；
 * 后端命中词会包 <mark>，这里按文本片段渲染，绝不 v-html。
 */
import { computed, ref, watch } from 'vue'
import FormInput from '@/components/form/FormInput.vue'
import { call } from '@/api/request'
import { getFullUrl } from '@/utils/runtimeConfig'

const props = defineProps({
  visible: { type: Boolean, default: false },
  // 'user' | 'article'
  kind: { type: String, default: 'user' }
})
const emit = defineEmits(['update:visible', 'select'])

const isUser = computed(() => props.kind !== 'article')
const keyword = ref('')
const list = ref([])
const loading = ref(false)
const searched = ref(false)
let timer = null

watch(
  () => [props.visible, props.kind],
  ([visible, kind]) => {
    if (!visible) return
    keyword.value = ''
    list.value = []
    searched.value = false
    loading.value = false
  }
)

function close() {
  emit('update:visible', false)
}

function fullUrl(url) {
  return getFullUrl(url)
}

// 后端可能返回 <mark> 高亮：拆成文本片段，既保留高亮又不执行用户输入的 HTML
function highlightParts(text) {
  const raw = String(text ?? '')
  const parts = []
  const re = /<mark>([\s\S]*?)<\/mark>/gi
  let last = 0
  let match
  while ((match = re.exec(raw)) !== null) {
    if (match.index > last) parts.push({ text: raw.slice(last, match.index), hit: false })
    parts.push({ text: match[1], hit: true })
    last = re.lastIndex
  }
  if (last < raw.length) parts.push({ text: raw.slice(last), hit: false })
  return parts
}

function plain(text) {
  return String(text ?? '').replace(/<mark>|<\/mark>/gi, '')
}

function titleOf(item) {
  return plain(isUser.value ? item.nickname : item.title) || (isUser.value ? `用户 #${item.id}` : `文章 #${item.id}`)
}

function descOf(item) {
  if (isUser.value) {
    return plain(item.description || '') || (item.user_no ? `用户号 ${item.user_no}` : '')
  }
  return plain(item.abstract || item.snippet || '') || `文章 #${item.id}`
}

async function runSearch() {
  const kw = keyword.value.trim()
  if (!kw) {
    list.value = []
    searched.value = false
    return
  }
  loading.value = true
  searched.value = true
  try {
    const res = await call('search', isUser.value ? 'users' : 'article', {
      method: 'GET',
      params: { keyword: kw, page: 1, limit: 20 }
    })
    const arr = res.data?.data || res.data
    list.value = Array.isArray(arr) ? arr.filter((item) => Number(item.id) > 0) : []
  } catch {
    list.value = []
  } finally {
    loading.value = false
  }
}

function searchNow() {
  clearTimeout(timer)
  runSearch()
}

function choose(item) {
  // 只回传 ID：展示信息由渲染层按 ID 拉取，正文里不写死昵称 / 标题
  emit('select', {
    kind: isUser.value ? 'user' : 'article',
    id: Number(item.id)
  })
  close()
}
</script>

<style scoped>
.cp-mask {
  position: fixed;
  inset: 0;
  z-index: 3500;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}
.cp-box {
  width: min(560px, 100%);
  max-height: min(80vh, 640px);
  display: flex;
  flex-direction: column;
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-md);
  overflow: hidden;
}
.cp-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 16px;
  border-bottom: 1px solid var(--border-soft);
}
.cp-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}
.cp-close {
  border: none;
  background: transparent;
  color: var(--text-muted);
  font-size: 16px;
  cursor: pointer;
}
.cp-search {
  display: flex;
  gap: 8px;
  padding: 12px 16px;
}
.cp-body {
  flex: 1;
  min-height: 160px;
  overflow-y: auto;
  padding: 0 16px;
}
.cp-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 160px;
  color: var(--text-light);
  font-size: 13px;
}
.cp-state.is-empty .bi {
  font-size: 28px;
}
.cp-state small {
  font-size: 11px;
}
.cp-list {
  margin: 0 0 12px;
  padding: 0;
  list-style: none;
}
.cp-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 4px;
  border-bottom: 1px solid var(--border-soft);
}
.cp-avatar,
.cp-icon {
  width: 34px;
  height: 34px;
  flex-shrink: 0;
  border-radius: 50%;
  object-fit: cover;
}
.cp-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--bg-muted);
  color: var(--text-muted);
  font-size: 18px;
}
.cp-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.cp-name {
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cp-hit {
  background: var(--accent-soft);
  color: var(--primary-deep);
  border-radius: calc(var(--radius-xs) / 3);
}
.cp-desc {
  font-size: 11px;
  color: var(--text-light);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cp-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 10px 16px;
  border-top: 1px solid var(--border-soft);
}
.cp-meta {
  font-size: 11px;
  color: var(--text-light);
}
.cp-fade-enter-active,
.cp-fade-leave-active {
  transition: opacity 0.18s ease;
}
.cp-fade-enter-from,
.cp-fade-leave-to {
  opacity: 0;
}
</style>
