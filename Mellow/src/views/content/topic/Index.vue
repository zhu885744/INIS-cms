<template>
  <div class="topics-page">
    <!-- 社区主页 banner：编辑式排版，数据与当前榜单同步 -->
    <section class="topic-hero">
      <div class="hero-grain" aria-hidden="true" />
      <div class="hero-copy">
        <span class="hero-eyebrow">TOPIC COMMUNITY</span>
        <h1>话题广场</h1>
        <p>从一个 <strong>#话题#</strong> 开始，遇见同好、找到正在发生的讨论。</p>
        <div class="hero-actions">
          <a class="hero-explore" href="#topic-board" @click.prevent="scrollToBoard">
            <i class="bi bi-compass" /> 探索话题
          </a>
          <RouterLink v-if="isLogged" to="/" class="hero-create">
            <i class="bi bi-pencil-square" /> 去发布带话题的内容
          </RouterLink>
          <button v-else type="button" class="hero-create" @click="goLogin">
            <i class="bi bi-pencil-square" /> 登录后参与讨论
          </button>
        </div>
      </div>
      <div class="hero-stats" aria-label="榜单统计">
        <div><strong>{{ totalTopics }}</strong><span>话题</span></div>
        <div><strong>{{ totalContent }}</strong><span>内容</span></div>
        <div><strong>{{ totalFollows }}</strong><span>关注</span></div>
      </div>
    </section>

    <!-- 我关注的 / 登录引导 -->
    <section v-if="isLogged" class="followed-strip">
      <div class="strip-head">
        <span class="strip-label"><i class="bi bi-star-fill" /> 我关注的</span>
        <span class="strip-count">{{ mine.length }}</span>
      </div>
      <div v-if="mine.length" class="strip-chips">
        <RouterLink v-for="item in mine" :key="item.id" :to="`/topic/${item.id}`" class="followed-chip">
          <span class="chip-hash">#</span>{{ item.name }}
          <span class="chip-count">{{ item.follow_count || 0 }}</span>
        </RouterLink>
      </div>
      <p v-else class="strip-empty">还没有关注的话题，点下方卡片上的「关注」即可订阅。</p>
    </section>
    <section v-else class="login-invite">
      <div>
        <strong>把感兴趣的话题收进你的关注列表</strong>
        <p>登录后可以关注话题、在话题页置顶内容，也能第一时间看到新讨论。</p>
      </div>
      <button type="button" class="btn btn-primary btn-sm" @click="goLogin">登录 / 注册</button>
    </section>

    <!-- 搜索与筛选 -->
    <section class="topic-toolbar">
      <div class="topic-search">
        <i class="bi bi-search" aria-hidden="true" />
        <FormInput
          v-model="keyword"
          type="search"
          placeholder="搜索话题：旅行 / 美食 / 摄影…"
          aria-label="搜索话题"
          @keyup.enter="searchNow"
          @keyup.esc="clearSearch"
        />
        <button type="button" class="search-submit" @click="searchNow">搜索</button>
      </div>
      <div class="toolbar-row">
        <div class="filter-tabs" role="tablist" aria-label="话题筛选">
          <button
            v-for="tab in FILTERS"
            :key="tab.value"
            type="button"
            role="tab"
            :aria-selected="filter === tab.value"
            :class="{ active: filter === tab.value }"
            @click="filter = tab.value"
          >{{ tab.label }}</button>
        </div>
        <div class="sort-pick">
          <FormSelect v-model="sort" :options="SORTS" />
        </div>
      </div>
    </section>

    <!-- 精选展区：只在无搜索、看全部时露出 -->
    <section v-if="!keyword && filter === 'all' && featured.length" class="featured-section">
      <div class="section-head">
        <div>
          <span class="section-kicker">EDITOR'S PICK</span>
          <h2>精选话题</h2>
        </div>
        <span class="section-note">社区里值得一看的栏目</span>
      </div>
      <div class="featured-grid">
        <TopicPlazaCard
          v-for="item in featured"
          :key="`f-${item.id}`"
          :item="item"
          featured
          @changed="onFollowChanged"
        />
      </div>
    </section>

    <!-- 话题榜 -->
    <section id="topic-board" class="board-section">
      <div class="section-head">
        <div>
          <span class="section-kicker">TRENDING</span>
          <h2>{{ keyword ? '搜索结果' : '热门话题榜' }}</h2>
        </div>
        <span class="section-note">{{ items.length }} 个话题 · 按{{ sortLabel }}排序</span>
      </div>

      <div v-if="loading" class="board-grid" aria-busy="true">
        <div v-for="n in 6" :key="n" class="skeleton-card">
          <span class="skeleton-cover" />
          <span class="skeleton-lines"><i /><i /></span>
        </div>
      </div>

      <template v-else>
        <div v-if="items.length" class="board-grid">
          <TopicPlazaCard
            v-for="(item, index) in items"
            :key="item.id"
            :item="item"
            :rank="index + 1"
            @changed="onFollowChanged"
          />
        </div>
        <EmptyState
          v-else
          :text="emptyText"
        />
        <div v-if="!items.length && (keyword || filter !== 'all')" class="empty-actions">
          <button type="button" class="btn btn-sm" @click="resetFilters">查看全部话题</button>
        </div>
      </template>
    </section>
  </div>
