<template>
  <Teleport to="body">
    <Transition name="stc-fade">
      <div v-if="visible" class="stc-mask" @click.self="close">
        <div class="stc-box" role="dialog" aria-modal="true" aria-label="发送给好友或群聊">
          <header class="stc-head">
            <h3 class="stc-title">发送给</h3>
            <button class="stc-close" type="button" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <!-- 私信 / 群聊：两个入口共用一份列表样式，只换数据源 -->
          <div class="stc-tabs" role="tablist">
            <button
              v-for="item in TABS"
              :key="item.key"
              type="button"
              role="tab"
              class="stc-tab"
              :class="{ 'is-active': tab === item.key }"
              :aria-selected="tab === item.key"
              @click="switchTab(item.key)"
            >
              <i :class="item.icon" aria-hidden="true" />{{ item.label }}
            </button>
          </div>

          <FormInput
            v-model="keyword"
            class="stc-search"
            type="text"
            :placeholder="tab === 'dm' ? '搜索好友' : '搜索群聊'"
          />

          <div class="stc-body">
            <p v-if="loading" class="stc-state"><span class="spinner" aria-hidden="true" /> 加载中…</p>

            <p v-else-if="!logged" class="stc-state is-empty">
              <i class="bi bi-person-lock" aria-hidden="true" />
              <span>登录后才能分享给好友或群聊</span>
            </p>

            <p v-else-if="!filtered.length" class="stc-state is-empty">
              <i :class="tab === 'dm' ? 'bi bi-people' : 'bi bi-chat-square-dots'" aria-hidden="true" />
              <span>{{ emptyText }}</span>
            </p>

            <template v-else>
              <button
                v-for="item in filtered"
                :key="item.key"
                type="button"
                class="stc-row"
                :disabled="!!sending"
                @click="send(item)"
              >
                <span class="stc-avatar" :class="{ 'is-room': item.type === 'room' }">
                  <img v-if="item.avatar" :src="item.avatar" alt="" loading="lazy" />
                  <i v-else :class="item.type === 'room' ? 'bi bi-people-fill' : 'bi bi-person-fill'" aria-hidden="true" />
                </span>
                <span class="stc-main">
                  <strong>{{ item.name }}</strong>
                  <small>{{ item.sub }}</small>
                </span>
                <span class="stc-action">
                  <span v-if="sending === item.key" class="spinner" aria-hidden="true" />
                  <i v-else class="bi bi-send" aria-hidden="true" />
                </span>
              </button>
            </template>
          </div>

          <p class="stc-tip">对方会收到一张卡片，点开即可查看原文</p>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
/**
 * 分享到聊天：把当前内容以卡片形式发给互关好友或已加入的群聊
 *
 * 列表只给「真能发出去」的对象：
 *   - 私信：GET chat/friends（互关好友，服务端 ChatPermission 也只放行互关）；
 *   - 群聊：GET room/list?scope=mine（已加入的群，公共大厅也在其中）。
 * 内容本身只传 kind + id，卡片由服务端生成，前端不拼文案。
 */
import { computed, ref, watch } from 'vue'
import FormInput from '@/shared/components/form/FormInput.vue'
import { listChatFriends, shareChatCard } from '@/api/chat'
import { listRooms, shareRoomCard } from '@/shared/api/room'
import { useUserStore } from '@/shared/stores/user'
import { getFullUrl } from '@/shared/utils/emoji'
import { toast } from '@/shared/utils/toast'

const props = defineProps({
  visible: { type: Boolean, default: false },
  // 'article' | 'page' | 'moment' | 'user'
  kind: { type: String, default: '' },
  targetId: { type: [Number, String], default: 0 }
})

const emit = defineEmits(['update:visible', 'sent'])

const TABS = [
  { key: 'dm', label: '私信', icon: 'bi bi-person' },
  { key: 'room', label: '群聊', icon: 'bi bi-people' }
]

const userStore = useUserStore()

const tab = ref('dm')
const keyword = ref('')
const loading = ref(false)
const sending = ref('')
const friends = ref([])
const rooms = ref([])

const logged = computed(() => !!userStore.isLogged)

// 每次打开都从「私信」开始：绝大多数分享是发给某个人
watch(
  () => props.visible,
  (visible) => {
    if (!visible) return
    tab.value = 'dm'
    keyword.value = ''
    sending.value = ''
    load()
  }
)

async function load() {
  if (!userStore.isLogged) return

  loading.value = true
  try {
    const [friendRes, roomRes] = await Promise.all([
      listChatFriends().catch(() => null),
      listRooms({ scope: 'mine' }).catch(() => null)
    ])
    if (friendRes?.code === 200) friends.value = friendRes.data?.data || []
    if (roomRes?.code === 200) rooms.value = roomRes.data?.data || []
  } finally {
    loading.value = false
  }
}

const dmList = computed(() =>
  friends.value.map((item) => ({
    key: `u-${item.uid}`,
    type: 'dm',
    uid: Number(item.uid),
    name: item.user?.nickname || `用户 #${item.uid}`,
    sub: item.online ? '在线' : '互相关注',
    avatar: item.user?.avatar ? getFullUrl(item.user.avatar) : ''
  }))
)

const roomList = computed(() =>
  rooms.value.map((item) => ({
    key: `r-${item.id}`,
    type: 'room',
    id: Number(item.id),
    name: item.name || '群聊',
    sub: item.member_count ? `${item.member_count} 人` : '群聊',
    avatar: item.avatar ? getFullUrl(item.avatar) : ''
  }))
)

