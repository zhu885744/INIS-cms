<template>
  <div>
    <SectionTitle title="文章分类">
      <template #extra>
        <span class="text-muted">共 {{ allCategories.length }} 个文章分类</span>
      </template>
    </SectionTitle>
    <div v-if="catLoading" class="is-loading">
      <span class="spinner" /> 加载中...
    </div>
    <div v-else class="category-wrap">
      <!-- 顶层分类：封面 + 描述 + 文章数 -->
      <div class="category-grid">
        <router-link
          v-for="c in roots"
          :key="c.id"
          :to="categoryPath(c)"
          class="category-card"
          :style="cardStyle(c)"
        >
          <img v-if="c.avatar" :src="c.avatar" class="category-cover" @error="onImgError" loading="lazy" />
          <span v-else class="category-cover category-cover-empty">
            <i v-if="c.icon" :class="c.icon" />
            <template v-else>{{ c.name?.[0] || '·' }}</template>
          </span>
          <span class="category-name">{{ c.name }}</span>
          <span v-if="c.description" class="category-desc">{{ c.description }}</span>
          <span class="category-count"><i class="bi bi-file-earmark-text" /> {{ countOf(c.id) }} 篇</span>
        </router-link>
      </div>

      <!-- 子分类：紧凑标签行 -->
      <div v-for="c in roots" :key="'sub-' + c.id" v-show="childrenOf(c.id).length" class="subcategory-row">
        <span class="subcategory-label">{{ c.name }} · 子分类</span>
        <router-link
          v-for="s in childrenOf(c.id)"
          :key="s.id"
          :to="categoryPath(s, c)"
          class="subcategory-chip"
        >
          {{ s.name }}
          <span class="subcategory-count">{{ countOf(s.id) }}</span>
        </router-link>
      </div>

      <EmptyState v-if="!allCategories.length" text="暂无分类" />
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import SectionTitle from '@/components/SectionTitle.vue'
import EmptyState from '@/components/EmptyState.vue'
import { call } from '@/api/request'
import { categoryPath } from '@/utils/categoryUrl'
import { useUserStore } from '@/stores/user'

const userStore = useUserStore()
const allCategories = ref([])
const stats = ref({})
const catLoading = ref(false)

// 只展示启用 + 可见范围内的分类（后端已按身份过滤，这里再兜一层，防止缓存/旧产物漏出）
const visible = computed(() =>
  allCategories.value.filter((c) => {
    if (Number(c.status ?? 1) !== 1) return false
    const scope = Number(c.scope ?? 1)
    return scope === 1 || (scope === 2 && userStore.isLogged)
  })
)
const roots = computed(() => visible.value.filter((c) => Number(c.pid || 0) === 0))
const childrenOf = (id) => visible.value.filter((c) => Number(c.pid || 0) === Number(id))
const countOf = (id) => stats.value[id]?.total || 0

function cardStyle(c) {
  return c.color ? { borderColor: c.color } : {}
}

function onImgError(e) {
  e.target.style.display = 'none'
}

async function loadAllCategories() {
  catLoading.value = true
  try {
    const [res, statRes] = await Promise.all([
      call('article-group', 'all', {
        method: 'GET',
        params: { page: 1, limit: 200, order: 'sort asc, id asc' }
      }),
      call('article-group', 'stats', { method: 'GET' }).catch(() => null)
    ])
    allCategories.value = res?.data?.data || []
    // stats 直接以 { [id]: {direct,total} } 作为 data，没有 all 那样的嵌套 data
    stats.value = statRes?.data || {}
  } catch {
    allCategories.value = []
  } finally {
    catLoading.value = false
  }
}

onMounted(loadAllCategories)
</script>

<style scoped>
.is-loading {
  padding: 64px;
  text-align: center;
  color: var(--text-muted);
}
.category-wrap {
  padding: 8px 0 24px;
}
.category-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 16px;
}
.category-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 18px 14px;
  border-radius: var(--radius);
  background: var(--bg-card);
  border: 1px solid var(--border);
  text-align: center;
  transition: all 0.2s;
}
.category-card:hover {
  border-color: var(--primary);
  transform: translateY(-2px);
  box-shadow: var(--shadow-sm);
}
.category-cover {
  width: 64px;
  height: 64px;
  border-radius: 50%;
  object-fit: cover;
  background: var(--bg-muted);
}
.category-cover-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 26px;
  font-family: var(--font-serif);
  color: var(--primary);
  background: var(--accent-soft);
}
.category-cover-empty i {
  font-size: 28px;
}
.category-name {
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}
.category-desc {
  font-size: 12px;
  color: var(--text-muted);
  line-height: 1.5;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.category-count {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--text-light);
}
.subcategory-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 18px;
  padding: 12px 14px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
}
.subcategory-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-soft);
  margin-right: 4px;
}
.subcategory-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  font-size: 13px;
  color: var(--text-soft);
  background: var(--bg-muted);
  border-radius: 999px;
}
.subcategory-chip:hover {
  color: var(--primary);
}
.subcategory-count {
  font-size: 11px;
  color: var(--text-light);
}
</style>