</template>

<script setup>
/**
 * 话题广场 /topics
 *
 * - 榜单来自 topics/board（热度 = 文章×3 + 动态×2 + 关注×2），前端提供筛选 / 排序 / 搜索
 * - 我关注的来自 topics/mine（未登录不展示，改为登录引导）
 * - 卡片（含关注交互）由 TopicPlazaCard 渲染；/feed 的话题 tab 仍用 TopicBoard，互不影响
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import FormInput from '@/components/form/FormInput.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import EmptyState from '@/components/EmptyState.vue'
import TopicPlazaCard from '@/components/TopicPlazaCard.vue'
import { listTopics, listMyTopics } from '@/api/topics'
import { useUserStore } from '@/stores/user'
import { openAuth } from '@/auth/useAuth'
import { storeToRefs } from 'pinia'

const FILTERS = [
  { value: 'all', label: '全部' },
  { value: 'recommend', label: '精选' },
  { value: 'mine', label: '我已关注' }
]
const SORTS = [
  { value: 'heat', label: '热度' },
  { value: 'content', label: '讨论量' },
  { value: 'follow', label: '关注数' },
  { value: 'new', label: '最新创建' }
]

const router = useRouter()
const userStore = useUserStore()
const { user } = storeToRefs(userStore)
const isLogged = computed(() => !!user.value?.id)

const loading = ref(true)
const keyword = ref('')
const appliedKeyword = ref('')
const filter = ref('all')
const sort = ref('heat')
const list = ref([])
const mine = ref([])
let searchTimer = null

// 榜单统计（搜索时随结果变化，文案不写死「全站」）
const totalTopics = computed(() => list.value.length)
const totalContent = computed(() =>
  list.value.reduce((sum, item) => sum + Number(item.article_count || 0) + Number(item.moment_count || 0), 0)
)
const totalFollows = computed(() =>
  list.value.reduce((sum, item) => sum + Number(item.follow_count || 0), 0)
)
const sortLabel = computed(() => SORTS.find((s) => s.value === sort.value)?.label || '热度')

const sortValue = (item) => {
  if (sort.value === 'content') return Number(item.article_count || 0) + Number(item.moment_count || 0)
  if (sort.value === 'follow') return Number(item.follow_count || 0)
  if (sort.value === 'new') return Number(item.create_time || 0)
  return Number(item.heat || 0)
}

// 精选展区取榜单里 recommend 的前三位；无搜索、看全部时才展示
const featured = computed(() => {
  if (appliedKeyword.value || filter.value !== 'all') return []
  return list.value.filter((item) => Number(item.recommend) === 1).sort((a, b) => sortValue(b) - sortValue(a)).slice(0, 3)
})

// 榜单：筛选 → 排序（派生，不在模板里算）
const items = computed(() => {
  let source = list.value
  if (filter.value === 'recommend') source = source.filter((item) => Number(item.recommend) === 1)
  if (filter.value === 'mine') {
    // 我关注的可能不在榜单前 50，合并 mine 全量并去重，避免「关注了却看不到」
    const followed = new Set(mine.value.map((item) => item.id))
    source = [...mine.value, ...list.value.filter((item) => !followed.has(item.id))]
      .filter((item) => item.is_following)
  }
  return [...source].sort((a, b) => sortValue(b) - sortValue(a))
})

const emptyText = computed(() => {
  if (appliedKeyword.value) return '没有找到相关话题，换个关键词试试'
  if (filter.value === 'mine') return isLogged.value ? '你还没有关注任何话题' : '登录后即可关注话题'
  if (filter.value === 'recommend') return '暂时没有精选话题'
  return '还没有话题，去动态或文章里写 #话题# 试试'
})

async function loadBoard() {
  loading.value = true
  try {
    const res = await listTopics({ keyword: appliedKeyword.value.trim(), limit: 50 })
    list.value = res?.data || []
  } catch {
    list.value = []
  } finally {
    loading.value = false
  }
}

async function loadMine() {
  if (!isLogged.value) {
    mine.value = []
    return
  }
  try {
    const res = await listMyTopics()
    mine.value = res?.data || []
  } catch {
    mine.value = []
  }
}

function searchNow() {
  clearTimeout(searchTimer)
  const next = keyword.value.trim()
  if (next === appliedKeyword.value.trim()) return
  appliedKeyword.value = keyword.value
  loadBoard()
}

function clearSearch() {
  keyword.value = ''
  searchNow()
}

function resetFilters() {
  keyword.value = ''
  appliedKeyword.value = ''
  filter.value = 'all'
  sort.value = 'heat'
  loadBoard()
}

function onFollowChanged({ id, is_following, follow_count }) {
  // 事件上行：页面作为数据所有者更新状态，卡片不直接改 props
  const rows = [...list.value, ...mine.value].filter((item) => item.id === id)
  rows.forEach((row) => {
    row.is_following = is_following
    row.follow_count = follow_count
  })
  loadMine()
}

function goLogin() {
  openAuth('login', { redirect: router.currentRoute.value.fullPath })
}

function scrollToBoard() {
  document.getElementById('topic-board')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

// 输入防抖：停 300ms 自动搜索，回车立即搜；Esc 清空
watch(keyword, (value) => {
  clearTimeout(searchTimer)
  if (value.trim() === appliedKeyword.value.trim()) return
  searchTimer = setTimeout(() => {
    appliedKeyword.value = value
    loadBoard()
  }, 300)
})

watch(isLogged, (logged) => { if (logged) loadMine() })

onMounted(() => {
  loadBoard()
  loadMine()
})

onBeforeUnmount(() => clearTimeout(searchTimer))
</script>

<style scoped>
.topics-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

/* ---------- Hero ---------- */
.topic-hero {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  overflow: hidden;
  padding: 34px 36px;
  border: 1px solid var(--primary-soft);
  border-radius: var(--radius-xl);
  background:
    radial-gradient(circle at 88% 18%, var(--accent-soft), transparent 42%),
    linear-gradient(135deg, var(--accent-wash), var(--bg-card) 70%);
}
.hero-grain {
  position: absolute;
  inset: 0;
  pointer-events: none;
  opacity: 0.5;
  background-image: radial-gradient(var(--primary-soft) 0.6px, transparent 0.6px);
  background-size: 14px 14px;
  mask-image: linear-gradient(90deg, transparent 45%, #000 100%);
  -webkit-mask-image: linear-gradient(90deg, transparent 45%, #000 100%);
}
.hero-copy,
.hero-stats { position: relative; z-index: 1; }
.hero-eyebrow {
  font-size: 10px;
  letter-spacing: 0.2em;
  font-weight: 700;
  color: var(--primary);
}
.hero-copy h1 {
  margin: 8px 0 10px;
  font-size: clamp(28px, 4vw, 38px);
  font-family: var(--font-serif);
  letter-spacing: 0.04em;
  color: var(--text);
}
.hero-copy p {
  margin: 0;
  max-width: 46ch;
  font-size: 13px;
  line-height: 1.8;
  color: var(--text-muted);
}
.hero-copy p strong { color: var(--primary-deep); font-weight: 600; }
.hero-actions { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 20px; }
.hero-explore,
.hero-create {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 9px 16px;
  border: 1px solid var(--primary);
  border-radius: 999px;
  background: var(--primary);
  color: var(--primary-contrast);
  font-size: 13px;
  font-weight: 600;
  text-decoration: none;
  cursor: pointer;
  transition: transform 0.18s, box-shadow 0.18s;
}
.hero-create {
  background: transparent;
  color: var(--primary);
  border-color: var(--primary-soft);
}
.hero-explore:hover,
.hero-create:hover { transform: translateY(-1px); box-shadow: var(--shadow-sm); }
.hero-stats { display: flex; gap: 28px; flex-shrink: 0; }
.hero-stats > div {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  min-width: 56px;
}
.hero-stats strong {
  font-family: var(--font-serif);
  font-size: 26px;
  line-height: 1;
  color: var(--primary-deep);
  font-variant-numeric: tabular-nums;
}
.hero-stats span { font-size: 11px; letter-spacing: 0.1em; color: var(--text-muted); }

/* ---------- 关注 / 登录引导 ---------- */
.followed-strip,
.login-invite {
  padding: 14px 18px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-card);
}
.strip-head { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; }
.strip-label { font-size: 13px; font-weight: 600; color: var(--text-soft); }
.strip-label .bi { color: var(--warning); margin-right: 4px; }
.strip-count {
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--bg-muted);
  color: var(--text-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}
.strip-chips { display: flex; gap: 8px; flex-wrap: wrap; }
.followed-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 12px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--bg-muted);
  color: var(--text-soft);
  font-size: 12px;
  text-decoration: none;
  transition: border-color 0.18s, color 0.18s;
}
.followed-chip:hover { border-color: var(--primary-soft); color: var(--primary); }
.chip-hash { color: var(--primary); font-weight: 700; }
.chip-count { font-size: 10px; color: var(--text-light); font-variant-numeric: tabular-nums; }
.strip-empty { margin: 0; font-size: 12px; color: var(--text-muted); }
.login-invite {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  border-color: var(--primary-soft);
  background: linear-gradient(135deg, var(--accent-wash), var(--bg-card));
}
.login-invite strong { font-size: 13px; color: var(--text); }
.login-invite p { margin: 4px 0 0; font-size: 12px; color: var(--text-muted); }

