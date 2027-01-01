<script setup>
/**
 * MCP 调用日志（后台「查看日志 → MCP 调用日志」）
 *
 * 数据来源：app/transport/api/controller/mcp-log.go（结构化落库，见 app/model/mcp_call_log.go）。
 * 按工具 / 状态 / 账号 / 关键字筛选，展开行可查看完整参数与错误信息。
 */
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import FormInput from '@/components/form/FormInput.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import EmptyState from '@/components/EmptyState.vue'
import Pagination from '@/components/Pagination.vue'
import { clearMcpLogs, getMcpLogStats, listMcpLogs, removeMcpLogs } from '@/api/mcp-log.js'
import { PAGE_SIZE_DEFAULT, PAGE_SIZE_OPTIONS } from '@/utils/page-size.js'
import { formatDateTime } from '@/utils/time.js'
import { toast } from '@/utils/toast'

const TOOL_LABELS = {
  content_search: '全站搜索',
  article_list: '文章列表',
  article_get: '文章详情',
  moment_list: '动态列表',
  moment_get: '动态详情',
  comment_list: '评论列表',
  comment_get: '评论详情',
  page_list: '页面列表',
  page_get: '页面详情',
  article_save: '保存文章',
  article_remove: '删除文章',
  article_audit: '审核文章',
  moment_save: '保存动态',
  moment_remove: '删除动态',
  comment_save: '保存评论',
  comment_remove: '删除评论',
  page_save: '保存页面',
  page_remove: '删除页面'
}

const STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'success', label: '成功' },
  { value: 'failed', label: '失败' }
]

const tool = ref('')
const status = ref('')
const uid = ref('')
const keyword = ref('')
const page = ref(1)
const limit = ref(PAGE_SIZE_DEFAULT)

const loading = ref(false)
const expanded = ref(-1)
const confirmClear = ref(false)
const clearing = ref(false)

const list = shallowRef([])
const total = ref(0)
const stats = shallowRef({ total: 0, success: 0, failed: 0, avg_cost_ms: 0, tools: [] })

const toolOptions = computed(() => {
  const items = Array.isArray(stats.value.tools) ? stats.value.tools : []
  const options = [{ value: '', label: '全部工具' }]
  const seen = new Set()
  for (const item of items) {
    const name = String(item?.tool || '')
    if (!name || seen.has(name)) continue
    seen.add(name)
    options.push({ value: name, label: `${toolLabel(name)}（${item.count || 0}）` })
  }
  if (tool.value && !seen.has(tool.value)) {
    options.push({ value: tool.value, label: toolLabel(tool.value) })
  }
  return options
})

const statCards = computed(() => [
  { key: 'total', label: '总调用', value: Number(stats.value.total) || 0, icon: 'bi bi-activity', tone: 'primary', clickable: false },
  { key: 'success', label: '成功', value: Number(stats.value.success) || 0, icon: 'bi bi-check-circle', tone: 'success', clickable: true },
  { key: 'failed', label: '失败', value: Number(stats.value.failed) || 0, icon: 'bi bi-x-octagon', tone: 'danger', clickable: true },
  { key: 'avg', label: '平均耗时', value: `${Math.round(Number(stats.value.avg_cost_ms) || 0)} ms`, icon: 'bi bi-stopwatch', tone: 'plain', clickable: false }
])

function toolLabel(name) {
  if (TOOL_LABELS[name]) return TOOL_LABELS[name]
  if (name === 'site_api_catalog') return '站点 API 目录'
  if (name && name.endsWith('_api')) return `${name.slice(0, -4)} API`
  return name || '—'
}

function isSuccess(code) {
  const value = Number(code) || 0
  return value >= 200 && value < 300
}

function prettyArgs(raw) {
  if (!raw) return '—'
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return String(raw)
  }
}

function shortArgs(raw) {
  if (!raw) return '—'
  const text = String(raw)
  return text.length > 72 ? `${text.slice(0, 72)}…` : text
}

async function loadStats() {
  try {
    const res = await getMcpLogStats()
    stats.value = res?.data || { total: 0, success: 0, failed: 0, avg_cost_ms: 0, tools: [] }
  } catch {
    stats.value = { total: 0, success: 0, failed: 0, avg_cost_ms: 0, tools: [] }
  }
}

