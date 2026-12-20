<template>
  <article class="plaza-card" :class="{ 'is-featured': featured, 'is-top': rank > 0 && rank <= 3 }">
    <span v-if="rank > 0" class="plaza-rank" :class="{ hot: rank <= 3 }" aria-hidden="true">{{ rank }}</span>

    <RouterLink :to="`/topic/${item.id}`" class="plaza-card-main">
      <div class="plaza-cover">
        <img
          v-if="item.avatar && !coverFailed"
          :src="item.avatar"
          :alt="`${item.name} 话题封面`"
          loading="lazy"
          @error="coverFailed = true"
        />
        <span v-else class="plaza-cover-fallback" aria-hidden="true">#</span>
        <span v-if="featured && item.recommend" class="plaza-featured-badge"><i class="bi bi-stars" /> 精选</span>
      </div>

      <div class="plaza-card-body">
        <h3 class="plaza-name">
          <span class="plaza-name-text">#{{ item.name }}#</span>
          <span v-if="item.recommend && !featured" class="plaza-inline-badge"><i class="bi bi-stars" /> 精选</span>
        </h3>
        <p v-if="item.description" class="plaza-desc" :class="{ 'is-clamped': !featured }">{{ item.description }}</p>
        <div class="plaza-stats" aria-label="话题数据">
          <span :title="`${item.article_count || 0} 篇文章`"><i class="bi bi-file-earmark-text" /> {{ item.article_count || 0 }} 篇</span>
          <span :title="`${item.moment_count || 0} 条动态`"><i class="bi bi-chat-square-quote" /> {{ item.moment_count || 0 }} 动态</span>
          <span :title="`${item.follow_count || 0} 人关注`"><i class="bi bi-people" /> {{ item.follow_count || 0 }} 关注</span>
        </div>
      </div>
    </RouterLink>

    <button
      type="button"
      class="plaza-follow"
      :class="{ 'is-active': item.is_following }"
      :disabled="busy"
      :aria-label="item.is_following ? `取消关注 ${item.name}` : `关注 ${item.name}`"
      :aria-pressed="!!item.is_following"
      @click="toggleFollow"
    >
      <i :class="item.is_following ? 'bi bi-check2' : 'bi bi-plus-lg'" aria-hidden="true" />
      <span>{{ item.is_following ? '已关注' : '关注' }}</span>
    </button>
  </article>
</template>

<script setup>
/**
 * 话题广场卡片：封面 / 精选标记 / 描述 / 内容与关注统计 / 关注按钮。
 * 关注状态由自身管理（busy 防连点），变化后 emit('changed') 通知页面联动「我关注的」。
 * /feed 的话题 tab 仍用原来的 TopicBoard，本组件只服务话题广场。
 */
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { followTopic, unfollowTopic } from '@/api/topics'
import { useUserStore } from '@/stores/user'
import { openAuth } from '@/auth/useAuth'
import { toast } from '@/utils/toast'

const props = defineProps({
  item: { type: Object, required: true },
  rank: { type: Number, default: 0 },
  featured: { type: Boolean, default: false }
})
const emit = defineEmits(['changed'])

const route = useRoute()
const userStore = useUserStore()
const busy = ref(false)
const coverFailed = ref(false)

// 切换话题时重置封面失败标记，避免沿用上一张卡的状态
watch(() => props.item.id, () => { coverFailed.value = false })

async function toggleFollow() {
  if (!userStore.isLogged) {
    openAuth('login', { redirect: route.fullPath })
    return
  }
  if (busy.value) return
  busy.value = true
  try {
    const wasFollowing = !!props.item.is_following
    const res = wasFollowing ? await unfollowTopic(props.item.id) : await followTopic(props.item.id)
    const is_following = !wasFollowing
    // 关注数优先取接口返回值；没有就本地加减，保证卡片立即反馈
    const follow_count = res?.data?.follow_count !== undefined
      ? res.data.follow_count
      : Number(props.item.follow_count || 0) + (is_following ? 1 : -1)
    emit('changed', { id: props.item.id, is_following, follow_count })
  } catch (e) {
    toast.error(e?.msg || '操作失败，请稍后重试')
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.plaza-card {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 12px 14px;
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  transition: border-color 0.2s, box-shadow 0.2s, transform 0.2s;
}
.plaza-card:hover {
  border-color: var(--primary-soft);
  box-shadow: var(--shadow-sm);
  transform: translateY(-2px);
}
.plaza-card.is-top {
  border-color: var(--gold-line);
  background: linear-gradient(135deg, var(--gold-wash), var(--bg-card) 65%);
}
.plaza-card.is-featured {
  flex-direction: column;
  align-items: stretch;
  gap: 0;
  padding: 0;
  overflow: hidden;
}
.plaza-rank {
  flex-shrink: 0;
  width: 26px;
  font-family: var(--font-serif);
  font-size: 18px;
  font-weight: 700;
  color: var(--text-light);
  text-align: center;
  font-variant-numeric: tabular-nums;
}
.plaza-rank.hot { color: var(--warning); }

.plaza-card-main {
  display: flex;
  align-items: center;
  gap: 12px;
  flex: 1;
  min-width: 0;
  color: inherit;
  text-decoration: none;
}
.is-featured .plaza-card-main {
  flex-direction: column;
  align-items: stretch;
  gap: 0;
}
.plaza-cover {
  position: relative;
  flex-shrink: 0;
  width: 46px;
  height: 46px;
  border-radius: var(--radius-sm);
  overflow: hidden;
  background: var(--accent-soft);
}
.is-featured .plaza-cover {
  width: 100%;
  height: 116px;
  border-radius: 0;
}
.plaza-cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.plaza-cover-fallback {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  font-family: var(--font-serif);
  font-size: 22px;
  font-weight: 700;
  color: var(--primary);
}
.plaza-featured-badge {
  position: absolute;
  top: 6px;
  left: 6px;
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--bg-overlay);
  color: var(--warning);
  font-size: 10px;
  font-weight: 600;
  white-space: nowrap;
  backdrop-filter: blur(4px);
}
.plaza-inline-badge {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--gold-soft);
  color: var(--warning);
  font-size: 10px;
  font-weight: 600;
  white-space: nowrap;
}
.plaza-card-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.is-featured .plaza-card-body { padding: 12px 14px 4px; }
.plaza-name {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
}
.plaza-name-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.is-featured .plaza-name { font-size: 16px; }
.plaza-desc {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.plaza-desc.is-clamped { -webkit-line-clamp: 1; }
.plaza-stats {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
  font-size: 11px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}
.plaza-stats .bi { margin-right: 3px; }
.plaza-heat { color: var(--warning); }

.plaza-follow {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px 12px;
  border: 1px solid var(--primary-soft);
  border-radius: 999px;
  background: transparent;
  color: var(--primary);
  font-size: 12px;
  font-family: inherit;
  cursor: pointer;
  transition: background 0.18s, color 0.18s, border-color 0.18s;
}
.plaza-follow:hover { background: var(--accent-soft); }
.plaza-follow.is-active {
  border-color: var(--border);
  color: var(--text-muted);
}
.plaza-follow:disabled { opacity: 0.55; cursor: default; }
.is-featured .plaza-follow {
  margin: 4px 14px 14px;
  justify-content: center;
}
.plaza-follow:focus-visible,
.plaza-card-main:focus-visible {
  outline: 2px solid var(--primary);
  outline-offset: 2px;
}

@media (max-width: 480px) {
  .plaza-stats { gap: 8px; }
  .plaza-follow { padding: 5px 10px; }
  .plaza-follow span { display: none; }
}
</style>
