<template>
  <div class="topics-page">
    <!-- 社区主页头图：用轻量 banner 代替阅读卡片，突出「发现兴趣」 -->
    <section class="topic-community-hero">
      <div class="hero-copy">
        <span class="hero-eyebrow">TOPIC COMMUNITY</span>
        <h1>话题广场</h1>
        <p>发现正在发生的话题，关注感兴趣的栏目，参与讨论与创作。</p>
      </div>
      <div class="hero-stats">
        <div><strong>{{ list.length }}</strong><span>{{ keyword ? '搜索结果' : '热门话题' }}</span></div>
        <div><strong>{{ mine.length }}</strong><span>我关注的</span></div>
      </div>
    </section>

    <section class="topic-panel">
      <div class="topic-search">
        <i class="bi bi-search" />
        <FormInput
          v-model="keyword"
          type="search"
          placeholder="搜索话题，如：旅行 / 美食 / 摄影"
          @keyup.enter="search" />
        <button v-if="keyword" type="button" title="清空" @click="clearSearch">
          <i class="bi bi-x-lg" />
        </button>
        <button class="topic-search-btn" type="button" @click="search">搜索</button>
      </div>

      <!-- 我关注的话题 -->
      <section v-if="mine.length" class="topic-mine">
        <div class="topic-block-label"><i class="bi bi-star" /> 我关注的</div>
        <div class="topic-chips">
          <RouterLink v-for="item in mine" :key="item.id" :to="`/topic/${item.id}`" class="topic-chip">
            <span class="topic-chip-hash">#</span>{{ item.name }}
            <span class="topic-chip-count">{{ item.moment_count }}</span>
          </RouterLink>
        </div>
      </section>

      <div v-if="loading" class="is-loading"><span class="spinner" /> 加载中...</div>
      <TopicBoard
        v-else
        :items="list"
        :empty-text="keyword ? '没有找到相关话题' : '还没有话题，去动态或文章里写 #话题# 试试'"
        @changed="loadMine"
      />
    </section>
  </div>
</template>

<script setup>
import FormInput from '@/components/form/FormInput.vue'
/**
 * 话题广场 /topics
 *
 * - 热门榜：topics/board 按热度（文章×3 + 动态×2 + 关注×2）排序
 * - 我关注的：topics/mine（未登录不展示）
 * - 搜索：keyword 传给 board，按话题名模糊匹配
 * 榜单卡片（含关注按钮）由 TopicBoard 渲染，/feed 的「话题」tab 复用同一组件。
 */
import { ref, onMounted } from 'vue'
import { storeToRefs } from 'pinia'
import TopicBoard from '@/components/TopicBoard.vue'
import { listTopics, listMyTopics } from '@/api/topics'
import { useUserStore } from '@/stores/user'

const userStore = useUserStore()
const { user } = storeToRefs(userStore)

const loading = ref(true)
const keyword = ref('')
const list = ref([])
const mine = ref([])

async function loadBoard() {
  loading.value = true
  try {
    const res = await listTopics({ keyword: keyword.value.trim(), limit: 50 })
    list.value = res?.data || []
  } catch {
    list.value = []
  } finally {
    loading.value = false
  }
}

async function loadMine() {
  if (!user.value?.id) {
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

function search() {
  loadBoard()
}

function clearSearch() {
  keyword.value = ''
  loadBoard()
}

onMounted(() => {
  loadBoard()
  loadMine()
})
</script>

<style scoped>
.is-loading {
  padding: 40px;
  text-align: center;
  color: var(--text-muted);
}

/* 社区主页 banner */
.topic-community-hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 24px;
  margin-bottom: 18px;
  border: 1px solid var(--primary-soft);
  border-radius: var(--radius-lg);
  background:
    radial-gradient(circle at 85% 20%, var(--accent-wash), transparent 45%),
    linear-gradient(135deg, var(--accent-wash), var(--bg-card));
}
.hero-eyebrow {
  font-size: 11px;
  letter-spacing: 0.16em;
  color: var(--primary);
  font-weight: 700;
}
.hero-copy h1 {
  margin: 6px 0 6px;
  font-size: 26px;
  font-family: var(--font-serif);
}
.hero-copy p {
  margin: 0;
  font-size: 13px;
  color: var(--text-muted);
}
.hero-stats {
  display: flex;
  gap: 22px;
  flex-shrink: 0;
}
.hero-stats > div {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
}
.hero-stats strong {
  font-size: 22px;
  color: var(--primary-deep);
  font-variant-numeric: tabular-nums;
}
.hero-stats span {
  font-size: 11px;
  color: var(--text-muted);
}
.topic-panel {
  /* 社区内容区不再套阅读卡片，只保留自然间距 */
  padding: 0;
}
.topic-search {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 20px;
  padding: 0 10px 0 14px;
  height: 40px;
  background: var(--bg-muted);
  border: 1px solid var(--border);
  border-radius: 999px;
  color: var(--text-light);
}
.topic-search:focus-within {
  border-color: var(--primary-soft);
}
.topic-search input {
  flex: 1;
  min-width: 0;
  border: none;
  background: transparent;
  outline: none;
  color: var(--text);
  font-size: 14px;
  font-family: inherit;
}
.topic-search input::-webkit-search-cancel-button {
  display: none;
}
.topic-search button {
  border: none;
  background: transparent;
  color: var(--text-light);
  font-size: 12px;
  cursor: pointer;
}
.topic-search-btn {
  padding: 6px 14px;
  border-radius: 999px !important;
  background: var(--accent-soft) !important;
  color: var(--primary) !important;
  font-size: 13px;
  font-weight: 600;
}

.topic-mine {
  margin-bottom: 22px;
}
.topic-block-label {
  margin-bottom: 10px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-soft);
}
.topic-block-label .bi {
  color: var(--primary);
  margin-right: 4px;
}
.topic-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.topic-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px 12px;
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: 999px;
  color: var(--text-soft);
  font-size: 13px;
  text-decoration: none;
  transition: all 0.18s;
}
.topic-chip:hover {
  border-color: var(--primary-soft);
  color: var(--primary);
}
.topic-chip-hash {
  color: var(--primary);
}
.topic-chip-count {
  font-size: 11px;
  color: var(--text-light);
}
@media (max-width: 640px) {
  .topic-community-hero {
    align-items: flex-start;
    flex-direction: column;
    padding: 18px;
  }
  .hero-stats {
    gap: 28px;
  }
  .topic-search {
    padding-left: 10px;
  }
  .topic-search-btn {
    padding: 6px 10px !important;
  }
}
</style>
