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
  router.push(AUTH_PATHS[mode] || AUTH_PATHS.login)
}
</script>
