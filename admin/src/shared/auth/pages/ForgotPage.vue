<template>
  <ForgotPanel :login-path="loginPath" @switch="go" />
</template>

<script setup>
import { useRoute, useRouter } from 'vue-router'
import ForgotPanel from '../panels/ForgotPanel.vue'
import { AUTH_PATHS } from '../paths.js'

const props = defineProps({
  // 重置成功后 / 点「立即登录」要去的登录页；默认就是统一的 /auth/login
  loginPath: { type: String, default: AUTH_PATHS.login }
})

const router = useRouter()
const route = useRoute()

function go(mode) {
  // 回登录页时带上 redirect：登录成功后还能回到原本要去的后台地址
  const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : ''
  const target = mode === 'login' ? props.loginPath : AUTH_PATHS[mode] || props.loginPath
  router.push(redirect && target === props.loginPath ? { path: target, query: { redirect } } : target)
}
</script>
