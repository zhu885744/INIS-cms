<template>
  <Teleport to="body">
    <Transition name="fm-fade">
      <div v-if="visible" class="fm-mask" @click.self="close">
        <div class="fm-box" role="dialog" aria-modal="true" aria-label="好友管理器">
          <header class="fm-head">
            <div class="fm-head-main">
              <h3 class="fm-title">好友管理器</h3>
              <p class="fm-desc">互相关注的好友都在这里；取消互关会解除你对 TA 的关注，TA 仍可关注你</p>
            </div>
            <button class="fm-close" type="button" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <div class="fm-search">
            <label class="fm-input">
              <i class="bi bi-search" aria-hidden="true" />
              <FormInput
                v-model="keyword"
                variant="bare"
                type="search"
                placeholder="搜索昵称或签名"
                aria-label="搜索好友" />
            </label>
            <button class="btn btn-ghost btn-sm" type="button" :disabled="loading" @click="load">
              <i class="bi bi-arrow-clockwise" :class="{ 'is-spin': loading }" /> 刷新
            </button>
          </div>

          <div class="fm-body">
            <div v-if="loading" class="fm-state"><span class="spinner" /> 加载中...</div>

            <div v-else-if="!filteredList.length" class="fm-state is-empty">
              <i class="bi bi-person-heart" aria-hidden="true" />
              <span>{{ keyword ? '没有匹配的好友' : '还没有互关好友' }}</span>
              <small v-if="!keyword">互相关注后，对方会出现在这里</small>
            </div>

            <ul v-else class="fm-list">
              <li v-for="item in filteredList" :key="item.uid" class="fm-item">
                <span class="fm-avatar">
                  <img v-if="item.user?.avatar" :src="fullUrl(item.user.avatar)" alt="" loading="lazy" />
                  <i v-else class="bi bi-person-fill" aria-hidden="true" />
                  <i v-if="item.online" class="fm-online" title="在线" />
                </span>

                <div class="fm-main">
                  <div class="fm-name-row">
                    <strong class="fm-name">{{ item.user?.nickname || `用户 #${item.uid}` }}</strong>
                    <span v-if="item.online" class="fm-tag is-online">在线</span>
                  </div>
                  <p class="fm-sign">{{ item.user?.title || item.user?.description || '这个家伙很懒，什么都没写' }}</p>
                </div>

                <div class="fm-actions">
                  <RouterLink
                    :to="{ path: `/chat/${item.uid}`, query: { panel: 'contacts' } }"
                    class="btn btn-ghost btn-sm"
                    @click="close">
                    <i class="bi bi-chat-dots" aria-hidden="true" />发消息
                  </RouterLink>
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm is-danger"
                    :disabled="removing === item.uid"
                    @click="askRemove(item)">
                    {{ removing === item.uid ? '处理中…' : '取消互关' }}
                  </button>
                </div>
              </li>
            </ul>
          </div>

          <footer class="fm-foot">
            <span class="fm-meta">共 {{ filteredList.length }} 位互关好友</span>
            <button class="btn btn-sm" type="button" @click="close">关闭</button>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>

  <ConfirmDialog
    v-model:visible="confirm.visible"
    :title="confirm.title"
    :message="confirm.message"
    confirm-text="取消互关"
    :danger="true"
    :loading="confirm.loading"
    @confirm="runRemove"
  />
</template>

<script setup>
import FormInput from '@/shared/components/form/FormInput.vue'
/**
 * 好友管理器（联系人面板「好友管理器」入口打开）
 *
 * 数据：GET chat/friends（互关好友，含在线状态与公开资料）
 * 操作：取消互关 = user-follows/unfollow（PUT，follow_uid）——只解除「我关注 TA」，
 *      对方对我的关注不受影响；取消后 Ta 不再出现在互关列表里。
 */
import { computed, reactive, ref, watch } from 'vue'
import ConfirmDialog from '@/shared/components/ConfirmDialog.vue'
import { listChatFriends } from '@/api/chat'
import { call } from '@/shared/api/request'
import { getFullUrl } from '@/shared/utils/emoji'
import { toast } from '@/shared/utils/toast'

const props = defineProps({
  visible: { type: Boolean, default: false }
})

const emit = defineEmits(['update:visible', 'changed'])

const keyword = ref('')
const list = ref([])
const loading = ref(false)
const removing = ref(0)

const confirm = reactive({
  visible: false,
  title: '取消互关',
  message: '',
  loading: false,
  target: null
})

const filteredList = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return list.value
  return list.value.filter((item) => {
    const name = String(item.user?.nickname || '').toLowerCase()
    const sign = String(item.user?.title || item.user?.description || '').toLowerCase()
    return name.includes(kw) || sign.includes(kw)
  })
})

function fullUrl(url) {
  return getFullUrl(url || '')
}