let loadSeq = 0
async function load() {
  const seq = ++loadSeq
  loading.value = true
  expanded.value = -1
  try {
    const params = {
      page: page.value,
      limit: limit.value,
      tool: tool.value,
      status: status.value,
      uid: uid.value ? Number(uid.value) : undefined,
      keyword: keyword.value.trim()
    }
    const res = await listMcpLogs(params)
    if (seq !== loadSeq) return
    const payload = res?.data || {}
    list.value = Array.isArray(payload.list) ? payload.list : []
    total.value = Number(payload.total) || 0
  } catch (e) {
    if (seq !== loadSeq) return
    toast.error(e?.msg || '读取 MCP 调用日志失败')
    list.value = []
    total.value = 0
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

async function refreshAll() {
  await Promise.all([loadStats(), load()])
}

function reloadFromFirstPage() {
  if (searchTimer) clearTimeout(searchTimer)
  page.value = 1
  load()
}

function pickStatus(key) {
  if (key !== 'success' && key !== 'failed') return
  status.value = status.value === key ? '' : key
  reloadFromFirstPage()
}

let searchTimer = null
function doSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(reloadFromFirstPage, 350)
}

async function onDelete(item) {
  try {
    await removeMcpLogs([item.id])
    toast.success('已删除该条日志')
    await refreshAll()
  } catch (e) {
    toast.error(e?.msg || '删除失败')
  }
}

async function onClear() {
  clearing.value = true
  try {
    await clearMcpLogs()
    confirmClear.value = false
    toast.success('已清空 MCP 调用日志')
    page.value = 1
    await refreshAll()
  } catch (e) {
    toast.error(e?.msg || '清空失败')
  } finally {
    clearing.value = false
  }
}

onMounted(refreshAll)
onUnmounted(() => {
  if (searchTimer) clearTimeout(searchTimer)
})
</script>

<template>
  <div class="mcp-log-admin">
    <!-- 概览 + 筛选 -->
    <section class="card card-pad">
      <header class="panel-head">
        <div>
          <h2 class="block-title">MCP 调用统计</h2>
          <p class="block-desc">
            记录通过鉴权的 <code>/mcp</code> 工具调用：工具名、调用账号、参数摘要、状态码与耗时（保留 90 天）
          </p>
        </div>
        <div class="head-actions">
          <button class="btn btn-sm" :disabled="loading" @click="refreshAll()">
            <i class="bi bi-arrow-clockwise" /> 刷新
          </button>
          <button
            v-if="Number(stats.total) > 0"
            class="btn btn-sm btn-danger"
            @click="confirmClear = true"
          >
            <i class="bi bi-trash3" /> 清空日志
          </button>
        </div>
      </header>

      <div class="stat-grid">
        <button
          v-for="item in statCards"
          :key="item.key"
          type="button"
          class="stat-card"
          :class="[`is-${item.tone}`, { 'is-link': item.clickable, 'is-active': item.clickable && status === item.key }]"
          @click="pickStatus(item.key)"
        >
          <span class="stat-icon"><i :class="item.icon" /></span>
          <span class="stat-body">
            <span class="stat-value">{{ item.value }}</span>
            <span class="stat-label">{{ item.label }}</span>
          </span>
        </button>
      </div>

      <div class="list-filter">
        <FormSelect
          v-model="tool"
          variant="pill"
          :options="toolOptions"
          icon="bi bi-tools"
          placeholder="全部工具"
          @change="reloadFromFirstPage" />
        <FormSelect
          v-model="status"
          variant="pill"
          :options="STATUS_OPTIONS"
          icon="bi bi-funnel"
          placeholder="全部状态"
          @change="reloadFromFirstPage" />
        <div class="search-box">
          <i class="bi bi-search" aria-hidden="true" />
          <FormInput
            v-model="keyword"
            variant="bare"
            class="search-input"
            type="search"
            placeholder="搜账号 / 工具 / IP / 错误…"
            aria-label="搜索 MCP 调用日志"
            @input="doSearch" />
        </div>
        <div class="search-box uid-box">
          <i class="bi bi-person" aria-hidden="true" />
          <FormInput
            v-model="uid"
            variant="bare"
            class="search-input uid-input"
            type="number"
            min="1"
            placeholder="UID"
            aria-label="按调用用户ID筛选"
            @input="doSearch" />
        </div>
      </div>
    </section>

    <!-- 调用明细 -->
    <section class="card card-pad">
      <header class="list-head">
        <div>
          <h2 class="block-title">调用记录</h2>
          <p class="block-desc">
            <template v-if="loading">加载中…</template>
            <template v-else-if="!total">暂无匹配的调用记录</template>
            <template v-else>共 {{ total }} 条 · 第 {{ page }} 页 · 点击行查看完整参数</template>
          </p>
        </div>
      </header>

      <div v-if="loading" class="is-loading"><span class="spinner" /> 加载中...</div>
      <EmptyState
        v-else-if="!list.length"
        icon="bi bi-journal-x"
        text="还没有 MCP 调用记录，或当前筛选条件下无结果"
      />

      <template v-else>
        <div class="log-table-wrap">
          <table class="log-table">
            <thead>
              <tr>
                <th class="col-time">时间</th>
                <th class="col-tool">工具</th>
                <th class="col-user">调用者</th>
                <th class="col-args">参数摘要</th>
                <th class="col-code">状态码</th>
                <th class="col-cost">耗时</th>
                <th class="col-ip">IP</th>
                <th class="col-act" aria-label="展开详情"></th>
              </tr>
            </thead>
            <tbody>
              <template v-for="(item, index) in list" :key="item.id">
                <tr
                  class="log-row"
                  :class="[{ 'is-expanded': expanded === index }, isSuccess(item.code) ? 'is-success' : 'is-error']"
                  @click="expanded = expanded === index ? -1 : index"
                >
                  <td class="col-time">{{ formatDateTime(item.create_time) }}</td>
                  <td class="col-tool" :title="item.tool">{{ toolLabel(item.tool) }}</td>
                  <td class="col-user" :title="item.account || ''">
                    {{ item.account || (Number(item.uid) > 0 ? `用户 #${item.uid}` : '系统') }}
                  </td>
                  <td class="col-args" :title="shortArgs(item.args)">{{ shortArgs(item.args) }}</td>
                  <td class="col-code">
                    <span class="code-badge" :class="isSuccess(item.code) ? 'is-success' : 'is-error'">
                      {{ item.code || '—' }}
                    </span>
                  </td>
                  <td class="col-cost">{{ Number(item.cost_ms) || 0 }} ms</td>
                  <td class="col-ip">{{ item.ip || '—' }}</td>
                  <td class="col-act">
                    <i class="bi log-toggle" :class="expanded === index ? 'bi-chevron-up' : 'bi-chevron-down'" />
                  </td>
                </tr>
                <tr v-if="expanded === index" class="log-detail-row">
                  <td colspan="8">
                    <div class="log-detail">
                      <div class="detail-row">
                        <span class="detail-label">工具</span>
                        <span class="detail-value">{{ toolLabel(item.tool) }} <code>{{ item.tool }}</code></span>
                      </div>
                      <div class="detail-row">
                        <span class="detail-label">参数</span>
                        <pre class="detail-pre">{{ prettyArgs(item.args) }}</pre>
                      </div>
                      <div v-if="item.error" class="detail-row">
                        <span class="detail-label">错误</span>
                        <span class="detail-value detail-msg">{{ item.error }}</span>
                      </div>
                      <div class="detail-actions">
                        <span class="detail-line">
                          {{ formatDateTime(item.create_time) }} · UID {{ item.uid || 0 }} · {{ item.ip || '未知 IP' }}
                        </span>
                        <button type="button" class="btn btn-sm btn-ghost" @click.stop="onDelete(item)">
                          <i class="bi bi-trash3" /> 删除此条
                        </button>
                      </div>
                    </div>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>

        <Pagination
          v-if="total > 0"
          :current="page"
          :total="total"
          :page-size="limit"
          :sizes="PAGE_SIZE_OPTIONS"
          @update:page-size="(size) => { limit = size; page = 1; load() }"
          @update:current="(p) => { page = p; load() }"
        />
      </template>
    </section>

    <ConfirmDialog
      v-model:visible="confirmClear"
      title="清空 MCP 调用日志"
      message="将删除全部 MCP 工具调用记录，操作不可撤销，确定继续吗？"
      confirm-text="清空"
      danger
      :loading="clearing"
      @confirm="onClear" />
  </div>
</template>

<style scoped>
.mcp-log-admin {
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
  font-size: 14px;
  font-weight: 600;
}
.block-desc {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-muted);
}
.block-desc code {
  padding: 1px 5px;
  font-size: 11px;
  border-radius: calc(var(--radius-xs) / 2);
  background: var(--bg-muted);
}
.head-actions {
  display: flex;
  gap: 8px;
}

