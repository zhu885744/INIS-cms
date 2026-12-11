<template>
  <div class="theme-packs">
    <!-- 概览 -->
    <section class="card card-pad">
      <header class="panel-head">
        <div>
          <h2 class="block-title">主题管理</h2>
          <p class="block-desc">
            一个主题就是一套前端静态产物（themes/&lt;key&gt;）。启用后站点页面整套切换，
            后台固定使用自身界面、不受主题影响；未完成安装时始终使用内置主题（安装向导只在内置产物里）
          </p>
        </div>
        <div class="head-actions">
          <button class="btn btn-ghost btn-sm" :disabled="loading || busy" @click="load">
            <i class="bi bi-arrow-clockwise" /> 重新加载
          </button>
          <button
            class="btn btn-sm"
            :disabled="loading || busy || !installed"
            :title="installed ? '上传 zip 主题包' : '站点尚未完成安装'"
            @click="pickFile"
          >
            <span v-if="uploading" class="spinner" />
            <i v-else class="bi bi-upload" />
            {{ uploading ? '安装中…' : '上传主题包' }}
          </button>
        </div>
      </header>

      <p v-if="loadError" class="stat-error">
        <i class="bi bi-exclamation-circle" aria-hidden="true" />
        <span>{{ loadError }}</span>
      </p>

      <div class="theme-meta">
        <span class="theme-chip">当前主题：{{ activeName }}</span>
        <span class="theme-chip">主题目录：themes/</span>
        <span class="theme-chip">包大小上限：{{ maxSizeLabel }}</span>
        <span class="theme-chip" :class="{ 'is-dirty': !installed }">
          {{ installed ? '切换后前台刷新生效' : '安装完成前固定使用内置主题' }}
        </span>
      </div>
    </section>

    <!-- 主题列表 -->
    <section class="card card-pad">
      <header class="section-head">
        <div>
          <h3 class="section-title">已安装主题</h3>
          <p class="section-desc">内置主题不可卸载；正在使用的主题需要先切换到其他主题才能卸载</p>
        </div>
      </header>

      <div v-if="loading && !packs.length" class="is-loading"><span class="spinner" /> 加载中...</div>

      <div v-else-if="!packs.length" class="pack-empty">还没有可用主题，请上传主题包或把主题放到 themes/ 目录</div>

      <div v-else class="pack-grid">
        <article
          v-for="pack in packs"
          :key="pack.key"
          class="pack-card"
          :class="{ 'is-active': pack.active }"
        >
          <div class="pack-preview">
            <img
              v-if="pack.has_preview"
              :src="previewUrl(pack)"
              :alt="pack.name"
              loading="lazy"
              @error="pack.has_preview = false"
            />
            <span v-else class="pack-preview-empty">
              <i class="bi bi-window" aria-hidden="true" />
              无预览图
            </span>
          </div>

          <div class="pack-body">
            <div class="pack-title-row">
              <h4 class="pack-name">{{ pack.name }}</h4>
              <span v-if="pack.active" class="pack-badge is-active"><i class="bi bi-check-circle" /> 使用中</span>
              <span v-else-if="pack.builtin" class="pack-badge">内置</span>
            </div>

            <p class="pack-meta">
              <code>{{ pack.key }}</code>
              <span>v{{ pack.version || '—' }}</span>
              <span v-if="pack.author">by {{ pack.author }}</span>
            </p>

            <p class="pack-desc">{{ pack.description || '暂无说明' }}</p>

            <div class="pack-actions">
              <button
                class="btn btn-primary btn-sm"
                :disabled="pack.active || busy || !installed"
                @click="onActivate(pack)"
              >
                <span v-if="activating === pack.key" class="spinner" />
                <i v-else class="bi bi-play-fill" />
                {{ pack.active ? '已启用' : '启用' }}
              </button>
              <button
                class="btn btn-ghost btn-sm is-danger"
                :disabled="pack.active || pack.builtin || busy"
                @click="askRemove(pack)"
              >
                <i class="bi bi-trash3" /> 卸载
              </button>
            </div>
          </div>
        </article>
      </div>
    </section>

    <!-- 接入说明：第三方的主题包长什么样 -->
    <section class="card card-pad">
      <header class="section-head">
        <div>
          <h3 class="section-title">主题包结构</h3>
          <p class="section-desc">把前端产物打包成 zip 上传即可；根目录（或唯一一层子目录）要有 theme.json</p>
        </div>
      </header>

      <pre class="pack-tree">themes/aurora/
