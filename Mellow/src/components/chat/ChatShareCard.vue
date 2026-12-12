<template>
  <button type="button" class="chat-share" :class="`is-${kind}`" @click="open">
    <span v-if="cover" class="chat-share-cover">
      <img :src="cover" alt="" loading="lazy" @error="coverBroken = true" />
    </span>

    <span class="chat-share-body">
      <span class="chat-share-kind">
        <i :class="kindIcon" aria-hidden="true" />{{ kindText }}
      </span>
      <span class="chat-share-title">{{ card.title || '分享内容' }}</span>
      <span v-if="card.desc" class="chat-share-desc">{{ card.desc }}</span>
      <span class="chat-share-foot">
        <span v-if="card.author" class="chat-share-author">{{ card.author }}</span>
        <span class="chat-share-go">查看详情<i class="bi bi-chevron-right" aria-hidden="true" /></span>
      </span>
    </span>
  </button>
</template>

<script setup>
/**
 * 聊天里的内容分享卡片
 *
 * 私信与群聊共用：文章 / 页面 / 动态 / 用户都是「封面 + 标题 + 摘要 + 跳转」，
 * 只有类型标签和图标不同。卡片数据由服务端随消息下发（msg.share），
 * 前端只负责渲染，不解析 content 里的 JSON。
 */
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { getFullUrl } from '@/shared/utils/emoji'
import { thumbUrl } from '@/utils/image'

const props = defineProps({
  // { kind, id, title, desc, cover, url, author }
  card: { type: Object, default: () => ({}) }
})

const router = useRouter()

const KIND_META = {
  article: { text: '文章', icon: 'bi bi-file-earmark-text' },
  page: { text: '页面', icon: 'bi bi-journal-text' },
  moment: { text: '动态', icon: 'bi bi-chat-square-quote' },
  user: { text: '用户', icon: 'bi bi-person' }
}

const kind = computed(() => String(props.card?.kind || 'article'))
const kindText = computed(() => KIND_META[kind.value]?.text || '分享')
const kindIcon = computed(() => KIND_META[kind.value]?.icon || 'bi bi-link-45deg')

// 封面走缩略图：卡片只有两百多宽，原图动辄几 MB
const coverBroken = ref(false)
const cover = computed(() => {
  if (coverBroken.value) return ''
  const url = String(props.card?.cover || '').trim()
  return url ? thumbUrl(getFullUrl(url), 360) : ''
})

// 同一组件复用到不同消息时（虚拟列表复用）把失败标记复位
watch(
  () => props.card?.cover,
  () => {
    coverBroken.value = false
  }
)

function open() {
  const url = String(props.card?.url || '').trim()
  if (!url) return
  // 卡片地址一律由服务端生成（站内相对路径），直接走 SPA 跳转
  router.push(url)
}
</script>

<style scoped>
.chat-share {
  display: block;
  width: 236px;
  max-width: 100%;
  padding: 0;
  overflow: hidden;
  text-align: left;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  box-shadow: var(--shadow-sm);
  cursor: pointer;
  transition: border-color var(--dur-fast) var(--ease), transform var(--dur-fast) var(--ease);
}
.chat-share:hover {
  border-color: var(--primary-soft);
}
.chat-share:active {
  transform: scale(0.99);
}

.chat-share-cover {
  display: block;
  width: 100%;
  height: 112px;
  overflow: hidden;
  background: var(--bg-muted);
}
.chat-share-cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.chat-share-body {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px 9px;
}

.chat-share-kind {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  line-height: 1;
  color: var(--text-muted);
}
.chat-share-kind .bi {
  font-size: 11px;
}

.chat-share-title {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1.45;
  color: var(--text);
  word-break: break-word;
}

.chat-share-desc {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-muted);
  word-break: break-word;
}

.chat-share-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 2px;
  font-size: 11px;
  color: var(--text-light);
}
.chat-share-author {
  max-width: 55%;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.chat-share-go {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
  color: var(--primary);
  white-space: nowrap;
}
.chat-share-go .bi {
  font-size: 10px;
}

/* 用户卡片：头像当封面时按圆形裁一裁，别被拉成横条 */
.chat-share.is-user .chat-share-cover {
  height: 88px;
  background: var(--accent-wash);
}
.chat-share.is-user .chat-share-cover img {
  object-fit: contain;
  padding: 10px 0;
}
</style>
