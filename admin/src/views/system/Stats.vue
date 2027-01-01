<template>
  <div class="screen-shell" :class="{ 'is-immersive': immersive }">
    <!-- 大屏顶栏 -->
    <header class="screen-topbar">
      <div class="screen-brand">
        <span class="brand-mark"><i class="bi bi-bar-chart-fill" /></span>
        <span class="brand-name">INIS</span>
        <span class="brand-tag">{{ activeView.brand }}</span>
      </div>

      <div class="screen-heading">
        <h1>{{ activeView.title }}</h1>
        <p>{{ activeView.subtitle }}</p>
      </div>

      <div class="screen-actions">
        <div class="view-tabs" role="tablist" aria-label="态势视图">
          <button
            v-for="tab in views"
            :key="tab.key"
            type="button"
            role="tab"
            :aria-selected="view === tab.key"
            class="view-tab"
            :class="{ 'is-active': view === tab.key }"
            @click="view = tab.key"
          >
            {{ tab.short }}
          </button>
        </div>
        <span class="screen-live" :class="`is-${connection}`">
          <i class="bi bi-circle-fill" />
          {{ connText }}
        </span>
        <div class="screen-clock">
          <strong>{{ clock.time }}</strong>
          <span>{{ clock.date }}</span>
        </div>
        <button type="button" class="screen-btn" title="告警阈值" @click="alertOpen = true">
          <i class="bi bi-sliders" />
        </button>
        <button type="button" class="screen-btn" title="重新连接" @click="reconnect">
          <i class="bi bi-arrow-repeat" />
        </button>
        <button type="button" class="screen-btn screen-btn-exit" @click="toggleImmersive">
          <i class="bi" :class="immersive ? 'bi-fullscreen-exit' : 'bi-arrows-fullscreen'" />
          {{ immersive ? '退出放映' : '全屏放映' }}
        </button>
      </div>
    </header>

    <!-- 实时通道离线提示（保留排障指引） -->
    <section v-if="!ready" class="screen-offline">
      <i class="bi" :class="connIcon" />
      <div>
        <strong>
          {{
            connection === 'disabled'
              ? '实时连接已被管理员关闭'
              : connection === 'failed'
                ? '自动重连已停止'
                : '尚未收到实时数据'
          }}
        </strong>
        <p v-if="connection === 'disabled'" class="offline-desc">
          {{ socketDisabled }}。需要实时数据时，请在服务器 <code>config/app.toml</code> 的
          <code>[socket]</code> 段把 <code>enabled</code> 改为 <code>true</code> 并重启后端；
          告警阈值设置走 HTTP 接口，不受影响。
        </p>
        <p v-else class="offline-desc">
          请确认：① 当前账号是管理员（系统状态仅推送给管理员）；② 反向代理已放通
          <code>/socket</code> 的 WebSocket 升级；③ 本地开发时 <code>vite.config.js</code> 已代理
          <code>/socket</code>。
        </p>
      </div>
    </section>

    <!-- 顶部 6 项核心指标 -->
    <section class="kpi-grid">
      <article
        v-for="(item, idx) in activeKpis"
        :key="item.label"
        class="kpi-card"
        :class="{ 'is-alert': item.alert }"
      >
        <div class="kpi-head">
          <span class="kpi-label">{{ item.label }}</span>
          <span class="kpi-icon" :style="{ color: item.color, background: item.bg }">
            <i :class="item.icon" />
          </span>
        </div>
        <div class="kpi-value">{{ item.value }}<small>{{ item.unit }}</small></div>
        <div class="kpi-foot">
          <span class="kpi-hint" :title="item.hint">{{ item.hint }}</span>
          <span class="kpi-seq">{{ String(idx + 1).padStart(2, '0') }}</span>
        </div>
      </article>
    </section>

    <!-- 三栏主区 -->
    <section class="screen-main">
      <!-- 左列 -->
      <div class="screen-col">
        <article class="panel">
          <header class="panel-head">
            <h2>{{ view === 'overview' ? '用户构成' : view === 'im' ? '在线连接构成' : '服务器资源' }}</h2>
            <span class="panel-aside">{{ view === 'server' ? '实时占用' : '实时状态' }}</span>
          </header>

          <template v-if="view === 'server'">
            <div class="ring-row">
              <div v-for="ring in resourceRings" :key="ring.label" class="ring-cell">
                <RingChart
                  :value="ring.value"
                  :color="ring.color"
                  :size="96"
                  :stroke="8"
                  :label="`${ring.value.toFixed(1)}%`"
                  :sub="ring.label"
                />
                <span class="ring-caption">{{ ring.caption }}</span>
              </div>
            </div>
            <dl class="mini-kv">
              <div><dt>处理器型号</dt><dd>{{ cpu.model || '—' }}</dd></div>
              <div><dt>核心数（逻辑）</dt><dd>{{ cpu.count || '—' }} 核</dd></div>
              <div><dt>并发协程</dt><dd>{{ resource.goroutines ?? '—' }}</dd></div>
            </dl>
          </template>

          <template v-else-if="view === 'overview'">
            <div class="ring-row">
              <RingChart
                :size="128"
                :stroke="16"
                :segments="userSegments"
                :label="String(counts.users?.total ?? 0)"
                sub="用户总量"
              />
              <ul class="legend-list">
                <li v-for="seg in userSegments" :key="seg.label">
                  <i class="dot" :style="{ background: seg.color }" />
                  <span>{{ seg.label }}</span>
                  <strong>{{ seg.value }}</strong>
                </li>
              </ul>
            </div>
            <dl class="mini-kv">
              <div><dt>近 30 天活跃</dt><dd>{{ counts.users?.active ?? 0 }} 人</dd></div>
              <div><dt>当前在线</dt><dd>{{ online.count }} 人</dd></div>
            </dl>
          </template>

          <template v-else>
            <div class="ring-row">
              <RingChart
                :size="128"
                :stroke="16"
                :segments="connectionSegments"
                :label="String(online.count)"
                sub="在线用户"
              />
              <ul class="legend-list">
                <li><i class="dot" :style="{ background: 'var(--success)' }" /><span>去重用户</span><strong>{{ online.count }}</strong></li>
                <li><i class="dot" :style="{ background: 'var(--primary)' }" /><span>实时连接</span><strong>{{ online.users.length }}</strong></li>
              </ul>
            </div>
            <dl class="mini-kv">
              <div><dt>当前连接</dt><dd>{{ selfId ? '正常' : '—' }}</dd></div>
              <div><dt>采样间隔</dt><dd>{{ intervalText }}</dd></div>
            </dl>
          </template>
        </article>

        <article class="panel">
          <header class="panel-head">
            <h2>{{ view === 'im' ? '网络吞吐趋势' : '资源使用率趋势' }}</h2>
            <span class="panel-aside">最近 {{ windowText }}</span>
          </header>
          <div class="chart-legend">
            <span v-for="line in activeTrendLines" :key="line.name">
              <i :style="{ background: line.color }" />{{ line.name }}
            </span>
          </div>
          <div class="chart-wrap">
            <LineChart
              :series="activeTrendLines"
              :max="activeTrendMax"
              :capacity="MAX_POINTS"
              :height="150"
              :fill="activeTrendLines.length === 1"
            />
          </div>
          <div class="chart-axis">
            <span>{{ windowText }}前</span>
            <span>现在</span>
          </div>
        </article>
      </div>

      <!-- 中列 -->
      <div class="screen-col">
        <article class="panel panel-hero">
          <header class="panel-head">
            <h2>{{ activeView.heroTitle }}</h2>
            <span class="panel-aside">{{ activeView.heroAside }}</span>
          </header>
          <div class="hero-body">
            <div class="hero-score">
              <RingChart
                :value="healthScore"
                :size="158"
                :stroke="14"
                :color="healthColor"
                :label="String(healthScore)"
                sub="健康评分"
              />
              <span class="health-tag" :class="{ 'is-warn': healthScore < 80 }">{{ healthText }}</span>
            </div>
            <div class="hero-grid">
              <div v-for="field in heroFields" :key="field.label" class="hero-field">
                <span>{{ field.label }}</span>
                <strong>{{ field.value }}</strong>
              </div>
            </div>
          </div>
        </article>

        <article class="panel panel-growth">
          <header class="panel-head">
            <h2>{{ view === 'im' ? '在线连接明细' : '内容数据概览' }}</h2>
            <span class="panel-aside">{{ view === 'im' ? '实时连接' : '数据库统计' }}</span>
          </header>

          <template v-if="view === 'im'">
            <EmptyState v-if="!online.users.length" icon="bi bi-people" text="当前没有 WebSocket 连接" />
            <ul v-else class="online-list">
              <li v-for="item in online.users" :key="item.id">
                <span class="online-name"><i class="bi bi-person-circle" />{{ item.name || '访客' }}</span>
                <span class="online-ip">{{ item.ip || '—' }}</span>
                <span class="online-time">{{ activeText(item.last_active) }}</span>
                <span v-if="item.id === selfId" class="online-self">当前连接</span>
                <button v-else type="button" class="online-kick" title="断开该连接" @click="kickUser(item)">
                  <i class="bi bi-x-octagon" /> 踢下线
                </button>
              </li>
            </ul>
          </template>

          <template v-else>
            <div class="growth-body">
              <div class="bar-chart">
                <div v-for="bar in contentBars" :key="bar.label" class="bar-col">
                  <span class="bar-num">{{ bar.value }}</span>
                  <div class="bar-track">
                    <div class="bar-fill" :style="{ height: `${bar.percent}%` }" />
                  </div>
                  <span class="bar-label">{{ bar.label }}</span>
                </div>
              </div>
              <div class="rank-box">
                <header><strong>{{ view === 'overview' ? '内容排行' : '数据量排行' }}</strong><span>前 6 名</span></header>
                <div v-for="(bar, idx) in contentBars" :key="bar.label" class="rank-row">
                  <span class="rank-idx" :class="{ 'is-top': idx === 0 }">{{ String(idx + 1).padStart(2, '0') }}</span>
                  <span class="rank-name">{{ bar.label }}</span>
                  <span class="rank-bar"><i :style="{ width: `${bar.percent}%` }" /></span>
                  <strong class="rank-val">{{ bar.value }}</strong>
                </div>
              </div>
            </div>
          </template>
        </article>
      </div>

      <!-- 右列 -->
      <div class="screen-col">
        <article class="panel">
          <header class="panel-head">
            <h2>{{ view === 'overview' ? '数据库与缓存' : '程序与处理器' }}</h2>
            <span class="panel-aside">{{ view === 'server' ? '当前运行的程序' : '运行状态' }}</span>
          </header>

          <template v-if="view === 'server'">
            <div class="mini-stats">
              <div><span>进程内存</span><strong>{{ memory.alloc || '—' }}</strong></div>
              <div><span>协程数量</span><strong>{{ resource.goroutines ?? '—' }}</strong></div>
              <div><span>GC 次数</span><strong>{{ memory.gc_count ?? 0 }}</strong></div>
              <div><span>内存占比</span><strong>{{ memoryPercent }}%</strong></div>
            </div>
            <div class="core-strip">
              <span class="core-title">各核心使用率 · {{ cpu.count || 0 }} 核</span>
              <div class="core-bars">
                <i v-for="n in Math.min(Number(cpu.count) || 0, 16)" :key="n" />
              </div>
            </div>
          </template>

          <template v-else>
            <dl class="mini-kv">
              <div><dt>数据库连接</dt><dd :class="database.connected ? 'is-ok' : 'is-bad'">{{ database.connected ? '正常' : '异常' }}</dd></div>
              <div><dt>查询延迟</dt><dd>{{ database.latency || '—' }}</dd></div>
              <div><dt>缓存开关</dt><dd :class="cache.enabled ? 'is-ok' : 'is-muted'">{{ cache.enabled ? '已开启' : '未开启' }}</dd></div>
              <div><dt>缓存驱动</dt><dd>{{ cache.type || '—' }}</dd></div>
              <div><dt>缓存读写</dt><dd :class="cache.working ? 'is-ok' : 'is-bad'">{{ cache.working ? '正常' : '异常' }}</dd></div>
            </dl>
          </template>
        </article>

        <article class="panel">
          <header class="panel-head">
            <h2>{{ view === 'overview' ? '在线用户' : '网络流量' }}</h2>
            <span class="panel-aside">{{ view === 'overview' ? '实时连接' : '实时速率' }}</span>
          </header>

          <template v-if="view === 'overview'">
            <EmptyState v-if="!online.users.length" icon="bi bi-people" text="当前没有 WebSocket 连接" />
            <ul v-else class="online-list is-compact">
              <li v-for="item in online.users.slice(0, 6)" :key="item.id">
                <span class="online-name"><i class="bi bi-person-circle" />{{ item.name || '访客' }}</span>
                <span class="online-time">{{ activeText(item.last_active) }}</span>
                <span v-if="item.id === selfId" class="online-self">当前</span>
                <button v-else type="button" class="online-kick" title="断开该连接" @click="kickUser(item)">
                  <i class="bi bi-x-octagon" />
                </button>
              </li>
            </ul>
          </template>

          <template v-else>
            <ul class="flow-list">
              <li>
                <span>实时下行</span>
                <strong class="is-down">↓ {{ network.down || '0 B/s' }}</strong>
              </li>
              <li>
                <span>实时上行</span>
                <strong class="is-up">↑ {{ network.up || '0 B/s' }}</strong>
              </li>
              <li>
                <span>累计接收</span>
                <strong>{{ network.total_received || '—' }}</strong>
              </li>
              <li>
                <span>累计发送</span>
                <strong>{{ network.total_sent || '—' }}</strong>
              </li>
            </ul>
          </template>
        </article>

        <article class="panel">
          <header class="panel-head">
            <h2>磁盘空间</h2>
            <span class="panel-aside">空间使用率</span>
          </header>
          <div class="disk-summary">
            <strong>{{ toPercent(disk.usage).toFixed(1) }}%</strong>
            <span>已用 {{ disk.used || '—' }} / 共 {{ disk.total || '—' }}</span>
          </div>
          <div class="progress-track"><i :style="{ width: `${Math.min(100, toPercent(disk.usage))}%` }" /></div>
          <dl class="mini-kv">
            <div><dt>文件系统</dt><dd>{{ disk.fs_type || '—' }}</dd></div>
            <div><dt>磁盘读取</dt><dd>{{ disk.read_per_sec || '0 B/s' }}</dd></div>
            <div><dt>磁盘写入</dt><dd>{{ disk.write_per_sec || '0 B/s' }}</dd></div>
          </dl>
        </article>
      </div>
    </section>

    <!-- 底部实时事件条 -->
    <footer class="screen-eventbar">
      <span class="event-tag"><i class="bi bi-broadcast" /> 实时事件</span>
      <div class="event-track">
        <span v-for="(evt, idx) in events" :key="idx" class="event-item">
          <i class="dot" :style="{ background: evt.color }" />
          {{ evt.text }}
        </span>
      </div>
      <span class="event-time">更新于 {{ lastUpdateText }}</span>
    </footer>

    <!-- 告警阈值弹窗（保留原有设置能力） -->
    <div v-if="alertOpen" class="screen-overlay" @click.self="alertOpen = false">
      <section class="alert-dialog">
        <header class="panel-head">
          <h2>告警阈值</h2>
          <button type="button" class="screen-btn" title="关闭" @click="alertOpen = false">
            <i class="bi bi-x-lg" />
          </button>
        </header>
        <p class="alert-desc">
          超过阈值时给所有管理员发站内信 + 邮件（冷却期内不重复通知）。判定由服务端每分钟采样执行，
          即使没人打开后台也能收到告警。
        </p>
        <div class="alert-form">
          <div class="alert-field">
            <span class="alert-label">开启告警</span>
            <FormSelect v-model="alertForm.enabled" :options="ALERT_ON_OFF_OPTIONS" />
          </div>
          <label class="alert-field">
            <span class="alert-label">CPU 阈值 (%)</span>
            <FormInput v-model.number="alertForm.cpu" class="alert-input" type="number" min="1" max="100" />
          </label>
          <label class="alert-field">
            <span class="alert-label">内存阈值 (%)</span>
            <FormInput v-model.number="alertForm.mem" class="alert-input" type="number" min="1" max="100" />
          </label>
          <label class="alert-field">
            <span class="alert-label">磁盘阈值 (%)</span>
            <FormInput v-model.number="alertForm.disk" class="alert-input" type="number" min="1" max="100" />
          </label>
          <label class="alert-field">
            <span class="alert-label">冷却 (秒)</span>
            <FormInput
              v-model.number="alertForm.cooldown"
              class="alert-input"
              type="number"
              min="60"
              max="86400" />
          </label>
        </div>
        <div class="alert-foot">
          <button type="button" class="btn btn-sm" @click="alertOpen = false">取消</button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="alertSaving" @click="saveAlert">
            <i class="bi bi-check2" /> 保存阈值
          </button>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import FormInput from '@/components/form/FormInput.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import LineChart from '@/components/LineChart.vue'
