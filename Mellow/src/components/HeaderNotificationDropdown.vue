<template>
  <div
    ref="rootRef"
    class="header-notif"
    @mouseenter="onEnter"
    @mouseleave="onLeave"
  >
    <button
      type="button"
      class="header-icon header-notif-btn"
      :class="{ 'is-on': visible }"
      aria-label="消息通知"
      :aria-expanded="visible"
      aria-haspopup="true"
      title="消息通知"
      @click="onToggle"
    >
      <i class="bi bi-bell" aria-hidden="true" />
      <span v-if="notif.count > 0" class="header-notif-badge">
        {{ notif.count > 99 ? '99+' : notif.count }}
      </span>
    </button>

    <Transition name="notif-pop">
      <div v-if="visible" class="notif-dropdown" role="dialog" aria-label="通知中心" @click.stop>
        <div class="notif-dropdown-head">
          <strong>通知中心</strong>
          <button
            v-if="userStore.isLogged && notif.count > 0"
            type="button"
            class="notif-read-all"
            :disabled="readAllLoading"
            @click="onReadAll"
          >
            <i class="bi bi-check2-all" aria-hidden="true" />
            {{ readAllLoading ? '处理中…' : '一键已读' }}
          </button>
        </div>

        <div class="notif-tabs" role="tablist">
          <button
            v-for="tab in tabs"
            :key="tab.key"
            type="button"
            role="tab"
            class="notif-tab"
            :class="{ 'is-active': activeTab === tab.key }"
            :aria-selected="activeTab === tab.key"
            @click="selectTab(tab.key)"
          >{{ tab.label }}</button>
        </div>

        <div class="notif-dropdown-body">
          <div v-if="!userStore.isLogged" class="notif-empty">
            <i class="bi bi-bell-slash" aria-hidden="true" />
            <span>登录后查看消息通知</span>
            <button type="button" class="btn btn-sm btn-primary" @click="openAuth('login')">立即登录</button>
          </div>
          <div v-else-if="loading" class="notif-loading">加载中…</div>
          <div v-else-if="!items.length" class="notif-empty">
            <i class="bi bi-bell-slash" aria-hidden="true" />
            <span>暂无新通知</span>
          </div>
          <ul v-else class="notif-list">
            <li
              v-for="n in items"
              :key="n.id"
              class="notif-item"
              :class="{ 'is-unread': !n.is_read }"
              role="button"
              tabindex="0"
              @click="onItemClick(n)"
              @keydown.enter.prevent="onItemClick(n)"
            >
              <span class="notif-item-icon" :class="`tone-${notificationTone(n.type)}`">
                <i :class="notificationIcon(n.type)" aria-hidden="true" />
              </span>
              <span class="notif-item-main">
                <span class="notif-item-title">{{ n.title || notificationTypeLabel(n.type) }}</span>
                <span class="notif-item-desc">{{ n.content || '' }}</span>
              </span>
              <span class="notif-item-time">{{ fromNow(n.create_time) }}</span>
            </li>
          </ul>
        </div>

        <div class="notif-dropdown-foot">
          <router-link to="/notifications" @click="close">
            <span>查看全部通知</span>
            <i class="bi bi-arrow-right" aria-hidden="true" />
          </router-link>
        </div>
      </div>
    </Transition>

    <NotificationDetailDialog
      v-model:visible="detailVisible"
      :notification="detailItem"
      @navigate="onDetailNavigate"
    />
  </div>
</template>

<script setup>
/**
 * 顶栏消息通知快捷下拉：悬浮或点击铃铛打开，展示最新通知与分类筛选。
 * 数据源复用 notification store（未读角标由轮询维护）与通知中心同一套
 * notification/list、read、read-all 接口，跳转/详情也复用公共模块。
 */
