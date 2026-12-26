<template>
  <div class="theme-packs">
    <!-- 概览 -->
    <section class="card card-pad overview">
      <header class="overview-head">
        <div class="overview-title">
          <span class="eyebrow"><i class="bi bi-palette2" aria-hidden="true" /> 外观</span>
          <h2>主题管理</h2>
          <p>
            一个主题就是一套前端静态产物（<code>themes/&lt;key&gt;</code>）。启用后站点页面整套切换，
            后台固定使用自身界面、不受主题影响；未完成安装时始终使用内置主题（安装向导只在内置产物里）
          </p>
        </div>
        <div class="head-actions">
          <button class="btn btn-ghost btn-sm" :disabled="loading || busy" @click="load">
            <i class="bi bi-arrow-clockwise" /> 重新加载
          </button>
          <button
            class="btn btn-primary btn-sm"
            :disabled="loading || busy || !installed"
            :title="installed ? '上传 zip 主题包' : '站点尚未完成安装'"
            @click="pickFile"
          >
            <span v-if="uploading" class="spinner" />
            <i v-else class="bi bi-cloud-arrow-up" />
            {{ uploading ? '安装中…' : '上传主题包' }}
          </button>
        </div>
      </header>

      <p v-if="loadError" class="stat-error">
        <i class="bi bi-exclamation-circle" aria-hidden="true" />
        <span>{{ loadError }}</span>
      </p>

      <div class="stat-row">
        <div class="stat-tile is-brand">
          <span class="stat-icon"><i class="bi bi-check2-circle" aria-hidden="true" /></span>
          <div class="stat-text">
            <span class="stat-label">当前主题</span>
            <strong>{{ activeName }}</strong>
            <small><code>themes/{{ active }}</code></small>
          </div>
        </div>

        <div class="stat-tile">
          <span class="stat-icon"><i class="bi bi-window-stack" aria-hidden="true" /></span>
          <div class="stat-text">
            <span class="stat-label">已安装主题</span>
            <strong>{{ packs.length }} 个</strong>
            <small>内置 {{ builtinCount }} 个 · 外部 {{ packs.length - builtinCount }} 个</small>
          </div>
        </div>

        <div class="stat-tile">
          <span class="stat-icon"><i class="bi bi-box-seam" aria-hidden="true" /></span>
          <div class="stat-text">
            <span class="stat-label">包大小上限</span>
            <strong>{{ maxSizeLabel }}</strong>
            <small>zip 上传后自动解压到 themes/</small>
          </div>
        </div>
      </div>

      <p v-if="!installed" class="notice-strip">
        <i class="bi bi-info-circle" aria-hidden="true" />
        站点还没有完成安装，当前固定使用内置主题；完成安装后才能上传、启用外部主题包。
      </p>
    </section>

    <!-- 主题列表 -->
    <section class="card card-pad">
      <header class="section-head">
        <div>
          <h3 class="section-title">已安装主题</h3>
          <p class="section-desc">内置主题不可卸载；正在使用的主题需要先切换到其他主题才能卸载</p>
        </div>
        <span v-if="packs.length" class="count-pill">{{ packs.length }} 个可用</span>
      </header>

      <div v-if="loading && !packs.length" class="pack-grid">
        <div v-for="index in 2" :key="index" class="pack-card skeleton-card" aria-hidden="true">
          <div class="skeleton-preview" />
          <div class="pack-body">
            <span class="skeleton-line is-title" />
            <span class="skeleton-line" />
            <span class="skeleton-line is-short" />
          </div>
        </div>
      </div>

      <div v-else-if="!packs.length" class="pack-empty">
        <span class="empty-icon"><i class="bi bi-window-stack" aria-hidden="true" /></span>
        <strong>还没有可用主题</strong>
        <p>上传一个 zip 主题包，或把主题目录放到 <code>themes/</code> 下后点「重新加载」</p>
        <button class="btn btn-sm" :disabled="!installed || busy" @click="pickFile">
          <i class="bi bi-cloud-arrow-up" /> 上传主题包
        </button>
      </div>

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
              暂无预览图
            </span>
            <span v-if="pack.active" class="pack-flag is-active">
              <i class="bi bi-broadcast" aria-hidden="true" /> 使用中
            </span>
            <span v-else-if="pack.builtin" class="pack-flag">内置</span>
          </div>

          <div class="pack-body">
            <div class="pack-title-row">
              <h4 class="pack-name">{{ pack.name }}</h4>
            </div>

            <p class="pack-meta">
              <span class="meta-item"><i class="bi bi-hash" aria-hidden="true" /><code>{{ pack.key }}</code></span>
              <span class="meta-item"><i class="bi bi-tag" aria-hidden="true" />{{ versionLabel(pack) }}</span>
              <span v-if="pack.author" class="meta-item"><i class="bi bi-person" aria-hidden="true" />{{ pack.author }}</span>
            </p>

            <p class="pack-desc">{{ pack.description || '暂无说明' }}</p>

            <div class="pack-actions">
              <button
                class="btn btn-primary btn-sm"
                :disabled="pack.active || busy || !installed"
                @click="onActivate(pack)"
              >
                <span v-if="activating === pack.key" class="spinner" />
                <i v-else :class="pack.active ? 'bi bi-check2-circle' : 'bi bi-play-fill'" />
                {{ pack.active ? '已启用' : '启用' }}
              </button>
              <button
                v-if="pack.active && settingsFields(pack).length"
                class="btn btn-sm"
                :disabled="busy"
                :title="`${pack.name} 主题设置`"
                @click="openSettings(pack)"
              >
                <i class="bi bi-sliders2" /> 设置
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

      <div class="guide-grid">
        <ol class="guide-list">
          <li>
            <span class="step-no">1</span>
            <div>
              <strong>准备目录</strong>
              <small>主题根目录放 <code>theme.json</code> 清单、<code>dist/</code> 前端产物，以及固定命名的预览图 <code>screenshot.png</code>。</small>
            </div>
          </li>
          <li>
            <span class="step-no">2</span>
            <div>
              <strong>上传安装</strong>
              <small>把整个目录压成 zip（不超过 {{ maxSizeLabel }}），在右上角上传；同名主题会询问是否覆盖。</small>
            </div>
          </li>
          <li>
            <span class="step-no">3</span>
            <div>
              <strong>启用切换</strong>
              <small>点「启用」写入 <code>SYSTEM_THEME_PACK</code>，前台刷新即整站换肤；回滚只需切回内置主题。</small>
            </div>
          </li>
        </ol>

        <pre class="pack-tree">themes/aurora/
