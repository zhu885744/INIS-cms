<template>
  <div class="docs-shell">
    <!-- 移动端遮罩 -->
    <div v-if="drawerOpen" class="docs-mask" @click="drawerOpen = false" />

    <!-- 独立侧边栏：文档目录 -->
    <aside class="docs-sidebar" :class="{ 'is-open': drawerOpen }">
      <div class="docs-brand">
        <i class="bi bi-journal-bookmark" aria-hidden="true" />
        <span class="docs-brand-text">文档</span>
      </div>

      <div v-if="projects.length > 1" class="docs-version-row">
        <FormSelect
          :model-value="version"
          :options="projectOptions"
          aria-label="文档项目"
          @update:model-value="switchProject" />
      </div>

      <!-- 项目内搜索：标题 + 正文，结果带命中摘要 -->
      <div v-if="version" class="docs-search">
        <input
          v-model="keyword"
          type="search"
          class="docs-search-input"
          placeholder="搜索本项目文档…"
          aria-label="搜索本项目文档"
        />
        <div v-if="searching" class="docs-search-state">
          <span class="spinner" aria-hidden="true" /> 搜索中…
        </div>
        <ul v-else-if="results.length" class="docs-search-list">
          <li v-for="item in results" :key="item.id">
            <RouterLink :to="item.path" class="docs-search-item" @click="closeSearch">
              <span class="docs-search-title">
                <template v-for="(part, index) in splitHit(item.title, keyword)" :key="index">
                  <mark v-if="part.hit">{{ part.text }}</mark>
                  <template v-else>{{ part.text }}</template>
                </template>
              </span>
              <span v-if="item.snippet" class="docs-search-snippet">
                <template v-for="(part, index) in splitHit(item.snippet, keyword)" :key="index">
                  <mark v-if="part.hit">{{ part.text }}</mark>
                  <template v-else>{{ part.text }}</template>
                </template>
              </span>
            </RouterLink>
          </li>
        </ul>
        <p v-else-if="searched && keyword.trim()" class="docs-search-empty">没有找到相关文档</p>
      </div>

      <nav class="docs-nav" aria-label="文档目录">
        <RouterLink
          to="/docs"
          class="docs-nav-item"
          :class="{ 'is-active': !version }"
          @click="drawerOpen = false"
        >
          <i class="bi bi-collection" aria-hidden="true" />
          <span class="docs-nav-text">全部项目</span>
        </RouterLink>

        <template v-if="version">
          <RouterLink
            :to="`/docs/${version}`"
            class="docs-nav-item"
            :class="{ 'is-active': !route.params.slug }"
            @click="drawerOpen = false"
          >
            <i class="bi bi-house" aria-hidden="true" />
            <span class="docs-nav-text">概览</span>
          </RouterLink>

          <!-- 侧边栏默认全部收起，只有第一个目录默认展开 -->
          <NavNode
            v-for="(node, index) in tree"
            :key="node.id"
            :node="node"
            :version="version"
            :default-expanded="index === 0"
            @select="drawerOpen = false"
          />

          <p v-if="!loading && !tree.length" class="docs-empty">暂无文档内容</p>
        </template>
      </nav>

      <div class="docs-sidebar-footer">
        <RouterLink to="/" class="docs-nav-item">
          <i class="bi bi-box-arrow-left" aria-hidden="true" />
          <span class="docs-nav-text">返回前台</span>
        </RouterLink>
      </div>
    </aside>

    <!-- 独立内容区 -->
    <div class="docs-main">
      <header class="docs-topbar">
        <button type="button" class="docs-toggle" title="目录" @click="drawerOpen = !drawerOpen">
          <i class="bi bi-list" aria-hidden="true" />
        </button>
        <div class="docs-topbar-title">{{ pageTitle }}</div>
      </header>

      <main class="docs-content">
        <RouterView />
      </main>
    </div>
  </div>
</template>

<script setup>
import FormSelect from '@/components/form/FormSelect.vue'
import { ref, computed, watch, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call } from '@/api/request'
import { listDocsProjects, searchDocs } from '@/api/docs'
import { setRouteTitle } from '@/utils/pageTitle'
import NavNode from './NavNode.vue'

const route = useRoute()
const router = useRouter()

const tree = ref([])
const projects = ref([])
const loading = ref(true)
const drawerOpen = ref(false)

