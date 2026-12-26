<template>
  <div class="audit-consistency-admin">
    <!-- 驱动概览 -->
    <section class="card card-pad">
      <header class="panel-head">
        <div>
          <h2 class="block-title">多实例一致性审计</h2>
          <p class="block-desc">
            检查 session / 验证码 / 限流 / 在线状态等状态在缓存与进程内存间的分布，只读，不改动任何状态
          </p>
        </div>
        <div class="head-actions">
          <button class="btn btn-sm" :disabled="loading" @click="load()">
            <i class="bi bi-arrow-clockwise" /> 刷新
          </button>
        </div>
      </header>

      <div class="driver-panel" :aria-busy="loading">
        <div class="driver-main">
          <span class="driver-icon"><i class="bi bi-diagram-3" /></span>
          <div>
            <div class="driver-title">
              缓存驱动
              <code class="driver-value">{{ snapshot.driver || '—' }}</code>
            </div>
            <div class="driver-desc">
              {{ snapshot.distributed ? 'Redis 驱动，关键状态可跨实例共享' : 'file / ram 驱动，多实例下各自为政' }}
              <span v-if="snapshot.cache_open !== undefined" class="open-flag">
                · 缓存{{ snapshot.cache_open ? '已开启' : '未开启' }}
              </span>
            </div>
          </div>
        </div>
        <span class="driver-chip" :class="snapshot.distributed ? 'is-yes' : 'is-no'">
          <i class="bi" :class="snapshot.distributed ? 'bi-check2-circle' : 'bi-exclamation-circle'" />
          {{ snapshot.distributed ? '具备跨实例能力' : '仅单实例有效' }}
        </span>
      </div>

      <p v-if="snapshot.note" class="note-line"><i class="bi bi-info-circle" /> {{ snapshot.note }}</p>

      <div class="stat-grid">
        <div class="stat-card">
          <span class="stat-value">{{ summary.total }}</span>
          <span class="stat-label">状态类型总数</span>
        </div>
        <div class="stat-card is-shared">
          <span class="stat-value">{{ summary.shared }}</span>
          <span class="stat-label">可跨实例共享</span>
        </div>
        <div class="stat-card is-local">
          <span class="stat-value">{{ summary.local }}</span>
          <span class="stat-label">仅进程内存</span>
        </div>
      </div>
    </section>

    <!-- 分布矩阵 -->
    <div class="card card-pad">
      <header class="list-head">
        <div>
          <h2 class="block-title">状态分布矩阵</h2>
          <p class="block-desc">「是否跨实例」以当前驱动为准；进程内存项与驱动无关</p>
        </div>
      </header>

      <div v-if="loading" class="is-loading"><span class="spinner" /> 加载中...</div>
      <EmptyState v-else-if="!list.length" icon="bi bi-shield-exclamation" :text="'暂无一致性快照数据'" />

      <template v-else>
        <div class="matrix-wrap">
          <table class="matrix-table">
            <thead>
              <tr>
                <th class="col-name">状态</th>
                <th class="col-prefix">key 前缀 / 位置</th>
                <th class="col-dist">是否跨实例</th>
                <th class="col-layer">存储层</th>
                <th class="col-note">说明</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in list" :key="item.name">
                <td class="col-name">{{ item.name }}</td>
                <td class="col-prefix"><code>{{ item.key_prefix }}</code></td>
                <td class="col-dist">
                  <span class="dist-chip" :class="item.distributed ? 'is-yes' : 'is-no'">
                    {{ item.distributed ? '是' : '否' }}
                  </span>
                </td>
                <td class="col-layer">
                  <span class="layer-chip" :class="item.layer === 'memory' ? 'is-memory' : 'is-cache'">
                    {{ item.layer === 'memory' ? '进程内存' : '缓存' }}
                  </span>
                </td>
                <td class="col-note">{{ item.note }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import EmptyState from '@/components/EmptyState.vue'
import { consistencySnapshot } from '@/api/audit-consistency.js'

const loading = ref(false)
const snapshot = reactive({ driver: '', distributed: false, cache_open: undefined, note: '', summary: null })
const list = ref([])

const summary = computed(() => ({
  total: Number(snapshot.summary?.total) || 0,
  shared: Number(snapshot.summary?.shared) || 0,
  local: Number(snapshot.summary?.local) || 0
}))

async function load() {
  loading.value = true
  try {
    const res = await consistencySnapshot()
    const payload = res.data || {}
    snapshot.driver = payload.driver || ''
    snapshot.distributed = !!payload.distributed
    snapshot.cache_open = payload.cache_open
    snapshot.note = payload.note || ''
    snapshot.summary = payload.summary || null
    list.value = Array.isArray(payload.items) ? payload.items : []
  } catch {
    list.value = []
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  load()
})
</script>

<style scoped>
.audit-consistency-admin {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.panel-head,
.list-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}
.block-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}
.block-desc {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--text-muted);
}
.head-actions {
  display: flex;
  gap: 8px;
}
.driver-panel {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  padding: 14px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
}
.driver-main {
  display: flex;
  align-items: center;
  gap: 12px;
}
.driver-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  font-size: 18px;
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  color: var(--primary);
}
.driver-title {
  font-size: 13px;
  font-weight: 600;
}
.driver-value {
  margin-left: 6px;
  padding: 2px 8px;
  font-size: 12px;
  color: var(--primary-deep);
  background: var(--bg-card);
  border-radius: calc(var(--radius-xs) / 2);
}
.driver-desc {
  margin-top: 4px;
  font-size: 12px;
  color: var(--text-muted);
}
.open-flag {
  color: var(--text-soft);
}
.driver-chip,
.dist-chip,
.layer-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 10px;
  font-size: 11px;
  border-radius: 999px;
  white-space: nowrap;
}
.driver-chip.is-yes,
.dist-chip.is-yes {
  color: var(--success, #6c9a4d);
  background: color-mix(in srgb, var(--success) 14%, transparent);
}
.driver-chip.is-no,
.dist-chip.is-no {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 12%, transparent);
}
.layer-chip.is-cache {
  color: var(--primary);
  background: color-mix(in srgb, var(--primary) 12%, transparent);
}
.layer-chip.is-memory {
  color: var(--warning, #b8860b);
  background: color-mix(in srgb, var(--warning) 12%, transparent);
}
.note-line {
  margin: 12px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-soft);
}
.stat-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
  gap: 10px;
  margin-top: 14px;
}
.stat-card {
  display: flex;
  flex-direction: column;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-card);
}
.stat-card.is-shared .stat-value { color: var(--success, #6c9a4d); }
.stat-card.is-local .stat-value { color: var(--warning, #b8860b); }
.stat-value {
  font-size: 20px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}
.stat-label {
  font-size: 11px;
  color: var(--text-muted);
}
.is-loading {
  padding: 40px;
  text-align: center;
  color: var(--text-muted);
}
.matrix-wrap {
  overflow-x: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
}
.matrix-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.matrix-table th {
  padding: 8px 10px;
  font-size: 12px;
  font-weight: 600;
  text-align: left;
  color: var(--text-muted);
  background: var(--bg-muted);
  border-bottom: 1px solid var(--border);
}
.matrix-table td {
  padding: 9px 10px;
  border-bottom: 1px dashed var(--border-soft);
  color: var(--text-soft);
  vertical-align: top;
}
.matrix-table tr:last-child td {
  border-bottom: none;
}
.matrix-table tbody tr:hover td {
  background: var(--bg-muted);
}
.col-name { width: 15%; }
.col-prefix { width: 22%; }
.col-dist { width: 100px; }
.col-layer { width: 90px; }
.col-note { width: 40%; }
.matrix-table code {
  padding: 2px 6px;
  font-size: 11px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  color: var(--text);
  background: var(--bg-muted);
  border-radius: calc(var(--radius-xs) / 2);
  word-break: break-all;
}
@media (max-width: 900px) {
  .col-note { width: auto; }
}
</style>
