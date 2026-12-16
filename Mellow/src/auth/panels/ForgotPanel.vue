<template>
  <div>
    <h2 class="title">找回密码</h2>
    <p class="subtitle">通过邮箱或手机号重置密码</p>

    <!-- 步骤条 -->
    <div class="steps">
      <div :class="['step', { 'is-active': step >= 1 }]">
        <span class="num">1</span>
        <span class="label">验证身份</span>
      </div>
      <div class="line" :class="{ 'is-active': step >= 2 }"></div>
      <div :class="['step', { 'is-active': step >= 2 }]">
        <span class="num">2</span>
        <span class="label">设置新密码</span>
      </div>
    </div>

    <!-- 第一步：发送验证码 -->
    <form v-if="step === 1" class="auth-form" @submit.prevent="nextStep">
      <div class="form-item">
        <label class="form-label" for="forgot-social">邮箱 / 手机号 *</label>
        <FormInput id="forgot-social" v-model="form.social" required placeholder="已注册的邮箱或手机号" />
      </div>

      <div class="form-item">
        <label class="form-label" for="forgot-code">验证码 *</label>
        <div class="code-row">
          <FormInput id="forgot-code" v-model="form.code" required maxlength="6" />
          <button
            type="button"
            class="btn"
            :disabled="sending || countdown > 0"
            @click="sendCode"
          >
            {{ countdown > 0 ? `${countdown}s 后重试` : '发送验证码' }}
          </button>
        </div>
      </div>

      <button class="btn btn-primary btn-block btn-lg" :disabled="sending || loading" :aria-busy="sending || loading" type="submit">
        {{ sending ? '发送中...' : '下一步' }}
      </button>
    </form>

    <!-- 第二步：重置密码 -->
    <form v-else class="auth-form" @submit.prevent="submit">
      <div class="form-item">
        <label class="form-label" for="forgot-password">新密码 *</label>
        <FormInput
          id="forgot-password"
          v-model="form.password"
          type="password"
          minlength="6"
          required />
      </div>
      <div class="form-item">
        <label class="form-label" for="forgot-password2">确认新密码 *</label>
        <FormInput
          id="forgot-password2"
          v-model="form.password2"
          type="password"
          minlength="6"
          required />
        <p v-if="form.password2 && form.password !== form.password2" class="form-error">
          两次密码不一致
        </p>
      </div>
      <button class="btn btn-primary btn-block btn-lg" :disabled="loading" :aria-busy="loading" type="submit">
        {{ loading ? '提交中...' : '重置密码' }}
      </button>
    </form>

    <AuthAgreement />

    <div class="auth-bottom">
      想起来了？<button type="button" class="link link-btn" @click="emit('switch', 'login')">立即登录</button>
    </div>
  </div>
</template>

<script setup>
import FormInput from '@/components/form/FormInput.vue'
import AuthAgreement from '@/components/AuthAgreement.vue'
import { useResetPassword } from '../useResetPassword.js'

const props = defineProps({
  // inline = 作为弹层内嵌：重置成功后只发 success 事件，由外层切回登录表单
  inline: { type: Boolean, default: false },
  // loginPath = 重置成功后的登录页路径（默认即统一的 /auth/login）
  loginPath: { type: String, default: '/auth/login' }
})

const emit = defineEmits(['switch', 'success'])

const { step, form, sending, loading, countdown, sendCode, nextStep, submit } = useResetPassword({
  loginPath: props.loginPath,
  onSuccess: props.inline ? () => emit('success') : null
})
</script>

<style scoped>
.title {
  text-align: center;
  font-family: var(--font-serif);
  font-size: 22px;
  margin-bottom: 8px;
}
.subtitle {
  text-align: center;
  font-size: 13px;
  color: var(--text-muted);
  margin-bottom: 24px;
}
.steps {
  display: flex;
  align-items: center;
  justify-content: center;
  margin-bottom: 24px;
}
.step {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-muted);
  font-size: 13px;
}
.step .num {
  display: inline-flex;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  border: 2px solid var(--border);
  align-items: center;
  justify-content: center;
  background: var(--bg-card);
  color: var(--text-muted);
  font-size: 12px;
  transition: all 0.3s;
}
.step.is-active {
  color: var(--primary-deep);
}
.step.is-active .num {
  background: var(--primary);
  border-color: var(--primary);
  color: var(--primary-contrast, #fff);
}
.line {
  width: 40px;
  height: 1px;
  background: var(--border);
  margin: 0 16px;
}
.line.is-active {
  background: var(--primary);
}

.code-row {
  display: flex;
  gap: 8px;
}
.code-row .input {
  flex: 1;
}
.link-btn {
  padding: 0;
  background: transparent;
  border: none;
  font: inherit;
  cursor: pointer;
}
.link-btn:hover {
  color: var(--primary);
}
.auth-bottom {
  text-align: center;
  margin-top: 24px;
  font-size: 13px;
  color: var(--text-muted);
}
</style>
