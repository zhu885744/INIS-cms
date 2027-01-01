<template>
  <div class="profile-page">
    <div v-if="loading" class="tip-line"><span class="spinner" /> 正在读取资料…</div>

    <template v-else-if="profile">
      <!-- 头部资料卡 -->
      <section class="card card-pad hero">
        <div class="hero-main">
          <span class="hero-avatar">
            <img v-if="avatarUrl" :src="avatarUrl" :alt="profile.nickname || '头像'" @error="avatarFailed = true" />
            <span v-else>{{ (profile.nickname || '?').slice(0, 1) }}</span>
          </span>
          <div class="hero-info">
            <div class="hero-name-row">
              <h2>{{ profile.nickname || '未设置昵称' }}</h2>
              <TitleBadge v-if="title || titlePayload" :payload="titlePayload || {}" :text="title" size="md" />
              <span v-if="isSelf" class="tag tag-self">当前账号</span>
              <span v-if="Number(profile.id) === 1" class="tag tag-root">系统管理员</span>
            </div>
            <div class="hero-meta">
              <span v-if="profile.user_no">用户号 {{ profile.user_no }}</span>
              <span v-if="level">Lv.{{ level }}</span>
              <span :class="statusClass">{{ statusText }}</span>
            </div>
            <p class="hero-desc">{{ profile.description || '这位用户还没有填写个人简介。' }}</p>
          </div>
        </div>
        <div class="hero-side">
          <RouterLink v-if="!isSelf" class="btn btn-sm" :to="`/admin/users/profile/${profile.id}`">
            <i class="bi bi-person-badge" /> 资料详情
          </RouterLink>
          <RouterLink class="btn btn-sm" to="/admin/users">
            <i class="bi bi-people" /> 用户管理
          </RouterLink>
        </div>
      </section>

      <div class="profile-grid">
        <!-- 基础信息 -->
        <section class="card card-pad">
          <h3 class="card-title"><i class="bi bi-person-lines-fill" /> 基础信息</h3>
          <dl class="info-list">
            <div><dt>用户 ID</dt><dd>{{ profile.id }}</dd></div>
            <div><dt>用户号</dt><dd>{{ profile.user_no || '—' }}</dd></div>
            <div><dt>账号</dt><dd>{{ profile.account || '—' }}</dd></div>
            <div><dt>昵称</dt><dd>{{ profile.nickname || '—' }}</dd></div>
            <div><dt>邮箱</dt><dd>{{ profile.email || '—' }}</dd></div>
            <div><dt>手机号</dt><dd>{{ profile.phone || '—' }}</dd></div>
            <div><dt>性别</dt><dd>{{ genderText }}</dd></div>
            <div><dt>注册时间</dt><dd>{{ formatTime(profile.create_time) || '—' }}</dd></div>
            <div><dt>最近登录</dt><dd>{{ formatTime(profile.login_time) || '—' }}</dd></div>
            <div><dt>注册来源</dt><dd>{{ profile.source || '—' }}</dd></div>
          </dl>
        </section>

        <!-- 成长数据 -->
        <section class="card card-pad">
          <h3 class="card-title"><i class="bi bi-graph-up-arrow" /> 成长数据</h3>
          <div class="stat-grid">
            <div class="stat-item"><strong>{{ level || 0 }}</strong><span>等级</span></div>
            <div class="stat-item"><strong>{{ profile.exp || 0 }}</strong><span>经验</span></div>
            <div class="stat-item"><strong>{{ profile.integral || 0 }}</strong><span>积分</span></div>
            <div class="stat-item"><strong>{{ badgeCount }}</strong><span>勋章</span></div>
          </div>
          <dl class="info-list">
            <div>
              <dt>头衔</dt>
              <dd>
                <TitleBadge v-if="title || titlePayload" :payload="titlePayload || {}" :text="title" size="sm" />
                <span v-else>—</span>
              </dd>
            </div>
            <div><dt>权限组</dt><dd>{{ groupNames || '—' }}</dd></div>
            <div><dt>封禁次数</dt><dd>{{ profile.ban_count || 0 }}</dd></div>
            <div><dt>账号状态</dt><dd>{{ statusText }}</dd></div>
          </dl>
        </section>

        <!-- 认证信息 -->
        <section class="card card-pad">
          <h3 class="card-title"><i class="bi bi-patch-check" /> 认证信息</h3>
          <template v-if="cert">
            <div v-if="cert.title" class="cert-banner">
              <i class="bi bi-patch-check-fill" />
              <strong>{{ cert.title }}</strong>
              <span v-if="cert.description">{{ cert.description }}</span>
            </div>
            <dl class="info-list">
              <div><dt>认证类型</dt><dd>{{ cert.cert_type_text || cert.type_text || '—' }}</dd></div>
              <div><dt>认证领域</dt><dd>{{ cert.category || '—' }}</dd></div>
              <div><dt>认证状态</dt><dd>{{ cert.status_text || certStatusText }}</dd></div>
              <div><dt>认证时间</dt><dd>{{ formatTime(cert.handle_time || cert.create_time) || '—' }}</dd></div>
              <div v-if="cert.reason"><dt>驳回原因</dt><dd>{{ cert.reason }}</dd></div>
            </dl>
          </template>
          <p v-else class="muted">该用户暂无认证信息。</p>
        </section>

        <!-- 佩戴勋章 -->
        <section class="card card-pad">
          <h3 class="card-title"><i class="bi bi-award" /> 勋章</h3>
          <div v-if="badges.length" class="badge-grid">
            <AchievementBadge
              v-for="b in badges"
              :key="b.id || b.target"
              :badge="b"
              size="sm"
              held
            />
          </div>
          <p v-else class="muted">该用户还没有获得勋章。</p>
        </section>
      </div>
    </template>

    <div v-else class="card card-pad"><EmptyState text="未找到该用户" /></div>
  </div>
