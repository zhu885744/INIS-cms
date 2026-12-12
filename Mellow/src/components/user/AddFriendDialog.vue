<template>
  <Teleport to="body">
    <Transition name="af-fade">
      <div v-if="visible" class="af-mask" @click.self="close">
        <div class="af-box" role="dialog" aria-modal="true" aria-label="添加好友">
          <header class="af-head">
            <div class="af-head-main">
              <h3 class="af-title">添加好友</h3>
              <p class="af-desc">
                按昵称或用户号搜索并关注；对方回关后，你们就是互关好友，会出现在联系人里
              </p>
            </div>
            <button class="af-close" type="button" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <div class="af-search">
            <label class="af-input">
              <i class="bi bi-search" aria-hidden="true" />
              <FormInput
                ref="searchInput"
                v-model="keyword"
                variant="bare"
                type="search"
                placeholder="昵称 / 用户号"
                aria-label="搜索昵称或用户号"
                @keyup.enter="searchNow" />
            </label>
            <button class="btn btn-primary btn-sm" type="button" :disabled="loading" @click="searchNow">搜索</button>
          </div>

          <div class="af-body">
            <div v-if="loading" class="af-state"><span class="spinner" /> 搜索中...</div>

            <div v-else-if="!searched" class="af-state is-empty">
              <i class="bi bi-person-plus" aria-hidden="true" />
              <span>输入昵称或用户号，找到想添加的人</span>
              <small>关注后对方回关即成为互关好友，可以私信</small>
            </div>

            <div v-else-if="!list.length" class="af-state is-empty">
              <i class="bi bi-search" aria-hidden="true" />
              <span>没有找到匹配的用户</span>
              <small>换个昵称再试试</small>
            </div>

            <ul v-else class="af-list">
              <li v-for="item in list" :key="item.id" class="af-item">
                <RouterLink
                  :to="authorPath(item)"
                  class="af-avatar"
                  :title="`查看 ${plainName(item) || 'TA'} 的主页`">
                  <img v-if="item.avatar" :src="fullUrl(item.avatar)" alt="" loading="lazy" />
                  <i v-else class="bi bi-person-fill" aria-hidden="true" />
                </RouterLink>

                <div class="af-main">
                  <div class="af-name-row">
                    <!-- 搜索接口会在命中的关键词外包一层 <mark>：按片段渲染，既保留高亮
                         又不会把标签当文本显示（也不用 v-html，避免昵称里的 HTML 被执行） -->
                    <strong class="af-name">
                      <template v-for="(part, index) in highlightParts(item.nickname)" :key="index">
                        <mark v-if="part.hit" class="af-hit">{{ part.text }}</mark>
                        <template v-else>{{ part.text }}</template>
                      </template>
                      <template v-if="!plainName(item)">用户 #{{ item.id }}</template>
                    </strong>
                    <span v-if="item.user_no" class="af-no">用户号 {{ item.user_no }}</span>
                  </div>
                  <p class="af-sign">{{ plainText(item.description || item.remarks) || '这个家伙很懒，什么都没写' }}</p>
                </div>

                <div class="af-actions">
                  <span v-if="isFollowed(item)" class="af-followed">
                    <i class="bi bi-check2" aria-hidden="true" /> 已关注
                  </span>
                  <button
                    v-else
                    type="button"
                    class="btn btn-primary btn-sm"
                    :disabled="following === item.id"
                    @click="follow(item)">
                    {{ following === item.id ? '关注中…' : '关注' }}
                  </button>
                </div>
              </li>
            </ul>
          </div>

          <footer class="af-foot">
            <span class="af-meta">{{ searched ? `找到 ${list.length} 位用户` : '仅展示公开资料，敏感信息一律脱敏' }}</span>
            <button class="btn btn-sm" type="button" @click="close">关闭</button>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import FormInput from '@/shared/components/form/FormInput.vue'
/**
 * 添加好友（消息页「+」下拉菜单里的入口）
 *
 * 搜索走 GET search/users（与全站搜索同一个接口，普通用户可用）；
 * 关注走 user-follows/follow，关注后按钮变「已关注」，不重复请求。
 *
 * 项目里「好友」= 互相关注：单向关注只是订阅动态，对方回关后才会出现在
 * 联系人面板的「我的好友」里（所以这里不宣称「已添加好友」）。
 */
import { nextTick, ref, watch } from 'vue'
import { call } from '@/shared/api/request'
import { getFullUrl } from '@/shared/utils/emoji'
import { authorPath } from '@/utils/author'
import { toast } from '@/shared/utils/toast'
import { useUserStore } from '@/shared/stores/user'

const props = defineProps({
  visible: { type: Boolean, default: false }
})

const emit = defineEmits(['update:visible', 'changed'])

const userStore = useUserStore()

const keyword = ref('')
const list = ref([])
const loading = ref(false)
const searched = ref(false)
const following = ref(0)
// 本次弹窗内已关注成功的 uid（后端没有批量查「我是否已关注」的接口，先按本页操作记录）
const followedIds = ref([])
const searchInput = ref(null)

let timer = null

function fullUrl(url) {
  return getFullUrl(url || '')
}

function isFollowed(item) {
  return followedIds.value.includes(Number(item.id))
}

/** 去掉搜索接口注入的高亮标签（只剥 <mark>，昵称里的其它字符原样保留） */
function plainText(text) {
  return String(text || '').replace(/<\/?mark>/gi, '')
}

function plainName(item) {
  return plainText(item?.nickname)
}

