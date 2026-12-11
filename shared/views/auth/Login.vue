<template>
  <LoginPanel :redirect="redirect" :panel="panel" @switch="go" />
</template>

<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import LoginPanel from '../../auth/panels/LoginPanel.vue'
import { AUTH_PATHS } from '../../auth/paths.js'

const router = useRouter()
const route = useRoute()

const redirect = computed(() => (typeof route.query.redirect === 'string' ? route.query.redirect : ''))

// 后台登录路由带 meta.panel = 'admin'：登录时一并签发后台会话（见 admin/src/router.js）
const panel = computed(() => (route.meta?.panel === 'admin' ? 'admin' : ''))

function go(mode) {
  // 后台工程只构建了 /admin 下的认证页：切到找回密码时在后台内部跳转，
  // 否则会落到 /auth/forgot 被整页交给站点（开发态还会在兜底重定向上打转）
  if (panel.value === 'admin') {
    const target = mode === 'forgot' ? '/admin/forgot' : '/admin/login'
    router.push(redirect.value ? { path: target, query: { redirect: redirect.value } } : target)
    return
  }
  router.push(AUTH_PATHS[mode] || AUTH_PATHS.login)
}
</script>
