<template>
  <RegisterPanel @switch="go" />
</template>

<script setup>
import { useRouter } from 'vue-router'
import RegisterPanel from '../panels/RegisterPanel.vue'
import { AUTH_PATHS } from '../paths.js'

const router = useRouter()

function go(mode) {
  router.push(AUTH_PATHS[mode] || AUTH_PATHS.login)
}
</script>