├── theme.json      # 清单：key / name / version / description / author / entry
├── screenshot.png  # 预览图（固定文件名，放主题根目录）
└── dist/           # 前端产物目录（默认 dist，可用 entry 改名）
    ├── index.html
    └── static/...
</pre>
      </div>

      <p class="form-hint">
        主题包只能解压到 <code>themes/&lt;key&gt;/</code>，不允许绝对路径、<code>..</code>、符号链接；
        单个包不超过 {{ maxSizeLabel }}。启用后如需回滚，切回「Mellow（内置）」即可。
        <code>/auth/login</code>、<code>/auth/register</code>、<code>/auth/forgot</code> 与安装向导由系统统一提供，不受主题切换影响；
        主题可以自带登录弹窗或自有路径的认证页，但不能占用这些系统地址。清单里的 <code>auth_pages</code> 已废弃。
      </p>
    </section>

    <!-- 主题设置：字段由主题清单 theme.json 的 settings 声明，值存站点配置 theme_settings[key] -->
    <AdminFormDialog
      v-model:visible="settingsDialog.visible"
      :title="`${settingsPack?.name || '主题'} 设置`"
      icon="bi bi-sliders2"
      :width="settingsWidth"
      :confirm-text="editableFields.length ? '保存设置' : '关闭'"
      :loading="savingSettings"
      @confirm="saveSettings"
    >
      <p v-if="settingsPack?.settings?.description" class="settings-desc">
        {{ settingsPack.settings.description }}
      </p>
      <div v-if="!settingsFields(settingsPack).length" class="settings-empty">
        该主题没有声明设置项。
      </div>
      <div v-else class="form-grid">
        <template v-for="field in settingsFields(settingsPack)" :key="field.key || field.label">
          <div v-if="field.type === 'component'" class="form-item is-component">
            <label class="form-label">{{ field.label || field.key }}</label>
            <SiteLayoutForm
              v-if="field.component === 'sidebar'"
              :ref="(el) => { sidebarFormRef = el }"
              sidebar-only
              embedded
            />
            <FloatButtonsForm
              v-else-if="field.component === 'float-buttons'"
              :ref="(el) => { floatButtonsFormRef = el }"
              embedded
            />
            <div v-else class="settings-empty">暂不支持的内置编辑器：{{ field.component }}</div>
            <p v-if="field.hint" class="form-hint">{{ field.hint }}</p>
          </div>
          <div v-else-if="field.type === 'link'" class="form-item">
            <button type="button" class="btn" @click="goSettingLink(field.url)">
              <i class="bi bi-box-arrow-up-right" /> {{ field.label }}
            </button>
            <p v-if="field.hint" class="form-hint">{{ field.hint }}</p>
          </div>
          <div v-else class="form-item">
            <label class="form-label">{{ field.label || field.key }}</label>
            <FormCheckbox
              v-if="field.type === 'switch'"
              v-model="settingsValues[field.key]"
              variant="switch"
              :label="String(settingsValues[field.key] ? '开启' : '关闭')"
            />
            <FormSelect
              v-else-if="field.type === 'select'"
              v-model="settingsValues[field.key]"
              :options="field.options || []"
              :placeholder="field.placeholder || '请选择'"
            />
            <FormTextarea
              v-else-if="field.type === 'textarea'"
              v-model="settingsValues[field.key]"
              :placeholder="field.placeholder || ''"
              rows="4"
            />
            <FormInput
              v-else
              v-model="settingsValues[field.key]"
              :type="field.type === 'number' ? 'number' : field.type === 'color' ? 'color' : 'text'"
              :placeholder="field.placeholder || ''"
            />
            <p v-if="field.hint" class="form-hint">{{ field.hint }}</p>
          </div>
        </template>
      </div>
    </AdminFormDialog>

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
 * 主题管理（/admin/themes）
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
import { useRouter } from 'vue-router'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import AdminFormDialog from '@/components/AdminFormDialog.vue'
import SiteLayoutForm from '@/components/SiteLayoutForm.vue'
import FloatButtonsForm from '@/components/FloatButtonsForm.vue'
import FormInput from '@/components/form/FormInput.vue'
import FormTextarea from '@/components/form/FormTextarea.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import FormCheckbox from '@/components/form/FormCheckbox.vue'
import { useSiteStore } from '@/stores/site'
import {
  activateThemePack,
  getThemePacks,
  installThemePack,
  removeThemePack
} from '@/api/theme.js'
import { toast } from '@/utils/toast'
import { isAdminPath, siteEntryUrl } from '@/auth/paths.js'