/**
 * 把 `<mark>命中</mark>` 拆成片段，交给模板用文本节点渲染
 *
 * 不用 v-html：昵称是用户自己填的，后端只加高亮不做 XSS 清洗，
 * 直接 innerHTML 等于把 `<img onerror=…>` 之类交给浏览器执行。
 */
function highlightParts(text) {
  const raw = String(text || '')
  if (!raw) return []

  const parts = []
  const pattern = /<mark>([\s\S]*?)<\/mark>/gi
  let last = 0
  let match

  while ((match = pattern.exec(raw)) !== null) {
    if (match.index > last) parts.push({ text: raw.slice(last, match.index), hit: false })
    parts.push({ text: match[1], hit: true })
    last = pattern.lastIndex
  }
  if (last < raw.length) parts.push({ text: raw.slice(last), hit: false })

  return parts
}

function close() {
  emit('update:visible', false)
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
    const res = await call('search', 'users', {
      method: 'GET',
      params: { keyword: kw, page: 1, limit: 20 }
    })
    // INIS 列表返回可能是数组，也可能包在 data.data 里
    const arr = res.data?.data || res.data
    const me = Number(userStore.user?.id || 0)
    list.value = Array.isArray(arr)
      ? arr.filter((item) => Number(item.id) !== me)
      : []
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

function onKeywordInput() {
  clearTimeout(timer)
  if (!keyword.value.trim()) {
    list.value = []
    searched.value = false
    return
  }
  // 防抖：边输入边搜，但别每敲一个字就发一次请求
  timer = setTimeout(runSearch, 350)
}

async function follow(item) {
  if (following.value) return

  following.value = item.id
  try {
    const res = await call('user-follows', 'follow', {
      method: 'POST',
      data: { follow_uid: item.id }
    })
    if (res?.code !== 200) return

    followedIds.value = [...followedIds.value, Number(item.id)]
    toast.success('已关注，等对方回关后成为互关好友')
    emit('changed')
  } catch {
    /* 错误已由 request.js 提示（如已关注 / 被拉黑） */
  } finally {
    following.value = 0
  }
}

// 输入变化走防抖搜索（@input 在 FormInput 上透传为原生 input 事件）
watch(keyword, onKeywordInput)

watch(
  () => props.visible,
  async (value) => {
    if (!value) return

    keyword.value = ''
    list.value = []
    searched.value = false
    followedIds.value = []
    await nextTick()
    searchInput.value?.$el?.focus?.()
  }
)
</script>

<style scoped>
.af-mask {
  position: fixed;
  inset: 0;
  z-index: 3000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.af-box {
  display: flex;
  flex-direction: column;
  width: min(560px, 100%);
  max-height: min(84vh, 720px);
  overflow: hidden;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow, 0 18px 48px rgba(0, 0, 0, 0.2));
}

.af-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px 12px;
  border-bottom: 1px solid var(--border-soft);
}

.af-head-main {
  min-width: 0;
}

.af-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
}

.af-desc {
  margin: 5px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-light);
}

.af-close {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  font-size: 13px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: 6px;
  cursor: pointer;
}

.af-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}

.af-search {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 18px;
}

.af-input {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 6px;
  min-width: 0;
  height: var(--control-h-sm, 34px);
  padding: 0 12px;
  background: var(--bg-muted);
  border: 1px solid var(--border);
  border-radius: var(--radius);
}

.af-input:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px var(--accent-ring);
}

.af-input .bi {
  font-size: 13px;
  color: var(--text-light);
}

.af-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 14px;
  scrollbar-width: thin;
}

.af-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 48px 0;
  font-size: 12px;
  color: var(--text-light);
}

.af-state.is-empty {
  flex-direction: column;
  gap: 8px;
}

.af-state.is-empty .bi {
  font-size: 26px;
}

.af-state.is-empty small {
  font-size: 11px;
  color: var(--text-light);
}

.af-list {
  display: flex;
  flex-direction: column;
  padding: 0;
  margin: 0 0 8px;
  list-style: none;
}

.af-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 8px;
  border-bottom: 1px dashed var(--border-soft);
}

.af-item:last-child {
  border-bottom: none;
}

.af-item:hover {
  background: var(--bg-muted);
}

.af-avatar {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  flex-shrink: 0;
  overflow: hidden;
  font-size: 17px;
  color: var(--text-light);
  background: var(--bg-muted);
  border-radius: 50%;
}

.af-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.af-main {
  flex: 1;
  min-width: 0;
}

.af-name-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.af-name {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.af-no {
  font-size: 10.5px;
  color: var(--text-light);
  font-variant-numeric: tabular-nums;
}

/* 搜索命中的关键词：只换颜色，不铺默认的黄底 */
.af-hit {
  padding: 0;
  font-weight: inherit;
  color: var(--primary);
  background: transparent;
}

.af-sign {
  margin: 4px 0 0;
  font-size: 11.5px;
  line-height: 1.5;
  color: var(--text-light);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.af-actions {
  display: flex;
  flex-shrink: 0;
  align-items: center;
}

.af-followed {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 12px;
  color: var(--text-light);
}

.af-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 18px;
  border-top: 1px solid var(--border-soft);
}

.af-meta {
  font-size: 11.5px;
  color: var(--text-light);
}

.af-fade-enter-active,
.af-fade-leave-active {
  transition: opacity 0.18s ease;
}

.af-fade-enter-active .af-box,
.af-fade-leave-active .af-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.af-fade-enter-from,
.af-fade-leave-to {
  opacity: 0;
}

.af-fade-enter-from .af-box,
.af-fade-leave-to .af-box {
  opacity: 0;
  transform: translateY(-10px) scale(0.985);
}

@media (max-width: 640px) {
  .af-box {
    max-height: 90vh;
  }
}
</style>
