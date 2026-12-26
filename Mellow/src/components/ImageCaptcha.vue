<template>
  <Teleport to="body">
    <Transition name="captcha-fade">
      <div v-if="visible" class="captcha-mask" @click.self="onCancel">
        <div class="captcha-box" role="dialog" aria-modal="true" aria-label="安全验证">
          <header class="captcha-head">
            <span class="captcha-badge"><i class="bi bi-shield-check" /></span>
            <div class="captcha-head-text">
              <div class="captcha-title">安全验证</div>
              <div class="captcha-sub">请输入下方图片中的 6 位字符</div>
            </div>
            <button class="captcha-close" type="button" aria-label="关闭" @click="onCancel">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <p v-if="limitedMessage" class="captcha-limited">{{ limitedMessage }}</p>

          <button
            type="button"
            class="captcha-image-btn"
            :disabled="loading || refreshing"
            title="点击换一张"
            @click="refresh"
          >
            <span v-if="loading || refreshing" class="captcha-image-loading"><span class="spinner" /> 正在加载...</span>
            <img v-else-if="imageUrl" :src="imageUrl" alt="验证码图片" />
            <span v-else class="captcha-image-loading">图片加载失败，点击重试</span>
            <i v-if="imageUrl && !loading && !refreshing" class="bi bi-arrow-clockwise captcha-refresh-icon" />
          </button>

          <div class="captcha-input-wrap">
            <input
              ref="inputRef"
              v-model="input"
              class="captcha-input"
              type="text"
              inputmode="text"
              autocomplete="off"
              autocapitalize="characters"
              spellcheck="false"
              maxlength="6"
              placeholder="输入 6 位字符"
              :disabled="submitting"
              @keyup.enter="submit"
            />
            <span class="captcha-count">{{ input.length }}/6</span>
          </div>

          <div class="captcha-actions">
            <button type="button" class="captcha-cancel" @click="onCancel">取消</button>
            <button type="button" class="captcha-submit" :disabled="submitting || input.length !== 6" @click="submit">
              {{ submitting ? '验证中...' : '确认验证' }}
            </button>
          </div>

          <p class="captcha-tip">看不清可点击图片换一张 · 验证不区分大小写</p>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
/**
 * ImageCaptcha - 全局图片验证码弹窗
 *
 * 与后端的协作方式：
 *   1. 命中安全验证场景时，后端返回 428 + { need_captcha, captcha: { type:"image", token, image, ... } }；
 *   2. request.js 的响应拦截器按 captcha.type 分发到本组件；
 *   3. 用户输入 6 位字符，提交 { captcha_token: token, captcha_value: 输入字符 }；
 *   4. 拦截器用这对票据自动重放原请求，调用方无感知。
 *
 * 兼容协议与 SliderCaptcha 一致：通过 captchaGate 的 resolver Promise 交付票据。
 */
import { ref, computed, onMounted, onUnmounted, nextTick } from 'vue'
import { registerCaptchaHandler, unregisterCaptchaHandler } from '@/utils/captchaGate'
import { getImageCaptcha } from '@/api/comm'

const visible = ref(false)
const loading = ref(false)
const submitting = ref(false)
const refreshing = ref(false)
const challenge = ref(null)
const input = ref('')
const limitedMessage = ref('')
const inputRef = ref(null)

let resolver = null

const imageUrl = computed(() => challenge.value?.image || '')
const mode = computed(() => challenge.value?.mode || 'mixed')

function open(item) {
  challenge.value = item || null
  input.value = ''
  limitedMessage.value = item?.limited ? item.message || '操作过于频繁，请稍后再试！' : ''
  submitting.value = false
  visible.value = true
  nextTick(() => inputRef.value?.focus())
}

function close(ticket) {
  visible.value = false
  challenge.value = null
  input.value = ''
  const done = resolver
  resolver = null
  if (done) done(ticket || null)
}

function onCancel() {
  close(null)
}

function submit() {
  const value = input.value.trim()
  if (!challenge.value?.token || value.length !== 6 || submitting.value) return
  submitting.value = true
  close({ token: challenge.value.token, value })
}

async function refresh() {
  if (refreshing.value || loading.value) return
  refreshing.value = true
  limitedMessage.value = ''
  try {
    const res = await getImageCaptcha(mode.value)
    const data = res?.data
    if (data?.token) {
      challenge.value = data
      input.value = ''
      nextTick(() => inputRef.value?.focus())
    } else if (data?.limited) {
      limitedMessage.value = data.message || '操作过于频繁，请稍后再试！'
    }
  } catch {
    // 换图失败：保留原题，用户仍可重试
  } finally {
    refreshing.value = false
  }
}

