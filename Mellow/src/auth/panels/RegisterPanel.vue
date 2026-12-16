<template>
  <div>
    <h2 class="title">加入我们</h2>
    <p class="subtitle">注册账号，开启你的创作之旅</p>

    <!-- 注册后需要人工审核时展示的提示 -->
    <div v-if="notice" class="notice">
      <i class="bi bi-hourglass-split notice-icon" />
      <p class="notice-text">{{ notice.message }}</p>
      <button type="button" class="btn btn-primary btn-block btn-lg notice-action" @click="emit('switch', 'login')">去登录</button>
    </div>

    <form v-else class="auth-form" @submit.prevent="onSubmit">
      <div class="form-item">
        <label class="form-label" for="register-social">邮箱 / 手机号 *</label>
        <FormInput
          id="register-social"
          v-model="form.social"
          required
          placeholder="用于接收验证码" />
      </div>

      <div class="form-item">
        <label class="form-label" for="register-code">验证码 *</label>
        <div class="code-row">
          <FormInput id="register-code" v-model="form.code" required maxlength="6" />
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

      <div class="form-item">
        <label class="form-label" for="register-password">密码 *</label>
        <FormInput
          id="register-password"
          v-model="form.password"
          type="password"
          required
          minlength="6"
          autocomplete="new-password" />
      </div>

      <div class="form-item">
        <label class="form-label" for="register-password2">确认密码 *</label>
        <FormInput
          id="register-password2"
          v-model="form.password2"
          type="password"
          required />
        <p v-if="form.password2 && form.password !== form.password2" class="form-error">
          两次密码不一致
        </p>
      </div>

      <AuthAgreement v-model="agreed" ref="agreeRef" required />

      <button class="btn btn-primary btn-block btn-lg register-btn" :disabled="loading" :aria-busy="loading" type="submit">
        {{ loading ? '注册中...' : '注 册' }}
      </button>
    </form>

    <!-- 第三方注册（QQ / GitHub / Gitee）：后台开启后才会出现 -->
    <SocialLogin mode="register" />

    <div class="auth-bottom">
      已有账号？<button type="button" class="link link-btn" @click="emit('switch', 'login')">立即登录</button>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import FormInput from '@/components/form/FormInput.vue'
import AuthAgreement from '@/components/AuthAgreement.vue'
import SocialLogin from '@/components/SocialLogin.vue'
import { toast } from '@/utils/toast'
import { useRegister } from '../useRegister.js'

const props = defineProps({
  // inline = 作为弹层内嵌：成功后只发 success 事件，由外层关闭弹层，不自动跳转
  inline: { type: Boolean, default: false }
})

const emit = defineEmits(['switch', 'success'])

const { form, loading, sending, countdown, notice, sendCode, submit } = useRegister({
  onSuccess: props.inline ? (data) => emit('success', data) : null
})

// 协议勾选属于界面状态，不放进 composable
const agreed = ref(false)
const agreeRef = ref(null)

function onSubmit() {
  if (agreeRef.value && !agreeRef.value.validate()) {
    toast.warning('请先阅读并同意用户协议和隐私政策')
    return
  }
  submit()
}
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
  margin-top: 16px;
  font-size: 13px;
  color: var(--text-muted);
}

/* 注册后的确认提示（人工审核） */
.notice {
  text-align: center;
}
.notice-icon {
  display: block;
  margin: 0 auto 12px;
  font-size: 42px;
  color: var(--primary);
}
.notice-text {
  margin-bottom: 10px;
  font-size: 14px;
  line-height: 1.7;
  color: var(--text-soft);
}
.notice-action {
  margin-top: 10px;
}
</style>
