<template>
  <div>
    <!-- 登录可见：给出明确提示与登录入口，而不是误报「未找到分类」 -->
    <div v-if="needLogin" class="card card-pad restrict-card">
      <div class="restrict-icon"><i class="bi bi-lock" aria-hidden="true" /></div>
      <h2 class="restrict-title">该分类仅登录可见</h2>
      <p class="restrict-desc">登录后即可查看此分类下的文章</p>
      <div class="restrict-actions">
        <button type="button" class="btn btn-primary" @click="goLogin">立即登录</button>
        <button type="button" class="btn" @click="goCategories">浏览其他分类</button>
      </div>
    </div>
    <EmptyState v-else-if="error" :text="errorMsg" />
    <template v-else>
      <div v-if="categoryInfo.name" class="category-info card card-pad" :style="infoStyle">
        <img
          v-if="categoryInfo.avatar"
          :src="categoryInfo.avatar"
          class="category-avatar"
          @error="onAvatarError"
          loading="lazy"
        />
        <span v-else-if="categoryInfo.icon" class="category-avatar category-avatar-icon">
          <i :class="categoryInfo.icon" />
        </span>
        <div class="category-info-main">
          <h1 class="category-title">
            {{ categoryInfo.name }}
            <span class="category-count">({{ total }})</span>
          </h1>
          <p v-if="categoryInfo.description" class="category-desc">{{ categoryInfo.description }}</p>
        </div>
      </div>

      <!-- 子分类导航：进入父分类时可快速下钻 -->
      <div v-if="children.length" class="sub-nav">
        <span class="sub-nav-label"><i class="bi bi-diagram-3" /> 子分类</span>
        <router-link
          v-for="c in children"
          :key="c.id"
          :to="categoryPath(c, categoryInfo)"
          class="sub-nav-chip"
        >{{ c.name }}</router-link>
      </div>

      <SectionTitle v-if="categoryInfo.name" :title="categoryInfo.name">
        <template #extra>
          <span class="text-muted">共 {{ total }} 篇</span>
        </template>
      </SectionTitle>

      <!-- 热门文章：按阅读量取本分类前 5 篇，纯文字链接 -->
      <div v-if="hotArticles.length" class="hot-card card card-pad">
        <h2 class="hot-title"><i class="bi bi-fire" /> 热门文章</h2>
        <ol class="hot-list">
          <li v-for="(a, i) in hotArticles" :key="a.id">
            <span class="hot-rank" :class="{ 'is-top': i < 3 }">{{ i + 1 }}</span>
            <router-link :to="`/archives/${a.id}`">{{ a.title }}</router-link>
            <span class="hot-views">{{ a.views || 0 }} 阅读</span>
          </li>
        </ol>
      </div>

      <!-- 文章列表与首页「发现」流同款：作者头部 + 标题 + 正文片段 + 互动栏 -->
      <div class="feed">
        <template v-if="loading || listLoading">
          <ArticleSkeleton v-for="i in limit" :key="'sk-' + i" :cover="false" />
        </template>
        <template v-else>
          <ArticleFeedItem
            v-for="a in articles"
            :key="a.id"
            :article="a"
            :like-state="articleLikeStates[a.id]"
          />
          <EmptyState v-if="!articles.length" text="该分类下暂无文章" />
        </template>
      </div>

      <Pagination
        :current="page"
        :total="total"
        :page-size="limit"
        @update:current="(p) => { page = p; loadArticles() }"
      />
    </template>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SectionTitle from '@/components/SectionTitle.vue'
import ArticleFeedItem from '@/components/ArticleFeedItem.vue'
import ArticleSkeleton from '@/components/ArticleSkeleton.vue'
import Pagination from '@/components/Pagination.vue'
import EmptyState from '@/components/EmptyState.vue'
import { call } from '@/api/request'
import { categoryPath } from '@/utils/categoryUrl'
import { likeStates } from '@/api/tags'
import { useUserStore } from '@/stores/user'
import { openAuth } from '@/auth/useAuth'
import { setRouteTitle } from '@/utils/pageTitle'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const loading = ref(true)
const listLoading = ref(false)
const error = ref(false)
const errorMsg = ref('')
const needLogin = ref(false)
const categoryInfo = ref({})
const articles = ref([])
const children = ref([])
const hotArticles = ref([])
const page = ref(1)
const total = ref(0)
const limit = 10

/* 文章卡片的批量点赞状态：与首页 / 话题页同一套做法，
 * 拿到一页文章后批量查一次再下发给卡片，避免每张卡各自请求 */
const articleLikeStates = reactive({})