onMounted(() => {
  registerCaptchaHandler('image', (item) => {
    // 上一次没结束就再来一次：把上一次当作「取消」，避免旧 Promise 永远挂起
    if (resolver) {
      const stale = resolver
      resolver = null
      stale(null)
    }
    return new Promise((resolve) => {
      resolver = resolve
      open(item)
    })
  })
})

onUnmounted(() => {
  unregisterCaptchaHandler('image')
  if (resolver) {
    const done = resolver
    resolver = null
    done(null)
  }
})
</script>

<style scoped>
/* 弹窗容器 / 过渡与 SliderCaptcha 保持同一套视觉语言 */
.captcha-mask {
  position: fixed;
  inset: 0;
  z-index: 4000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(15, 23, 42, 0.5);
  backdrop-filter: blur(3px);
}
.captcha-box {
  width: 100%;
  max-width: 376px;
  padding: 16px 18px 14px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-xs);
  box-shadow: var(--shadow-md);
}
.captcha-head {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 14px;
}
.captcha-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--accent-soft);
  color: var(--primary-deep);
  font-size: 16px;
}
.captcha-head-text { flex: 1; min-width: 0; }
.captcha-title { font-size: 15px; font-weight: 600; color: var(--text); }
.captcha-sub { margin-top: 2px; font-size: 11px; color: var(--text-muted); }
.captcha-close {
  border: none; background: transparent; color: var(--text-light);
  font-size: 14px; cursor: pointer; padding: 4px;
}
.captcha-close:hover { color: var(--text); }
.captcha-limited {
  margin: 0 0 10px;
  padding: 8px 10px;
  border-radius: var(--radius-xs);
  background: color-mix(in srgb, var(--danger) 12%, transparent);
  color: var(--danger);
  font-size: 12px;
}

.captcha-image-btn {
  position: relative;
  display: block;
  width: 100%;
  height: 52px;
  padding: 0;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  overflow: hidden;
  background: var(--bg-muted);
  cursor: pointer;
}
.captcha-image-btn img { width: 100%; height: 100%; object-fit: cover; display: block; }
.captcha-image-btn:disabled { cursor: default; }
.captcha-image-loading {
  display: flex; align-items: center; justify-content: center;
  width: 100%; height: 100%; font-size: 12px; color: var(--text-muted);
}
.captcha-refresh-icon {
  position: absolute; top: 6px; right: 8px;
  padding: 4px; border-radius: var(--radius-xs);
  background: rgba(15, 23, 42, 0.55); color: #fff; font-size: 12px;
}

.captcha-input-wrap { position: relative; margin-top: 12px; }
.captcha-input {
  width: 100%;
  height: 40px;
  padding: 0 52px 0 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--bg-card);
  color: var(--text);
  font-size: 16px;
  letter-spacing: 4px;
  text-transform: uppercase;
  transition: border-color 0.2s, box-shadow 0.2s;
}
.captcha-input:focus {
  outline: none;
  border-color: var(--primary);
  box-shadow: 0 0 0 3px var(--accent-ring);
}
.captcha-count {
  position: absolute; right: 12px; top: 50%; transform: translateY(-50%);
  font-size: 11px; color: var(--text-light);
}
.captcha-actions {
  display: flex; gap: 8px; margin-top: 12px;
}
.captcha-cancel, .captcha-submit {
  flex: 1; height: 38px; border-radius: var(--radius-xs);
  font-size: 13px; cursor: pointer;
}
.captcha-cancel { border: 1px solid var(--border); background: transparent; color: var(--text-muted); }
.captcha-submit {
  border: none;
  background: var(--primary);
  background-image: var(--gradient-brand);
  color: var(--primary-contrast, #fff);
  font-weight: 600;
}
.captcha-submit:disabled { opacity: 0.5; cursor: default; }
.captcha-tip { margin: 10px 0 0; text-align: center; font-size: 11px; color: var(--text-light); }

.captcha-fade-enter-active, .captcha-fade-leave-active { transition: opacity 0.2s; }
.captcha-fade-enter-from, .captcha-fade-leave-to { opacity: 0; }
.captcha-fade-enter-active .captcha-box, .captcha-fade-leave-active .captcha-box { transition: transform 0.2s; }
.captcha-fade-enter-from .captcha-box, .captcha-fade-leave-to .captcha-box { transform: translateY(8px) scale(0.98); }
</style>