.list-filter {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 14px;
}
.search-box {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 10px;
  height: 32px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-card);
  color: var(--text-muted);
}
.search-input {
  width: 220px;
  border: none;
  outline: none;
  background: transparent;
  font-size: 13px;
  color: var(--text);
}
.uid-box .search-input {
  width: 76px;
}

.stat-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 10px;
}
.stat-card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-card);
  text-align: left;
  cursor: default;
  box-shadow: var(--shadow-sm);
}
.stat-card.is-link {
  cursor: pointer;
}
.stat-card.is-link:hover,
.stat-card.is-active {
  border-color: var(--primary);
}
.stat-card.is-active {
  background: var(--accent-soft);
}
.stat-icon {
  font-size: 16px;
  color: var(--text-light);
}
.stat-card.is-success .stat-icon {
  color: var(--success);
}
.stat-card.is-danger .stat-icon {
  color: var(--danger);
}
.stat-body {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.stat-value {
  font-size: 16px;
  font-weight: 600;
  line-height: 1.2;
  font-variant-numeric: tabular-nums;
}
.stat-label {
  font-size: 11px;
  color: var(--text-muted);
}

.log-table-wrap {
  overflow-x: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
}
.log-table {
  width: max-content;
  min-width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 12px;
}
.log-table thead th {
  padding: 8px 10px;
  font-size: 11px;
  font-weight: 600;
  text-align: left;
  white-space: nowrap;
  color: var(--text-muted);
  background: var(--bg-muted);
  border-bottom: 1px solid var(--border);
}
.log-table td {
  padding: 7px 10px;
  vertical-align: middle;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  border-bottom: 1px solid var(--border-soft);
}
.log-table tbody tr:last-child td {
  border-bottom: none;
}
.col-time {
  width: 152px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}
.col-tool {
  width: 120px;
  color: var(--text);
}
.col-user {
  width: 130px;
  color: var(--text-soft);
}
.col-args {
  width: 360px;
  color: var(--text-soft);
}
.col-code {
  width: 78px;
}
.col-cost {
  width: 80px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}
.col-ip {
  width: 140px;
  color: var(--text-muted);
}
.col-act {
  width: 36px;
  text-align: center;
  color: var(--text-light);
}
.log-row {
  cursor: pointer;
}
.log-row:hover td,
.log-row.is-expanded td {
  background: var(--bg-muted);
}
.code-badge {
  display: inline-block;
  min-width: 44px;
  padding: 1px 6px;
  font-size: 11px;
  text-align: center;
  border-radius: calc(var(--radius-xs) / 2);
  color: var(--primary-contrast);
  background: var(--primary);
}
.code-badge.is-error {
  color: var(--danger-contrast);
  background: var(--danger);
}
.log-toggle {
  color: var(--text-light);
}

.log-detail-row > td {
  padding: 0;
  white-space: normal;
  background: var(--bg-muted);
}
.log-detail {
  padding: 4px 12px 12px;
}
.detail-row {
  display: flex;
  gap: 10px;
  margin-bottom: 8px;
}
.detail-label {
  flex-shrink: 0;
  width: 56px;
  padding-top: 6px;
  font-size: 11px;
  color: var(--text-muted);
}
.detail-value {
  font-size: 12px;
}
.detail-value code {
  padding: 1px 5px;
  font-size: 11px;
  border-radius: calc(var(--radius-xs) / 2);
  background: var(--bg-muted);
}
.detail-pre {
  flex: 1;
  min-width: 0;
  margin: 0;
  padding: 8px 10px;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-card);
  color: var(--text-soft);
}
.detail-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.detail-line {
  font-size: 11px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}
.detail-msg {
  word-break: break-all;
  white-space: pre-wrap;
}
</style>