const router = useRouter()
const siteStore = useSiteStore()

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

// 主题设置：schema 来自主题清单，值存在站点配置 theme_settings[主题 key]
const settingsPack = ref(null)
const settingsDialog = reactive({ visible: false })
const settingsValues = reactive({})
const savingSettings = ref(false)
const sidebarFormRef = ref(null)
const floatButtonsFormRef = ref(null)

function settingsFields(pack) {
  return Array.isArray(pack?.settings?.fields) ? pack.settings.fields : []
}

const editableFields = computed(() => settingsFields(settingsPack.value).filter((field) => field.type !== 'link'))
const componentFields = computed(() => editableFields.value.filter((field) => field.type === 'component'))
const plainFields = computed(() => editableFields.value.filter((field) => field.type !== 'component'))
// 内嵌编辑器（如侧边栏画布）需要更宽的弹窗
const settingsWidth = computed(() => (componentFields.value.length ? '1020px' : '560px'))

function fieldDefault(field) {
  if (field.default !== undefined && field.default !== null) return field.default
  if (field.type === 'switch') return false
  return ''
}

async function openSettings(pack) {
  settingsPack.value = pack
  sidebarFormRef.value = null
  floatButtonsFormRef.value = null
  for (const key of Object.keys(settingsValues)) delete settingsValues[key]
  try {
    const config = (await siteStore.load(true)) || {}
    const saved = config.theme_settings?.[pack.key] || {}
    for (const field of settingsFields(pack)) {
      if (field.type === 'link') continue
      const value = saved[field.key]
      settingsValues[field.key] = value === undefined || value === null ? fieldDefault(field) : value
    }
  } catch {
    toast.warning('站点配置读取失败，已使用主题默认值')
    for (const field of settingsFields(pack)) {
      if (field.type !== 'link') settingsValues[field.key] = fieldDefault(field)
    }
  }
  settingsDialog.visible = true
}

function goSettingLink(url) {
  settingsDialog.visible = false
  if (!url) return
  // 主题自带的设置页在站点应用里，必须整页跳过去；后台地址仍走 SPA
  if (isAdminPath(url)) router.push(url)
  else window.location.assign(siteEntryUrl(url))
}