import RingChart from '@/components/RingChart.vue'
import EmptyState from '@/components/EmptyState.vue'
import { createSocketClient, probeSocket } from '@/utils/socket'
import { fromNow } from '@/utils/time'
import { toast } from '@/utils/toast'
import { getStatsAlert, saveStatsAlert } from '@/api/stats.js'

/**
 * 运行态势大屏（后台 /admin/stats）
 *
 * 数据源是后端 socket 推送（app/transport/socket/controller/status.go）：
 *   - 系统状态（CPU / 内存 / 磁盘 / 网络 / 数据库统计 / 缓存 / 系统信息），仅管理员；
 *   - 连接与断开时广播在线人数与在线列表（所有连接）。
 * 大屏提供「服务器 / 全域运营 / 即时通讯」三个视角，所有指标均由这两类消息计算，
 * 不引入没有数据源的虚构指标。
 */
const MAX_POINTS = 60

const views = [
  {
    key: 'server', short: '服务器', brand: '服务器监控中心',
    title: '服务器运行态势', subtitle: '资源占用 · 网络速度 · 访问情况 · 运行状态',
    heroTitle: '服务器运行总览', heroAside: '整体运行状态'
  },
  {
    key: 'overview', short: '运营', brand: '运营指挥中心',
    title: '全域运营态势', subtitle: '数据驱动决策 · 实时感知平台脉搏',
    heroTitle: '全域内容总览', heroAside: '数据库实时统计'
  },
  {
    key: 'im', short: '即时通讯', brand: 'IM 运营中心',
    title: '即时通讯态势', subtitle: '连接 · 实时通道 · 在线会话',
    heroTitle: '实时通道总览', heroAside: 'WebSocket 链路'
  }
]
const view = ref('server')
const activeView = computed(() => views.find((item) => item.key === view.value) || views[0])

