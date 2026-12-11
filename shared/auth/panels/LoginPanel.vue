<template>
  <div>
    <h2 class="title">欢迎回来！</h2>
    <p class="subtitle">登录以访问更多功能</p>

    <!-- 登录方式切换：密码登录 / 验证码登录（免密） -->
    <!-- 后台登录页只保留密码：后台会话只认密码，验证码登录进后台还要再输一次，
         不如直接不提供这个入口，避免用户困惑 -->
    <div v-if="!isAdminPanel" class="login-tabs">
      <button
        v-for="item in tabs"
        :key="item.value"
        type="button"
        class="login-tab"
        :class="{ 'is-active': loginMode === item.value }"
        @click="loginMode = item.value"
      >
        {{ item.label }}
      </button>
    </div>

    <!-- ===== 密码登录 ===== -->
    <form v-if="loginMode === 'password'" class="auth-form" @submit.prevent="onSubmitPassword">
      <div class="form-item">
        <label class="form-label">账号 / 邮箱 / 手机号</label>
        <FormInput
          v-model="account"
          type="text"
          autocomplete="username"
          required
          placeholder="请输入账号" />
      </div>

      <div class="form-item">
        <label class="form-label">密码</label>
        <FormInput
          v-model="password"
          type="password"
          autocomplete="current-password"
          required
          placeholder="请输入密码" />
      </div>

      <div class="form-actions">
        <button type="button" class="link link-btn" @click="emit('switch', 'forgot')">忘记密码？</button>
      </div>

      <button class="btn btn-primary btn-block btn-lg" :disabled="loading" type="submit">
        {{ loading ? '登录中...' : '登 录' }}
      </button>

      <AuthAgreement />
    </form>

    <!-- ===== 验证码登录（免密） ===== -->
    <form v-else class="auth-form" @submit.prevent="onSubmitCode">
      <div class="form-item">
        <label class="form-label">邮箱 / 手机号</label>
        <FormInput
          v-model="codeForm.social"
          type="text"
          autocomplete="username"
          required
          placeholder="请输入邮箱或手机号" />
      </div>

      <div class="form-item">
        <label class="form-label">验证码</label>
        <div class="code-row">
          <FormInput
            v-model="codeForm.code"
            required
            maxlength="6"
            inputmode="numeric"
            autocomplete="one-time-code"
            placeholder="请输入验证码" />
          <button
            type="button"
            class="btn"
            :disabled="sending || countdown > 0"
            @click="sendCode"
          >
            {{ countdown > 0 ? `${countdown}s 后重试` : '发送验证码' }}
          </button>
        </div>
        <p class="form-hint">验证码 5 分钟内有效，仅可使用一次</p>
      </div>

      <button class="btn btn-primary btn-block btn-lg" :disabled="loading" type="submit">
        {{ loading ? '登录中...' : '登 录' }}
      </button>

      <AuthAgreement />
    </form>

    <!-- 第三方登录（QQ / GitHub / Gitee）：后台开启后才会出现；
         后台登录页不提供（第三方登录拿不到后台会话，进后台还要再输密码） -->
    <SocialLogin v-if="!isAdminPanel" mode="login" />

    <div v-if="!isAdminPanel" class="auth-bottom">
      还没有账号？<button type="button" class="link link-btn" @click="emit('switch', 'register')">立即注册</button>
    </div>
  </div>
</template>

<script setup>
import { computed, unref } from 'vue'
import FormInput from '@shared/components/form/FormInput.vue'
import AuthAgreement from '@shared/components/AuthAgreement.vue'
import SocialLogin from '@shared/components/SocialLogin.vue'
import { useLogin } from '../useLogin.js'

const props = defineProps({
  // 登录成功后的回跳地址；页面从 route.query.redirect 传，弹层从 useAuth 的 redirect 传
  redirect: { type: String, default: '' },
  // inline = 作为弹层内嵌：成功后只发 success 事件，由外层关闭弹层，不自动跳转
  inline: { type: Boolean, default: false },
  // panel = 'admin' 表示后台登录页：只提供密码登录，后端在同一次请求里签发后台会话
  panel: { type: String, default: '' }
})

const emit = defineEmits(['switch', 'success'])

const isAdminPanel = computed(() => props.panel === 'admin')

const {
  loginMode,
  tabs,
  account,
  password,
  codeForm,
  loading,
  sending,
  countdown,
  loginByPassword,
  sendCode,
  loginByCode
} = useLogin({
  redirect: () => unref(props.redirect),
  panel: props.panel,
  onSuccess: props.inline ? (data) => emit('success', data) : null
})

function onSubmitPassword() {
  loginByPassword()
}

function onSubmitCode() {
  loginByCode()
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
  margin-bottom: 20px;
}
/* 登录方式切换 */
.login-tabs {
  display: flex;
  gap: 4px;
  padding: 4px;
  margin-bottom: 20px;
  border-radius: 10px;
  background: rgba(0, 0, 0, 0.04);
}
.login-tab {
  flex: 1;
  padding: 8px 0;
  font-size: 13px;
  color: var(--text-muted);
  background: transparent;
  border: none;
  border-radius: 8px;
  cursor: pointer;
  transition: color 0.2s, background 0.2s;
}
.login-tab.is-active {
  /* 用卡片色而不是 #fff：深色模式下白底 + 浅色文字会几乎不可读 */
  color: var(--text-strong, var(--text));
  background: var(--bg-card);
  box-shadow: var(--shadow-sm);
}
.auth-form {
  margin-bottom: 16px;
}
.code-row {
  display: flex;
  gap: 8px;
}
.code-row .input {
  flex: 1;
}
.form-hint {
  margin-top: 6px;
  font-size: 12px;
  color: var(--text-muted);
}
.form-actions {
  display: flex;
  justify-content: flex-end;
  margin: -8px 0 16px;
}
.link {
  font-size: 12px;
  color: var(--text-muted);
}
.link:hover {
  color: var(--primary);
}
/* 与 <router-link> 保持一致：按钮形态的无下划线文字链接 */
.link-btn {
  padding: 0;
  background: transparent;
  border: none;
  font: inherit;
  cursor: pointer;
}
.login-tab:focus-visible,
.link-btn:focus-visible {
  outline: 2px solid var(--primary);
  outline-offset: 2px;
}
.auth-bottom {
  text-align: center;
  margin-top: 24px;
  font-size: 13px;
  color: var(--text-muted);
}
</style>