async function saveSettings() {
  if (!editableFields.value.length) {
    settingsDialog.visible = false
    return
  }
  savingSettings.value = true
  try {
    let savedPlain = false
    if (plainFields.value.length) {
      // siteStore.save 以主题 key 的原始数据为基底合并，不会写入 SITE_INFO 字段
      const latest = (await siteStore.loadRaw('Mellow_functions')) || {}
      await siteStore.save('Mellow_functions', {
        theme_settings: {
          ...(latest.theme_settings || {}),
          [settingsPack.value.key]: { ...settingsValues }
        }
      })
      savedPlain = true
    }
    // 内嵌编辑器自己负责保存（如 Mellow 的个性侧边栏 / 悬浮按钮）
    for (const field of componentFields.value) {
      if (field.component === 'sidebar') await sidebarFormRef.value?.save()
      if (field.component === 'float-buttons') await floatButtonsFormRef.value?.save()
    }
    siteStore.invalidate()
    settingsDialog.visible = false
    if (savedPlain || !componentFields.value.length) toast.success('主题设置已保存')
  } catch (err) {
    toast.error(err?.msg || '主题设置保存失败')
  } finally {
    savingSettings.value = false
  }
}

const maxSizeLabel = computed(() => `${Math.round(maxSize.value / (1 << 20))}MB`)

const builtinCount = computed(() => packs.value.filter((pack) => pack.builtin).length)

const activeName = computed(() => {
  const item = packs.value.find((pack) => pack.key === active.value)
  return item?.name || active.value || '—'
})

// 内置主题的 version 是「内置」，外部主题统一显示成 vX.Y.Z
function versionLabel(pack) {
  const version = String(pack.version || '').trim()
  if (!version) return '—'
  return version === '内置' ? '内置' : `v${version}`
}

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

/* ---------- 概览 ---------- */
.overview-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.overview-title {
  max-width: 780px;
}

.eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  padding: 3px 9px;
  border: 1px solid var(--accent-ring);
  border-radius: 999px;
  background: var(--accent-wash);
  color: var(--primary);
  font-size: 11px;
  letter-spacing: 0.08em;
}

.overview-title h2 {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: 0.01em;
  color: var(--text);
}

.overview-title p {
  margin: 8px 0 0;
  color: var(--text-muted);
  font-size: 13px;
  line-height: 1.75;
}

.overview-title p code,
.form-hint code,
.guide-list code {
  padding: 1px 5px;
  border-radius: var(--radius-xs);
  background: var(--bg-muted);
  color: var(--text-soft);
  font-size: 12px;
}

.head-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.stat-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 12px;
  margin-top: 18px;
}

.stat-tile {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  background: var(--bg-muted);
}

.stat-tile.is-brand {
  border-color: var(--accent-ring);
  background: linear-gradient(135deg, var(--accent-wash), var(--bg-card));
}

.stat-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  flex: none;
  border: 1px solid var(--border);
  border-radius: 50%;
  background: var(--bg-card);
  color: var(--primary);
  font-size: 17px;
}

.stat-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.stat-label {
  color: var(--text-light);
  font-size: 11px;
  letter-spacing: 0.06em;
}

.stat-text strong {
  color: var(--text);
  font-size: 15px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-text small {
  color: var(--text-muted);
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-text small code {
  background: transparent;
  padding: 0;
}

.notice-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 14px 0 0;
  padding: 10px 12px;
  border: 1px solid var(--gold-line);
  border-radius: var(--radius-sm);
  background: var(--gold-wash);
  color: var(--text-soft);
  font-size: 12.5px;
}

.stat-error {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 12px 0 0;
  color: var(--danger);
  font-size: 12px;
}

/* ---------- 列表 ---------- */
.section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
}

.section-desc {
  margin: 6px 0 0;
  color: var(--text-muted);
  font-size: 12.5px;
  line-height: 1.7;
}

.count-pill {
  padding: 3px 10px;
  border: 1px solid var(--border-soft);
  border-radius: 999px;
  background: var(--bg-muted);
  color: var(--text-muted);
  font-size: 12px;
  white-space: nowrap;
}

.pack-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 16px;
  margin-top: 16px;
}

.pack-card {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  overflow: hidden;
  transition: border-color 0.18s, box-shadow 0.18s, transform 0.18s;
}

.pack-card:hover {
  transform: translateY(-2px);
  box-shadow: var(--shadow);
}

.pack-card.is-active {
  border-color: var(--primary);
  box-shadow: 0 0 0 1px var(--accent-ring), var(--shadow-sm);
}

.pack-preview {
  position: relative;
  aspect-ratio: 16 / 10;
  background:
    repeating-linear-gradient(45deg, var(--border-soft), var(--border-soft) 8px, var(--border) 8px, var(--border) 16px);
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
  flex-direction: column;
  align-items: center;
  gap: 6px;
  color: var(--text-light);
  font-size: 12px;
}

.pack-preview-empty i {
  font-size: 26px;
  opacity: 0.7;
}

