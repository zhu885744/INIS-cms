<template>
  <span
    v-if="text"
    class="declaration-badge"
    :class="{ 'is-compact': compact }"
    :title="`自主声明：${text}`"
  >
    <i class="bi" :class="compact ? 'bi-patch-check' : 'bi-info-circle'" aria-hidden="true" />
    {{ text }}
  </span>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  declaration: { type: [Number, String], default: 0 },
  // 紧凑形态：与卡片的「长文 / 动态」类型标签同款，放在其右侧
  compact: { type: Boolean, default: false }
})

// 与发布表单、后端模型保持一致：0 无需声明 1 AI 生成 2 官方媒体/网络新闻 3 剧情演绎 4 个人观点
const DECLARATIONS = {
  1: '内容由AI生成',
  2: '素材来源官方媒体/网络新闻',
  3: '内容剧情演绎，仅供娱乐',
  4: '个人观点，仅供参考'
}
const text = computed(() => DECLARATIONS[Number(props.declaration)] || '')
</script>

<style scoped>
.declaration-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  padding: 3px 8px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.4;
  vertical-align: middle;
}
/* 紧凑形态：与卡片底部 .kind-tag 同款低对比度胶囊 */
.declaration-badge.is-compact {
  padding: 2px 8px;
  border: none;
  border-radius: 999px;
  font-size: 11px;
  line-height: 1.6;
  color: var(--text-muted);
  background: var(--bg-muted);
  white-space: nowrap;
}
.declaration-badge.is-compact .bi {
  font-size: 12px;
}
</style>