const immersive = ref(false)
const alertOpen = ref(false)
const clock = ref({ time: '00:00:00', date: '' })
let clockTimer = null

function tickClock() {
  const now = new Date()
  clock.value = {
    time: now.toLocaleTimeString('zh-CN', { hour12: false }),
    date: `${now.toLocaleDateString('zh-CN')} ${['周日', '周一', '周二', '周三', '周四', '周五', '周六'][now.getDay()]}`
  }
}

async function toggleImmersive() {
  if (!immersive.value) {
    immersive.value = true
    try {
      await document.documentElement.requestFullscreen?.()
    } catch {
      // 浏览器拒绝全屏时仍保留页面级放映覆盖层
    }
    return
  }
  immersive.value = false
  if (document.fullscreenElement) {
    try {
      await document.exitFullscreen?.()
    } catch {
      // 忽略退出失败
    }
  }
}

function onFullscreenChange() {
  if (!document.fullscreenElement) immersive.value = false
}

const connection = ref('closed') // connecting / open / closed / failed / kicked / disabled
const socketDisabled = ref('')
const status = ref(null)
const lastUpdate = ref(0)
const paused = ref(false)
const online = ref({ count: 0, users: [] })
const history = ref([])

const sampleInterval = ref(3)
let lastPushAt = 0
let client = null
const selfId = ref('')