</template>

<script setup>
/**
 * 后台个人资料页 /admin/users/profile（看自己）/:id（看他人），用户管理的附属页
 *
 * 只读展示用户资料，数据全部复用现有接口：
 *   - users/one     用户基础字段 + result（等级/权限组）
 *   - badge/held    用户勋章
 *   - user-certification/one  认证信息
 *   - auth-group/all 权限组名称
 * 管理员视角 users/one 返回全量（含 email/phone），非管理员只能看自己。
 */
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import TitleBadge from '@/components/TitleBadge.vue'
import AchievementBadge from '@/components/AchievementBadge.vue'
import EmptyState from '@/components/EmptyState.vue'
import { getUser } from '@/api/users'
import { getUserBadges } from '@/api/badge'
import { listCertifications } from '@/api/user-certification'
import { listAuthGroups } from '@/api/auth-group'
import { useUserStore } from '@/stores/user'
import { pickUserLevel, pickUserTitle, pickUserTitlePayload } from '@/utils/helper'
import { formatTime } from '@/utils/time'
import { getFullUrl } from '@/utils/runtimeConfig'

const route = useRoute()
const userStore = useUserStore()
const { user: me } = storeToRefs(userStore)

const loading = ref(false)
const profile = ref(null)
const badges = ref([])
const cert = ref(null)
const groups = ref([])
const avatarFailed = ref(false)

const uid = computed(() => {
  const raw = route.params.id
  if (raw) {
    // 支持 n10001 形式
    if (/^n\d+$/i.test(raw)) return Number(raw.slice(1))
    return Number(raw) || 0
  }
  return Number(me.value?.id) || 0
})
const isSelf = computed(() => uid.value > 0 && uid.value === Number(me.value?.id))
const title = computed(() => pickUserTitle(profile.value))
const titlePayload = computed(() => pickUserTitlePayload(profile.value))
const level = computed(() => pickUserLevel(profile.value))
const avatarUrl = computed(() => avatarFailed.value ? '' : getFullUrl(profile.value?.avatar || ''))
// 后端 gender 存字符串 boy / girl / 空（与用户列表编辑、前台资料页一致），兼容历史数字值
const genderText = computed(() => {
  const raw = profile.value?.gender
  const g = typeof raw === 'string' ? raw.trim() : raw
  if (g === 'boy' || g === 'male' || g === '男' || g === 1 || g === '1') return '男'
  if (g === 'girl' || g === 'female' || g === '女' || g === 2 || g === '2') return '女'
  if (g === '' || g === 0 || g === '0') return '保密'
  return '未设置'
})
const statusText = computed(() => {
  const s = Number(profile.value?.status)
  if (profile.value?.ban_count > 0 && profile.value?.current_ban_id) return '封禁中'
  if (s === 1) return '冻结'
  if (s === 2) return '待审核'
  return '正常'
})
const statusClass = computed(() => statusText.value === '正常' ? 'is-ok' : 'is-warn')
const certStatusText = computed(() => ({ 0: '待审核', 1: '已通过', 2: '已拒绝' })[Number(cert.value?.status)] || '—')
const badgeCount = computed(() => badges.value.length)
const groupNames = computed(() => {
  const ids = profile.value?.result?.auth?.group?.list || profile.value?.auth?.group?.list || []
  const idList = Array.isArray(ids) ? ids.map((g) => (typeof g === 'object' ? g.id : g)) : []
  const names = groups.value
    .filter((g) => idList.includes(g.id))
    .map((g) => g.name)
    .filter(Boolean)
  return names.join('、')
})

