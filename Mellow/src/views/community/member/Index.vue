<template>
  <div class="members-page">
    <section class="members-shell">
      <header class="members-head">
        <div class="head-copy">
          <h1>社区成员</h1>
          <p>认识正在共同建设这个社区的人。</p>
        </div>
        <div class="head-search">
          <i class="bi bi-search" aria-hidden="true" />
          <FormInput
            v-model="keyword"
            type="search"
            placeholder="搜索用户名或昵称"
            aria-label="搜索成员"
            @keyup.enter="searchNow"
            @keyup.esc="clearSearch"
          />
          <button type="button" class="search-go" title="搜索" @click="searchNow">
            <i class="bi bi-search" />
          </button>
        </div>
      </header>

      <div v-if="loading && !list.length" class="is-loading"><span class="spinner" /> 正在加载成员…</div>

      <template v-else>
        <div v-if="list.length" class="member-grid">
          <RouterLink
            v-for="item in list"
            :key="item.id"
            :to="authorPath(item) || '/'"
            class="member-card"
          >
            <div class="member-main">
              <AvatarFrame
                :src="item.avatar || ''"
                :name="item.nickname || ''"
                size="42px"
                :verified="item.cert || null"
                alt="头像"
              />
              <div class="member-info">
                <div class="member-name-row">
                  <span class="member-name">{{ item.nickname || '未设置昵称' }}</span>
                  <span v-if="item.user_no" class="member-no">@{{ item.user_no }}</span>
                </div>
                <div class="member-joined">
                  <i class="bi bi-calendar3" aria-hidden="true" />
                  {{ item.create_time ? formatDate(item.create_time) : '—' }} 加入
                </div>
                <p class="member-desc">{{ item.description || '这位成员还没有填写个人简介。' }}</p>
              </div>
              <i class="bi bi-chevron-right member-arrow" aria-hidden="true" />
            </div>
          </RouterLink>
        </div>

        <EmptyState v-else :text="keyword ? '没有找到相关成员' : '还没有成员'" />

        <div v-if="totalPages > 1" class="member-pagination">
          <Pagination :current="page" :total="total" :page-size="limit" @update:current="onPage" />
        </div>
      </template>
    </section>
  </div>
</template>

<script setup>
/**
 * 社区成员 /members
 *
 * 展示全部正常账号（status=0）的成员卡片：头像 / 昵称 / 用户号 / 加入日期 / 简介。
 * 列表来自 users/all（type=common，匿名可读），字段按当前身份自动脱敏。
 * 搜索走 users/all 的 like=nickname|关键词（后端按 common 规则处理）。
 */
import { computed, onMounted, ref, watch } from 'vue'
import FormInput from '@/components/form/FormInput.vue'
import AvatarFrame from '@/components/AvatarFrame.vue'
import EmptyState from '@/components/EmptyState.vue'
import Pagination from '@/components/Pagination.vue'
import { listUsers } from '@/api/users'
import { authorPath } from '@/utils/author'
import { formatDate } from '@/utils/time'
import { debounce } from '@/utils/helper'

const limit = 24
const list = ref([])
const total = ref(0)
const page = ref(1)
const keyword = ref('')
const appliedKeyword = ref('')
const loading = ref(false)

const totalPages = computed(() => Math.ceil(total.value / limit))

async function load() {
  loading.value = true
  try {
    const params = {
      page: page.value,
      limit,
      order: 'create_time desc',
      field: 'id,user_no,nickname,avatar,description,cert,create_time',
      where: JSON.stringify({ status: 0 })
    }
    if (appliedKeyword.value.trim()) params.like = `nickname|${appliedKeyword.value.trim()}`

    const res = await listUsers(params)
    const data = res?.data || {}
    list.value = Array.isArray(data.data) ? data.data : (Array.isArray(data) ? data : [])
    total.value = Number(data.count || 0)
  } catch {
    list.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

function searchNow() {
  page.value = 1
  appliedKeyword.value = keyword.value
  load()
}

function clearSearch() {
  keyword.value = ''
  searchNow()
}

function onPage(p) {
  page.value = p
  load()
}

// 输入防抖：停 300ms 自动搜索；回车立即搜
const debouncedSearch = debounce(searchNow, 300)
watch(keyword, (value) => {
  if (value.trim() === appliedKeyword.value.trim()) return
  debouncedSearch()
})

onMounted(load)
</script>

<style scoped>
.members-page {
  /* 顶部不用再加间距：layout-body 已给左右两栏统一 padding-top，避免比右侧栏低一截 */
  padding: 0 0 32px;
}
.members-shell {
  padding: 20px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  box-shadow: var(--shadow-sm);
}
.members-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 18px;
}
.head-copy h1 {
  margin: 0 0 4px;
  font-size: 20px;
  font-family: var(--font-serif);
  color: var(--text);
}
.head-copy p {
  margin: 0;
  font-size: 13px;
  color: var(--text-muted);
}
.head-search {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 36px;
  padding: 0 6px 0 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
  color: var(--text-light);
  min-width: 240px;
}
.head-search:focus-within {
  border-color: var(--primary-soft);
}
.head-search :deep(input),
.head-search :deep(input:focus) {
  flex: 1;
  min-width: 0;
  border: none !important;
  background: transparent !important;
  box-shadow: none !important;
  outline: none !important;
  height: auto;
  padding: 0;
  font-size: 13px;
  color: var(--text);
}
.search-clear,
.search-go {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  border: none;
  background: transparent;
  color: var(--text-muted);
  font-size: 12px;
  cursor: pointer;
}
.search-go {
  width: 28px;
  height: 26px;
  border-radius: var(--radius-xs);
  background: var(--primary);
  color: var(--primary-contrast, #fff);
  font-size: 13px;
}

.member-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: 12px;
}
.member-card {
  display: flex;
  min-width: 0;
  padding: 14px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: transparent;
  color: inherit;
  text-decoration: none;
  transition: border-color 0.18s, box-shadow 0.18s, transform 0.18s;
}
.member-card:hover {
  border-color: var(--primary-soft);
  box-shadow: var(--shadow-sm);
  transform: translateY(-2px);
}
/* 头像尺寸兜底：即便 AvatarFrame 的 inline 尺寸失效，也不允许撑爆卡片。
   注意不能给 .avatar-frame 加 overflow:hidden —— 头像框装饰与认证角标需要探出边界，
   所以只约束里面的 <img>，并让容器 flex-shrink:0。 */
.member-card :deep(.avatar-frame) {
  flex-shrink: 0;
  width: 42px !important;
  height: 42px !important;
}
.member-card :deep(.avatar-frame-img) {
  max-width: 100%;
  max-height: 100%;
}
.member-main {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  flex: 1;
  min-width: 0;
}
.member-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.member-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex-wrap: wrap;
}
.member-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.member-no {
  font-size: 11px;
  color: var(--text-light);
}
.member-joined {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--text-muted);
}
.member-desc {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.member-arrow {
  flex-shrink: 0;
  align-self: center;
  font-size: 14px;
  color: var(--text-light);
}
.member-card:hover .member-arrow { color: var(--primary); }

.member-pagination {
  display: flex;
  justify-content: center;
  margin-top: 18px;
}
.is-loading {
  padding: 48px;
  text-align: center;
  color: var(--text-muted);
  font-size: 13px;
}

@media (max-width: 640px) {
  .members-shell { padding: 14px; }
  .head-search { width: 100%; }
  .member-grid { grid-template-columns: 1fr; }
}
</style>