async function loadArticleLikeStates(list) {
  const ids = list.map((item) => Number(item.id)).filter(Boolean)
  if (!ids.length) return
  try {
    const res = await likeStates('article', ids)
    const states = res?.data?.states || {}
    Object.entries(states).forEach(([id, state]) => {
      articleLikeStates[id] = state
    })
  } catch {
    // 批量失败不阻塞列表：卡片会退化成自己查一次（见 ArticleFeedItem 的 onMounted）
  }
}

function onAvatarError(e) {
  e.target.style.display = 'none'
}

const infoStyle = computed(() => (categoryInfo.value?.color ? { borderLeft: `3px solid ${categoryInfo.value.color}` } : {}))

// 获取分类信息，解析出分类 id（文章 group 字段用的是 |id|）
// 路由参数可能是 id 或 key/中文名：
//  - 纯数字 → article-group/one?id=
//  - key    → article-group/all?where={"key":...}（one 不支持按 key 查）
//  - 中文名  → 在 article-group/all 列表里按 name 匹配
// 可见范围兜底：登录可见分类对匿名访客视为不存在（后端已过滤，这里防止缓存/旧产物漏出）
function categoryVisible(cat) {
  if (!cat) return false
  const scope = Number(cat.scope ?? 1)
  return scope === 1 || (scope === 2 && userStore.isLogged)
}

// 该分类是否存在但仅登录可见（用于区分「未找到」与「需要登录」）
function categoryRestricted(cat) {
  return !!cat && Number(cat.scope ?? 1) === 2 && !userStore.isLogged
}

function goLogin() {
  openAuth('login', { redirect: route.fullPath })
}

function goCategories() {
  router.push('/categories')
}

async function loadCategory() {
  const key = route.params.key
  const parentKey = route.params.parent
  try {
    // 二级分类 /category/父key/子key：先按父 key/id 定位父分类，再在其子级里找目标分类
    if (parentKey) {
      const all = await call('article-group', 'all', { method: 'GET' })
      const list = (all?.data?.data || []).filter(categoryVisible)
      const parent =
        list.find((c) => String(c.id) === String(parentKey)) ||
        list.find((c) => c.key === parentKey) ||
        list.find((c) => c.name === decodeURIComponent(parentKey))
      if (parent) {
        const children = list.filter((c) => Number(c.pid || 0) === Number(parent.id))
        const child =
          children.find((c) => String(c.id) === String(key)) ||
          children.find((c) => c.key === key) ||
          children.find((c) => c.name === decodeURIComponent(key))
        if (child) {
          categoryInfo.value = child
          error.value = false
          return child
        }
      }
      // 父级或子级没匹配上：落到下面单段兜底，避免旧链接/错链直接 404
    }

    if (/^\d+$/.test(String(key))) {
      const one = await call('article-group', 'one', {
        method: 'GET',
        params: { id: key }
      })
      if (one?.data?.id && categoryVisible(one.data)) {
        categoryInfo.value = one.data
        error.value = false
        return one.data
      }
    } else {
      // 用 key 反查分类 id
      const byKey = await call('article-group', 'all', {
        method: 'GET',
        params: {
          where: JSON.stringify({ key }),
          // 必须带 scope/status，否则 categoryVisible 读不到可见范围，匿名会误放行登录可见分类
          field: 'id,key,name,avatar,description,scope,status'
        }
      })
      const hit = (byKey?.data?.data || []).find(categoryVisible)
      if (hit?.id) {
        categoryInfo.value = hit
        error.value = false
        return hit
      }
    }
    // 兜底：全部列表里按 key / 中文名匹配
    const res = await call('article-group', 'all', { method: 'GET' })
    const list = res?.data?.data || []
    const visibleList = list.filter(categoryVisible)
    const matched =
      visibleList.find((c) => String(c.id) === String(key)) ||
      visibleList.find((c) => c.key === key) ||
      visibleList.find((c) => c.name === decodeURIComponent(key))
    if (matched) {
      categoryInfo.value = matched
      error.value = false
      return matched
    }
    // 未找到可见分类时，查一次 gate 区分「不存在」与「仅登录可见」
    try {
      const gate = await call('article-group', 'gate', {
        method: 'GET',
        params: { key }
      })
      if (gate?.data && Number(gate.data.scope) === 2 && !userStore.isLogged) {
        needLogin.value = true
        return null
      }
    } catch {
      // gate 失败就按原来的「未找到」处理
    }
    error.value = true
    errorMsg.value = '未找到该分类'
    return null
  } catch {
    error.value = true
    errorMsg.value = '获取分类信息失败'
    return null
  }
}