const ALERT_ON_OFF_OPTIONS = [
  { value: 0, label: '关闭' },
  { value: 1, label: '开启' }
]
const alertForm = ref({ enabled: 0, cpu: 90, mem: 90, disk: 90, cooldown: 1800 })
const alertSaving = ref(false)

// ---------- 状态字段 ----------
const info = computed(() => status.value?.info || {})
const database = computed(() => status.value?.database || {})
const cache = computed(() => status.value?.cache || {})
const resource = computed(() => status.value?.resource || {})
const memory = computed(() => resource.value.memory || {})
const cpu = computed(() => resource.value.cpu || {})
const disk = computed(() => resource.value.disk || {})
const network = computed(() => resource.value.network || {})
const system = computed(() => resource.value.system || {})
const counts = computed(() => database.value.counts || {})

const ready = computed(() => connection.value === 'open' || !!status.value)
const osText = computed(() =>
  [system.value.os, system.value.os_version].filter(Boolean).join(' ') || '—'
)

const connText = computed(
  () =>
    ({
      open: '实时刷新中',
      connecting: '连接中…',
      closed: '已断开',
      failed: '自动重连已停止',
      kicked: '已被管理员断开',
      disabled: '实时连接已关闭'
    })[connection.value] || '已断开'
)
const connIcon = computed(
  () =>
    ({
      open: 'bi-broadcast',
      connecting: 'bi-arrow-repeat',
      closed: 'bi-plug',
      failed: 'bi-exclamation-triangle',
      kicked: 'bi-x-octagon',
      disabled: 'bi-slash-circle'
    })[connection.value] || 'bi-plug'
)

const lastUpdateText = computed(() =>
  lastUpdate.value ? new Date(lastUpdate.value * 1000).toLocaleTimeString('zh-CN', { hour12: false }) : '—'
)

const intervalText = computed(() => {
  const seconds = Math.round(sampleInterval.value * 10) / 10
  if (seconds < 1) return '不到 1 秒'
  return Number.isInteger(seconds) ? `${seconds} 秒` : `${seconds.toFixed(1)} 秒`
})

const windowText = computed(() => {
  const seconds = Math.max(1, Math.round(MAX_POINTS * sampleInterval.value))
  return seconds < 90 ? `${seconds} 秒` : `${Math.round((seconds / 60) * 10) / 10} 分钟`
})

// ---------- 数值解析 ----------
function toPercent(value) {
  const num = parseFloat(String(value ?? '').replace(/[^\d.]/g, ''))
  return Number.isFinite(num) ? num : 0
}

function toKB(value) {
  const match = String(value ?? '')
    .trim()
    .match(/^([\d.]+)\s*([KMGTP]?B)/i)
  if (!match) return 0
  const units = { B: 1 / 1024, KB: 1, MB: 1024, GB: 1024 * 1024, TB: 1024 * 1024 * 1024 }
  return (parseFloat(match[1]) || 0) * (units[match[2].toUpperCase()] || 1)
}

function num(value) {
  const n = Number(value)
  return Number.isFinite(n) ? n.toFixed(2) : '0.00'
}

function splitPercent(value) {
  return { value: toPercent(value).toFixed(1), unit: '%' }
}

// ---------- 告警与评分 ----------
const alertState = computed(() => {
  const on = Number(alertForm.value.enabled) === 1
  return {
    on,
    cpu: on && toPercent(cpu.value.usage) >= Number(alertForm.value.cpu || 0),
    mem: on && toPercent(memory.value.system_usage) >= Number(alertForm.value.mem || 0),
    disk: on && toPercent(disk.value.usage) >= Number(alertForm.value.disk || 0)
  }
})

const healthScore = computed(() => {
  if (!ready.value) return 0
  let score = 100
  score -= Math.max(0, toPercent(cpu.value.usage) - 60) * 0.5
  score -= Math.max(0, toPercent(memory.value.system_usage) - 70) * 0.5
  score -= Math.max(0, toPercent(disk.value.usage) - 80) * 0.8
  if (!database.value.connected) score -= 20
  if (cache.value.enabled && !cache.value.working) score -= 10
  return Math.max(0, Math.min(100, Math.round(score)))
})
const healthColor = computed(() =>
  healthScore.value >= 80 ? 'var(--success)' : healthScore.value >= 50 ? 'var(--warning)' : 'var(--danger)'
)
const healthText = computed(() => {
  if (!ready.value) return '等待数据'
  return healthScore.value >= 80 ? '运行良好' : healthScore.value >= 50 ? '需要关注' : '存在告警'
})

const memoryPercent = computed(() => {
  const total = toKB(memory.value.system_total)
  const used = toKB(memory.value.system_used)
  return total > 0 ? ((used / total) * 100).toFixed(1) : '0.0'
})

// ---------- 大屏指标 ----------
const COLORS = {
  orange: 'var(--primary)',
  orangeBg: 'var(--primary-soft)',
  green: 'var(--success)',
  greenBg: 'rgba(34, 160, 108, 0.12)',
  purple: '#7c6cf0',
  purpleBg: 'rgba(124, 108, 240, 0.12)',
  blue: '#4b8bf4',
  blueBg: 'rgba(75, 139, 244, 0.12)',
  amber: '#f2a43b',
  amberBg: 'rgba(242, 164, 59, 0.14)'
}

const contentTotal = computed(() => {
  const c = counts.value
  return (
    Number(c.users?.total || 0) +
    Number(c.articles?.total || 0) +
    Number(c.moments?.total || 0) +
    Number(c.comments || 0) +
    Number(c.pages || 0) +
    Number(c.links || 0) +
    Number(c.banners || 0) +
    Number(c.placards || 0) +
    Number(c.tags || 0) +
    Number(c.attachments || 0)
  )
})

