<template>
  <div class="bar-list">
    <div
      v-for="row in rows"
      :key="row.key"
      class="bar-row"
      :class="{ 'is-empty': row.loading || row.error }"
      :title="row.tip"
    >
      <span class="bar-label">
        <i :class="row.icon" :style="{ color: row.color }" />
        <span class="bar-text">{{ row.label }}</span>
      </span>
      <span class="bar-track">
        <span
          v-if="!row.loading && !row.error"
          class="bar-fill"
          :style="{ width: row.width, background: row.color }"
        />
      </span>
      <b class="bar-value">
        <template v-if="row.loading">···</template>
        <template v-else-if="row.error">—</template>
        <template v-else>{{ row.text }}</template>
      </b>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'

/**
 * 横向条形排行（纯 CSS，无依赖）
 *
 * 分组统计里的指标量级差得很远（文章几千、分类几条），共用一条线性刻度会让小项
 * 变成看不见的细线，所以条长按「组内最大值」归一，并给非零项一个 2% 的保底宽度；
 * 数值始终以文本形式给出，不会因为条短而读不出数。
 *
 * 排序：有值的按数值降序，加载中 / 失败的排在最后，避免数字回来时整行跳来跳去。
 */
const props = defineProps({
  // [{ key, label, icon, color, value, loading, error }]
  items: { type: Array, default: () => [] }
})

const maxValue = computed(() => {
  let max = 0
  props.items.forEach((item) => {
    const value = Number(item.value) || 0
    if (value > max) max = value
  })
  return max
})

const rows = computed(() => {
  const list = props.items.map((item) => {
    const value = Number(item.value) || 0
    const empty = item.loading || item.error
    const ratio = maxValue.value > 0 ? value / maxValue.value : 0
    return {
      ...item,
      value,
      width: empty ? '0%' : `${Math.max(value > 0 ? 2 : 0, ratio * 100).toFixed(1)}%`,
      text: value.toLocaleString('zh-CN'),
      tip: item.error || `${item.label}：${value.toLocaleString('zh-CN')}`
    }
  })

  return list.sort((a, b) => {
    const aEmpty = a.loading || a.error ? 1 : 0
    const bEmpty = b.loading || b.error ? 1 : 0
    if (aEmpty !== bEmpty) return aEmpty - bEmpty
    return b.value - a.value
  })
})
</script>

<style scoped>
.bar-list {
  display: flex;
  flex-direction: column;
}
.bar-row {
  display: grid;
  grid-template-columns: minmax(88px, 34%) minmax(40px, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 3px 4px;
  border-radius: var(--radius-xs);
  font-size: 12px;
  transition: background 0.18s;
}
.bar-row:hover {
  background: var(--bg-muted);
}
.bar-label {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--text-muted);
}
.bar-label i {
  flex-shrink: 0;
  font-size: 13px;
  opacity: 0.85;
}
.bar-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.bar-track {
  position: relative;
  display: block;
  height: 7px;
  border-radius: 999px;
  background: var(--bg-muted);
  overflow: hidden;
}
.bar-fill {
  display: block;
  height: 100%;
  border-radius: 999px;
  opacity: 0.85;
  transition: width 0.45s cubic-bezier(0.22, 0.61, 0.36, 1), opacity 0.18s;
}
.bar-row:hover .bar-fill {
  opacity: 1;
}
.bar-value {
  min-width: 44px;
  text-align: right;
  font-weight: 600;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}
.bar-row.is-empty .bar-value {
  color: var(--text-light);
  font-weight: 400;
}
</style>