// 未带项目名（/docs）时展示项目列表，不加载目录树
const version = computed(() => String(route.params.version || ''))

/* ---------------- 项目内搜索 ---------------- */

const keyword = ref('')
const results = ref([])
const searching = ref(false)
const searched = ref(false)
let searchTimer = 0

watch(keyword, (value) => {
  window.clearTimeout(searchTimer)
  results.value = []
  searched.value = false

  const word = value.trim()
  if (!word || !version.value) return

  // 输入停顿 300ms 再请求，避免每敲一个字都打一次接口
  searchTimer = window.setTimeout(runSearch, 300)
})

async function runSearch() {
  const word = keyword.value.trim()
  if (!word || !version.value) return

  searching.value = true
  try {
    const res = await searchDocs({ version: version.value, keyword: word, limit: 8 })
    results.value = res?.code === 200 ? res.data?.data || [] : []
    searched.value = true
  } catch {
    results.value = []
  } finally {
    searching.value = false
  }
}

function closeSearch() {
  keyword.value = ''
  results.value = []
  searched.value = false
  drawerOpen.value = false
}

/**
 * 按关键词切分文本并标记命中
 *
 * 不用 v-html：摘要来自文档正文，直接当 HTML 渲染等于允许正文里的标签执行。
 */
function splitHit(text, word) {
  const raw = String(text || '')
  const key = String(word || '').trim()
  if (!raw || !key) return [{ text: raw, hit: false }]

  const parts = []
  const lower = raw.toLowerCase()
  const lowerKey = key.toLowerCase()
  let from = 0

  while (from < raw.length) {
    const at = lower.indexOf(lowerKey, from)
    if (at < 0) {
      parts.push({ text: raw.slice(from), hit: false })
      break
    }
    if (at > from) parts.push({ text: raw.slice(from, at), hit: false })
    parts.push({ text: raw.slice(at, at + key.length), hit: true })
    from = at + key.length
  }

  return parts.length ? parts : [{ text: raw, hit: false }]
}

// 项目切换下拉（SelectMenu 选项格式：{ value, label }）
const projectOptions = computed(() =>
  projects.value.map((item) => ({ value: item.slug, label: item.name }))
)

// 顶栏标题：详情页显示项目名，项目列表页显示「文档中心」
const pageTitle = computed(() => {
  if (!version.value) return '文档中心'
  const hit = projects.value.find((item) => item.slug === version.value)
  return hit?.name || '文档'
})

// 文档首页 / 项目概览的标签标题跟随项目名；文档正文页由 docs/Page.vue 自己设置文档标题
watch(
  [pageTitle, () => route.name],
  ([title, name]) => {
    if (name === 'docs-detail') return
    setRouteTitle(title || '文档')
  },
  { immediate: true }
)

async function loadTree() {
  if (!version.value) {
    tree.value = []
    return
  }

  loading.value = true
  try {
    const res = await call('docs-group', 'tree', {
      method: 'GET',
      params: { version: version.value, with_docs: 1 }
    })
    tree.value = res?.data || []
  } catch {
    tree.value = []
  } finally {
    loading.value = false
  }
}

async function loadProjects() {
  try {
    const res = await listDocsProjects()
    projects.value = res?.data || []
  } catch {
    projects.value = []
  }
}

function switchProject(next) {
  if (!next || next === version.value) return
  router.push(`/docs/${next}`)
}

// 项目列表页没有 loading 态的目录树，进来时把 loading 收掉
watch(
  version,
  (val) => {
    // 切了项目，上一个项目的搜索结果与关键词都清掉
    keyword.value = ''
    results.value = []
    searched.value = false

    if (val) loadTree()
    else {
      tree.value = []
      loading.value = false
    }
  },
  { immediate: true }
)

// 切路由自动收起移动端抽屉
watch(() => route.path, () => {
  drawerOpen.value = false
})

onMounted(loadProjects)
</script>

<style scoped>
.docs-shell {
  display: flex;
  min-height: 100vh;
  background: var(--bg);
}