const serverKpis = computed(() => {
  const cpuPct = splitPercent(cpu.value.usage)
  const memPct = splitPercent(memory.value.system_usage)
  const diskPct = splitPercent(disk.value.usage)
  const load1 = Number(cpu.value.load_1m) || 0
  return [
    {
      label: '处理器使用率', ...cpuPct, alert: alertState.value.cpu,
      hint: `共 ${cpu.value.count || '—'} 核`, icon: 'bi bi-cpu', color: COLORS.orange, bg: COLORS.orangeBg
    },
    {
      label: '内存使用率', ...memPct, alert: alertState.value.mem,
      hint: `已用 ${memory.value.system_used || '—'} / ${memory.value.system_total || '—'}`,
      icon: 'bi bi-memory', color: COLORS.amber, bg: COLORS.amberBg
    },
    {
      label: '磁盘使用率', ...diskPct, alert: alertState.value.disk,
      hint: `${disk.value.used || '—'} / ${disk.value.total || '—'}`,
      icon: 'bi bi-device-hdd', color: COLORS.amber, bg: COLORS.amberBg
    },
    {
      label: '服务器繁忙度', value: load1.toFixed(2), unit: '',
      hint: `近 5 分钟 ${num(cpu.value.load_5m)} · 近 15 分钟 ${num(cpu.value.load_15m)}`,
      icon: 'bi bi-activity', color: COLORS.purple, bg: COLORS.purpleBg
    },
    {
      label: '下载速度', value: network.value.down || '0', unit: network.value.down ? '' : 'B/s',
      hint: `上传 ${network.value.up || '0 B/s'}`,
      icon: 'bi bi-download', color: COLORS.green, bg: COLORS.greenBg
    },
    {
      label: '在线连接', value: String(online.value.count), unit: '次',
      hint: `WebSocket · ${online.value.users.length} 条连接`,
      icon: 'bi bi-people', color: COLORS.orange, bg: COLORS.orangeBg
    }
  ]
})

const overviewKpis = computed(() => [
  {
    label: '用户总量', value: String(counts.value.users?.total ?? 0), unit: '人',
    hint: `近 30 天活跃 ${counts.value.users?.active ?? 0}`,
    icon: 'bi bi-person', color: COLORS.orange, bg: COLORS.orangeBg
  },
  {
    label: '在线人数', value: String(online.value.count), unit: '人',
    hint: '当前实时在线用户', icon: 'bi bi-people', color: COLORS.green, bg: COLORS.greenBg
  },
  {
    label: '内容总量', value: String(contentTotal.value), unit: '条',
    hint: `文章 ${counts.value.articles?.total ?? 0} · 动态 ${counts.value.moments?.total ?? 0}`,
    icon: 'bi bi-file-earmark-text', color: COLORS.purple, bg: COLORS.purpleBg
  },
  {
    label: '帖子总量', value: String((counts.value.articles?.total ?? 0) + (counts.value.moments?.total ?? 0)), unit: '条',
    hint: `已发布 ${(counts.value.articles?.published ?? 0) + (counts.value.moments?.published ?? 0)}`,
    icon: 'bi bi-card-text', color: COLORS.blue, bg: COLORS.blueBg
  },
  {
    label: '互动评论', value: String(counts.value.comments ?? 0), unit: '条',
    hint: `话题 ${counts.value.tags ?? 0} · 友链 ${counts.value.links ?? 0}`,
    icon: 'bi bi-chat-dots', color: COLORS.amber, bg: COLORS.amberBg
  },
  {
    label: '附件总量', value: String(counts.value.attachments ?? 0), unit: '个',
    hint: `数据库延迟 ${database.value.latency || '—'}`,
    icon: 'bi bi-paperclip', color: COLORS.orange, bg: COLORS.orangeBg
  }
])

const imKpis = computed(() => [
  {
    label: '实时在线', value: String(online.value.count), unit: '人',
    hint: `设备连接 ${online.value.users.length} 条`,
    icon: 'bi bi-people', color: COLORS.green, bg: COLORS.greenBg
  },
  {
    label: '活跃连接', value: String(online.value.users.length), unit: '条',
    hint: '单窗口实时通道',
    icon: 'bi bi-broadcast', color: COLORS.orange, bg: COLORS.orangeBg
  },
  {
    label: '采样窗口', value: String(history.value.length), unit: '点',
    hint: `实测间隔 ${intervalText.value}`,
    icon: 'bi bi-graph-up', color: COLORS.purple, bg: COLORS.purpleBg
  },
  {
    label: '数据库延迟', value: database.value.latency || '—', unit: '',
    hint: database.value.connected ? '连接正常' : database.value.error || '连接异常',
    icon: 'bi bi-database-check', color: COLORS.blue, bg: COLORS.blueBg
  },
  {
    label: '缓存读写', value: cache.value.working ? '正常' : '异常', unit: '',
    hint: `${cache.value.type || '—'} · ${cache.value.enabled ? '已开启' : '未开启'}`,
    icon: 'bi bi-hdd-stack', color: COLORS.amber, bg: COLORS.amberBg
  },
  {
    label: '后台程序', value: String(resource.value.goroutines ?? 0), unit: '协程',
    hint: `进程内存 ${memory.value.alloc || '—'}`,
    icon: 'bi bi-cpu', color: COLORS.orange, bg: COLORS.orangeBg
  }
])

const activeKpis = computed(() =>
  view.value === 'overview' ? overviewKpis.value : view.value === 'im' ? imKpis.value : serverKpis.value
)

const resourceRings = computed(() => [
  { label: '处理器', value: toPercent(cpu.value.usage), color: COLORS.orange, caption: `${cpu.value.count || '—'} 核` },
  { label: '内存', value: toPercent(memory.value.system_usage), color: COLORS.amber, caption: `${memory.value.system_used || '—'} / ${memory.value.system_total || '—'}` },
  { label: '磁盘', value: toPercent(disk.value.usage), color: COLORS.orange, caption: `${disk.value.used || '—'} / ${disk.value.total || '—'}` }
])

const userSegments = computed(() => [
  { label: '正常', value: Number(counts.value.users?.normal ?? 0), color: COLORS.orange },
  { label: '冻结', value: Number(counts.value.users?.frozen ?? 0), color: '#4b5563' }
])

const connectionSegments = computed(() => [
  { label: '去重用户', value: Math.max(1, online.value.count), color: COLORS.green },
  { label: '额外连接', value: Math.max(0, online.value.users.length - online.value.count), color: COLORS.orange }
])

const historySeries = (key) => history.value.map((item) => item[key])

const resourceLines = computed(() => [
  { name: '处理器', color: COLORS.orange, values: historySeries('cpu') },
  { name: '内存', color: COLORS.green, values: historySeries('mem') },
  { name: '磁盘', color: COLORS.amber, values: historySeries('disk') }
])
const netLines = computed(() => [
  { name: '下行', color: COLORS.orange, values: historySeries('down') },
  { name: '上行', color: COLORS.green, values: historySeries('up') }
])
const activeTrendLines = computed(() => (view.value === 'im' ? netLines.value : resourceLines.value))
const activeTrendMax = computed(() => (view.value === 'im' ? 0 : 100))