├── theme.json     # 清单：key / name / version / description / author / preview / entry
└── dist/          # 前端产物目录（默认 dist，可用 entry 改名）
    ├── index.html
    └── static/...
</pre>

      <p class="form-hint">
        清单里 <code>preview</code> 指向预览图（相对主题根目录，缺省时自动找 preview.png）。
        主题包只能解压到 <code>themes/&lt;key&gt;/</code>，不允许绝对路径、<code>..</code>、符号链接；
        单个包不超过 {{ maxSizeLabel }}。启用后如需回滚，切回「Mellow（内置）」即可。
      </p>
    </section>

    <ConfirmDialog
      v-model:visible="confirm.visible"
      :title="confirm.title"
      :message="confirm.message"
      :confirm-text="confirm.confirmText"
      :danger="true"
      :loading="confirm.loading"
      @confirm="runConfirm"
    />

    <!-- 上传用原生 file input（表单类控件统一用 Form*，文件选择没有对应组件） -->
    <input ref="fileRef" type="file" accept=".zip,application/zip" hidden @change="onFileChange" />
  </div>
</template>

<script setup>
/**
 * 主题管理（/admin/system/themes）
 *
 * 数据来自 /api/theme/packs（app/api/controller/theme.go + inis/theme）：
 * - packs：内置主题（key=mellow，不可卸载）+ themes/ 下已安装的主题
 * - 启用：POST pack-activate，写 config 表的 SYSTEM_THEME_PACK，站点静态产物即时切换
 * - 安装：POST pack-install（zip），后端校验清单 / index.html / 路径后解到 themes/<key>
 * - 卸载：POST pack-remove，正在使用的主题会被后端拒绝
 *
 * 后台固定由 adminui 独立产物托管，所以这里启用任何主题都不会影响当前页面。
 */
import { computed, onMounted, reactive, ref } from 'vue'
import ConfirmDialog from '@shared/components/ConfirmDialog.vue'
import {
  activateThemePack,
  getThemePacks,
  installThemePack,
  removeThemePack
} from '@/api/theme.js'
import { toast } from '@shared/utils/toast'

const loading = ref(false)
const busy = ref(false)
const uploading = ref(false)
const activating = ref('')
const loadError = ref('')

const packs = ref([])
const active = ref('')
const installed = ref(true)
const maxSize = ref(32 << 20)

const fileRef = ref(null)

const confirm = reactive({
  visible: false,
  loading: false,
  title: '',
  message: '',
  confirmText: '确定',
  action: null
})

const maxSizeLabel = computed(() => `${Math.round(maxSize.value / (1 << 20))}MB`)

const activeName = computed(() => {
  const item = packs.value.find((pack) => pack.key === active.value)
  return item?.name || active.value || '—'
})

// 预览图按主题 key 取，带上版本号做缓存区分（覆盖安装后同名图片会被浏览器缓存住）
function previewUrl(pack) {
  return `/theme-preview/${encodeURIComponent(pack.key)}?v=${encodeURIComponent(pack.version || '')}`
}

// 后端统一返回 { code, data, msg }：request 拦截器给出的是整个响应体，
// 主题数据在 data 里（少了这层解包，列表会永远是空的）
function applyPayload(res) {
  const data = res?.data && typeof res.data === 'object' ? res.data : res
  if (!data) return
  packs.value = Array.isArray(data.packs) ? data.packs : []
  active.value = data.active || 'mellow'
  installed.value = data.installed !== false
  if (data.max_size) maxSize.value = data.max_size
}

async function load() {
  if (loading.value) return
  loading.value = true
  loadError.value = ''

  try {
    applyPayload(await getThemePacks())
  } catch (err) {
    loadError.value = err?.message || '主题列表加载失败'
  } finally {
    loading.value = false
  }
}

// ---------- 启用 ----------
async function onActivate(pack) {
  if (busy.value || pack.active) return
  busy.value = true
  activating.value = pack.key

  try {
    applyPayload(await activateThemePack(pack.key))
    toast.success(`已切换到「${pack.name}」，前台刷新后生效`)
  } catch (err) {
    toast.error(err?.message || '切换主题失败')
  } finally {
    activating.value = ''
    busy.value = false
  }
}

// ---------- 安装 ----------
function pickFile() {
  if (busy.value || uploading.value) return
  if (fileRef.value) fileRef.value.value = ''
  fileRef.value?.click()
}

