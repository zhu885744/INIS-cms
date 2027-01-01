<template>
  <div class="oauth-finish">
    <div class="oauth-finish-card">
      <template v-if="status === 'loading'">
        <span class="spinner" />
        <h2>正在完成登录</h2>
        <p>正在从统一回调域取回登录状态，请稍候…</p>
      </template>
      <template v-else>
        <i class="bi bi-exclamation-triangle oauth-finish-icon" />
        <h2>登录未完成</h2>
        <p>{{ message }}</p>
        <RouterLink to="/" class="btn btn-primary btn-sm">返回首页</RouterLink>
      </template>
    </div>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { exchangeOauthRelayTicket } from '@/api/oauth'
import { useUserStore } from '@/stores/user'
import { toast } from '@/utils/toast'
import { safeOauthRedirect } from '@/utils/oauth'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const status = ref('loading')
const message = ref('')

onMounted(async () => {
  const ticket = String(route.query.ticket || '')
  if (!ticket) {
    status.value = 'error'
    message.value = '缺少登录票据，请重新发起社交登录'
    return
  }
  // 票据一次性有效：清掉地址栏参数，避免刷新重复兑换
  history.replaceState(null, '', window.location.pathname)

  try {
    const res = await exchangeOauthRelayTicket(ticket)
    const data = res?.data || {}
    const validTime = Number(data.valid_time) > 0 ? Number(data.valid_time) : 15 * 24 * 60 * 60
    if (!data.token) throw new Error('登录票据无效')

    userStore.persistToken(data.token, validTime)
    userStore.setUser(data.user, validTime)
    await userStore.checkLoginState()
    toast.success('登录成功')
    router.replace(safeOauthRedirect(data.redirect || '/', userStore.user))
  } catch (err) {
    status.value = 'error'
    message.value = err?.msg || err?.message || '登录票据无效或已过期，请重新发起社交登录'
  }
})
</script>

<style scoped>
.oauth-finish {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 60vh;
}
.oauth-finish-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 32px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  box-shadow: var(--shadow-sm);
  text-align: center;
}
.oauth-finish-card h2 {
  margin: 0;
  font-size: 18px;
}
.oauth-finish-card p {
  margin: 0;
  color: var(--text-muted);
  font-size: 13px;
}
.oauth-finish-icon {
  color: var(--danger);
  font-size: 28px;
}
</style>
