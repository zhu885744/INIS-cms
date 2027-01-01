<template>
  <article class="docs-projects">
    <header class="docs-landing-head">
      <span class="docs-eyebrow">DOCUMENTATION</span>
      <h1 class="docs-title">文档中心</h1>
      <p class="docs-lead">选择一个文档项目开始阅读，每个项目都是一套独立的内容。</p>
    </header>

    <div class="docs-landing-grid">
      <section class="docs-project-list">
        <div v-if="projects.length" class="docs-grid">
          <RouterLink
            v-for="item in projects"
            :key="item.id"
            :to="item.path"
            class="docs-card"
          >
            <span class="docs-card-icon" aria-hidden="true">
              <i :class="iconOf(item)" />
            </span>

            <span class="docs-card-body">
              <span class="docs-card-title">{{ item.name }}</span>
              <span v-if="item.description" class="docs-card-desc">{{ item.description }}</span>
              <span class="docs-card-meta">
                共 {{ item.docs_count || 0 }} 篇文档
                <template v-if="!item.comment_enabled"> · 评论已关闭</template>
              </span>
            </span>

            <i class="bi bi-arrow-right docs-card-arrow" aria-hidden="true" />
          </RouterLink>
        </div>

        <p v-else-if="!loading" class="docs-empty">
          还没有可访问的文档项目，请先在后台「文档库」中创建并启用。
        </p>
      </section>

      <!-- 最近更新：跨项目，按更新时间倒序 -->
      <aside v-if="recent.length" class="docs-recent">
        <h2 class="docs-recent-title">
          <i class="bi bi-clock-history" aria-hidden="true" /> 最近更新
        </h2>
        <ul class="docs-recent-list">
          <li v-for="item in recent" :key="item.id">
            <RouterLink :to="item.path" class="docs-recent-item">
              <span class="docs-recent-name">{{ item.title }}</span>
              <span class="docs-recent-meta">
                <span class="docs-recent-project">{{ projectName(item.version) }}</span>
                <span>{{ fromNow(item.update_time) }}</span>
              </span>
            </RouterLink>
          </li>
        </ul>
      </aside>
    </div>
  </article>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { listDocsProjects, recentDocs } from '@/api/docs'
import { fromNow } from '@/utils/time'

const projects = ref([])
const recent = ref([])
const loading = ref(true)

// 最近更新里只有项目 slug，这里映射成项目名展示
function projectName(slug) {
  return projects.value.find((item) => item.slug === slug)?.name || slug
}

// 后台自定义图标为空时给个兜底，避免出现空白方块
const DEFAULT_ICON = 'bi bi-journal-bookmark'

function iconOf(item) {
  const icon = String(item?.icon || '').trim()
  return icon ? (icon.startsWith('bi') ? icon : `bi ${icon}`) : DEFAULT_ICON
}

async function load() {
  loading.value = true
  try {
    // 两个请求互不依赖，并行拉；最近更新失败不影响项目列表
    const [projectRes, recentRes] = await Promise.all([
      listDocsProjects(),
      recentDocs({ limit: 6 }).catch(() => null)
    ])
    projects.value = projectRes?.data || []
    recent.value = recentRes?.data || []
  } catch {
    projects.value = []
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.docs-landing-head {
  padding-bottom: 20px;
  margin-bottom: 22px;
  border-bottom: 1px solid var(--border-soft);
}
.docs-eyebrow {
  display: block;
  margin-bottom: 6px;
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.16em;
  color: var(--primary);
}
.docs-landing-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 260px;
  gap: 24px;
  align-items: start;
}
@media (max-width: 900px) {
  .docs-landing-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
.docs-title {
  margin: 0;
  font-family: var(--font-serif);
  font-size: 28px;
  font-weight: 700;
  color: var(--text);
  letter-spacing: 1px;
}
.docs-lead {
  margin: 12px 0 28px;
  font-size: 14px;
  line-height: 1.9;
  color: var(--text-muted);
}
.docs-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.docs-card {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 16px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  box-shadow: var(--shadow-sm);
  text-decoration: none;
  transition: border-color 0.2s, transform 0.2s;
}
.docs-card:hover {
  border-color: var(--primary-soft);
  transform: translateY(-2px);
}
.docs-card-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 34px;
  height: 34px;
  font-size: 17px;
  color: var(--primary);
  background: var(--accent-wash);
  border-radius: var(--radius-sm);
}
.docs-card-body {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  flex: 1;
}
.docs-card-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.docs-card-desc {
  font-size: 12.5px;
  line-height: 1.7;
  color: var(--text-light);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.docs-card-meta {
  margin-top: 2px;
  font-size: 11.5px;
  color: var(--text-light);
}
.docs-card-arrow {
  flex-shrink: 0;
  margin-top: 8px;
  font-size: 13px;
  color: var(--text-light);
  transition: color 0.2s, transform 0.2s;
}
.docs-card:hover .docs-card-arrow {
  color: var(--primary);
  transform: translateX(2px);
}
.docs-empty {
  margin: 24px 0 0;
  font-size: 14px;
  color: var(--text-light);
}

/* 最近更新 */
.docs-recent {
  margin-top: 36px;
}
.docs-recent-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 10px;
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
}
.docs-recent-title .bi {
  color: var(--text-light);
}
.docs-recent-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.docs-recent-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 10px;
  border-radius: var(--radius-xs);
  text-decoration: none;
  transition: background 0.2s;
}
.docs-recent-item:hover {
  background: var(--bg-muted);
}
.docs-recent-name {
  min-width: 0;
  font-size: 13px;
  color: var(--text-soft);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.docs-recent-meta {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 10px;
  font-size: 11px;
  color: var(--text-light);
}
.docs-recent-project {
  padding: 0 6px;
  line-height: 17px;
  color: var(--primary);
  background: var(--accent-wash);
  border-radius: var(--radius-xs);
}

@media (max-width: 900px) {
  .docs-grid {
    grid-template-columns: 1fr;
  }
}
</style>