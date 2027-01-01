<template>
  <div class="audit-queue-admin">
    <!-- 待审工作台：内容表 audit=0（待审核）/ 3（复审中） -->
    <section class="card card-pad panel">
      <header class="panel-head">
        <div>
          <h2 class="block-title">待审工作台</h2>
          <p class="block-desc">
            机器初审后进入人工队列的内容，共 {{ pendingTotal }} 条。
            处置后会写一条留痕并回写内容审核状态。
          </p>
        </div>
        <div class="head-actions">
          <button class="btn btn-sm btn-soft" :disabled="loadingPending" @click="loadPending()">
            <i class="bi bi-arrow-clockwise" /> 刷新
          </button>
        </div>
      </header>

      <div class="audit-filter">
        <FormSelect v-model="pendingType" variant="pill" :options="AUDIT_TARGETS" @change="resetAndLoadPending" />
        <FormSelect v-model="pendingStatus" variant="pill" :options="PENDING_STATUSES" @change="resetAndLoadPending" />
      </div>

      <div v-if="loadingPending" class="is-loading"><span class="spinner" /> 加载中...</div>
      <EmptyState v-else-if="!pendingList.length" icon="bi bi-check2-circle" text="没有待审内容" />

      <ul v-else class="pending-list">
        <li v-for="item in pendingList" :key="String(item.target_type) + '-' + item.id" class="pending-item">
          <div class="pending-head">
            <span class="tag">{{ targetLabel(item.target_type) }}</span>
            <span class="audit-status" :class="statusClass(item.audit)">{{ item.audit_text }}</span>
            <span class="meta-text">ID {{ item.target_id }} · 作者 UID {{ item.uid || 0 }}</span>
            <time class="meta-text">{{ formatDate(item.create_time) }}</time>
          </div>
          <p class="pending-summary">{{ summary(item) }}</p>
          <p v-if="item.reason" class="pending-reason">原因：{{ item.reason }}</p>
          <div class="pending-actions">
            <button class="btn btn-sm btn-primary" :disabled="busy" @click="openReview(item, 'pass')">
              <i class="bi bi-check2" /> 通过
            </button>
            <button class="btn btn-sm btn-ghost" :disabled="busy" @click="openReview(item, 'reject')">
              <i class="bi bi-x-lg" /> 驳回
            </button>
            <button class="btn btn-sm btn-soft" :disabled="busy" @click="openReview(item, 'reviewing')">
              <i class="bi bi-arrow-repeat" /> 转复审
            </button>
          </div>
        </li>
      </ul>

      <Pagination
        v-if="!loadingPending && pendingTotal > 0"
        :current="pendingPage"
        :total="pendingTotal"
        :page-size="pageSize"
        :sizes="PAGE_SIZE_OPTIONS"
        @update:page-size="(size) => { pageSize = size; pendingPage = 1; loadPending() }"
        @update:current="(p) => { pendingPage = p; loadPending() }"
      />
    </section>

    <!-- 审核留痕：每次处置一条，构成「初审 → 处置 → 复审 → 定案」闭环 -->
    <section class="card card-pad panel">
      <header class="panel-head">
        <div>
          <h2 class="block-title">审核留痕</h2>
          <p class="block-desc">共 {{ historyTotal }} 条处置记录，可撤销误操作留痕（不改内容状态）。</p>
        </div>
        <div class="head-actions">
          <button class="btn btn-sm btn-soft" :disabled="loadingHistory" @click="loadHistory()">
            <i class="bi bi-arrow-clockwise" /> 刷新
          </button>
        </div>
      </header>

      <div class="audit-filter">
        <FormSelect v-model="historyType" variant="pill" :options="AUDIT_TARGETS" @change="resetAndLoadHistory" />
        <FormSelect v-model="historyStatus" variant="pill" :options="AUDIT_STATUSES" @change="resetAndLoadHistory" />
        <FormSelect v-model="historyAction" variant="pill" :options="ACTION_OPTIONS" @change="resetAndLoadHistory" />
      </div>

      <div v-if="loadingHistory" class="is-loading"><span class="spinner" /> 加载中...</div>
      <EmptyState v-else-if="!historyList.length" icon="bi bi-clock-history" text="没有符合条件的留痕" />

      <div v-else class="table-wrap">
        <table class="audit-table">
          <thead>
            <tr>
              <th>内容</th>
              <th>动作</th>
              <th>状态变化</th>
              <th>原因</th>
              <th>操作人</th>
              <th>时间</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in historyList" :key="item.id">
              <td>{{ targetLabel(item.target_type) }} #{{ item.target_id }}</td>
              <td><span class="tag">{{ item.action_text || actionLabel(item.action) }}</span></td>
              <td>{{ item.from_status_text }} → {{ item.to_status_text }}</td>
              <td class="reason-cell">{{ item.reason || '—' }}</td>
              <td>UID {{ item.operator_uid || 0 }}</td>
              <td>{{ formatDate(item.create_time) }}</td>
              <td>
                <button class="btn btn-xs btn-ghost" :disabled="busy" title="撤销留痕" @click="onCancelRecord(item)">
                  <i class="bi bi-trash3" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <Pagination
        v-if="!loadingHistory && historyTotal > 0"
        :current="historyPage"
        :total="historyTotal"
        :page-size="pageSize"
        :sizes="PAGE_SIZE_OPTIONS"
        @update:page-size="(size) => { pageSize = size; historyPage = 1; loadHistory() }"
        @update:current="(p) => { historyPage = p; loadHistory() }"
      />
    </section>

    <!-- 处置弹窗：驳回 / 复审建议填写原因，通过可留空 -->
    <AdminFormDialog
      :visible="dialog.visible"
      :title="dialogTitle"
      icon="bi bi-shield-check"
      :loading="dialog.loading"
      :confirm-text="dialog.action === 'reject' ? '确认驳回' : dialog.action === 'reviewing' ? '确认转复审' : '确认通过'"
      @update:visible="dialog.visible = $event"
      @confirm="runReview"
    >
      <p class="dialog-hint">内容：{{ targetLabel(dialog.item?.target_type) }} #{{ dialog.item?.target_id }}</p>
      <label class="field-label" for="audit-reason">处置原因</label>
      <FormTextarea
        id="audit-reason"
        v-model="dialog.reason"
        :rows="4"
        :placeholder="dialog.action === 'pass' ? '可留空' : '请说明处置原因，作者可见'"
      />
    </AdminFormDialog>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import FormSelect from '@/components/form/FormSelect.vue'
