<script setup>
/**
 * 好友通知 / 群通知弹窗
 *
 * 聊天联系人面板上的两个入口共用这一个弹窗，kind 决定默认分组与刷新范围；
 * 数据来自独立的 chat-notification 控制器，与消息中心的站内通知互不干扰。
 */
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useDialogFocus } from '@/composables/useDialogFocus'
import {
  clearChatNotifications,
  listChatNotifications,
  readAllChatNotifications,
  readChatNotification,
  removeChatNotification
} from '@/api/chatNotification'
import { formatDateTime } from '@/utils/time'
import { toast } from '@/utils/toast'

const props = defineProps({
  visible: { type: Boolean, default: false },
  kind: { type: String, default: 'friend' }
})

const emit = defineEmits(['update:visible', 'update:kind', 'changed'])

const router = useRouter()
const dialogRef = ref(null)
const loading = ref(false)
const rows = ref([])
const activeKind = ref(props.kind === 'group' ? 'group' : 'friend')

useDialogFocus({
  visible: () => props.visible,
  container: dialogRef,
  onClose: close,
  initialSelector: '.cn-close'
})

const typeIcons = {
  follow: 'bi-person-plus',
  mutual: 'bi-person-check',
  private_msg: 'bi-chat-left-text',
  private_share: 'bi-box-arrow-up-right',
  pat: 'bi-hand-index-thumb',
  chat_revoke: 'bi-arrow-counterclockwise',
  join_request: 'bi-person-plus-fill',
  join_approved: 'bi-check-circle',
  join_rejected: 'bi-x-circle',
  room_invite: 'bi-people',
  room_kick: 'bi-person-dash',
  room_role: 'bi-shield-check',
  room_dissolve: 'bi-trash',
  room_mute: 'bi-mic-mute',
  room_mention: 'bi-at',
  room_announce: 'bi-megaphone'
}

const iconOf = (item) => typeIcons[item?.type] || 'bi-bell'
const isGroup = computed(() => activeKind.value === 'group')
const hasUnread = computed(() => rows.value.some((item) => Number(item.is_read) === 0))

function close() {
  emit('update:visible', false)
}

function switchKind(kind) {
  if (activeKind.value === kind) return
  activeKind.value = kind
  emit('update:kind', kind)
}

async function load() {
  if (!props.visible) return
  loading.value = true
  try {
    const res = await listChatNotifications({ kind: activeKind.value })
    rows.value = res?.data?.data || []
  } catch {
    rows.value = []
  } finally {
    loading.value = false
  }
}

function targetOf(item) {
  if (isGroup.value) {
    const roomId = Number(item.bind_id) || 0
    return roomId > 0 ? `/chat/room/${roomId}` : ''
  }
  const uid = Number(item.from_uid) || Number(item.bind_id) || 0
  return uid > 0 ? `/chat/${uid}` : ''
}

async function openItem(item) {
  const link = targetOf(item)
  if (Number(item.is_read) === 0) {
    try {
      await readChatNotification(item.id)
      item.is_read = 1
      emit('changed')
    } catch {
      /* 已读失败不影响跳转 */
    }
  }
  if (link) {
    close()
    router.push(link)
  }
}

async function markAllRead() {
  try {
    await readAllChatNotifications(activeKind.value)
    rows.value.forEach((item) => {
      item.is_read = 1
    })
    emit('changed')
    toast.success('已全部标为已读')
  } catch {
    /* 错误已由 request.js 提示 */
  }
}

async function clearAll() {
  try {
    await clearChatNotifications(activeKind.value)
    rows.value = []
    emit('changed')
    toast.success('已清空')
  } catch {
    /* 错误已由 request.js 提示 */
  }
}

async function removeItem(item) {
  try {
    await removeChatNotification(item.id, activeKind.value)
    rows.value = rows.value.filter((row) => row.id !== item.id)
    emit('changed')
  } catch {
    /* 错误已由 request.js 提示 */
  }
}

watch(
  () => [props.visible, props.kind],
  ([visible, kind]) => {
    if (!visible) {
      rows.value = []
      return
    }
    activeKind.value = kind === 'group' ? 'group' : 'friend'
    load()
  },
  { immediate: true }
)
</script>