const heroFields = computed(() => {
  if (view.value === 'overview') {
    return [
      { label: '用户总量', value: `${counts.value.users?.total ?? 0} 人` },
      { label: '文章总量', value: `${counts.value.articles?.total ?? 0} 篇` },
      { label: '动态总量', value: `${counts.value.moments?.total ?? 0} 条` },
      { label: '评论 / 附件', value: `${counts.value.comments ?? 0} / ${counts.value.attachments ?? 0}` },
      { label: '数据库', value: database.value.connected ? (database.value.latency || '正常') : '异常' },
      { label: '缓存状态', value: cache.value.working ? '读写正常' : '异常' }
    ]
  }
  if (view.value === 'im') {
    return [
      { label: '通道状态', value: connText.value },
      { label: '在线用户', value: `${online.value.count} 人` },
      { label: '实时连接', value: `${online.value.users.length} 条` },
      { label: '采样点数', value: `${history.value.length} / ${MAX_POINTS}` },
      { label: '采样间隔', value: intervalText.value },
      { label: '服务器时间', value: info.value.current_time || '—' }
    ]
  }
  return [
    { label: '操作系统', value: osText.value },
    { label: '硬件架构', value: info.value.arch || '—' },
    { label: '运行平台', value: info.value.os || '—' },
    { label: 'Go 版本', value: info.value.go_version || '—' },
    { label: '程序 / 协程', value: `${info.value.app_name || 'INIS'} / ${resource.value.goroutines ?? 0}` },
    { label: '系统内核', value: system.value.kernel || '—' },
    { label: '启动时间', value: system.value.boot_time || '—' },
    { label: '服务器时间', value: info.value.current_time || '—' }
  ]
})

const contentBars = computed(() => {
  const c = counts.value
  const list = [
    { label: '用户', value: Number(c.users?.total || 0) },
    { label: '文章', value: Number(c.articles?.total || 0) },
    { label: '动态', value: Number(c.moments?.total || 0) },
    { label: '评论', value: Number(c.comments || 0) },
    { label: '附件', value: Number(c.attachments || 0) },
    { label: '话题', value: Number(c.tags || 0) },
    { label: '页面', value: Number(c.pages || 0) },
    { label: '友链', value: Number(c.links || 0) }
  ].sort((a, b) => b.value - a.value).slice(0, 6)
  const max = Math.max(1, ...list.map((item) => item.value))
  return list.map((item) => ({ ...item, percent: Math.max(4, Math.round((item.value / max) * 100)) }))
})

const events = computed(() => {
  const list = []
  if (alertState.value.cpu || alertState.value.mem || alertState.value.disk) {
    list.push({ text: '资源使用率已超过告警阈值', color: COLORS.orange })
  }
  if (database.value.connected) {
    list.push({ text: `数据库连通正常 · 延迟 ${database.value.latency || '—'}`, color: COLORS.green })
  } else if (ready.value) {
    list.push({ text: `数据库异常 ${database.value.error || ''}`, color: 'var(--danger)' })
  }
  if (cache.value.enabled) {
    list.push({ text: `缓存 ${cache.value.type || ''} ${cache.value.working ? '读写正常' : '读写异常'}`, color: cache.value.working ? COLORS.green : COLORS.orange })
  }
  list.push({ text: `在线 ${online.value.count} 人 · ${online.value.users.length} 条实时连接`, color: COLORS.blue })
  online.value.users.slice(0, 3).forEach((item) => {
    list.push({ text: `${item.name || '访客'} 已连接 · ${activeText(item.last_active)}`, color: COLORS.purple })
  })
  if (!list.length) list.push({ text: '等待实时数据推送…', color: COLORS.orange })
  return list
})

function activeText(timestamp) {
  const value = Number(timestamp) || 0
  return value ? fromNow(value) : '—'
}

// ---------- socket 消息 ----------
function onMessage(payload) {
  if (payload.type === 'connect') {
    if (payload.id) selfId.value = String(payload.id)
    return
  }

  if (payload.type !== 'status') return
  const content = payload.content
  if (!content || typeof content !== 'object') return

  if ('online_count' in content || Array.isArray(content.online_users)) {
    const uniqueCount = Number(content.online_user_count)
    online.value = {
      count: Number.isFinite(uniqueCount) ? uniqueCount : Number(content.online_count) || 0,
      users: Array.isArray(content.online_users) ? content.online_users : []
    }
    return
  }

  if (!('resource' in content) && !('database' in content)) return

  lastUpdate.value = Number(content.timestamp) || Math.floor(Date.now() / 1000)
  status.value = content

  if (lastPushAt && lastUpdate.value > lastPushAt) {
    const gap = lastUpdate.value - lastPushAt
    if (gap >= 1 && gap <= 300) sampleInterval.value = sampleInterval.value * 0.7 + gap * 0.3
  }
  lastPushAt = lastUpdate.value

  if (paused.value) return
  history.value = [
    ...history.value,
    {
      cpu: toPercent(content.resource?.cpu?.usage),
      mem: toPercent(content.resource?.memory?.system_usage),
      disk: toPercent(content.resource?.disk?.usage),
      up: toKB(content.resource?.network?.up),
      down: toKB(content.resource?.network?.down)
    }
  ].slice(-MAX_POINTS)
}

// ---------- 告警阈值 ----------
async function loadAlert() {
  try {
    const res = await getStatsAlert()
    const data = res?.data || {}
    alertForm.value = {
      enabled: Number(data.enabled) === 1 ? 1 : 0,
      cpu: Number(data.cpu) || 90,
      mem: Number(data.mem) || 90,
      disk: Number(data.disk) || 90,
      cooldown: Number(data.cooldown) || 1800
    }
  } catch {
    // 读取失败保留默认值
  }
}

async function saveAlert() {
  alertSaving.value = true
  try {
    const res = await saveStatsAlert({ ...alertForm.value })
    const data = res?.data
    if (data && typeof data === 'object') {
      alertForm.value = {
        enabled: Number(data.enabled) === 1 ? 1 : 0,
        cpu: Number(data.cpu) || alertForm.value.cpu,
        mem: Number(data.mem) || alertForm.value.mem,
        disk: Number(data.disk) || alertForm.value.disk,
        cooldown: Number(data.cooldown) || alertForm.value.cooldown
      }
    }
    toast.success('告警阈值已保存')
    alertOpen.value = false
  } catch {
    // request 拦截器已弹出错误提示
  } finally {
    alertSaving.value = false
  }
}

function kickUser(item) {
  if (!item?.id) return
  if (!window.confirm(`确定断开「${item.name || '访客'}」的当前连接吗？`)) return
  const ok = client?.send({ type: 'kick', to: item.id })
  if (ok) toast.success('已发送断开指令')
  else toast.error('发送失败：实时通道未连接')
}

