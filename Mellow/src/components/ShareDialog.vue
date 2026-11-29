<template>
  <Teleport to="body">
    <Transition name="sd-fade">
      <div v-if="visible" class="sd-mask" @click.self="close">
        <div class="sd-box" role="dialog" aria-modal="true" aria-label="分享">
          <header class="sd-head">
            <h3 class="sd-title">分享主页</h3>
            <button class="sd-close" type="button" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <div v-if="loading" class="sd-state"><span class="spinner" aria-hidden="true" /> 生成二维码...</div>

          <div v-else-if="error" class="sd-state is-empty">
            <i class="bi bi-qr-code" aria-hidden="true" />
            <span>二维码生成失败，可直接复制下方链接</span>
          </div>

          <div v-else class="sd-qr">
            <img :src="qrDataUrl" alt="主页二维码" />
            <p class="sd-tip">{{ title || '扫码打开' }}</p>
          </div>

          <div class="sd-link">
            <span class="sd-link-text" :title="url">{{ url }}</span>
            <button class="btn btn-primary btn-sm" type="button" @click="copy">
              {{ copied ? '已复制' : '复制链接' }}
            </button>
          </div>

          <p class="sd-note">链接里用的是用户号，换域名或换服务器都不会指错人</p>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
/**
 * 分享弹窗（二维码 + 复制链接）
 *
 * 二维码用前端 qrcode 库现画，不走服务端图片接口：
 * 内容是纯文本 URL，没必要为它增加一次请求与一份缓存。
 */
import QRCode from 'qrcode'
import { ref, watch } from 'vue'
import { toast } from '@/utils/toast'

const props = defineProps({
  visible: { type: Boolean, default: false },
  url: { type: String, default: '' },
  title: { type: String, default: '' }
})

const emit = defineEmits(['update:visible'])

const qrDataUrl = ref('')
const loading = ref(false)
const error = ref(false)
const copied = ref(false)

let copiedTimer = null

function close() {
  emit('update:visible', false)
}

async function build() {
  if (!props.url) return

  loading.value = true
  error.value = false
  copied.value = false
  try {
    qrDataUrl.value = await QRCode.toDataURL(props.url, {
      width: 220,
      margin: 1,
      errorCorrectionLevel: 'M',
      color: { dark: '#1f2328', light: '#ffffff' }
    })
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}

async function copy() {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(props.url)
      copied.value = true
      toast.success('链接已复制')
      clearTimeout(copiedTimer)
      copiedTimer = setTimeout(() => {
        copied.value = false
      }, 2000)
      return
    }
  } catch {
    /* 非安全上下文（http 局域网）下 clipboard 不可用，走兜底 */
  }

  // 兜底：把链接显示出来让用户手动复制
  toast.info(`链接：${props.url}`)
}

watch(
  () => [props.visible, props.url],
  ([visible]) => {
    if (visible) build()
  }
)
</script>

<style scoped>
.sd-mask {
  position: fixed;
  inset: 0;
  z-index: 3400;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.sd-box {
  width: min(340px, 100%);
  padding: 16px 18px 16px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: 0 18px 48px rgba(0, 0, 0, 0.2);
}

.sd-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.sd-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}

.sd-close {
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

.sd-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}

.sd-qr {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 12px 0 6px;
}

.sd-qr img {
  width: 200px;
  height: 200px;
  padding: 8px;
  background: #fff;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
}

.sd-tip {
  margin: 0;
  max-width: 100%;
  font-size: 12px;
  color: var(--text-light);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.sd-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 48px 0;
  font-size: 12px;
  color: var(--text-light);
}

.sd-state.is-empty {
  flex-direction: column;
  gap: 10px;
}

.sd-state.is-empty .bi {
  font-size: 26px;
}

.sd-link {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
  padding: 8px 10px;
  background: var(--bg-muted);
  border-radius: var(--radius);
}

.sd-link-text {
  flex: 1;
  min-width: 0;
  font-size: 11.5px;
  color: var(--text-soft);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.sd-note {
  margin: 10px 0 0;
  font-size: 11px;
  line-height: 1.6;
  color: var(--text-light);
}

.sd-fade-enter-active,
.sd-fade-leave-active {
  transition: opacity 0.18s ease;
}

.sd-fade-enter-active .sd-box,
.sd-fade-leave-active .sd-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.sd-fade-enter-from,
.sd-fade-leave-to {
  opacity: 0;
}

.sd-fade-enter-from .sd-box,
.sd-fade-leave-to .sd-box {
  opacity: 0;
  transform: translateY(-8px) scale(0.985);
}
</style>
