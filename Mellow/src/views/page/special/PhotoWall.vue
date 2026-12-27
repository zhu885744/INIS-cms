<template>
  <div class="photowall-page">
    <section class="pw-hero">
      <span class="pw-hero-icon" aria-hidden="true"><i class="bi bi-camera" /></span>
      <div class="pw-hero-copy">
        <h1 class="pw-title"><EmojiText :text="page.title || '照片墙'" :size="22" /></h1>
        <p class="pw-desc">{{ page.remark || '把带图的动态自动汇集在这里，留住生活里的每个瞬间。' }}</p>
      </div>
      <div class="pw-stats">
        <strong>{{ photoCount }}</strong>
        <span>张照片</span>
      </div>
    </section>

    <div v-if="loading && !photos.length" class="is-loading">
      <span class="spinner" /> 正在加载照片…
    </div>

    <div v-else-if="!photos.length" class="card card-pad">
      <EmptyState icon="bi bi-images" text="还没有带图片的动态，去发布第一条吧" />
    </div>

    <template v-else>
      <div class="pw-masonry">
        <div v-for="item in photos" :key="item.id" class="pw-item">
          <MomentCard :moment="item" />
        </div>
      </div>

      <div class="pw-more">
        <button v-if="!finished" type="button" class="btn btn-sm" :disabled="loading" @click="load(false)">
          <span v-if="loading" class="spinner" />
          {{ loading ? '加载中…' : '加载更多照片' }}
        </button>
        <span v-else class="pw-end">已经到底啦</span>
      </div>
    </template>
  </div>
</template>

<script setup>
/**
 * 照片墙（专属独立页面，key = photowall）
 *
 * 不新增后端表：复用动态列表接口（moments/all，公开审核通过的动态），
 * 只保留带配图的动态，以瀑布流卡片展示；点击进入动态详情查看全部图片。
 */
import { computed, onMounted, onUnmounted, ref } from 'vue'
import EmojiText from '@/components/EmojiText.vue'
import EmptyState from '@/components/EmptyState.vue'
import MomentCard from '@/components/MomentCard.vue'
import { listMoments } from '@/api/moments'
import { parseMomentMedia } from '@/utils/moment'

defineProps({
  page: { type: Object, required: true }
})

const PAGE_SIZE = 24

const photos = ref([])
const loading = ref(false)
const finished = ref(false)
const pageNo = ref(0)
let destroyed = false

const photoCount = computed(() =>
  photos.value.reduce((sum, item) => sum + (item._media?.length || 0), 0)
)

async function load(reset = false) {
  if (loading.value) return
  if (!reset && finished.value) return

  loading.value = true
  const nextPage = reset ? 1 : pageNo.value + 1
  try {
    const res = await listMoments({
      page: nextPage,
      limit: PAGE_SIZE,
      order: 'create_time desc'
    })
    if (destroyed) return

    const rows = Array.isArray(res.data?.data) ? res.data.data : []
    const next = rows
      .map((item) => ({ ...item, _media: parseMomentMedia(item.images) }))
      .filter((item) => item._media.length > 0)

    photos.value = reset ? next : [...photos.value, ...next]
    pageNo.value = nextPage
    finished.value = rows.length < PAGE_SIZE
  } catch {
    if (!destroyed) finished.value = true
  } finally {
    if (!destroyed) loading.value = false
  }
}

onMounted(() => load(true))
onUnmounted(() => {
  destroyed = true
})
</script>

<style scoped>
.photowall-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.pw-hero {
  position: relative;
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 24px;
  overflow: hidden;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-sm);
}
.pw-hero::after {
  content: '';
  position: absolute;
  right: -36px;
  bottom: -48px;
  width: 140px;
  height: 140px;
  border-radius: 50%;
  background: var(--gold-soft);
  opacity: 0.7;
  pointer-events: none;
}
.pw-hero-icon {
  position: relative;
  z-index: 1;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 52px;
  height: 52px;
  border-radius: var(--radius-xl);
  background: var(--gold-wash);
  color: var(--warning);
  font-size: 24px;
}
.pw-hero-copy {
  position: relative;
  z-index: 1;
  flex: 1;
  min-width: 0;
}
.pw-title {
  margin: 0 0 6px;
  font-family: var(--font-serif);
  font-size: 22px;
  font-weight: 700;
  line-height: 1.35;
  color: var(--text);
}
.pw-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--text-muted);
  word-break: break-word;
}
.pw-stats {
  position: relative;
  z-index: 1;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  min-width: 64px;
  padding: 8px 14px;
  border-radius: var(--radius);
  background: var(--bg-muted);
  color: var(--text-muted);
  font-size: 11px;
}
.pw-stats strong {
  font-size: 20px;
  line-height: 1.2;
  color: var(--primary-deep);
  font-variant-numeric: tabular-nums;
}

/* 瀑布流：列布局让卡片按内容高度自然排布 */
.pw-masonry {
  column-count: 3;
  column-gap: 16px;
}
.pw-item {
  break-inside: avoid;
  margin-bottom: 16px;
}
.pw-item :deep(.moment-card) {
  display: flex;
  width: 100%;
}

.pw-more {
  display: flex;
  justify-content: center;
  padding: 4px 0 8px;
}
.pw-more .spinner {
  width: 14px;
  height: 14px;
  margin-right: 6px;
  vertical-align: -2px;
}
.pw-end {
  font-size: 12px;
  color: var(--text-light);
}

@media (max-width: 1080px) {
  .pw-masonry {
    column-count: 2;
  }
}
@media (max-width: 640px) {
  .pw-hero {
    padding: 18px;
    gap: 12px;
  }
  .pw-hero-icon {
    width: 44px;
    height: 44px;
    font-size: 20px;
  }
  .pw-stats {
    display: none;
  }
  .pw-masonry {
    column-count: 1;
  }
}
</style>