async function load() {
  if (!uid.value) return
  loading.value = true
  avatarFailed.value = false
  try {
    const [userRes, badgeRes, certRes, groupRes] = await Promise.allSettled([
      getUser(uid.value),
      getUserBadges(uid.value),
      listCertifications({ uid: uid.value, limit: 1 }),
      listAuthGroups()
    ])
    profile.value = userRes.status === 'fulfilled' && userRes.value?.code === 200 ? (userRes.value.data || null) : null
    const bd = badgeRes.status === 'fulfilled' ? badgeRes.value?.data : null
    badges.value = Array.isArray(bd) ? bd : (Array.isArray(bd?.list) ? bd.list : (Array.isArray(bd?.data) ? bd.data : []))
    cert.value = certRes.status === 'fulfilled'
      ? (Array.isArray(certRes.value?.data?.data) ? certRes.value.data.data[0] : null)
      : null
    const gr = groupRes.status === 'fulfilled' ? groupRes.value?.data : null
    groups.value = Array.isArray(gr?.data) ? gr.data : (Array.isArray(gr) ? gr : [])
  } finally {
    loading.value = false
  }
}

watch(uid, load, { immediate: true })
</script>

<style scoped>
.profile-page { display: flex; flex-direction: column; gap: 16px; }
.hero { display: flex; align-items: center; justify-content: space-between; gap: 20px; }
.hero-main { display: flex; align-items: center; gap: 16px; min-width: 0; }
.hero-avatar {
  display: inline-flex; width: 64px; height: 64px; flex-shrink: 0;
  align-items: center; justify-content: center; overflow: hidden;
  border-radius: 50%; background: var(--accent-soft);
  font-size: 24px; color: var(--primary-deep);
}
.hero-avatar img { width: 100%; height: 100%; object-fit: cover; }
.hero-info { min-width: 0; }
.hero-name-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.hero-name-row h2 { margin: 0; font-size: 18px; color: var(--text); }
.hero-meta { display: flex; gap: 12px; margin-top: 5px; font-size: 12px; color: var(--text-muted); }
.hero-meta .is-ok { color: var(--success); }
.hero-meta .is-warn { color: var(--warning); }
.hero-desc { margin: 7px 0 0; font-size: 12px; color: var(--text-muted); max-width: 640px; }
.hero-side { display: flex; gap: 8px; flex-shrink: 0; }
.tag { padding: 2px 8px; border-radius: 999px; font-size: 11px; }
.tag-self { color: var(--primary); background: var(--accent-soft); }
.tag-root { color: var(--warning); background: var(--gold-wash); }

.profile-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(360px, 1fr)); gap: 16px; align-items: start; }
.card-title { margin: 0 0 14px; font-size: 14px; font-weight: 600; color: var(--text); }
.card-title .bi { margin-right: 6px; color: var(--primary); }
.info-list { margin: 0; display: flex; flex-direction: column; gap: 9px; }
.info-list > div { display: flex; justify-content: space-between; gap: 12px; font-size: 13px; }
.info-list dt { color: var(--text-muted); flex-shrink: 0; }
.info-list dd { margin: 0; color: var(--text); text-align: right; word-break: break-all; }
.stat-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; margin-bottom: 16px; }
.stat-item { display: flex; flex-direction: column; align-items: center; padding: 12px 4px; border-radius: var(--radius-sm); background: var(--bg-muted); }
.stat-item strong { font-size: 20px; color: var(--primary-deep); font-variant-numeric: tabular-nums; }
.stat-item span { margin-top: 3px; font-size: 11px; color: var(--text-muted); }
.cert-banner { display: flex; align-items: center; gap: 8px; padding: 10px 12px; margin-bottom: 14px; border-radius: var(--radius-sm); background: var(--gold-wash); color: var(--warning); font-size: 13px; }
.cert-banner span { color: var(--text-muted); font-size: 12px; }
.muted { margin: 0; font-size: 13px; color: var(--text-muted); }
.badge-grid { display: flex; flex-wrap: wrap; gap: 8px; }
.tip-line { padding: 48px; text-align: center; color: var(--text-muted); font-size: 13px; }
@media (max-width: 720px) {
  .hero { flex-direction: column; align-items: flex-start; }
  .profile-grid { grid-template-columns: 1fr; }
}
</style>
