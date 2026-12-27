<template>
  <Teleport to="body">
    <Transition name="nd-fade">
      <div v-if="visible" class="nd-mask" @click.self="close">
        <div ref="dialogRef" class="nd-box" role="dialog" aria-modal="true" aria-label="通知详情">
          <button type="button" class="nd-close" title="关闭" aria-label="关闭" @click="close">
            <i class="bi bi-x-lg" aria-hidden="true" />
          </button>

          <header class="nd-head">
            <span class="nd-icon" :class="`tone-${notificationTone(n.type)}`">
              <i :class="notificationIcon(n.type)" aria-hidden="true" />
            </span>
            <div class="nd-head-text">
              <span class="nd-type">{{ notificationTypeLabel(n.type) }}</span>
              <h3 class="nd-title">{{ n.title || notificationTypeLabel(n.type) }}</h3>
            </div>
          </header>

          <div class="nd-body">
            <p v-if="n.content" class="nd-content">{{ n.content }}</p>
            <p v-else class="nd-content is-empty">暂无正文内容</p>
          </div>

          <dl class="nd-meta">
            <div class="nd-meta-row">
              <dt>通知类型</dt>
              <dd>{{ notificationTypeLabel(n.type) }}</dd>
            </div>
            <div class="nd-meta-row">
              <dt>接收时间</dt>
              <dd>{{ timeText || '—' }}</dd>
            </div>
            <div class="nd-meta-row">
              <dt>阅读状态</dt>
              <dd>{{ n.is_read ? '已读' : '未读' }}</dd>
            </div>
            <div v-if="sender" class="nd-meta-row">
              <dt>触发用户</dt>
              <dd>{{ sender }}</dd>
            </div>
            <div v-if="targetTitle" class="nd-meta-row">
              <dt>关联内容</dt>
              <dd>{{ targetTitle }}</dd>
            </div>
            <div v-if="aggregateCount > 1" class="nd-meta-row">
              <dt>同类消息</dt>
              <dd>已合并 {{ aggregateCount }} 条</dd>
            </div>
          </dl>

          <footer class="nd-actions">
            <button type="button" class="btn" @click="close">关闭</button>
            <button
              v-if="link"
              type="button"
              class="btn btn-primary nd-primary"
              @click="goTarget"
            >
              <i class="bi bi-box-arrow-up-right" aria-hidden="true" />
              查看详情
            </button>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
/**
 * 通知详情弹窗
 *
 * 点击通知列表项先展开完整正文与元信息，再由「查看详情」跳转到
 * utils/notification.js 解析出的目标页；没有可跳转目标时不显示该按钮。
 */
import { computed, ref, watch } from 'vue'
import { useDialogFocus } from '@/composables/useDialogFocus'
import {
  notificationIcon,
  notificationTarget,
  notificationTone,
  notificationTypeLabel
} from '@/utils/notification'
import { formatDateTime } from '@/utils/time'

const props = defineProps({
  visible: { type: Boolean, default: false },
  notification: { type: Object, default: null }
})

const emit = defineEmits(['update:visible', 'navigate'])

const dialogRef = ref(null)
const link = ref('')
const targetTitle = ref('')

useDialogFocus({
  visible: () => props.visible,
  container: dialogRef,
  onClose: close,
  initialSelector: '.nd-primary'
})

const n = computed(() => props.notification || {})
const timeText = computed(() => formatDateTime(n.value.create_time))
const meta = computed(() => {
  const raw = n.value.json
  if (!raw) return {}
  if (typeof raw === 'object') return raw
  try {
    return JSON.parse(raw) || {}
  } catch {
    return {}
  }
})
const sender = computed(() => {
  // 登录通知自带账号（本人账号），优先展示用户名，避免只显示内部 ID
  if (meta.value.account) return meta.value.account
  const from = n.value.from_user || n.value.user || {}
  return from.nickname || n.value.from_nickname || meta.value.nickname ||
    (Number(n.value.from_uid) > 0 ? `用户 #${n.value.from_uid}` : '')
})
const aggregateCount = computed(() => Number(n.value.aggregate_count) || 0)

