<template>
  <div class="donut-chart">
    <div class="donut-figure" :style="{ width: `${size}px`, height: `${size}px` }">
      <svg :viewBox="`0 0 ${size} ${size}`" role="img" :aria-label="ariaLabel">
        <circle
          class="donut-track"
          :cx="center"
          :cy="center"
          :r="radius"
          fill="none"
          :stroke-width="thickness"
        />
        <circle
          v-for="seg in segments"
          :key="seg.key"
          class="donut-seg"
          :class="{ 'is-dim': activeKey && activeKey !== seg.key }"
          :cx="center"
          :cy="center"
          :r="radius"
          fill="none"
          :stroke="seg.color"
          :stroke-width="thickness"
          :stroke-dasharray="`${seg.length} ${circumference - seg.length}`"
          :stroke-dashoffset="-seg.offset"
          :transform="`rotate(-90 ${center} ${center})`"
          @mouseenter="activeKey = seg.key"
          @mouseleave="activeKey = ''"
        />
      </svg>

      <div class="donut-center">
        <strong>{{ format(centerValue) }}</strong>
        <span>{{ centerLabel }}</span>
      </div>
      <div v-if="!total" class="donut-empty">暂无数据</div>
    </div>

    <ul v-if="items.length" class="donut-legend">
      <li
        v-for="item in items"
        :key="item.key"
        :class="{ 'is-active': activeKey === item.key }"
        @mouseenter="activeKey = item.key"
        @mouseleave="activeKey = ''"
      >
        <i class="legend-dot" :style="{ background: item.color }" />
        <span class="legend-name">{{ item.label }}</span>
        <b class="legend-value">{{ format(item.value) }}</b>
        <em class="legend-percent">{{ percentOf(item) }}</em>
      </li>
    </ul>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'

/**
 * 环形占比图（纯 SVG，无第三方依赖）
 *
 * 实现方式：一圈 <circle> + stroke-dasharray 切段，比画 path 圆弧简单得多，
 * 也不需要在 JS 里算三角函数。段与段之间留 3px 空隙，避免同色/相近色粘在一起。
 *
 * 交互：悬停某段或图例时，其余段降透明度，圆心显示该段的数值与占比。
 */
const props = defineProps({
  // [{ key, label, value, color }]
  items: { type: Array, default: () => [] },
  size: { type: Number, default: 184 },
  thickness: { type: Number, default: 16 }
})

const activeKey = ref('')

const total = computed(() =>
  props.items.reduce((sum, item) => sum + Math.max(0, Number(item.value) || 0), 0)
)

const center = computed(() => props.size / 2)
const radius = computed(() => Math.max(1, (props.size - props.thickness) / 2))
const circumference = computed(() => 2 * Math.PI * radius.value)

const segments = computed(() => {
  if (!total.value) return []
  let acc = 0
  const gap = 3
  return props.items
    .filter((item) => Number(item.value) > 0)
    .map((item) => {
      const ratio = Number(item.value) / total.value
      const length = Math.max(0, ratio * circumference.value - gap)
      const seg = {
        key: item.key,
        color: item.color,
        // dashoffset 用负值：沿圆周顺时针推进（配合 rotate(-90) 从 12 点开始）
        offset: acc * circumference.value,
        length
      }
      acc += ratio
      return seg
    })
})

const activeItem = computed(() => props.items.find((item) => item.key === activeKey.value) || null)

const centerValue = computed(() => (activeItem.value ? Number(activeItem.value.value) || 0 : total.value))
const centerLabel = computed(() => (activeItem.value ? activeItem.value.label : '总计'))

const ariaLabel = computed(
  () => `占比：${props.items.map((item) => `${item.label} ${item.value}`).join('，')}`
)

function percentOf(item) {
  if (!total.value) return '0%'
  return `${((Number(item.value) / total.value) * 100).toFixed(1)}%`
}

function format(value) {
  return Number(value || 0).toLocaleString('zh-CN')
}
</script>

<style scoped>
.donut-chart {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 18px;
  flex-wrap: wrap;
}
.donut-figure {
  position: relative;
  flex-shrink: 0;
}
.donut-figure svg {
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
}
.donut-track {
  stroke: var(--border-soft);
}
.donut-seg {
  transition: opacity 0.18s;
  cursor: default;
}
.donut-seg.is-dim {
  opacity: 0.25;
}
.donut-center {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  pointer-events: none;
}
.donut-center strong {
  font-size: 22px;
  font-weight: 700;
  line-height: 1.1;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}
.donut-center span {
  font-size: 12px;
  color: var(--text-muted);
}
.donut-empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: var(--text-light);
  background: var(--bg-card);
}
.donut-legend {
  flex: 1;
  min-width: 150px;
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 7px;
}
.donut-legend li {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 2px 4px;
  border-radius: var(--radius-xs);
  font-size: 12px;
  color: var(--text-soft);
  transition: background 0.18s;
}
.donut-legend li.is-active {
  background: var(--bg-muted);
}
.legend-dot {
  width: 8px;
  height: 8px;
  border-radius: calc(var(--radius-xs) / 3);
  flex-shrink: 0;
}
.legend-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.legend-value {
  font-weight: 600;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}
.legend-percent {
  width: 46px;
  text-align: right;
  font-style: normal;
  color: var(--text-light);
  font-variant-numeric: tabular-nums;
}
</style>
