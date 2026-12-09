<template>
  <div ref="wrap" class="trend-chart">
    <svg
      ref="svg"
      class="trend-svg"
      :width="width"
      :height="height"
      role="img"
      :aria-label="ariaLabel"
      @mousemove="onMove"
      @mouseleave="onLeave"
    >
      <defs>
        <linearGradient
          v-for="s in visibleSeries"
          :id="gradientId(s)"
          :key="`grad-${s.key}`"
          x1="0"
          y1="0"
          x2="0"
          y2="1"
        >
          <stop offset="0%" :stop-color="s.color" stop-opacity="0.22" />
          <stop offset="100%" :stop-color="s.color" stop-opacity="0" />
        </linearGradient>
      </defs>

      <!-- 横向网格 + 纵轴刻度 -->
      <g class="axis">
        <g v-for="tick in yTicks" :key="`y-${tick}`">
          <line :x1="pad.left" :x2="width - pad.right" :y1="yOf(tick)" :y2="yOf(tick)" />
          <text :x="pad.left - 8" :y="yOf(tick) + 4" text-anchor="end">{{ formatTick(tick) }}</text>
        </g>
      </g>

      <!-- 面积（只有单序列时绘制，多序列叠加会糊成一团） -->
      <path
        v-if="visibleSeries.length === 1"
        :d="areaPath(visibleSeries[0])"
        :fill="`url(#${gradientId(visibleSeries[0])})`"
      />

      <!-- 曲线 -->
      <path
        v-for="s in visibleSeries"
        :key="`line-${s.key}`"
        :d="linePath(s)"
        :stroke="s.color"
        class="trend-line"
        fill="none"
      />

      <!-- 悬停竖线 + 数据点 -->
      <g v-if="hoverIndex !== null && visibleSeries.length">
        <line
          class="hover-guide"
          :x1="xOf(hoverIndex)"
          :x2="xOf(hoverIndex)"
          :y1="pad.top"
          :y2="height - pad.bottom"
        />
        <circle
          v-for="s in visibleSeries"
          :key="`dot-${s.key}`"
          class="hover-dot"
          :cx="xOf(hoverIndex)"
          :cy="yOf(valueOf(s, hoverIndex))"
          :r="3.5"
          :fill="s.color"
        />
      </g>

      <!-- 横轴日期（最多 7 个，避免挤在一起） -->
      <g class="axis axis-x">
        <text
          v-for="item in xLabels"
          :key="`x-${item.index}`"
          :x="xOf(item.index)"
          :y="height - 7"
          :text-anchor="item.anchor"
        >
          {{ item.text }}
        </text>
      </g>
    </svg>

    <div v-if="!hasData" class="chart-empty">{{ loading ? '加载中…' : '暂无数据' }}</div>

    <!-- 悬停提示：用绝对定位的 HTML 而不是 SVG text，字体与换行更可控 -->
    <div v-if="hoverInfo" class="chart-tip" :style="tipStyle">
      <div class="tip-date">{{ hoverInfo.date }}</div>
      <div v-for="row in hoverInfo.rows" :key="row.key" class="tip-row">
        <i class="tip-dot" :style="{ background: row.color }" />
        <span class="tip-name">{{ row.name }}</span>
        <b class="tip-value">{{ formatTick(row.value) }}</b>
      </div>
    </div>

    <!-- 图例：点击可隐藏/显示某条曲线 -->
    <div v-if="series.length" class="chart-legend">
      <button
        v-for="s in series"
        :key="`legend-${s.key}`"
        type="button"
        class="legend-item"
        :class="{ 'is-off': hidden[s.key] }"
        :aria-pressed="!hidden[s.key]"
        @click="toggle(s.key)"
      >
        <i class="legend-dot" :style="{ background: s.color }" />
        {{ s.name }}
        <em>{{ formatTick(sumOf(s)) }}</em>
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