function close() {
  emit('update:visible', false)
}

async function load() {
  loading.value = true
  try {
    const res = await listChatFriends()
    if (res?.code === 200) {
      list.value = res.data?.data || []
    }
  } catch {
    /* 错误已由 request.js 提示 */
  } finally {
    loading.value = false
  }
}

function askRemove(item) {
  confirm.target = item
  confirm.title = '取消互关'
  confirm.message = `确定取消与「${item.user?.nickname || `用户 #${item.uid}`}」的互关吗？取消后 TA 会从互关好友里移除，你仍可以重新关注。`
  confirm.visible = true
}

async function runRemove() {
  const item = confirm.target
  if (!item) {
    confirm.visible = false
    return
  }

  confirm.loading = true
  removing.value = item.uid
  try {
    const res = await call('user-follows', 'unfollow', {
      method: 'PUT',
      data: { follow_uid: item.uid }
    })
    if (res?.code !== 200) return

    list.value = list.value.filter((row) => Number(row.uid) !== Number(item.uid))
    confirm.visible = false
    toast.success('已取消互关')
    // 联系人面板的好友列表同步移除
    emit('changed')
  } catch {
    /* 错误已由 request.js 提示，保持弹窗 */
  } finally {
    confirm.loading = false
    removing.value = 0
  }
}

watch(
  () => props.visible,
  (value) => {
    if (!value) return
    keyword.value = ''
    load()
  }
)
</script>

<style scoped>
.fm-mask {
  position: fixed;
  inset: 0;
  z-index: 3000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.fm-box {
  display: flex;
  flex-direction: column;
  width: min(620px, 100%);
  max-height: min(86vh, 760px);
  overflow: hidden;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow, 0 18px 48px rgba(0, 0, 0, 0.2));
}

.fm-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px 12px;
  border-bottom: 1px solid var(--border-soft);
}

.fm-head-main {
  min-width: 0;
}

.fm-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
}

.fm-desc {
  margin: 5px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-light);
}

.fm-close {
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

.fm-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}

.fm-search {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 18px;
}

.fm-input {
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

.fm-input:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px var(--accent-ring);
}

.fm-input .bi {
  font-size: 13px;
  color: var(--text-light);
}

.fm-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 14px;
  scrollbar-width: thin;
}

.fm-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 48px 0;
  font-size: 12px;
  color: var(--text-light);
}

.fm-state.is-empty {
  flex-direction: column;
  gap: 8px;
}

.fm-state.is-empty .bi {
  font-size: 26px;
}

.fm-state.is-empty small {
  font-size: 11px;
  color: var(--text-light);
}

.fm-list {
  display: flex;
  flex-direction: column;
  padding: 0;
  margin: 0 0 8px;
  list-style: none;
}

.fm-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 8px;
  border-bottom: 1px dashed var(--border-soft);
}

.fm-item:last-child {
  border-bottom: none;
}

.fm-item:hover {
  background: var(--bg-muted);
}

.fm-avatar {
  position: relative;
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

.fm-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.fm-online {
  position: absolute;
  right: 1px;
  bottom: 1px;
  width: 9px;
  height: 9px;
  background: var(--success);
  border: 2px solid var(--bg-card);
  border-radius: 50%;
}

.fm-main {
  flex: 1;
  min-width: 0;
}

.fm-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.fm-name {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.fm-tag {
  flex-shrink: 0;
  padding: 0 5px;
  font-size: 10.5px;
  line-height: 16px;
  border-radius: 4px;
}

.fm-tag.is-online {
  color: var(--success);
  background: color-mix(in srgb, var(--success) 12%, transparent);
}

.fm-sign {
  margin: 4px 0 0;
  font-size: 11.5px;
  line-height: 1.5;
  color: var(--text-light);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.fm-actions {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 4px;
}

.fm-actions .is-danger {
  color: var(--danger);
}

.fm-actions .is-danger:hover:not(:disabled) {
  border-color: var(--danger);
}

.fm-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 18px;
  border-top: 1px solid var(--border-soft);
}

.fm-meta {
  font-size: 11.5px;
  color: var(--text-light);
}

.fm-fade-enter-active,
.fm-fade-leave-active {
  transition: opacity 0.18s ease;
}

.fm-fade-enter-active .fm-box,
.fm-fade-leave-active .fm-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.fm-fade-enter-from,
.fm-fade-leave-to {
  opacity: 0;
}

.fm-fade-enter-from .fm-box,
.fm-fade-leave-to .fm-box {
  opacity: 0;
  transform: translateY(-10px) scale(0.985);
}

@media (max-width: 640px) {
  .fm-box {
    max-height: 90vh;
  }

  .fm-item {
    flex-wrap: wrap;
  }

  .fm-actions {
    width: 100%;
    justify-content: flex-end;
  }
}
</style>