/* ---------- 侧边栏 ---------- */
.docs-sidebar {
  position: sticky;
  top: 0;
  z-index: 60;
  display: flex;
  flex-direction: column;
  flex-shrink: 0;
  width: 252px;
  height: 100vh;
  padding: 16px 12px 12px;
  background: var(--bg-card);
  border-right: 1px solid var(--border-soft);
}
.docs-brand {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 2px 8px 14px;
  margin-bottom: 8px;
  border-bottom: 1px solid var(--border-soft);
  font-family: inherit;
  font-size: 15px;
  font-weight: 700;
  color: var(--text);
}
.docs-brand i {
  font-size: 18px;
  color: var(--primary);
}
.docs-brand-text {
  flex: 1;
}
.docs-version-row {
  padding: 0 8px 10px;
}

/* ---------- 项目内搜索 ---------- */
.docs-search {
  padding: 0 8px 8px;
}
.docs-search-input {
  width: 100%;
  height: 34px;
  padding: 0 10px;
  font-family: inherit;
  font-size: 12.5px;
  color: var(--text);
  background: var(--bg-muted);
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  outline: none;
  transition: border-color 0.2s, background 0.2s;
}
.docs-search-input:focus {
  background: var(--bg-card);
  border-color: var(--primary-soft);
}
.docs-search-state,
.docs-search-empty {
  margin: 8px 2px 0;
  font-size: 11.5px;
  color: var(--text-light);
}
.docs-search-state {
  display: flex;
  align-items: center;
  gap: 6px;
}
.docs-search-list {
  margin: 6px 0 0;
  padding: 0;
  max-height: 340px;
  overflow-y: auto;
  list-style: none;
}
.docs-search-item {
  display: block;
  padding: 7px 8px;
  border-radius: var(--radius-xs);
  text-decoration: none;
}
.docs-search-item:hover {
  background: var(--bg-muted);
}
.docs-search-title {
  display: block;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--text);
}
.docs-search-snippet {
  display: -webkit-box;
  margin-top: 2px;
  font-size: 11.5px;
  line-height: 1.55;
  color: var(--text-light);
  overflow: hidden;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  -webkit-box-orient: vertical;
}
.docs-search mark {
  padding: 0;
  font-weight: 600;
  color: var(--primary);
  background: transparent;
}

.docs-nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}
.docs-nav-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--text-soft);
  text-decoration: none;
  border-radius: var(--radius-sm);
  transition: color 0.15s, background-color 0.15s;
}
.docs-nav-item i {
  flex-shrink: 0;
  font-size: 14px;
  color: var(--text-light);
  transition: color 0.15s;
}
.docs-nav-item:hover {
  color: var(--primary);
  background: var(--bg-muted);
}
.docs-nav-item:hover i {
  color: var(--primary);
}
.docs-nav-item.is-active {
  color: var(--primary);
  font-weight: 600;
  background: var(--accent-wash);
}
.docs-nav-item.is-active i {
  color: var(--primary);
}
.docs-nav-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.docs-empty {
  margin: 14px 10px;
  font-size: 12px;
  color: var(--text-light);
}

.docs-sidebar-footer {
  padding-top: 10px;
  margin-top: 8px;
  border-top: 1px solid var(--border-soft);
}

/* ---------- 内容区 ---------- */
.docs-main {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}
.docs-topbar {
  position: sticky;
  top: 0;
  z-index: 50;
  display: flex;
  align-items: center;
  gap: 10px;
  height: 56px;
  padding: 0 24px;
  background: var(--bg);
  border-bottom: 1px solid var(--border-soft);
}
.docs-topbar-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
}
.docs-toggle {
  display: none;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  font-size: 16px;
  color: var(--text-soft);
  background: transparent;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.docs-content {
  flex: 1;
  width: 100%;
  max-width: 1120px;
  margin: 0 auto;
  padding: 24px 28px 64px;
}

/* ---------- 响应式 ---------- */
@media (max-width: 900px) {
  .docs-sidebar {
    position: fixed;
    left: 0;
    top: 0;
    z-index: 200;
    transform: translateX(-100%);
    transition: transform 0.2s ease;
    box-shadow: var(--shadow-md);
  }
  .docs-sidebar.is-open {
    transform: translateX(0);
  }
  .docs-mask {
    position: fixed;
    inset: 0;
    z-index: 190;
    background: rgba(0, 0, 0, 0.42);
  }
  .docs-toggle {
    display: inline-flex;
  }
  .docs-topbar {
    padding: 0 16px;
  }
  .docs-content {
    padding: 20px 16px calc(40px + env(safe-area-inset-bottom));
  }
}
</style>
