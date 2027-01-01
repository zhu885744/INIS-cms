<template>
  <LoginPanel :redirect="redirect" @switch="go" />
</template>

<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import LoginPanel from '../../../auth/panels/LoginPanel.vue'
import { AUTH_PATHS } from '../../../auth/paths.js'

const router = useRouter()
const route = useRoute()

const redirect = computed(() => (typeof route.query.redirect === 'string' ? route.query.redirect : ''))

function go(mode) {
  router.push(AUTH_PATHS[mode] || AUTH_PATHS.login)
}
</script>