import FormTextarea from '@/components/form/FormTextarea.vue'
import AdminFormDialog from '@/components/AdminFormDialog.vue'
import EmptyState from '@/components/EmptyState.vue'
import Pagination from '@/components/Pagination.vue'
import { PAGE_SIZE_DEFAULT, PAGE_SIZE_OPTIONS } from '@/utils/page-size.js'
import { formatDate } from '@/utils/time'
import { toast } from '@/utils/toast'
import {
  AUDIT_ACTIONS,
  AUDIT_STATUSES,
  AUDIT_TARGETS,
  listAuditQueue,
  listPendingAudit,
  reviewAudit,
  cancelAudit
} from '@/api/audit-queue'

/**
 * 后台「审核工作台」
 *
 * 与内容列表里的「通过 / 驳回」按钮不同，这里从四张内容表汇总 audit=0/3 的条目，
 * 处置时统一走 audit-queue/review：写留痕 + 回写内容表 audit/reason。
 */

const PENDING_STATUSES = [
  { value: '', label: '全部待审' },
  { value: '0', label: '待审核' },
  { value: '3', label: '复审中' }
]
const ACTION_OPTIONS = [{ value: '', label: '全部动作' }, ...AUDIT_ACTIONS.map((a) => ({ value: a.value, label: a.label }))]

const pageSize = ref(PAGE_SIZE_DEFAULT)
const busy = ref(false)

// 待审列表
const pendingList = ref([])
const pendingTotal = ref(0)
const pendingPage = ref(1)
const pendingType = ref('')
const pendingStatus = ref('')
const loadingPending = ref(false)

// 留痕历史
const historyList = ref([])
const historyTotal = ref(0)
const historyPage = ref(1)
const historyType = ref('')
const historyStatus = ref('')
const historyAction = ref('')
const loadingHistory = ref(false)

const dialog = reactive({ visible: false, loading: false, action: 'pass', reason: '', item: null })

const dialogTitle = computed(() => {
  const map = { pass: '审核通过', reject: '审核驳回', reviewing: '转复审' }
  return map[dialog.action] || '审核处置'
})