async function onFileChange(event) {
  const file = event.target.files?.[0]
  if (!file) return

  if (file.size > maxSize.value) {
    toast.warning(`主题包不能超过 ${maxSizeLabel.value}`)
    return
  }

  await uploadPack(file, false)
}

async function uploadPack(file, overwrite) {
  uploading.value = true

  try {
    const formData = new FormData()
    formData.append('file', file)
    if (overwrite) formData.append('overwrite', '1')

    applyPayload(await installThemePack(formData))
    toast.success(overwrite ? '主题包已覆盖安装' : '主题包已安装，确认预览后可启用')
  } catch (err) {
    const message = err?.message || '安装主题包失败'

    // 同名主题：后端要求显式覆盖，先问一次再带 overwrite 重传
    if (!overwrite && message.includes('已安装同名主题')) {
      openConfirm({
        title: '覆盖同名主题',
        message: `${message}\n覆盖后原主题的旧文件会被替换，正在使用该主题时前台会立即用新产物。`,
        confirmText: '覆盖安装',
        action: () => uploadPack(file, true)
      })
      return
    }

    toast.error(message)
  } finally {
    uploading.value = false
  }
}

// ---------- 卸载 ----------
function askRemove(pack) {
  if (busy.value || pack.active || pack.builtin) return

  openConfirm({
    title: '卸载主题',
    message: `确定卸载「${pack.name}」（themes/${pack.key}）吗？目录会被删除，配色等站点配置不受影响。`,
    confirmText: '卸载',
    action: async () => {
      applyPayload(await removeThemePack(pack.key))
      toast.success('主题已卸载')
    }
  })
}

// ---------- 确认框 ----------
function openConfirm({ title, message, confirmText, action }) {
  confirm.title = title
  confirm.message = message
  confirm.confirmText = confirmText || '确定'
  confirm.action = action
  confirm.visible = true
}

async function runConfirm() {
  if (!confirm.action || confirm.loading) {
    confirm.visible = false
    return
  }

  confirm.loading = true

  try {
    await confirm.action()
    confirm.visible = false
  } catch (err) {
    toast.error(err?.message || '操作失败')
  } finally {
    confirm.loading = false
    confirm.action = null
  }
}

onMounted(load)
</script>

<style scoped>
.theme-packs {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

/* .theme-meta / .theme-chip / .stat-error 在 Theme.vue 里是 scoped 样式，
   这里用同一套外观再声明一份，避免两页拼在一起显示成一串 */
.theme-meta {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 14px;
}
.theme-chip {
  padding: 4px 10px;
  border: 1px solid var(--border-soft);
  border-radius: 999px;
  background: var(--bg-muted);
  color: var(--text-soft);
  font-size: 12px;
}
.theme-chip.is-dirty {
  border-color: var(--primary-soft);
  color: var(--primary);
}
.stat-error {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 12px 0 0;
  color: var(--danger);
  font-size: 12px;
}

.pack-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 14px;
}

.pack-empty {
  padding: 24px;
  border: 1px dashed var(--border);
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  font-size: 13px;
  text-align: center;
}

.pack-card {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-card);
  overflow: hidden;
  transition: border-color 0.18s, box-shadow 0.18s;
}
.pack-card.is-active {
  border-color: var(--primary);
  box-shadow: 0 0 0 1px var(--primary-soft);
}

.pack-preview {
  aspect-ratio: 16 / 9;
  background: var(--bg-muted);
  border-bottom: 1px solid var(--border-soft);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}
.pack-preview img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.pack-preview-empty {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--text-light);
  font-size: 13px;
}

.pack-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 14px;
}

.pack-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pack-name {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}
.pack-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 7px;
  border: 1px solid var(--border);
  border-radius: 999px;
  font-size: 11px;
  color: var(--text-muted);
}
.pack-badge.is-active {
  border-color: var(--primary-soft);
  background: var(--accent-soft);
  color: var(--primary);
}

.pack-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 12px;
  color: var(--text-muted);
}
.pack-meta code {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--bg-muted);
  color: var(--text-soft);
}

.pack-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-soft);
}

.pack-actions {
  display: flex;
  gap: 8px;
  margin-top: auto;
  padding-top: 4px;
}
.btn.is-danger {
  color: var(--danger);
  border-color: var(--border);
}
.btn.is-danger:hover:not(:disabled) {
  background: rgba(217, 84, 77, 0.1);
  border-color: var(--danger);
}

.pack-tree {
  margin: 0;
  padding: 14px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
  color: var(--text-soft);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.7;
  overflow-x: auto;
}
</style>