function reconnect() {
  if (socketDisabled.value) return
  client?.reconnect()
}

onMounted(async () => {
  tickClock()
  clockTimer = setInterval(tickClock, 1000)
  document.addEventListener('fullscreenchange', onFullscreenChange)
  loadAlert()

  const probe = await probeSocket()
  if (!probe.available) {
    socketDisabled.value = probe.message || '站点已关闭实时连接'
    connection.value = 'disabled'
    return
  }

  client = createSocketClient({
    onMessage,
    onState: (state) => {
      connection.value = state
    },
    onKicked: (payload) => {
      toast.warning(payload?.content || '您已被管理员断开连接')
    }
  })
  client.connect()
})

onUnmounted(() => {
  if (clockTimer) clearInterval(clockTimer)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  client?.close()
  client = null
})
</script>

<style scoped>
/* 数据大屏：独立于后台常规卡片排版，浅灰蓝底 + 圆角白卡 + 橙红强调色，
   颜色全部走主题 token，跟随自定义配色与深色模式。 */
.screen-shell {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-height: calc(100vh - 110px);
  padding: 14px;
  border-radius: var(--radius-lg);
  background: linear-gradient(180deg, var(--bg-muted), var(--bg));
}
.screen-shell.is-immersive {
  position: fixed;
  inset: 0;
  z-index: 999;
  min-height: 100vh;
  overflow: auto;
  border-radius: 0;
  background: linear-gradient(180deg, var(--bg-muted), var(--bg));
}

/* 顶栏 */
.screen-topbar {
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: center;
  gap: 16px;
  padding: 4px 8px 8px;
}
.screen-brand {
  display: flex;
  align-items: center;
  gap: 9px;
}
.brand-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  background: var(--primary-soft);
  color: var(--primary);
}
.brand-mark .bi { font-size: 16px; }
.brand-name {
  font-size: 19px;
  font-weight: 800;
  letter-spacing: 0.08em;
  font-style: italic;
  color: var(--text);
}
.brand-tag {
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  color: var(--primary);
  background: var(--primary-soft);
}
.screen-heading { text-align: center; }
.screen-heading h1 {
  margin: 0;
  font-size: 25px;
  font-weight: 800;
  letter-spacing: 0.04em;
  color: var(--text);
}
.screen-heading p {
  margin: 3px 0 0;
  font-size: 12px;
  color: var(--text-muted);
}
.screen-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  flex-wrap: wrap;
}
.view-tabs {
  display: inline-flex;
  gap: 2px;
  padding: 3px;
  border-radius: 999px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
}
.view-tab {
  border: 0;
  background: transparent;
  color: var(--text-muted);
  font-size: 11px;
  font-weight: 600;
  padding: 4px 10px;
  border-radius: 999px;
  cursor: pointer;
}
.view-tab.is-active {
  background: var(--primary-soft);
  color: var(--primary);
}
.screen-live {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  color: var(--text-muted);
}
.screen-live .bi { font-size: 7px; }
.screen-live.is-open { color: var(--success); }
.screen-live.is-disabled,
.screen-live.is-connecting { color: var(--warning); }
.screen-live.is-closed,
.screen-live.is-failed,
.screen-live.is-kicked { color: var(--danger); }
.screen-clock {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  line-height: 1.25;
}
.screen-clock strong { font-size: 15px; color: var(--text); }
.screen-clock span { font-size: 10px; color: var(--text-muted); }
.screen-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--border-soft);
  border-radius: 8px;
  background: var(--bg-card);
  color: var(--text-soft);
  font-size: 11px;
  cursor: pointer;
}
.screen-btn:hover { border-color: var(--primary); color: var(--primary); }
.screen-btn-exit { background: var(--primary-soft); border-color: transparent; color: var(--primary); }

/* 离线提示 */
.screen-offline {
  display: flex;
  gap: 10px;
  padding: 12px 14px;
  border: 1px dashed var(--border-soft);
  border-radius: var(--radius);
  background: var(--bg-card);
  font-size: 12px;
  color: var(--text-muted);
}
.screen-offline .bi { font-size: 20px; color: var(--warning); }
.screen-offline strong { display: block; color: var(--text); margin-bottom: 4px; }
.offline-desc { margin: 0; line-height: 1.6; }
.offline-desc code {
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--bg-muted);
  font-size: 11px;
}

/* 顶部 KPI */
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 12px;
}
.kpi-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 14px 15px 12px;
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  box-shadow: var(--shadow-sm);
}
.kpi-card.is-alert { outline: 1px solid var(--danger); }
.kpi-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; }
.kpi-label { font-size: 12px; color: var(--text-muted); }
.kpi-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 8px;
  font-size: 13px;
}
.kpi-value {
  font-size: 27px;
  font-weight: 800;
  line-height: 1.15;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.kpi-value small { margin-left: 3px; font-size: 12px; font-weight: 500; color: var(--text-muted); }
.kpi-foot { display: flex; align-items: flex-end; justify-content: space-between; gap: 6px; }
.kpi-hint {
  font-size: 11px;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.kpi-seq { font-size: 11px; color: var(--text-light, var(--text-muted)); }

/* 三栏主区 */
.screen-main {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr) minmax(0, 1fr);
  gap: 12px;
  align-items: start;
}
.screen-col { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
.panel {
  padding: 14px 16px;
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  box-shadow: var(--shadow-sm);
  min-width: 0;
}
.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
}
.panel-head h2 { margin: 0; font-size: 14px; font-weight: 700; color: var(--text); }
.panel-aside { font-size: 11px; color: var(--text-muted); }

/* 圆环 */
.ring-row {
  display: flex;
  align-items: center;
  justify-content: space-around;
  gap: 10px;
  flex-wrap: wrap;
}
.ring-cell { display: flex; flex-direction: column; align-items: center; gap: 6px; }
.ring-caption { font-size: 11px; color: var(--text-muted); text-align: center; }
.legend-list { list-style: none; margin: 0; padding: 0 0 0 6px; display: grid; gap: 9px; }
.legend-list li { display: flex; align-items: center; gap: 7px; font-size: 12px; color: var(--text-soft); }
.legend-list strong { margin-left: auto; color: var(--text); }
.dot { width: 7px; height: 7px; border-radius: 50%; flex: none; }

/* 键值列表 */
.mini-kv { display: grid; gap: 7px; margin: 12px 0 0; }
.mini-kv > div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 10px;
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
  font-size: 11px;
}
.mini-kv dt { color: var(--text-muted); }
.mini-kv dd { margin: 0; font-weight: 600; color: var(--text); text-align: right; }
.mini-kv dd.is-ok { color: var(--success); }
.mini-kv dd.is-bad { color: var(--danger); }
.mini-kv dd.is-muted { color: var(--text-muted); }