function targetLabel(type) {
  const found = AUDIT_TARGETS.find((t) => t.value === type)
  return found ? found.label : type || '未知'
}
function actionLabel(action) {
  const found = AUDIT_ACTIONS.find((a) => a.value === action)
  return found ? found.label : action
}
function statusClass(value) {
  const status = Number(value)
  if (status === 0) return 'is-pending'
  if (status === 1) return 'is-passed'
  if (status === 2) return 'is-rejected'
  return 'is-reviewing'
}
function summary(item) {
  return item.title || item.content || item.text || '（无摘要）'
}

async function loadPending() {
  loadingPending.value = true
  try {
    const res = await listPendingAudit({
      page: pendingPage.value,
      limit: pageSize.value,
      target_type: pendingType.value,
      status: pendingStatus.value
    })
    pendingList.value = res.data?.data || []
    pendingTotal.value = Number(res.data?.count) || 0
  } catch {
    pendingList.value = []
    pendingTotal.value = 0
  } finally {
    loadingPending.value = false
  }
}

async function loadHistory() {
  loadingHistory.value = true
  try {
    const res = await listAuditQueue({
      page: historyPage.value,
      limit: pageSize.value,
      target_type: historyType.value,
      status: historyStatus.value,
      action: historyAction.value
    })
    historyList.value = res.data?.data || []
    historyTotal.value = Number(res.data?.count) || 0
  } catch {
    historyList.value = []
    historyTotal.value = 0
  } finally {
    loadingHistory.value = false
  }
}

function resetAndLoadPending() {
  pendingPage.value = 1
  loadPending()
}
function resetAndLoadHistory() {
  historyPage.value = 1
  loadHistory()
}

function openReview(item, action) {
  dialog.item = item
  dialog.action = action
  dialog.reason = ''
  dialog.loading = false
  dialog.visible = true
}

async function runReview() {
  const item = dialog.item
  if (!item) {
    dialog.visible = false
    return
  }
  dialog.loading = true
  busy.value = true
  try {
    await reviewAudit({
      target_type: String(item.target_type),
      target_id: Number(item.target_id),
      action: dialog.action,
      reason: dialog.reason.trim()
    })
    toast.success(dialogTitle.value + '成功')
    dialog.visible = false
    await Promise.all([loadPending(), loadHistory()])
  } catch {
    /* 拦截器已提示 */
  } finally {
    dialog.loading = false
    busy.value = false
  }
}

async function onCancelRecord(item) {
  if (!item?.id) return
  busy.value = true
  try {
    await cancelAudit([item.id])
    toast.success('已撤销留痕')
    await loadHistory()
  } catch {
    /* 拦截器已提示 */
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  loadPending()
  loadHistory()
})
</script>

<style scoped>
.audit-queue-admin { display: flex; flex-direction: column; gap: 16px; }
.panel { margin-bottom: 0; }
.panel-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 16px; }
.block-title { margin: 0; font-size: 16px; font-weight: 600; }
.block-desc { margin: 4px 0 0; font-size: 12px; color: var(--text-muted); }
.head-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.is-loading { padding: 36px; text-align: center; color: var(--text-muted); }
.audit-filter { display: flex; flex-wrap: wrap; gap: 10px; margin-bottom: 14px; }
.pending-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
.pending-item { border: 1px solid var(--border-soft); border-radius: var(--radius); padding: 12px 14px; }
.pending-head { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.pending-summary { margin: 8px 0 4px; font-size: 13px; color: var(--text); word-break: break-all; }
.pending-reason { margin: 4px 0; font-size: 12px; color: var(--text-muted); }
.pending-actions { margin-top: 10px; display: flex; gap: 8px; flex-wrap: wrap; }
.tag { display: inline-block; padding: 2px 8px; border-radius: 999px; background: var(--bg-muted); font-size: 12px; }
.audit-status { font-size: 12px; font-weight: 600; }
.is-pending { color: var(--warning); }
.is-passed { color: var(--success); }
.is-rejected { color: var(--danger); }
.is-reviewing { color: var(--primary); }
.meta-text { font-size: 12px; color: var(--text-muted); }
.dialog-hint { margin: 0 0 12px; font-size: 13px; color: var(--text-muted); }
.field-label { display: block; margin-bottom: 6px; font-size: 13px; font-weight: 600; }
.table-wrap { overflow-x: auto; }
.audit-table { width: 100%; border-collapse: collapse; font-size: 13px; }
.audit-table th, .audit-table td { padding: 9px 10px; border-bottom: 1px solid var(--border-soft); text-align: left; white-space: nowrap; }
.audit-table th { color: var(--text-muted); font-weight: 600; }
.reason-cell { max-width: 260px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
