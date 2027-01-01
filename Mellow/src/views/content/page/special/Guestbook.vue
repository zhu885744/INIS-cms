<template>
  <div class="guestbook-page">
    <section class="gb-hero">
      <span class="gb-hero-icon" aria-hidden="true"><i class="bi bi-chat-heart" /></span>
      <div class="gb-hero-copy">
        <h1 class="gb-title"><EmojiText :text="page.title || '留言板'" :size="22" /></h1>
        <p class="gb-desc">{{ page.remark || '欢迎在这里留下你想说的话，每一句都会被认真看到。' }}</p>
      </div>
      <div class="gb-stats">
        <strong>{{ commentsCount }}</strong>
        <span>条留言</span>
      </div>
    </section>

    <section class="gb-body">
      <header class="gb-head">
        <h2 class="gb-head-title">
          <i class="bi bi-feather" aria-hidden="true" /> 写下留言
        </h2>
        <span v-if="commentAllow" class="gb-head-tip">支持表情、@ 提及与图片</span>
      </header>

      <CommentTree
        :bind-id="page.id"
        bind-type="page"
        :author-id="page.uid"
        :allow-comment="commentAllow"
        :highlight-id="route.query.comment"
        @loaded="(n) => (commentsCount = n)"
      />
    </section>
  </div>
</template>

<script setup>
/**
 * 留言板（专属独立页面，key = guestbook）
 *
 * 复用独立页面自身的评论系统（bind_type=page + page.id）：
 * 后台创建 key 为 guestbook 的独立页面即自动启用，留言审核 / 评论开关仍跟随「独立页面配置」。
 */
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import CommentTree from '@/components/CommentTree.vue'
import EmojiText from '@/components/EmojiText.vue'

const props = defineProps({
  page: { type: Object, required: true }
})

const route = useRoute()
const commentsCount = ref(Number(props.page?.result?.comment?.count) || 0)

const commentAllow = computed(() => Number(props.page?.result?.comment?.allow ?? 1) !== 2)
</script>

<style scoped>
.guestbook-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.gb-hero {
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
.gb-hero::after {
  content: '';
  position: absolute;
  right: -40px;
  top: -40px;
  width: 150px;
  height: 150px;
  border-radius: 50%;
  background: var(--primary-soft);
  opacity: 0.6;
  pointer-events: none;
}
.gb-hero-icon {
  position: relative;
  z-index: 1;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 52px;
  height: 52px;
  border-radius: var(--radius-xl);
  background: var(--primary-soft);
  color: var(--primary-deep);
  font-size: 24px;
}
.gb-hero-copy {
  position: relative;
  z-index: 1;
  flex: 1;
  min-width: 0;
}
.gb-title {
  margin: 0 0 6px;
  font-family: var(--font-serif);
  font-size: 22px;
  font-weight: 700;
  line-height: 1.35;
  color: var(--text);
}
.gb-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--text-muted);
  word-break: break-word;
}
.gb-stats {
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
.gb-stats strong {
  font-size: 20px;
  line-height: 1.2;
  color: var(--primary-deep);
  font-variant-numeric: tabular-nums;
}

.gb-body {
  padding: 20px 24px 24px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-sm);
}
.gb-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
  padding-bottom: 12px;
  border-bottom: 1px dashed var(--border-soft);
}
.gb-head-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}
.gb-head-title .bi {
  color: var(--primary);
}
.gb-head-tip {
  font-size: 12px;
  color: var(--text-muted);
}

@media (max-width: 640px) {
  .gb-hero {
    padding: 18px;
    gap: 12px;
  }
  .gb-hero-icon {
    width: 44px;
    height: 44px;
    font-size: 20px;
  }
  .gb-stats {
    display: none;
  }
  .gb-body {
    padding: 16px;
  }
  .gb-head {
    align-items: flex-start;
    flex-direction: column;
    gap: 4px;
  }
}
</style>
