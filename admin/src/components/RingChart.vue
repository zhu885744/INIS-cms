<template>
  <div class="ring-chart" :style="{ width: `${size}px`, height: `${size}px` }">
    <svg :viewBox="`0 0 ${size} ${size}`" role="img" :aria-label="ariaLabel">
      <circle
        :cx="center"
        :cy="center"
        :r="radius"
        fill="none"
        :stroke="track"
        :stroke-width="stroke"
      />
      <circle
        v-for="(seg, index) in segments"
        :key="index"
        :cx="center"
        :cy="center"
        :r="radius"
        fill="none"
        :stroke="seg.color"
        :stroke-width="stroke"
        :stroke-linecap="segments.length > 1 ? 'butt' : 'round'"
        :stroke-dasharray="`${seg.length} ${circumference}`"
        :stroke-dashoffset="seg.offset"
        :transform="`rotate(-90 ${center} ${center})`"
      />
    </svg>
    <div class="ring-center">
      <strong class="ring-value">{{ valueText }}</strong>
      <span v-if="sub" class="ring-sub">{{ sub }}</span>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'

/**
 * 环形进度 / 多段占比图（纯 SVG，无第三方图表依赖）
 *
 * 单值时按 value/100 绘制一段圆弧；传入 segments 时按各自占比绘制多段圆环。
 * 全部尺寸由 size / stroke 控制，颜色走调用方传入的主题 token。
 */
const props = defineProps({
  value: { type: Number, default: 0 },
  size: { type: Number, default: 120 },
  stroke: { type: Number, default: 10 },
  color: { type: String, default: 'var(--primary)' },
  track: { type: String, default: '#e9edf2' },
  label: { type: String, default: '' },
  sub: { type: String, default: '' },
  // [{ value, color, label }]；传入时忽略 value / color
  segments: { type: Array, default: () => [] }
})

const center = computed(() => props.size / 2)
const radius = computed(() => (props.size - props.stroke) / 2)
const circumference = computed(() => 2 * Math.PI * radius.value)

const valueText = computed(() => props.label || `${Math.round(props.value)}%`)

const ariaLabel = computed(() => {
  if (props.segments.length) {
    return props.segments.map((s) => `${s.label || '占比'} ${s.value}`).join('，')
  }
  return `${props.sub || '占比'} ${Math.round(props.value)}%`
})

const segments = computed(() => {
  if (props.segments.length) {
    const total = props.segments.reduce((sum, item) => sum + (Number(item.value) || 0), 0)
    if (total <= 0) return []
    let offset = 0
    return props.segments.map((item) => {
      const length = (Number(item.value) || 0) / total * circumference.value
      const seg = { length, offset: -offset, color: item.color }
      offset += length
      return seg
    })
  }
  const pct = Math.max(0, Math.min(100, Number(props.value) || 0)) / 100
  return [{ length: pct * circumference.value, offset: 0, color: props.color }]
})
</script>

<style scoped>
.ring-chart {
  position: relative;
  flex: none;
}
.ring-chart svg {
  display: block;
  width: 100%;
  height: 100%;
}
.ring-center {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  text-align: center;
}
.ring-value {
  font-size: 22px;
  font-weight: 700;
  line-height: 1.1;
  color: var(--text);
}
.ring-sub {
  font-size: 11px;
  color: var(--text-muted);
}
</style>
