<template>
  <RouterLink :to="`/moments/${moment.id}`" class="moment-card">
    <!-- 封面：有图就展示第一张，多图只标数量；实况图带 LIVE 角标 -->
    <div v-if="cover" class="mc-media">
      <img :src="cover" alt="" loading="lazy" />
      <span v-if="imageTotal > 1" class="mc-count">
        <i class="bi bi-images" aria-hidden="true" /> {{ imageTotal }}
      </span>
      <span v-if="hasVideo" class="mc-live">LIVE</span>
    </div>

    <div class="mc-body">
      <p v-if="text" class="mc-text">{{ text }}</p>
      <p v-else-if="!cover" class="mc-text is-empty">（这条动态没有文字内容）</p>

      <div class="mc-foot">
        <time class="mc-time">{{ fromNow(moment.create_time) }}</time>
        <span class="mc-meta">
          <span v-if="likeCount"><i class="bi bi-heart" aria-hidden="true" /> {{ likeCount }}</span>
          <span v-if="commentCount"><i class="bi bi-chat" aria-hidden="true" /> {{ commentCount }}</span>
        </span>
      </div>
    </div>
  </RouterLink>
</template>

<script setup>
/**
 * 动态瀑布流卡片（用户主页用）
 *
 * 与首页的 MomentItem 定位不同：这里只做「看」——
 * 不带头像、作者、点赞按钮和评论区，点整卡进详情页。
 * 放在多列瀑布流里，高度由图片与文字自然决定。
 */
import { computed } from 'vue'
import { fromNow } from '@/shared/utils/time'
import { parseMomentMedia } from '@/shared/utils/moment'
import { stripArticleMarkup } from '@/shared/utils/helper'

const props = defineProps({
  moment: { type: Object, required: true }
})

// 图片：复用动态统一的解析（兼容 JSON 字符串 / 数组、实况图结构）
const media = computed(() => parseMomentMedia(props.moment.images))
const cover = computed(() => media.value[0]?.image || '')
const imageTotal = computed(() => media.value.length)
const hasVideo = computed(() => media.value.some((item) => !!item.video))

// 正文：剥掉 HTML 与非文本标记（表情 / @提及 / 话题），按 90 个可见字符截断
const text = computed(() => {
  const raw = stripArticleMarkup(props.moment.content || '')
    .replace(/\[emoji:[^\]]*\]/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()

  return raw.length > 90 ? `${raw.slice(0, 90)}…` : raw
})

const likeCount = computed(() => {
  const list = props.moment.result?.like
  return Number(props.moment.likes || (Array.isArray(list) ? list.length : 0) || 0)
})

const commentCount = computed(() =>
  Number(props.moment.comment_count || props.moment.result?.comment || 0)
)
</script>

<style scoped>
.moment-card {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  transition: border-color 0.2s, box-shadow 0.2s;
}

.moment-card:hover {
  border-color: var(--primary-soft);
  box-shadow: var(--shadow-sm);
}

.mc-media {
  position: relative;
  display: block;
  line-height: 0;
  background: var(--bg-muted);
}

.mc-media img {
  display: block;
  width: 100%;
  max-height: 240px;
  object-fit: cover;
}

.mc-count,
.mc-live {
  position: absolute;
  padding: 1px 6px;
  font-size: 10px;
  line-height: 16px;
  color: #fff;
  background: rgba(0, 0, 0, 0.55);
  border-radius: 999px;
  backdrop-filter: blur(4px);
}

.mc-count {
  right: 8px;
  bottom: 8px;
}

.mc-live {
  left: 8px;
  bottom: 8px;
  border-radius: 4px;
  letter-spacing: 0.4px;
}

.mc-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px 11px;
}

.mc-text {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-soft);
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  word-break: break-word;
}

.mc-text.is-empty {
  color: var(--text-light);
}

.mc-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 11px;
  color: var(--text-light);
}

.mc-meta {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-variant-numeric: tabular-nums;
}

.mc-meta .bi {
  font-size: 11px;
}
</style>