let linkToken = null

watch(
  () => [props.visible, n.value.id, n.value.bind_type, n.value.bind_id],
  async ([visible]) => {
    if (!visible) {
      linkToken = null
      link.value = ''
      targetTitle.value = ''
      return
    }
    // 评论类通知要查一次评论定位所属内容，用序号丢弃过期响应
    const current = n.value
    const token = Symbol('notification-link')
    linkToken = token
    const { link: target, title } = await notificationTarget(current)
    if (linkToken === token) {
      link.value = target
      targetTitle.value = title
    }
  },
  { immediate: true }
)

function close() {
  emit('update:visible', false)
}

function goTarget() {
  if (!link.value) return
  emit('navigate', link.value)
  close()
}
</script>

<style scoped>
.nd-mask {
  position: fixed;
  inset: 0;
  z-index: 3400;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: var(--bg-overlay);
}
.nd-box {
  position: relative;
  width: min(480px, 100%);
  max-height: min(80vh, 640px);
  overflow-y: auto;
  padding: 22px 22px 18px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-md);
}
.nd-close {
  position: absolute;
  top: 12px;
  right: 12px;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  padding: 0;
  font-size: 12px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: var(--radius-xs);
  cursor: pointer;
}
.nd-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}
.nd-head {
  display: flex;
  align-items: center;
  gap: 12px;
  padding-right: 28px;
}
.nd-icon {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  flex-shrink: 0;
  font-size: 16px;
  border-radius: var(--radius);
}
.nd-icon.tone-reply {
  color: var(--primary);
  background: color-mix(in srgb, var(--primary) 10%, transparent);
}
.nd-icon.tone-like {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 10%, transparent);
}
.nd-icon.tone-follow {
  color: var(--success);
  background: color-mix(in srgb, var(--success) 10%, transparent);
}
.nd-icon.tone-mark {
  color: var(--warning);
  background: var(--gold-wash);
}
.nd-icon.tone-doc {
  color: var(--primary-deep);
  background: color-mix(in srgb, var(--primary-deep) 12%, transparent);
}
.nd-icon.tone-gift {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 12%, transparent);
}
.nd-icon.tone-system {
  color: var(--text-soft);
  background: var(--bg-muted);
}
.nd-head-text {
  min-width: 0;
}
.nd-type {
  display: inline-block;
  padding: 1px 7px;
  font-size: 10.5px;
  line-height: 17px;
  color: var(--primary);
  background: var(--accent-wash);
  border-radius: var(--radius-xs);
}
.nd-title {
  margin: 5px 0 0;
  font-size: 16px;
  font-weight: 600;
  line-height: 1.45;
  color: var(--text);
  word-break: break-word;
}
.nd-body {
  margin-top: 16px;
  padding: 14px;
  background: var(--bg-muted);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
}
.nd-content {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.75;
  color: var(--text-soft);
  white-space: pre-wrap;
  word-break: break-word;
}
.nd-content.is-empty {
  color: var(--text-light);
}
.nd-meta {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 16px 0 0;
  padding: 0;
}
.nd-meta-row {
  display: flex;
  align-items: baseline;
  gap: 12px;
  font-size: 12.5px;
}
.nd-meta-row dt {
  flex-shrink: 0;
  min-width: 62px;
  color: var(--text-muted);
}
.nd-meta-row dd {
  margin: 0;
  color: var(--text-soft);
  word-break: break-word;
}
.nd-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border-soft);
}
.nd-fade-enter-active,
.nd-fade-leave-active {
  transition: opacity 0.18s ease;
}
.nd-fade-enter-active .nd-box,
.nd-fade-leave-active .nd-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}
.nd-fade-enter-from,
.nd-fade-leave-to {
  opacity: 0;
}
.nd-fade-enter-from .nd-box,
.nd-fade-leave-to .nd-box {
  opacity: 0;
  transform: translateY(-8px) scale(0.985);
}
</style>
