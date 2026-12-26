<template>
  <Teleport to="body">
    <Transition name="uc-fade">
      <div v-if="visible" class="uc-mask" @click.self="close">
        <div class="uc-box" role="dialog" aria-modal="true" aria-label="用户资料">
          <button class="uc-close" type="button" title="关闭" aria-label="关闭" @click="close">
            <i class="bi bi-x-lg" />
          </button>

          <div v-if="loading" class="uc-state"><span class="spinner" aria-hidden="true" /> 加载中...</div>

          <div v-else-if="!profile.id" class="uc-state is-empty">
            <i class="bi bi-person-x" aria-hidden="true" />
            <span>{{ error || '用户不存在或已注销' }}</span>
          </div>

          <template v-else>
            <div class="uc-head">
              <img class="uc-avatar" :src="fullUrl(profile.avatar) || defaultAvatar" alt="" />
              <div class="uc-ident">
                <div class="uc-name-row">
                  <strong class="uc-name">{{ profile.nickname }}</strong>
                  <span v-if="profile.title" class="uc-title">{{ profile.title }}</span>
                </div>
                <p class="uc-meta">
                  <span v-if="profile.user_no" class="uc-no">用户号 {{ profile.user_no }}</span>
                  <span v-if="level > 0" class="uc-level">Lv.{{ level }}</span>
                </p>
              </div>
            </div>

            <p class="uc-desc">{{ profile.description || '这个人很懒，什么都没写' }}</p>

            <footer class="uc-actions">
              <RouterLink :to="authorPath(profile)" class="btn btn-sm" @click="close">
                <i class="bi bi-person-badge" aria-hidden="true" />查看主页
              </RouterLink>
              <RouterLink v-if="!isSelf" :to="`/chat/${profile.id}`" class="btn btn-primary btn-sm" @click="close">
                <i class="bi bi-chat-dots" aria-hidden="true" />发私信
              </RouterLink>
              <button v-if="pat && !isSelf" type="button" class="btn btn-sm" @click="emit('pat', profile.id)">
                <i class="bi bi-hand-index-thumb" aria-hidden="true" />拍一拍
              </button>
              <button v-if="manage" type="button" class="btn btn-sm" @click="emit('manage', profile.id)">
                <i class="bi bi-sliders2" aria-hidden="true" />管理
              </button>
            </footer>
          </template>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
/**
 * 用户资料卡（群聊 / 私聊点击头像弹出）
 *
 * 数据取 GET users/one：返回整行用户记录（密码已剔除），
 * 等级按 Author.vue 同一口径解析（result.level.current 或 users_rating）。
 * 「发私信」只做跳转，能不能发由私信页按关注关系判断，不在这里另做一套规则。
 */
import { computed, ref, watch } from 'vue'
import { getUser } from '@/api/users'
import { getFullUrl } from '@/utils/emoji'
import { authorPath } from '@/utils/author'
import { useUserStore } from '@/stores/user'

const props = defineProps({
  visible: { type: Boolean, default: false },
  uid: { type: Number, default: 0 },
  // 群主 / 管理员视角多一个「管理」按钮，点了由调用方打开禁言浮层
  manage: { type: Boolean, default: false },
  // 私聊里多一个「拍一拍」，由调用方执行（它需要当前会话上下文）
  pat: { type: Boolean, default: false }
})

const emit = defineEmits(['update:visible', 'manage', 'pat'])

const userStore = useUserStore()

const loading = ref(false)
const error = ref('')
const profile = ref({})
const level = ref(0)

const defaultAvatar =
  'data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 80"><circle cx="40" cy="40" r="40" fill="%23e8e6dd"/><text x="50%25" y="55%25" text-anchor="middle" font-size="34" fill="%238a8a82" font-family="serif">用</text></svg>'

const isSelf = computed(
  () => Number(props.uid) > 0 && Number(props.uid) === Number(userStore.user?.id || 0)
)

function fullUrl(url) {
  return getFullUrl(url || '')
}

function close() {
  emit('update:visible', false)
}

async function load() {
  if (!props.uid) return

  loading.value = true
  error.value = ''
  try {
    const res = await getUser(props.uid)
    if (res?.code !== 200) {
      error.value = res?.msg || ''
      profile.value = {}
      return
    }

    const u = res.data || {}
    profile.value = {
      id: Number(u.id) || Number(props.uid),
      user_no: u.user_no || 0,
      nickname: u.nickname || '匿名用户',
      avatar: u.avatar || '',
      description: u.description || u.remarks || '',
      title: u.title || ''
    }

    const lv = u.result?.level?.current || u.users_rating?.users_grade
    level.value = Number(lv?.value || u.users_rating?.grade || u.grade || 0)
  } catch {
    error.value = '资料加载失败，请稍后重试'
    profile.value = {}
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.visible, props.uid],
  ([visible]) => {
    if (visible) load()
  }
)
</script>

<style scoped>
.uc-mask {
  position: fixed;
  inset: 0;
  z-index: 3400;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.uc-box {
  position: relative;
  width: min(360px, 100%);
  padding: 22px 20px 18px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-md);
}

.uc-close {
  position: absolute;
  top: 10px;
  right: 10px;
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  font-size: 12px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: var(--radius-xs);
  cursor: pointer;
}

.uc-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}

.uc-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 0;
  font-size: 12px;
  color: var(--text-light);
}

.uc-state.is-empty {
  flex-direction: column;
  gap: 10px;
}

.uc-state.is-empty .bi {
  font-size: 26px;
}

.uc-head {
  display: flex;
  align-items: center;
  gap: 14px;
  padding-right: 24px;
}

.uc-avatar {
  width: 64px;
  height: 64px;
  flex-shrink: 0;
  object-fit: cover;
  background: var(--bg-muted);
  border: 1px solid var(--border-soft);
  border-radius: 50%;
}

.uc-ident {
  min-width: 0;
}

.uc-name-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.uc-name {
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  max-width: 190px;
}

.uc-title {
  padding: 0 6px;
  font-size: 10.5px;
  line-height: 17px;
  color: var(--primary);
  background: var(--accent-wash);
  border-radius: var(--radius-xs);
}

.uc-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin: 6px 0 0;
  font-size: 11.5px;
  color: var(--text-light);
}

.uc-no {
  font-variant-numeric: tabular-nums;
}

.uc-level {
  padding: 0 5px;
  font-size: 10.5px;
  line-height: 16px;
  color: var(--primary);
  background: var(--accent-wash);
  border-radius: var(--radius-xs);
}

.uc-desc {
  margin: 14px 0 0;
  padding-top: 12px;
  font-size: 12.5px;
  line-height: 1.7;
  color: var(--text-soft);
  border-top: 1px dashed var(--border-soft);
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 4;
  -webkit-box-orient: vertical;
  word-break: break-word;
}

.uc-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 16px;
}

.uc-fade-enter-active,
.uc-fade-leave-active {
  transition: opacity 0.18s ease;
}

.uc-fade-enter-active .uc-box,
.uc-fade-leave-active .uc-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.uc-fade-enter-from,
.uc-fade-leave-to {
  opacity: 0;
}

.uc-fade-enter-from .uc-box,
.uc-fade-leave-to .uc-box {
  opacity: 0;
  transform: translateY(-8px) scale(0.985);
}
</style>
