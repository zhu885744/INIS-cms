<template>
  <ForgotPanel @switch="go" />
</template>

<script setup>
import { useRouter } from 'vue-router'
import ForgotPanel from '../panels/ForgotPanel.vue'
import { AUTH_PATHS } from '../paths.js'

const router = useRouter()

function go(mode) {
  router.push(AUTH_PATHS[mode] || AUTH_PATHS.login)
}
</script>