/* ---------- 工具条 ---------- */
.topic-toolbar { display: flex; flex-direction: column; gap: 12px; }
.topic-search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 44px;
  padding: 0 8px 0 14px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--bg-card);
  color: var(--text-light);
  transition: border-color 0.18s, box-shadow 0.18s;
}
.topic-search:focus-within {
  border-color: var(--primary-soft);
  box-shadow: 0 0 0 3px var(--accent-ring);
}
.topic-search > i { flex-shrink: 0; font-size: 14px; }
.topic-search :deep(input) { flex: 1; min-width: 0; border: none; background: transparent; box-shadow: none; }
.topic-search :deep(input:focus) { box-shadow: none; }
.search-clear,
.search-submit {
  flex-shrink: 0;
  border: none;
  background: transparent;
  color: var(--text-light);
  font-size: 12px;
  cursor: pointer;
}
.search-submit {
  padding: 7px 16px;
  border-radius: 999px;
  background: var(--accent-soft);
  color: var(--primary);
  font-weight: 600;
}
.toolbar-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.filter-tabs { display: inline-flex; gap: 4px; padding: 3px; border-radius: 999px; background: var(--bg-muted); }
.filter-tabs button {
  padding: 6px 14px;
  border: none;
  border-radius: 999px;
  background: transparent;
  color: var(--text-muted);
  font-size: 12px;
  font-family: inherit;
  cursor: pointer;
  transition: color 0.18s, background 0.18s;
}
.filter-tabs button.active { background: var(--bg-card); color: var(--primary); font-weight: 600; box-shadow: var(--shadow-sm); }
.sort-pick { display: inline-flex; align-items: center; gap: 8px; font-size: 12px; color: var(--text-muted); }
.sort-pick :deep(.select-menu) { min-width: 108px; }