// 获取分类下文章列表：where={"group":"|分类ID|"}，竖线必须
async function loadArticles() {
  const groupId = categoryInfo.value?.id
  if (!groupId) return
  listLoading.value = true
  try {
    const res = await call('article', 'all', {
      method: 'GET',
      params: {
        page: page.value,
        limit,
        where: JSON.stringify({ group: `|${groupId}|` }),
        order: 'top desc, create_time desc'
      }
    })
    const list = res.data?.data || []
    // 先备好点赞状态再渲染，卡片挂载后就不会再各自查一次
    await loadArticleLikeStates(list)
    articles.value = list
    total.value = res.data?.count || 0
  } catch {
    articles.value = []
    total.value = 0
  } finally {
    listLoading.value = false
  }
}

// 加载子分类导航 + 本分类热门文章（按阅读量），失败时静默降级为空
async function loadExtras() {
  const groupId = categoryInfo.value?.id
  if (!groupId) return
  try {
    const [catRes, hotRes] = await Promise.all([
      call('article-group', 'all', {
        method: 'GET',
        params: { where: JSON.stringify({ pid: groupId }), order: 'sort asc, id asc', limit: 50 }
      }).catch(() => null),
      call('article', 'all', {
        method: 'GET',
        params: {
          page: 1, limit: 5,
          where: JSON.stringify({ group: `|${groupId}|` }),
          order: 'views desc'
        }
      }).catch(() => null)
    ])
    children.value = (catRes?.data?.data || []).filter(categoryVisible)
    hotArticles.value = hotRes?.data?.data || []
  } catch {
    children.value = []
    hotArticles.value = []
  }
}

async function init() {
  loading.value = true
  error.value = false
  needLogin.value = false
  const matched = await loadCategory()
  if (matched) {
    setRouteTitle(categoryInfo.value?.seo_title || categoryInfo.value?.name || '文章分类')
    await Promise.all([loadArticles(), loadExtras()])
  } else {
    setRouteTitle('文章分类')
  }
  loading.value = false
}

// 分类间跳转时组件复用（单段 ↔ 双段），监听两个参数变化重新加载
watch(() => [route.params.parent, route.params.key], () => {
  page.value = 1
  init()
})

onMounted(init)
</script>

<style scoped>
.category-info {
  display: flex;
  align-items: center;
  gap: 20px;
  margin-bottom: 24px;
  background: linear-gradient(135deg, var(--accent-wash), var(--bg-card));
}
.category-avatar {
  width: 80px;
  height: 80px;
  border-radius: var(--radius);
  object-fit: cover;
  flex-shrink: 0;
  background: var(--bg-muted);
}
.category-info-main {
  flex: 1;
  min-width: 0;
}
.category-title {
  font-family: var(--font-serif);
  font-size: 24px;
  font-weight: 600;
  margin-bottom: 6px;
}
.category-count {
  font-size: 16px;
  font-weight: normal;
  color: var(--text-muted);
}
.category-desc {
  font-size: 13px;
  color: var(--text-muted);
  margin: 0;
  line-height: 1.6;
}
.category-avatar-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 36px;
  color: var(--primary);
  background: var(--accent-soft);
}
.sub-nav {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 20px;
}
.sub-nav-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-soft);
}
.sub-nav-chip {
  padding: 4px 12px;
  font-size: 13px;
  color: var(--text-soft);
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: 999px;
}
.sub-nav-chip:hover {
  color: var(--primary);
  border-color: var(--primary);
}
.hot-card {
  margin-bottom: 20px;
}
.hot-title {
  margin: 0 0 12px;
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}
.hot-title i {
  color: var(--accent);
}
.hot-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.hot-list li {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
}
.hot-rank {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  color: var(--text-muted);
  background: var(--bg-muted);
  border-radius: var(--radius-xs);
}
.hot-rank.is-top {
  color: var(--primary-contrast, #fff);
  background: var(--primary);
}
.hot-list li a {
  flex: 1;
  min-width: 0;
  color: var(--text-soft);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hot-list li a:hover {
  color: var(--primary);
}
.hot-views {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--text-light);
}
.feed {
  padding: 8px 0;
}
.restrict-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  padding: 56px 24px;
}
.restrict-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 64px;
  height: 64px;
  margin-bottom: 16px;
  font-size: 28px;
  color: var(--primary);
  background: var(--accent-soft);
  border-radius: 50%;
}
.restrict-title {
  margin: 0 0 8px;
  font-size: 18px;
  font-weight: 600;
  color: var(--text);
}
.restrict-desc {
  margin: 0 0 20px;
  font-size: 13px;
  color: var(--text-muted);
}
.restrict-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  justify-content: center;
}
</style>