import { ref, watch, onMounted, onUnmounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { useNotificationStore } from '@/stores/notification'
import { listNotifications, readNotification } from '@/api/tags'
import { notificationIcon, notificationTone, notificationTypeLabel } from '@/utils/notification'
import { fromNow } from '@/utils/time'
import { openAuth } from '@/auth/useAuth'
import NotificationDetailDialog from '@/components/NotificationDetailDialog.vue'

const tabs = [
  { key: 'all', label: '全部' },
  { key: 'mention', label: '@我' },
  { key: 'interact', label: '互动' },
  { key: 'system', label: '系统' },
  { key: 'broadcast', label: '公告' }
]

const MAX_ITEMS = 8
const userStore = useUserStore()
const notif = useNotificationStore()
const router = useRouter()
const route = useRoute()

const rootRef = ref(null)
const visible = ref(false)
const pinned = ref(false)
const activeTab = ref('all')
const items = ref([])
const loading = ref(false)
const readAllLoading = ref(false)
const detailVisible = ref(false)
const detailItem = ref(null)

let closeTimer = null
let reqSeq = 0

function cancelClose() {
  if (closeTimer) {
    clearTimeout(closeTimer)
    closeTimer = null
  }
}

function open() {
  cancelClose()
  visible.value = true
  notif.refresh()
  load()
}

function close() {
  cancelClose()
  visible.value = false
  pinned.value = false
}

function onEnter() {
  if (!pinned.value) open()
}

function onLeave() {
  if (pinned.value) return
  cancelClose()
  // 移开时留一点缓冲，避免鼠标从铃铛移到面板的间隙误关
  closeTimer = setTimeout(() => { visible.value = false }, 160)
}

function onToggle() {
  if (visible.value && pinned.value) {
    close()
    return
  }
  const next = !visible.value
  pinned.value = next
  if (next) open()
  else cancelClose()
}

function selectTab(key) {
  if (activeTab.value === key) return
  activeTab.value = key
  load()
}

function filterList(list) {
  if (activeTab.value === 'interact') {
    return list.filter((n) => Number(n.uid) !== 0 && n.type !== 'system' && n.type !== 'mention')
  }
  if (activeTab.value === 'broadcast') {
    return list.filter((n) => Number(n.uid) === 0)
  }
  return list
}

async function load() {
  if (!userStore.isLogged) {
    items.value = []
    return
  }
  const seq = ++reqSeq
  loading.value = true
  try {
    const wide = activeTab.value === 'interact' || activeTab.value === 'broadcast'
    const params = {
      page: 1,
      limit: wide ? 30 : MAX_ITEMS,
      order: 'create_time desc'
    }
    if (activeTab.value === 'mention') params.type = 'mention'
    else if (activeTab.value === 'system') params.type = 'system'

    const res = await listNotifications(params)
    if (seq !== reqSeq) return
    const payload = res?.data?.data
    const list = Array.isArray(payload) ? payload : payload?.data || []
    items.value = filterList(list).slice(0, MAX_ITEMS)
  } catch {
    if (seq === reqSeq) items.value = []
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

async function onReadAll() {
  if (readAllLoading.value) return
  readAllLoading.value = true
  try {
    await notif.readAll()
    await load()
  } catch {
    // 失败时保留原状态，下次轮询会纠正角标
  } finally {
    readAllLoading.value = false
  }
}

async function onItemClick(n) {
  detailItem.value = n
  detailVisible.value = true
  close()
  if (n.is_read) return
  try {
    await readNotification(n.id)
    n.is_read = 1
    notif.count = Math.max(0, notif.count - 1)
  } catch {
    // 标记失败不影响查看详情
  }
}

function onDetailNavigate(link) {
  if (link) router.push(link)
}

function onDocPointerDown(e) {
  if (visible.value && rootRef.value && !rootRef.value.contains(e.target)) close()
}

function onGlobalKey(e) {
  if (e.key === 'Escape') close()
}

watch(() => route.path, close)
watch(() => userStore.isLogged, (logged) => {
  if (logged) {
    notif.startPolling()
    if (visible.value) load()
  } else {
    items.value = []
    close()
  }
})

onMounted(() => {
  if (userStore.isLogged) notif.startPolling()
  document.addEventListener('pointerdown', onDocPointerDown)
  window.addEventListener('keydown', onGlobalKey)
})
onUnmounted(() => {
  cancelClose()
  document.removeEventListener('pointerdown', onDocPointerDown)
  window.removeEventListener('keydown', onGlobalKey)
})
</script>

<style scoped>
.header-notif {
  position: relative;
  display: flex;
  align-items: center;
  flex-shrink: 0;
}
.header-notif-btn {
  position: relative;
}
.header-notif-badge {
  position: absolute;
  top: -4px;
  right: -4px;
  min-width: 15px;
  height: 15px;
  padding: 0 3px;
  border-radius: 999px;
  background: var(--danger);
  color: #fff;
  font-size: 10px;
  font-weight: 700;
  line-height: 15px;
  text-align: center;
  box-shadow: 0 0 0 2px var(--bg-card);
}

.notif-dropdown {
  position: absolute;
  top: calc(100% + 10px);
  right: 0;
  z-index: 230;
  width: 340px;
  max-width: calc(100vw - 24px);
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  box-shadow: var(--shadow);
  overflow: hidden;
}
.notif-dropdown-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 13px 16px 11px;
  font-size: 14px;
  color: var(--text);
}
.notif-read-all {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0;
  border: none;
  background: none;
  color: var(--primary);
  font-size: 12px;
  font-family: inherit;
  cursor: pointer;
}
.notif-read-all:hover {
  opacity: 0.8;
}
.notif-read-all:disabled {
  opacity: 0.5;
  cursor: default;
}

.notif-tabs {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 0 10px;
  border-bottom: 1px solid var(--border-soft);
}
.notif-tab {
  flex: 1;
  padding: 9px 4px 8px;
  border: none;
  border-bottom: 2px solid transparent;
  background: none;
  color: var(--text-muted);
  font-size: 12px;
  font-family: inherit;
  white-space: nowrap;
  cursor: pointer;
  transition: color 0.15s, border-color 0.15s;
}
.notif-tab:hover {
  color: var(--text);
}
.notif-tab.is-active {
  color: var(--primary);
  border-bottom-color: var(--primary);
  font-weight: 600;
}

.notif-dropdown-body {
  min-height: 220px;
  max-height: 340px;
  overflow-y: auto;
}
.notif-loading,
.notif-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 220px;
  color: var(--text-muted);
  font-size: 12px;
}
.notif-empty i {
  font-size: 30px;
  color: var(--text-light);
}
.notif-list {
  margin: 0;
  padding: 4px 0;
  list-style: none;
}
.notif-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 14px;
  cursor: pointer;
  transition: background-color 0.15s;
}
.notif-item:hover {
  background: var(--bg-muted);
}
.notif-item.is-unread {
  background: var(--accent-wash);
}
.notif-item-icon {
  width: 30px;
  height: 30px;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  font-size: 14px;
  background: var(--bg-muted);
  color: var(--text-soft);
}
.notif-item-icon.tone-reply {
  background: var(--accent-soft);
  color: var(--primary-deep);
}
.notif-item-icon.tone-like {
  background: color-mix(in srgb, var(--danger) 12%, transparent);
  color: var(--danger);
}
.notif-item-icon.tone-follow {
  background: color-mix(in srgb, var(--success) 12%, transparent);
  color: var(--success);
}
.notif-item-icon.tone-mark,
.notif-item-icon.tone-gift {
  background: var(--gold-wash);
  color: var(--warning);
}
.notif-item-icon.tone-doc,
.notif-item-icon.tone-system {
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  color: var(--primary);
}
.notif-item-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.notif-item-title {
  font-size: 12px;
  font-weight: 500;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.notif-item.is-unread .notif-item-title {
  font-weight: 600;
}
.notif-item-desc {
  font-size: 11px;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.notif-item-time {
  flex-shrink: 0;
  font-size: 10px;
  color: var(--text-light);
  padding-top: 2px;
}

.notif-dropdown-foot {
  border-top: 1px solid var(--border-soft);
  text-align: center;
}
.notif-dropdown-foot a {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 11px;
  color: var(--primary);
  font-size: 12px;
  text-decoration: none;
}
.notif-dropdown-foot a:hover {
  background: var(--bg-muted);
}

.notif-pop-enter-active,
.notif-pop-leave-active {
  transition: opacity 0.16s var(--ease), transform 0.16s var(--ease);
}
.notif-pop-enter-from,
.notif-pop-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}

@media (max-width: 640px) {
  .notif-dropdown {
    position: fixed;
    top: calc(var(--header-h) + 6px);
    left: 12px;
    right: 12px;
    width: auto;
    max-width: none;
  }
}
</style>