/**
 * 趋势折线图（纯 SVG，无第三方依赖）
 *
 * 与 components/admin/LineChart.vue 的区别：
 *   - LineChart 是固定槽位的迷你走势（后台实时监控用），没有坐标轴与交互；
 *   - 这里是带坐标轴 / 悬停提示 / 图例开关的正式图表，横轴是真实日期，纵轴是数量。
 *
 * 尺寸策略：用 ResizeObserver 量容器实际像素宽，再按像素绘制。
 * 不用 viewBox + preserveAspectRatio="none" 拉伸——那样文字和线宽会一起变形。
 */
const props = defineProps({
  // 横轴标签（日期字符串），与 series[].values 等长
  labels: { type: Array, default: () => [] },
  // [{ key, name, color, values: number[] }]
  series: { type: Array, default: () => [] },
  height: { type: Number, default: 248 },
  // 数据请求中：空态显示「加载中」而不是「暂无数据」
  loading: { type: Boolean, default: false }
})

const pad = { top: 14, right: 14, bottom: 26, left: 42 }

const wrap = ref(null)
const svg = ref(null)
const width = ref(640)
let observer = null

onMounted(() => {
  if (!wrap.value || typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver((entries) => {
    const next = Math.max(280, Math.floor(entries[0].contentRect.width))
    if (next !== width.value) width.value = next
  })
  observer.observe(wrap.value)
})

onBeforeUnmount(() => {
  observer?.disconnect()
  observer = null
})

const uid = Math.random().toString(36).slice(2, 8)
const gradientId = (s) => `tc-${uid}-${s.key}`

const hidden = ref({})

function toggle(key) {
  hidden.value = { ...hidden.value, [key]: !hidden.value[key] }
}

const visibleSeries = computed(() => props.series.filter((s) => !hidden.value[s.key]))

const count = computed(() => props.labels.length)

const hasData = computed(
  () => count.value > 0 && props.series.some((s) => (s.values || []).some((v) => Number(v) > 0))
)

const ariaLabel = computed(
  () => `近 ${count.value} 天趋势：${props.series.map((s) => s.name).join('、')}`
)

/** 纵轴刻度：尽量取 1/2/5×10^n 的整数步长，保证刻度值是整数且数量在 4~5 档 */
const scale = computed(() => {
  let max = 0
  visibleSeries.value.forEach((s) => {
    ;(s.values || []).forEach((v) => {
      const num = Number(v) || 0
      if (num > max) max = num
    })
  })

  if (max <= 4) return { max: 4, step: 1 }

  const rough = max / 4
  const pow = Math.pow(10, Math.floor(Math.log10(rough)))
  const norm = rough / pow
  const step = (norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 5 ? 5 : 10) * pow
  return { max: Math.ceil(max / step) * step, step }
})

const yTicks = computed(() => {
  const list = []
  for (let value = 0; value <= scale.value.max; value += scale.value.step) list.push(value)
  return list
})

const innerW = computed(() => Math.max(1, width.value - pad.left - pad.right))
const innerH = computed(() => Math.max(1, props.height - pad.top - pad.bottom))
const stepX = computed(() => (count.value > 1 ? innerW.value / (count.value - 1) : 0))

function xOf(index) {
  return pad.left + index * stepX.value
}

function yOf(value) {
  const ratio = scale.value.max > 0 ? Number(value) / scale.value.max : 0
  return pad.top + innerH.value - Math.min(1, Math.max(0, ratio)) * innerH.value
}

function valueOf(s, index) {
  return Number((s.values || [])[index]) || 0
}

function linePath(s) {
  if (!count.value) return ''
  return (s.values || [])
    .slice(0, count.value)
    .map((v, i) => `${i === 0 ? 'M' : 'L'}${xOf(i).toFixed(2)},${yOf(v).toFixed(2)}`)
    .join(' ')
}

function areaPath(s) {
  const line = linePath(s)
  if (!line) return ''
  const lastX = xOf(count.value - 1).toFixed(2)
  const baseY = (pad.top + innerH.value).toFixed(2)
  return `${line} L${lastX},${baseY} L${pad.left},${baseY} Z`
}

function sumOf(s) {
  return (s.values || []).reduce((sum, v) => sum + (Number(v) || 0), 0)
}

function formatTick(value) {
  return Number(value || 0).toLocaleString('zh-CN')
}

/** 横轴标签：最多 7 个，首尾必留，避免日期挤成一团 */
const xLabels = computed(() => {
  if (!count.value) return []
  const maxLabels = Math.min(7, count.value)
  const gap = Math.max(1, Math.ceil((count.value - 1) / Math.max(1, maxLabels - 1)))
  const list = []
  for (let i = 0; i < count.value; i += gap) {
    list.push({ index: i, text: shortDate(props.labels[i]), anchor: i === 0 ? 'start' : 'middle' })
  }
  const lastIndex = count.value - 1
  if (!list.some((item) => item.index === lastIndex)) {
    list.push({ index: lastIndex, text: shortDate(props.labels[lastIndex]), anchor: 'end' })
  }
  // 首个标签左对齐后仍可能贴边，给一点内边距感
  return list
})

function shortDate(value) {
  const text = String(value || '')
  return text.length >= 10 ? text.slice(5) : text
}

// ---------- 悬停 ----------
const hoverIndex = ref(null)
const hoverX = ref(0)

function onMove(event) {
  if (!count.value || !svg.value) return
  const rect = svg.value.getBoundingClientRect()
  const x = event.clientX - rect.left
  const raw = stepX.value > 0 ? (x - pad.left) / stepX.value : 0
  hoverIndex.value = Math.min(count.value - 1, Math.max(0, Math.round(raw)))
  hoverX.value = event.clientX - rect.left
}

function onLeave() {
  hoverIndex.value = null
}

const hoverInfo = computed(() => {
  if (hoverIndex.value === null) return null
  return {
    date: String(props.labels[hoverIndex.value] || ''),
    rows: visibleSeries.value.map((s) => ({
      key: s.key,
      name: s.name,
      color: s.color,
      value: valueOf(s, hoverIndex.value)
    }))
  }
})

const tipStyle = computed(() => {
  const boxWidth = 168
  const left = Math.min(Math.max(8, hoverX.value + 12), Math.max(8, width.value - boxWidth - 8))
  return { left: `${left}px`, width: `${boxWidth}px` }
})
</script>

<style scoped>
.trend-chart {
  position: relative;
  width: 100%;
}
.trend-svg {
  display: block;
  width: 100%;
  overflow: visible;
}
.axis text {
  font-size: 11px;
  fill: var(--text-light);
  font-variant-numeric: tabular-nums;
}
.axis line {
  stroke: var(--border);
  stroke-width: 1;
  stroke-dasharray: 2 4;
  opacity: 0.75;
}
.axis-x text {
  fill: var(--text-light);
}
.trend-line {
  stroke-width: 2;
  stroke-linejoin: round;
  stroke-linecap: round;
}
.hover-guide {
  stroke: var(--text-light);
  stroke-width: 1;
  stroke-dasharray: 3 3;
  opacity: 0.7;
}
.hover-dot {
  stroke: var(--bg-card);
  stroke-width: 1.5;
}
.chart-empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  color: var(--text-light);
}
.chart-tip {
  position: absolute;
  top: 10px;
  padding: 8px 10px;
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-sm);
  font-size: 12px;
  pointer-events: none;
  z-index: 2;
}
.tip-date {
  margin-bottom: 5px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}
.tip-row {
  display: flex;
  align-items: center;
  gap: 6px;
  line-height: 1.7;
}
.tip-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}
.tip-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-soft);
}
.tip-value {
  font-weight: 600;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}
.chart-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 8px;
  margin-top: 8px;
  padding-left: 4px;
}
.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 9px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--bg-muted);
  color: var(--text-soft);
  font-size: 12px;
  cursor: pointer;
  transition: border-color 0.18s, opacity 0.18s;
}
.legend-item:hover {
  border-color: var(--primary-soft);
}
.legend-item.is-off {
  opacity: 0.45;
}
.legend-item.is-off .legend-dot {
  background: var(--text-light) !important;
}
.legend-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}
.legend-item em {
  font-style: normal;
  font-weight: 600;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}
</style>