/* 折线图 */
.chart-legend { display: flex; gap: 14px; font-size: 11px; color: var(--text-muted); }
.chart-legend span { display: inline-flex; align-items: center; gap: 5px; }
.chart-legend i { width: 12px; height: 2px; border-radius: 2px; }
.chart-wrap { margin-top: 6px; }
.chart-axis {
  display: flex;
  justify-content: space-between;
  margin-top: 4px;
  font-size: 10px;
  color: var(--text-light, var(--text-muted));
}

/* 中央总览 */
.hero-body { display: flex; align-items: center; gap: 26px; padding: 4px 0 6px; }
.hero-score { display: flex; flex-direction: column; align-items: center; gap: 10px; flex: none; }
.health-tag {
  padding: 3px 12px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  color: var(--success);
  background: var(--bg-muted);
}
.health-tag.is-warn { color: var(--warning); }
.hero-grid { flex: 1; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 9px; min-width: 0; }
.hero-field {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 9px 12px;
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
  min-width: 0;
}
.hero-field span { font-size: 11px; color: var(--text-muted); }
.hero-field strong {
  font-size: 13px;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 柱状图 + 排行 */
.growth-body { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.15fr); gap: 18px; align-items: end; }
.bar-chart { display: flex; align-items: flex-end; justify-content: space-around; gap: 8px; height: 210px; padding-top: 18px; }
.bar-col { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 6px; min-width: 0; }
.bar-num { font-size: 11px; font-weight: 700; color: var(--text-soft); }
.bar-track {
  width: 100%;
  max-width: 36px;
  height: 155px;
  display: flex;
  align-items: flex-end;
  border-radius: 6px;
  background: var(--bg-muted);
  overflow: hidden;
}
.bar-fill {
  width: 100%;
  border-radius: 6px 6px 0 0;
  background: linear-gradient(180deg, var(--primary), var(--primary-soft));
}
.bar-label { font-size: 10px; color: var(--text-muted); white-space: nowrap; }
.rank-box { padding: 10px 12px; border-radius: var(--radius); background: var(--bg-muted); }
.rank-box > header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 9px; font-size: 12px; }
.rank-box > header span { font-size: 11px; color: var(--text-muted); }
.rank-row { display: flex; align-items: center; gap: 7px; padding: 6px 0; font-size: 11px; }
.rank-idx { color: var(--text-muted); font-weight: 700; }
.rank-idx.is-top { color: var(--primary); }
.rank-name { width: 42px; color: var(--text-soft); white-space: nowrap; }
.rank-bar { flex: 1; height: 4px; border-radius: 999px; background: var(--border-soft); overflow: hidden; }
.rank-bar i { display: block; height: 100%; border-radius: 999px; background: var(--primary); }
.rank-val { width: 32px; text-align: right; color: var(--text); }

/* 右侧小组件 */
.mini-stats { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
.mini-stats > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 9px 11px;
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
}
.mini-stats span { font-size: 11px; color: var(--text-muted); }
.mini-stats strong { font-size: 15px; color: var(--text); }
.core-strip { margin-top: 12px; }
.core-title { font-size: 11px; color: var(--text-muted); }
.core-bars { display: flex; gap: 5px; margin-top: 8px; height: 8px; }
.core-bars i { flex: 1; border-radius: 999px; background: var(--primary-soft); }
.flow-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 9px; }
.flow-list li { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 11px; color: var(--text-muted); }
.flow-list strong { color: var(--text); }
.flow-list strong.is-down { color: var(--primary); }
.flow-list strong.is-up { color: var(--success); }
.disk-summary { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; margin-bottom: 8px; }
.disk-summary strong { font-size: 20px; color: var(--text); }
.disk-summary span { font-size: 11px; color: var(--text-muted); }
.progress-track { height: 6px; border-radius: 999px; background: var(--bg-muted); overflow: hidden; }
.progress-track i { display: block; height: 100%; border-radius: 999px; background: linear-gradient(90deg, var(--primary), var(--primary-soft)); }

/* 在线连接 */
.online-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.online-list li { display: flex; align-items: center; gap: 8px; font-size: 11px; color: var(--text-soft); }
.online-list.is-compact li { flex-wrap: wrap; }
.online-name { display: inline-flex; align-items: center; gap: 5px; font-weight: 600; color: var(--text); }
.online-name .bi { color: var(--primary); }
.online-ip, .online-time { color: var(--text-muted); }
.online-self { padding: 2px 7px; border-radius: 999px; font-size: 10px; color: var(--success); background: var(--bg-muted); }
.online-kick {
  margin-left: auto;
  border: 0;
  background: transparent;
  color: var(--danger);
  font-size: 11px;
  cursor: pointer;
}

/* 底部事件条 */
.screen-eventbar {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 9px 14px;
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  box-shadow: var(--shadow-sm);
  font-size: 11px;
  overflow: hidden;
}
.event-tag { display: inline-flex; align-items: center; gap: 5px; flex: none; font-weight: 700; color: var(--primary); }
.event-track { display: flex; align-items: center; gap: 20px; flex: 1; white-space: nowrap; overflow: hidden; }
.event-item { display: inline-flex; align-items: center; gap: 6px; color: var(--text-soft); }
.event-time { flex: none; color: var(--text-muted); }

/* 告警弹窗 */
.screen-overlay {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background: rgba(20, 20, 20, 0.42);
}
.alert-dialog {
  width: min(560px, 100%);
  padding: 18px 20px;
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  box-shadow: var(--shadow-md);
}
.alert-desc { margin: 0 0 14px; font-size: 12px; line-height: 1.6; color: var(--text-muted); }
.alert-form { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.alert-field { display: flex; flex-direction: column; gap: 6px; }
.alert-label { font-size: 12px; color: var(--text-soft); }
.alert-foot { display: flex; justify-content: flex-end; gap: 8px; margin-top: 16px; }

@media (max-width: 1400px) {
  .kpi-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .screen-main { grid-template-columns: minmax(0, 1fr) minmax(0, 1.6fr); }
  .screen-col:last-child { grid-column: 1 / -1; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 900px) {
  .screen-topbar { grid-template-columns: 1fr; text-align: center; }
  .screen-heading { order: -1; }
  .screen-actions { justify-content: center; }
  .kpi-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .screen-main { grid-template-columns: 1fr; }
  .screen-col:last-child { grid-column: auto; display: flex; }
  .hero-body { flex-direction: column; }
  .growth-body { grid-template-columns: 1fr; }
}
</style>