const filtered = computed(() => {
  const list = tab.value === 'dm' ? dmList.value : roomList.value
  const text = keyword.value.trim().toLowerCase()
  if (!text) return list
  return list.filter((item) => item.name.toLowerCase().includes(text))
})

const emptyText = computed(() => {
  if (tab.value === 'dm') {
    return keyword.value.trim() ? '没有匹配的好友' : '还没有互相关注的好友'
  }
  return keyword.value.trim() ? '没有匹配的群聊' : '还没有加入任何群聊'
})

function switchTab(key) {
  if (tab.value === key) return
  tab.value = key
  keyword.value = ''
}

function close() {
  emit('update:visible', false)
}

/** 幂等键：连点 / 网络重试不会在聊天里重复出现同一张卡片 */
function clientMsgIdOf() {
  return `share-${props.kind}-${props.targetId}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
}

async function send(item) {
  if (!logged.value) {
    toast.warning('登录后才能分享给好友')
    return
  }
  if (sending.value) return

  sending.value = item.key
  try {
    const payload = {
      kind: props.kind,
      id: Number(props.targetId) || 0,
      client_msg_id: clientMsgIdOf()
    }
    if (item.type === 'dm') {
      await shareChatCard({ ...payload, target_uid: item.uid })
    } else {
      await shareRoomCard(item.id, payload)
    }

    toast.success(item.type === 'dm' ? `已发送给 ${item.name}` : `已发送到「${item.name}」`)
    emit('sent', item)
    close()
  } catch {
    // 业务错误（未互关 / 被禁言 / 内容已删除）由 request.js 统一提示
  } finally {
    sending.value = ''
  }
}
</script>

<style scoped>
.stc-mask {
  position: fixed;
  inset: 0;
  z-index: 3450;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.stc-box {
  display: flex;
  flex-direction: column;
  width: min(400px, 100%);
  max-height: min(82vh, 640px);
  padding: 16px 16px 12px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: 0 18px 48px rgba(0, 0, 0, 0.2);
}

.stc-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 10px;
}

.stc-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}

.stc-close {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  font-size: 12px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: 6px;
  cursor: pointer;
}
.stc-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}

.stc-tabs {
  display: flex;
  gap: 4px;
  padding: 3px;
  margin-bottom: 10px;
  background: var(--bg-muted);
  border-radius: 999px;
}

.stc-tab {
  display: inline-flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 30px;
  font-size: 12.5px;
  color: var(--text-muted);
  background: transparent;
  border: none;
  border-radius: 999px;
  cursor: pointer;
  transition: all var(--dur-fast) var(--ease);
}
.stc-tab.is-active {
  color: var(--primary-deep);
  font-weight: 600;
  background: var(--bg-card);
  box-shadow: var(--shadow-sm);
}

.stc-search {
  margin-bottom: 8px;
}

.stc-body {
  flex: 1;
  min-height: 120px;
  overflow-y: auto;
  overscroll-behavior: contain;
  margin: 0 -6px;
  padding: 0 6px;
}

.stc-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 0;
  font-size: 12px;
  color: var(--text-light);
}
.stc-state.is-empty {
  flex-direction: column;
  gap: 8px;
}
.stc-state.is-empty .bi {
  font-size: 24px;
}

.stc-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 8px 8px;
  margin-bottom: 2px;
  text-align: left;
  background: transparent;
  border: none;
  border-radius: var(--radius);
  cursor: pointer;
  transition: background var(--dur-fast) var(--ease);
}
.stc-row:hover:not(:disabled) {
  background: var(--bg-muted);
}
.stc-row:disabled {
  cursor: default;
  opacity: 0.7;
}

.stc-avatar {
  display: grid;
  place-items: center;
  flex: none;
  width: 40px;
  height: 40px;
  overflow: hidden;
  font-size: 18px;
  color: var(--text-light);
  background: var(--bg-muted);
  border-radius: 50%;
}
.stc-avatar.is-room {
  border-radius: var(--radius);
}
.stc-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.stc-main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.stc-main strong {
  overflow: hidden;
  font-size: 13.5px;
  font-weight: 500;
  color: var(--text);
  white-space: nowrap;
  text-overflow: ellipsis;
}
.stc-main small {
  overflow: hidden;
  font-size: 11.5px;
  color: var(--text-light);
  white-space: nowrap;
  text-overflow: ellipsis;
}

.stc-action {
  display: grid;
  place-items: center;
  flex: none;
  width: 28px;
  height: 28px;
  font-size: 14px;
  color: var(--text-light);
}
.stc-row:hover:not(:disabled) .stc-action {
  color: var(--primary);
}

.stc-tip {
  margin: 8px 0 0;
  font-size: 11px;
  text-align: center;
  color: var(--text-light);
}

.stc-fade-enter-active,
.stc-fade-leave-active {
  transition: opacity 0.18s ease;
}
.stc-fade-enter-active .stc-box,
.stc-fade-leave-active .stc-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}
.stc-fade-enter-from,
.stc-fade-leave-to {
  opacity: 0;
}
.stc-fade-enter-from .stc-box,
.stc-fade-leave-to .stc-box {
  opacity: 0;
  transform: translateY(-8px) scale(0.985);
}

@media (max-width: 560px) {
  .stc-mask {
    align-items: flex-end;
    padding: 0;
  }
  .stc-box {
    width: 100%;
    max-height: 86vh;
    padding: 16px 14px calc(14px + env(safe-area-inset-bottom));
    border-radius: var(--radius-xl) var(--radius-xl) 0 0;
  }
  .stc-fade-enter-from .stc-box,
  .stc-fade-leave-to .stc-box {
    transform: translateY(16px);
  }
}
</style>