.pack-flag {
  position: absolute;
  top: 10px;
  right: 10px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 9px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--bg-overlay);
  color: var(--text-soft);
  font-size: 11px;
  backdrop-filter: blur(4px);
}

.pack-flag.is-active {
  border-color: var(--primary);
  background: var(--primary);
  color: var(--primary-contrast);
}

.pack-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 14px 16px 16px;
  flex: 1;
}

.pack-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.pack-name {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
}

.pack-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
  margin: 0;
  color: var(--text-muted);
  font-size: 12px;
}

.meta-item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.meta-item i {
  font-size: 11px;
  color: var(--text-light);
}

.pack-meta code {
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  background: var(--bg-muted);
  color: var(--text-soft);
}

.pack-desc {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  margin: 0;
  color: var(--text-soft);
  font-size: 13px;
  line-height: 1.65;
  min-height: 2.6em;
}

.pack-actions {
  display: flex;
  gap: 8px;
  margin-top: auto;
  padding-top: 6px;
}

.pack-actions .btn {
  flex: 1;
  justify-content: center;
}

.btn.is-danger {
  color: var(--danger);
  border-color: var(--border);
}

.btn.is-danger:hover:not(:disabled) {
  background: var(--accent-wash);
  border-color: var(--danger);
}

/* ---------- 空态 / 骨架 ---------- */
.pack-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  margin-top: 16px;
  padding: 36px 20px;
  border: 1px dashed var(--border);
  border-radius: var(--radius-lg);
  background: var(--bg-muted);
  text-align: center;
}

.empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 54px;
  height: 54px;
  border: 1px solid var(--border);
  border-radius: 50%;
  background: var(--bg-card);
  color: var(--text-light);
  font-size: 24px;
}

.pack-empty strong {
  color: var(--text);
  font-size: 14px;
}

.pack-empty p {
  margin: 0 0 6px;
  color: var(--text-muted);
  font-size: 12.5px;
}

.pack-empty code {
  padding: 1px 5px;
  border-radius: var(--radius-xs);
  background: var(--bg-card);
}

.skeleton-card {
  pointer-events: none;
}

.skeleton-preview,
.skeleton-line {
  background: linear-gradient(90deg, var(--border-soft), var(--border), var(--border-soft));
  background-size: 200% 100%;
  animation: skeleton-shine 1.4s ease-in-out infinite;
}

.skeleton-preview {
  aspect-ratio: 16 / 10;
  border-bottom: 1px solid var(--border-soft);
}

.skeleton-line {
  display: block;
  height: 12px;
  border-radius: var(--radius-xs);
}

.skeleton-line.is-title {
  width: 46%;
  height: 16px;
}

.skeleton-line.is-short {
  width: 64%;
}

@keyframes skeleton-shine {
  from { background-position: 200% 0; }
  to { background-position: -200% 0; }
}

/* ---------- 结构说明 ---------- */
.guide-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 0.95fr);
  gap: 16px;
  margin-top: 16px;
  align-items: start;
}

.guide-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.guide-list li {
  display: flex;
  gap: 12px;
  padding: 12px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  background: var(--bg-muted);
}

.step-no {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  flex: none;
  border-radius: 50%;
  background: var(--accent-soft);
  color: var(--primary-deep);
  font-size: 12px;
  font-weight: 600;
}

.guide-list strong {
  display: block;
  margin-bottom: 3px;
  color: var(--text);
  font-size: 13px;
}

.guide-list small {
  display: block;
  color: var(--text-muted);
  font-size: 12.5px;
  line-height: 1.7;
}

.pack-tree {
  margin: 0;
  padding: 16px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  background: var(--bg-muted);
  color: var(--text-soft);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.8;
  overflow-x: auto;
}

.form-hint {
  margin: 14px 0 0;
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.75;
}
.settings-desc {
  margin: 0 0 14px;
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.7;
}
.settings-empty {
  padding: 24px 0;
  color: var(--text-muted);
  font-size: 13px;
  text-align: center;
}
.settings-desc + .form-grid .form-hint {
  margin-top: 5px;
}
.form-item.is-component .form-label {
  margin-bottom: 8px;
}
.form-item.is-component .layout-form {
  gap: 10px;
}
.form-grid {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.form-item .form-label {
  display: block;
  margin-bottom: 6px;
  font-size: 12px;
  font-weight: 600;
}
.form-item input[type='color'] {
  width: 72px;
  height: 34px;
  padding: 2px;
}

@media (max-width: 880px) {
  .guide-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 560px) {
  .overview-head {
    flex-direction: column;
  }

  .head-actions {
    width: 100%;
  }

  .head-actions .btn {
    flex: 1;
    justify-content: center;
  }

  .pack-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