<template>
  <Teleport to="body">
    <Transition name="cn-fade">
      <div v-if="visible" class="cn-mask" @click.self="close">
        <div ref="dialogRef" class="cn-box" role="dialog" aria-modal="true" aria-label="聊天通知">
          <header class="cn-head">
            <div class="cn-tabs" role="tablist">
              <button
                type="button"
                class="cn-tab"
                :class="{ 'is-active': !isGroup }"
                role="tab"
                :aria-selected="!isGroup"
                @click="switchKind('friend')"
              >好友通知</button>
              <button
                type="button"
                class="cn-tab"
                :class="{ 'is-active': isGroup }"
                role="tab"
                :aria-selected="isGroup"
                @click="switchKind('group')"
              >群通知</button>
            </div>
            <div class="cn-actions">
              <button v-if="hasUnread" type="button" class="cn-action" @click="markAllRead">全部已读</button>
              <button v-if="rows.length" type="button" class="cn-action" @click="clearAll">清空</button>
              <button type="button" class="cn-close" title="关闭" aria-label="关闭" @click="close">
                <i class="bi bi-x-lg" aria-hidden="true" />
              </button>
            </div>
          </header>

          <div class="cn-body">
            <div v-if="loading" class="cn-state"><span class="spinner" /> 加载中...</div>
            <div v-else-if="!rows.length" class="cn-state is-empty">
              <i :class="['bi', isGroup ? 'bi-people' : 'bi-person-lines-fill']" aria-hidden="true" />
              <span>{{ isGroup ? '暂无群通知' : '暂无好友通知' }}</span>
            </div>
            <ul v-else class="cn-list">
              <li v-for="item in rows" :key="item.id" class="cn-item" :class="{ 'is-unread': Number(item.is_read) === 0 }">
                <button type="button" class="cn-main" @click="openItem(item)">
                  <span class="cn-icon">
                    <i :class="['bi', iconOf(item)]" aria-hidden="true" />
                  </span>
                  <span class="cn-text">
                    <span class="cn-title-row">
                      <strong>{{ item.title }}</strong>
                      <time>{{ formatDateTime(item.create_time) }}</time>
                    </span>
                    <span class="cn-content">{{ item.content }}</span>
                    <span v-if="item.from_nickname" class="cn-from">来自：{{ item.from_nickname }}</span>
                  </span>
                </button>
                <button
                  type="button"
                  class="cn-del"
                  title="删除这条通知"
                  aria-label="删除这条通知"
                  @click="removeItem(item)"
                >
                  <i class="bi bi-x" aria-hidden="true" />
                </button>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.cn-mask {
  position: fixed;
  inset: 0;
  z-index: 3000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: color-mix(in srgb, var(--ink-900) 45%, transparent);
}

.cn-box {
  display: flex;
  flex-direction: column;
  width: min(520px, 100%);
  max-height: min(80vh, 660px);
  overflow: hidden;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-md);
}

.cn-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 16px;
  border-bottom: 1px solid var(--border-soft);
}

.cn-tabs {
  display: flex;
  gap: 4px;
}

.cn-tab {
  padding: 6px 12px;
  font-family: inherit;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: var(--radius-xs);
  cursor: pointer;
}
.cn-tab:hover {
  color: var(--text);
  background: var(--bg-muted);
}
.cn-tab.is-active {
  color: var(--primary);
  background: var(--accent-soft);
}

.cn-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.cn-action {
  padding: 4px 8px;
  font-family: inherit;
  font-size: 11.5px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: var(--radius-xs);
  cursor: pointer;
}
.cn-action:hover {
  color: var(--primary);
  background: var(--bg-muted);
}

.cn-close {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  font-size: 12px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: var(--radius-xs);
  cursor: pointer;
}
.cn-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}

.cn-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 10px;
  scrollbar-width: thin;
}

.cn-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 56px 0;
  font-size: 12.5px;
  color: var(--text-light);
}
.cn-state.is-empty .bi {
  font-size: 28px;
}

.cn-list {
  display: flex;
  flex-direction: column;
  padding: 0;
  margin: 0;
  list-style: none;
}

.cn-item {
  display: flex;
  align-items: center;
  gap: 4px;
  border-bottom: 1px dashed var(--border-soft);
}
.cn-item:last-child {
  border-bottom: none;
}
.cn-item:hover {
  background: var(--bg-muted);
}

.cn-main {
  display: flex;
  flex: 1;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
  padding: 11px 8px;
  font-family: inherit;
  text-align: left;
  background: transparent;
  border: none;
  cursor: pointer;
}

.cn-icon {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  flex-shrink: 0;
  font-size: 15px;
  color: var(--primary);
  background: var(--accent-soft);
  border-radius: 50%;
}

.cn-text {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.cn-title-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}
.cn-title-row strong {
  font-size: 13px;
  color: var(--text);
}
.cn-title-row time {
  flex-shrink: 0;
  font-size: 10.5px;
  color: var(--text-light);
}
.cn-content {
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-soft);
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
}
.cn-from {
  font-size: 10.5px;
  color: var(--text-light);
}
.cn-item.is-unread .cn-title-row strong::before {
  display: inline-block;
  width: 6px;
  height: 6px;
  margin-right: 6px;
  vertical-align: middle;
  content: '';
  background: var(--danger);
  border-radius: 50%;
}

.cn-del {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  flex-shrink: 0;
  margin-right: 4px;
  font-size: 13px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: var(--radius-xs);
  cursor: pointer;
}
.cn-del:hover {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 12%, transparent);
}

.cn-fade-enter-active,
.cn-fade-leave-active {
  transition: opacity 0.18s ease;
}
.cn-fade-enter-active .cn-box,
.cn-fade-leave-active .cn-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}
.cn-fade-enter-from,
.cn-fade-leave-to {
  opacity: 0;
}
.cn-fade-enter-from .cn-box,
.cn-fade-leave-to .cn-box {
  opacity: 0;
  transform: translateY(-10px) scale(0.985);
}
</style>