/* ---------- 分区 ---------- */
.section-head { display: flex; align-items: flex-end; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.section-kicker { font-size: 10px; letter-spacing: 0.18em; font-weight: 700; color: var(--primary); }
.section-head h2 { margin: 4px 0 0; font-size: 19px; font-family: var(--font-serif); color: var(--text); }
.section-note { font-size: 12px; color: var(--text-muted); }
.featured-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 14px; }
.board-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 12px; }
.empty-actions { display: flex; justify-content: center; margin-top: 4px; }

/* 骨架屏 */
.skeleton-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  background: var(--bg-card);
}
.skeleton-cover,
.skeleton-lines i {
  display: block;
  border-radius: var(--radius-xs);
  background: linear-gradient(90deg, var(--border-soft), var(--border), var(--border-soft));
  background-size: 200% 100%;
  animation: shimmer 1.3s linear infinite;
}
.skeleton-cover { width: 46px; height: 46px; flex-shrink: 0; }
.skeleton-lines { flex: 1; display: flex; flex-direction: column; gap: 8px; }
.skeleton-lines i { height: 10px; width: 70%; }
.skeleton-lines i:last-child { width: 45%; height: 8px; }
@keyframes shimmer { from { background-position: 200% 0; } to { background-position: -200% 0; } }

@media (prefers-reduced-motion: reduce) {
  .skeleton-cover, .skeleton-lines i { animation: none; }
}

@media (max-width: 720px) {
  .topic-hero { flex-direction: column; align-items: flex-start; padding: 24px; }
  .hero-stats { gap: 24px; align-self: stretch; justify-content: space-between; }
  .login-invite { flex-direction: column; align-items: flex-start; }
  .sort-pick { width: 100%; justify-content: flex-end; }
  .board-grid { grid-template-columns: 1fr; }
}
</style>
