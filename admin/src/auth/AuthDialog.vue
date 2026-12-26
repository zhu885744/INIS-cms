<template>
  <Teleport to="body">
    <Transition name="auth-pop">
      <div v-if="state.visible" class="auth-mask" @click.self="closeAuth">
        <div class="auth-dialog" role="dialog" aria-modal="true" aria-label="登录与注册">
          <button type="button" class="auth-close" aria-label="关闭" @click="closeAuth">
            <i class="bi bi-x-lg" aria-hidden="true" />
          </button>

          <LoginPanel
            v-if="state.mode === 'login'"
            :redirect="state.redirect"
            inline
            @switch="switchAuth"
            @success="closeAuth"
          />
          <RegisterPanel
            v-else-if="state.mode === 'register'"
            inline
            @switch="switchAuth"
            @success="closeAuth"
          />
          <ForgotPanel
            v-else
            inline
            @switch="switchAuth"
            @success="switchAuth('login')"
          />
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { onUnmounted, watch } from 'vue'
import { useAuth } from './useAuth.js'
import LoginPanel from './panels/LoginPanel.vue'
import RegisterPanel from './panels/RegisterPanel.vue'
import ForgotPanel from './panels/ForgotPanel.vue'

const { state, closeAuth, switchAuth } = useAuth()

// 打开时锁滚动，避免弹层背后的页面跟着滚
watch(
  () => state.visible,
  (visible) => {
    document.body.style.overflow = visible ? 'hidden' : ''
  }
)

function onKeydown(event) {
  if (event.key === 'Escape' && state.visible) {
    closeAuth()
  }
}

if (typeof window !== 'undefined') {
  window.addEventListener('keydown', onKeydown)
}

onUnmounted(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', onKeydown)
  }
  document.body.style.overflow = ''
})
</script>

<style scoped>
.auth-mask {
  position: fixed;
  inset: 0;
  z-index: 3500;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px 16px;
  background: rgba(15, 23, 42, 0.5);
  backdrop-filter: blur(2px);
}

.auth-dialog {
  position: relative;
  width: 100%;
  max-width: 420px;
  max-height: calc(100vh - 48px);
  overflow-y: auto;
  padding: 40px 32px;
  background: var(--bg-card, #fff);
  border: 1px solid var(--border-soft, rgba(0, 0, 0, 0.08));
  border-radius: var(--radius-lg, 16px);
  box-shadow: var(--shadow-md, 0 18px 48px rgba(0, 0, 0, 0.18));
}

.auth-close {
  position: absolute;
  top: 12px;
  right: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  color: var(--text-muted, #6b7280);
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: color 0.2s, background 0.2s;
}

.auth-close:hover {
  color: var(--text, #111827);
  background: var(--bg-muted, rgba(0, 0, 0, 0.06));
}

.auth-close:focus-visible {
  outline: 2px solid var(--primary, #6366f1);
  outline-offset: 2px;
}

/* 进出场：轻量缩放 + 淡入，不干扰主题自己的动画风格 */
.auth-pop-enter-active,
.auth-pop-leave-active {
  transition: opacity 0.18s ease;
}

.auth-pop-enter-active .auth-dialog,
.auth-pop-leave-active .auth-dialog {
  transition: transform 0.18s ease;
}

.auth-pop-enter-from,
.auth-pop-leave-to {
  opacity: 0;
}

.auth-pop-enter-from .auth-dialog,
.auth-pop-leave-to .auth-dialog {
  transform: scale(0.96) translateY(8px);
}

@media (max-width: 480px) {
  .auth-mask {
    padding: 16px 12px;
  }

  .auth-dialog {
    padding: 32px 20px;
  }
}
</style>
