<template>
  <div class="webhooks-admin">
    <!-- 订阅管理 -->
    <section class="card card-pad panel">
      <header class="panel-head">
        <div>
          <h2 class="block-title">Webhook 订阅</h2>
          <p class="block-desc">
            事件发生时按订阅推送到外部地址，HMAC-SHA256 签名（X-INIS-Signature）。
            共 {{ total }} 条配置 ·
            <span v-if="queueStats">队列：待投 {{ queueStats.pending }} / 成功 {{ queueStats.sent }} / 失败 {{ queueStats.failed }}</span>
          </p>
        </div>
        <div class="head-actions">
          <button class="btn btn-sm btn-ghost" :class="{ 'is-active': trash }" @click="toggleTrash">
            <i class="bi bi-trash3" /> {{ trash ? '返回列表' : '回收站' }}
          </button>
          <button class="btn btn-sm btn-soft" :disabled="loading" @click="load()">
            <i class="bi bi-arrow-clockwise" /> 刷新
          </button>
          <button v-if="!trash" class="btn btn-sm btn-primary" @click="openCreate()">
            <i class="bi bi-plus-lg" /> 新建订阅
          </button>
        </div>
      </header>

      <div v-if="loading" class="is-loading"><span class="spinner" /> 加载中...</div>
      <EmptyState v-else-if="!list.length" icon="bi bi-webhook" :text="trash ? '回收站是空的' : '还没有 Webhook 订阅'" />

      <div v-else class="table-wrap">
        <table class="hook-table">
          <thead>
            <tr>
              <th>名称</th>
              <th>接收地址</th>
              <th>订阅事件</th>
              <th>状态</th>
              <th>密钥</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in list" :key="item.id">
              <td>
                <strong>{{ item.name }}</strong>
                <div v-if="item.remark" class="cell-sub">{{ item.remark }}</div>
              </td>
              <td class="url-cell" :title="item.url">{{ item.url }}</td>
              <td class="events-cell">{{ item.events }}</td>
              <td>
                <span class="status-tag" :class="Number(item.status) === 1 ? 'is-on' : 'is-off'">
                  {{ item.status_text || (Number(item.status) === 1 ? '启用' : '停用') }}
                </span>
              </td>
              <td>
                <button class="btn btn-xs btn-ghost" @click="revealed[item.id] = !revealed[item.id]">
                  <i class="bi" :class="revealed[item.id] ? 'bi-eye-slash' : 'bi-eye'" />
                  {{ revealed[item.id] ? String(item.secret || '') : '••••••' }}
                </button>
              </td>
              <td>
                <div class="row-actions">
                  <template v-if="!trash">
                    <button class="btn btn-xs btn-soft" :disabled="busy" @click="openEdit(item)">编辑</button>
                    <button class="btn btn-xs btn-soft" :disabled="busy" @click="toggleStatus(item)">
                      {{ Number(item.status) === 1 ? '停用' : '启用' }}
                    </button>
                    <button class="btn btn-xs btn-ghost" :disabled="busy" @click="openTest(item)">测试</button>
                    <button class="btn btn-xs btn-ghost" :disabled="busy" @click="askDelete([item.id])">删除</button>
                  </template>
                  <template v-else>
                    <button class="btn btn-xs btn-primary" :disabled="busy" @click="onRestore([item.id])">恢复</button>
                    <button class="btn btn-xs btn-ghost" :disabled="busy" @click="askForceDelete([item.id])">彻底删除</button>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <Pagination
        v-if="!loading && total > 0"
        :current="page"
        :total="total"
        :page-size="pageSize"
        :sizes="PAGE_SIZE_OPTIONS"
        @update:page-size="(size) => { pageSize = size; page = 1; load() }"
        @update:current="(p) => { page = p; load() }"
      />
    </section>

    <!-- 投递日志 -->
    <section class="card card-pad panel">
      <header class="panel-head">
        <div>
          <h2 class="block-title">投递日志</h2>
          <p class="block-desc">先落库再投递；失败按 60 秒延迟重试，最多 5 次。共 {{ deliveryTotal }} 条记录。</p>
        </div>
        <div class="head-actions">
          <FormSelect v-model="deliveryHook" variant="pill" :options="hookOptions" @change="resetAndLoadDeliveries" />
          <FormSelect v-model="deliveryStatus" variant="pill" :options="DELIVERY_STATUSES" @change="resetAndLoadDeliveries" />
          <button class="btn btn-sm btn-soft" :disabled="deliveryLoading" @click="loadDeliveries()">
            <i class="bi bi-arrow-clockwise" /> 刷新
          </button>
        </div>
      </header>

      <div v-if="deliveryLoading" class="is-loading"><span class="spinner" /> 加载中...</div>
      <EmptyState v-else-if="!deliveryList.length" icon="bi bi-send" text="没有符合条件的投递记录" />

      <div v-else class="table-wrap">
        <table class="hook-table delivery-table">
          <thead>
            <tr>
              <th>事件</th>
              <th>订阅</th>
              <th>状态</th>
              <th>尝试</th>
              <th>错误</th>
              <th>响应摘要</th>
              <th>时间</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in deliveryList" :key="item.id">
              <td><code>{{ item.event }}</code></td>
              <td>#{{ item.webhook_id }}</td>
              <td>
                <span class="status-tag" :class="deliveryStatusClass(item.status)">
                  {{ item.status_text || deliveryStatusLabel(item.status) }}
                </span>
              </td>
              <td>{{ item.attempts }}</td>
              <td class="error-cell" :title="item.error">{{ item.error || '—' }}</td>
              <td class="response-cell" :title="item.response">{{ item.response || '—' }}</td>
              <td>{{ formatDate(item.create_time) }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <Pagination
        v-if="!deliveryLoading && deliveryTotal > 0"
        :current="deliveryPage"
        :total="deliveryTotal"
        :page-size="pageSize"
        :sizes="PAGE_SIZE_OPTIONS"
        @update:page-size="(size) => { pageSize = size; deliveryPage = 1; loadDeliveries() }"
        @update:current="(p) => { deliveryPage = p; loadDeliveries() }"
      />
    </section>

    <!-- 新建 / 编辑 -->
    <AdminFormDialog
      :visible="formDialog.visible"
      :title="formDialog.id ? '编辑订阅' : '新建订阅'"
      icon="bi bi-link-45deg"
      :loading="formDialog.loading"
      @update:visible="formDialog.visible = $event"
      @confirm="saveHook"
    >
      <div class="form-grid">
        <div class="form-row"><label>名称</label><FormInput v-model="form.name" placeholder="例如：内容审核通知" /></div>
        <div class="form-row"><label>接收地址</label><FormInput v-model="form.url" placeholder="https://example.com/webhook" /></div>
        <div class="form-row">
          <label>订阅事件</label>
          <FormInput v-model="form.events" placeholder="article.published,user.registered,comment.created" />
          <span class="form-help">逗号分隔；事件名由业务模块派发时约定</span>
        </div>
        <div class="form-row">
          <label>签名密钥</label>
          <FormInput v-model="form.secret" placeholder="留空则自动生成" />
          <span class="form-help">签名算法：HMAC-SHA256(raw body, secret)</span>
        </div>
        <div class="form-row">
          <label>状态</label>
          <FormSelect v-model="form.status" :options="STATUS_OPTIONS" />
        </div>
        <div class="form-row"><label>备注</label><FormTextarea v-model="form.remark" :rows="2" placeholder="选填" /></div>
      </div>
    </AdminFormDialog>

    <!-- 测试投递 -->
    <AdminFormDialog
      :visible="testDialog.visible"
      title="测试投递"
      icon="bi bi-send-check"
      confirm-text="立即投递"
      :loading="testDialog.loading"
      @update:visible="testDialog.visible = $event"
      @confirm="runTest"
    >
      <p class="dialog-hint">立即向下面的地址发一条示例 payload，并展示订阅方响应。</p>
      <div class="form-grid">
        <div class="form-row"><label>接收地址</label><FormInput v-model="testForm.url" placeholder="https://example.com/webhook" /></div>
        <div class="form-row"><label>签名密钥</label><FormInput v-model="testForm.secret" /></div>
        <div class="form-row"><label>事件名</label><FormInput v-model="testForm.event" placeholder="article.published" /></div>
      </div>
      <pre v-if="testResult" class="test-result">{{ testResult }}</pre>
    </AdminFormDialog>

    <!-- 删除确认 -->
    <ConfirmDialog
      :visible="confirm.visible"
      :title="confirm.title"
      :message="confirm.message"
      :danger="confirm.danger"
      :loading="confirm.loading"
      @update:visible="confirm.visible = $event"
      @confirm="runConfirm"
    />
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import FormInput from '@/components/form/FormInput.vue'
import FormTextarea from '@/components/form/FormTextarea.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import AdminFormDialog from '@/components/AdminFormDialog.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import EmptyState from '@/components/EmptyState.vue'
import Pagination from '@/components/Pagination.vue'
import { PAGE_SIZE_DEFAULT, PAGE_SIZE_OPTIONS } from '@/utils/page-size.js'
import { formatDate } from '@/utils/time'
import { toast } from '@/utils/toast'
import {
  listWebhooks,
  listWebhookDeliveries,
  createWebhook,
  updateWebhook,
  testWebhook,
  removeWebhooks,
  forceDeleteWebhooks,
  restoreWebhooks
} from '@/api/webhook'

/**
 * 后台「Webhook 开放平台」
 *
 * 订阅配置增删改 + 投递日志查询 + 单条测试投递。
 * 投递本身由 facade 异步队列完成，这里只负责「订阅什么 / 发得怎么样」。
 */

const DELIVERY_STATUSES = [
  { value: '', label: '全部状态' },
  { value: '0', label: '待投递' },
  { value: '1', label: '成功' },
  { value: '2', label: '失败' }
]
const STATUS_OPTIONS = [
  { value: 1, label: '启用' },
  { value: 0, label: '停用' }
]

const pageSize = ref(PAGE_SIZE_DEFAULT)
const busy = ref(false)
const trash = ref(false)
const revealed = reactive({})

const list = ref([])
const total = ref(0)
const page = ref(1)
const loading = ref(false)
const queueStats = ref(null)

const deliveryList = ref([])
const deliveryTotal = ref(0)
const deliveryPage = ref(1)
const deliveryHook = ref('')
const deliveryStatus = ref('')
const deliveryLoading = ref(false)

const formDialog = reactive({ visible: false, loading: false, id: 0 })
const form = reactive({ name: '', url: '', events: '', secret: '', status: 1, remark: '' })

const testDialog = reactive({ visible: false, loading: false })
const testForm = reactive({ url: '', secret: '', event: 'article.published' })
const testResult = ref('')

const confirm = reactive({ visible: false, loading: false, title: '', message: '', danger: false, action: null, ids: [] })

const hookOptions = computed(() => [
  { value: '', label: '全部订阅' },
  ...list.value.map((item) => ({ value: String(item.id), label: item.name || ('#' + item.id) }))
])

function deliveryStatusLabel(status) {
  const found = DELIVERY_STATUSES.find((s) => s.value === String(status))
  return found ? found.label : '未知'
}
function deliveryStatusClass(status) {
  const s = Number(status)
  if (s === 1) return 'is-on'
  if (s === 2) return 'is-off'
  return 'is-wait'
}

async function load() {
  loading.value = true
  try {
    const res = await listWebhooks({ page: page.value, limit: pageSize.value, onlyTrashed: trash.value ? true : undefined })
    list.value = res.data?.data || []
    total.value = Number(res.data?.count) || 0
    queueStats.value = res.data?.stats || null
  } catch {
    list.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

async function loadDeliveries() {
  deliveryLoading.value = true
  try {
    const res = await listWebhookDeliveries({
      page: deliveryPage.value,
      limit: pageSize.value,
      webhook_id: deliveryHook.value,
      status: deliveryStatus.value
    })
    deliveryList.value = res.data?.data || []
    deliveryTotal.value = Number(res.data?.count) || 0
    if (res.data?.stats) queueStats.value = res.data.stats
  } catch {
    deliveryList.value = []
    deliveryTotal.value = 0
  } finally {
    deliveryLoading.value = false
  }
}

function toggleTrash() {
  trash.value = !trash.value
  page.value = 1
  load()
}
function resetAndLoadDeliveries() {
  deliveryPage.value = 1
  loadDeliveries()
}

function openCreate() {
  form.id = 0
  form.name = ''
  form.url = ''
  form.events = ''
  form.secret = ''
  form.status = 1
  form.remark = ''
  formDialog.visible = true
}
function openEdit(item) {
  form.id = item.id
  form.name = item.name || ''
  form.url = item.url || ''
  form.events = item.events || ''
  form.secret = item.secret || ''
  form.status = Number(item.status) || 0
  form.remark = item.remark || ''
  formDialog.visible = true
}

async function saveHook() {
  formDialog.loading = true
  try {
    const payload = {
      name: form.name.trim(),
      url: form.url.trim(),
      events: form.events.trim(),
      status: Number(form.status),
      remark: form.remark.trim()
    }
    if (form.secret.trim()) payload.secret = form.secret.trim()
    if (form.id) {
      await updateWebhook({ id: form.id, ...payload })
      toast.success('已更新')
    } else {
      await createWebhook(payload)
      toast.success('已创建')
    }
    formDialog.visible = false
    await load()
  } catch {
    /* 拦截器已提示 */
  } finally {
    formDialog.loading = false
  }
}

async function toggleStatus(item) {
  busy.value = true
  try {
    await updateWebhook({ id: item.id, status: Number(item.status) === 1 ? 0 : 1 })
    toast.success('状态已更新')
    await load()
  } catch {
    /* 拦截器已提示 */
  } finally {
    busy.value = false
  }
}

function openTest(item) {
  testForm.url = item?.url || ''
  testForm.secret = item?.secret || ''
  testForm.event = 'article.published'
  testResult.value = ''
  testDialog.visible = true
}

async function runTest() {
  testDialog.loading = true
  try {
    const res = await testWebhook({
      url: testForm.url.trim(),
      secret: testForm.secret.trim(),
      event: testForm.event.trim()
    })
    testResult.value = JSON.stringify(res.data || {}, null, 2)
    toast.success('测试投递成功')
  } catch (err) {
    testResult.value = err?.msg || String(err)
  } finally {
    testDialog.loading = false
  }
}

function askDelete(ids) {
  confirm.title = '删除订阅'
  confirm.message = '删除后可在回收站恢复。确定继续？'
  confirm.danger = false
  confirm.action = 'remove'
  confirm.ids = ids
  confirm.visible = true
}
function askForceDelete(ids) {
  confirm.title = '彻底删除'
  confirm.message = '不可恢复，确定继续？'
  confirm.danger = true
  confirm.action = 'delete'
  confirm.ids = ids
  confirm.visible = true
}

async function runConfirm() {
  confirm.loading = true
  busy.value = true
  try {
    if (confirm.action === 'remove') await removeWebhooks(confirm.ids)
    if (confirm.action === 'delete') await forceDeleteWebhooks(confirm.ids)
    toast.success('已删除')
    confirm.visible = false
    await load()
  } catch {
    /* 拦截器已提示 */
  } finally {
    confirm.loading = false
    busy.value = false
  }
}

async function onRestore(ids) {
  busy.value = true
  try {
    await restoreWebhooks(ids)
    toast.success('已恢复')
    await load()
  } catch {
    /* 拦截器已提示 */
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  load()
  loadDeliveries()
})
</script>

<style scoped>
.webhooks-admin { display: flex; flex-direction: column; gap: 16px; }
.panel { margin-bottom: 0; }
.panel-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 16px; flex-wrap: wrap; }
.block-title { margin: 0; font-size: 16px; font-weight: 600; }
.block-desc { margin: 4px 0 0; font-size: 12px; color: var(--text-muted); }
.head-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.head-actions .is-active { background: var(--bg-muted); }
.is-loading { padding: 36px; text-align: center; color: var(--text-muted); }
.table-wrap { overflow-x: auto; }
.hook-table { width: 100%; border-collapse: collapse; font-size: 13px; }
.hook-table th, .hook-table td { padding: 9px 10px; border-bottom: 1px solid var(--border-soft); text-align: left; vertical-align: middle; }
.hook-table th { color: var(--text-muted); font-weight: 600; white-space: nowrap; }
.cell-sub { font-size: 11px; color: var(--text-muted); margin-top: 2px; }
.url-cell { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.events-cell { max-width: 240px; word-break: break-all; font-size: 12px; }
.status-tag { display: inline-block; padding: 2px 8px; border-radius: 999px; font-size: 12px; }
.is-on { background: color-mix(in srgb, var(--success) 12%, transparent); color: var(--success); }
.is-off { background: color-mix(in srgb, var(--danger) 12%, transparent); color: var(--danger); }
.is-wait { background: color-mix(in srgb, var(--warning) 12%, transparent); color: var(--warning); }
.row-actions { display: flex; gap: 4px; flex-wrap: wrap; }
.error-cell { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); }
.response-cell { max-width: 200px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); }
.form-grid { display: flex; flex-direction: column; gap: 12px; }
.form-row label { display: block; margin-bottom: 5px; font-size: 13px; font-weight: 600; }
.form-help { display: block; margin-top: 4px; font-size: 11px; color: var(--text-muted); }
.dialog-hint { margin: 0 0 12px; font-size: 13px; color: var(--text-muted); }
.test-result { margin: 12px 0 0; padding: 10px; max-height: 200px; overflow: auto; background: var(--bg-muted); border-radius: var(--radius); font-size: 12px; }
code { font-size: 12px; }
</style>
