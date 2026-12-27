<template>
  <div class="functions-page">
    <header class="functions-head">
      <div>
        <h1 class="functions-title">站点功能设置</h1>
        <p class="functions-desc">个性侧边栏与右侧悬浮按钮已内置在 Mellow，保存后前台立即生效</p>
      </div>
      <div class="functions-actions">
        <button type="button" class="btn" :disabled="loading || saving" @click="load">
          <i class="bi bi-arrow-clockwise" /> 刷新
        </button>
        <button type="button" class="btn btn-primary" :disabled="loading || saving || !canEdit" @click="save">
          <i class="bi bi-check2" /> {{ saving ? '保存中…' : '保存设置' }}
        </button>
      </div>
    </header>

    <p v-if="!isAdminUser" class="functions-notice">仅站点管理员可查看与修改这两项配置。</p>
    <p v-else-if="!canEdit" class="functions-notice">配置读取失败，请检查接口或点击刷新重试。</p>

    <!-- ============ 个性侧边栏 ============ -->
    <section class="card functions-card">
      <div class="card-head">
        <div>
          <h2 class="card-title">个性侧边栏</h2>
          <p class="card-desc">管理前台右侧栏的模块、顺序、标题与内容</p>
        </div>
        <FormCheckbox v-model="sidebar.enabled" variant="switch" :disabled="!canEdit" label="启用" />
      </div>

      <p v-if="!sidebar.enabled" class="functions-notice is-inline">
        已关闭：前台整栏不渲染，模块配置仍保留，随时可重新打开。
      </p>

      <div class="side-list">
        <template v-for="(module, index) in sidebar.modules" :key="module.id">
          <div
            class="side-card"
            :class="{ 'is-hidden': module.visible === false, 'is-editing': editingId === module.id }"
          >
            <div class="side-card-main" @click="toggleEditor(module.id)">
              <i :class="moduleIcon(module)" />
              <div class="side-card-text">
                <strong>{{ moduleTitle(module) }}</strong>
                <span>{{ moduleTypeMeta(module.type).name }}<template v-if="module.visible === false"> · 已隐藏</template></span>
              </div>
            </div>
            <div class="side-card-actions">
              <button type="button" :title="module.visible === false ? '显示' : '隐藏'" :disabled="!canEdit" @click="toggleVisible(module)">
                <i :class="module.visible === false ? 'bi bi-eye-slash' : 'bi bi-eye'" />
              </button>
              <button type="button" title="上移" :disabled="!canEdit || index === 0" @click="moveModule(index, -1)">
                <i class="bi bi-arrow-up" />
              </button>
              <button type="button" title="下移" :disabled="!canEdit || index === sidebar.modules.length - 1" @click="moveModule(index, 1)">
                <i class="bi bi-arrow-down" />
              </button>
              <button type="button" :title="editingId === module.id ? '收起属性' : '编辑属性'" :disabled="!canEdit" @click="toggleEditor(module.id)">
                <i class="bi bi-sliders" />
              </button>
              <button type="button" class="is-danger" title="删除" :disabled="!canEdit" @click="removeModule(index)">
                <i class="bi bi-trash3" />
              </button>
            </div>
          </div>

          <!-- 模块属性：就地展开，不依赖弹窗 -->
          <div v-if="editingId === module.id" class="module-editor">
            <div class="form-grid">
              <div class="form-item">
                <label class="form-label">模块类型</label>
                <FormSelect
                  :model-value="module.type"
                  :options="SIDEBAR_TYPE_OPTIONS"
                  :disabled="!canEdit"
                  @update:model-value="(value) => changeModuleType(module, value)" />
              </div>
              <div class="form-item">
                <label class="form-label">标题</label>
                <FormInput
                  v-model="module.title"
                  :disabled="!canEdit"
                  :placeholder="moduleTypeDefaults(module.type).title || '使用类型默认标题'" />
              </div>
            </div>

            <div class="form-grid">
              <div class="form-item">
                <label class="form-label">图标（bootstrap-icons）</label>
                <div class="icon-field">
                  <i class="icon-field-preview" :class="module.icon || 'bi bi-question-circle'" />
                  <FormInput v-model="module.icon" :disabled="!canEdit" placeholder="bi bi-shuffle" />
                  <a
                    class="icon-field-link"
                    href="https://icons.getbootstrap.com/"
                    target="_blank"
                    rel="noopener noreferrer"
                    title="去 Bootstrap Icons 官网查找并复制类名"
                  ><i class="bi bi-box-arrow-up-right" /></a>
                </div>
              </div>
              <div v-if="supportsField(module.type, 'limit')" class="form-item">
                <label class="form-label">显示条数</label>
                <FormInput v-model.number="module.limit" type="number" min="1" max="100" :disabled="!canEdit" />
              </div>
            </div>

            <div v-if="supportsField(module.type, 'moreUrl')" class="form-grid">
              <div class="form-item">
                <label class="form-label">「更多」文案</label>
                <FormInput v-model="module.moreText" :disabled="!canEdit" placeholder="留空则显示「更多」" />
              </div>
              <div class="form-item">
                <label class="form-label">「更多」链接</label>
                <FormInput v-model="module.moreUrl" :disabled="!canEdit" placeholder="站内路径或完整网址" />
              </div>
            </div>

            <div v-if="supportsField(module.type, 'content')" class="form-item">
              <label class="form-label">自定义内容（HTML）</label>
              <FormTextarea
                v-model="module.content"
                :disabled="!canEdit"
                rows="5"
                placeholder="<p>这里可以写公告、友链或任意 HTML</p>" />
              <p class="form-hint">原样渲染到前台，请只粘贴可信内容</p>
            </div>

            <div v-if="supportsField(module.type, 'items')" class="links-box">
              <div class="links-head">
                <span class="form-label">链接列表</span>
                <button type="button" class="btn btn-sm" :disabled="!canEdit" @click="addLink(module)">
                  <i class="bi bi-plus-lg" /> 添加链接
                </button>
              </div>
              <p v-if="!module.items.length" class="form-hint">还没有链接</p>
              <div v-for="(link, linkIndex) in module.items" :key="linkIndex" class="link-row">
                <FormInput v-model="link.name" :disabled="!canEdit" placeholder="名称" />
                <FormInput v-model="link.icon" :disabled="!canEdit" placeholder="bi bi-link" />
                <FormInput v-model="link.url" :disabled="!canEdit" placeholder="/about 或 https://…" />
                <FormSelect v-model="link.target" :options="TARGET_OPTIONS" :disabled="!canEdit" />
                <button type="button" class="icon-btn" title="删除" :disabled="!canEdit" @click="removeLink(module, linkIndex)">
                  <i class="bi bi-trash3" />
                </button>
              </div>
            </div>

            <div class="flags">
              <label class="flag">
                <FormCheckbox v-model="module.visible" :disabled="!canEdit" />
                <span>前台显示该模块</span>
              </label>
              <label class="flag">
                <FormCheckbox v-model="module.collapsible" :disabled="!canEdit" />
                <span>允许访客折叠</span>
              </label>
              <label v-if="module.collapsible" class="flag">
                <FormCheckbox v-model="module.collapsed" :disabled="!canEdit" />
                <span>默认折叠</span>
              </label>
            </div>
          </div>
        </template>
      </div>

      <div class="side-add">
        <FormSelect v-model="newModuleType" :options="SIDEBAR_TYPE_OPTIONS" :disabled="!canEdit" />
        <button type="button" class="btn btn-sm" :disabled="!canEdit" @click="addModule">
          <i class="bi bi-plus-lg" /> 添加模块
        </button>
        <button type="button" class="btn btn-sm" :disabled="!canEdit" @click="resetSidebar">
          <i class="bi bi-arrow-counterclockwise" /> 恢复默认
        </button>
      </div>
    </section>

    <!-- ============ 悬浮按钮 ============ -->
    <section class="card functions-card">
      <div class="card-head">
        <div>
          <h2 class="card-title">右侧悬浮按钮</h2>
          <p class="card-desc">管理前台右侧悬浮按钮与返回顶部入口</p>
        </div>
        <FormCheckbox v-model="floatButtons.enabled" variant="switch" :disabled="!canEdit" label="启用" />
      </div>

      <template v-if="floatButtons.enabled">
        <div class="switch-row">
          <span class="form-label">显示返回顶部按钮</span>
          <FormCheckbox v-model="floatButtons.show_back_to_top" variant="switch" :disabled="!canEdit" />
        </div>

        <div class="form-grid">
          <div class="form-item">
            <label class="form-label">按钮样式</label>
            <FormSelect v-model="floatButtons.style" :options="STYLE_OPTIONS" :disabled="!canEdit" />
          </div>
          <div class="form-item">
            <label class="form-label">显示位置</label>
            <FormSelect v-model="floatButtons.position" :options="POSITION_OPTIONS" :disabled="!canEdit" />
          </div>
        </div>

        <div class="manager-head">
          <span class="form-label">自定义按钮</span>
          <button type="button" class="btn btn-sm" :disabled="!canEdit" @click="addButton">
            <i class="bi bi-plus-lg" /> 添加按钮
          </button>
        </div>
        <p v-if="!floatButtons.buttons.length" class="form-hint">还没有自定义按钮，点击「添加按钮」创建第一个。</p>

        <div v-for="(button, index) in floatButtons.buttons" :key="button.id" class="float-btn-item">
          <div class="float-btn-head">
            <strong>{{ button.name || '未命名按钮' }}</strong>
            <div class="float-btn-actions">
              <button type="button" class="icon-btn" title="上移" :disabled="!canEdit || index === 0" @click="moveButton(index, -1)">
                <i class="bi bi-arrow-up" />
              </button>
              <button type="button" class="icon-btn" title="下移" :disabled="!canEdit || index === floatButtons.buttons.length - 1" @click="moveButton(index, 1)">
                <i class="bi bi-arrow-down" />
              </button>
              <button type="button" class="icon-btn is-danger" title="删除" :disabled="!canEdit" @click="removeButton(index)">
                <i class="bi bi-trash3" />
              </button>
            </div>
          </div>

          <div class="switch-row is-compact">
            <span class="form-label">启用</span>
            <FormCheckbox v-model="button.enabled" variant="switch" :disabled="!canEdit" />
          </div>

          <div class="form-grid">
            <div class="form-item">
              <label class="form-label">按钮名称</label>
              <FormInput v-model="button.name" :disabled="!canEdit" />
            </div>
            <div class="form-item">
              <label class="form-label">按钮图标</label>
              <FormInput v-model="button.icon" :disabled="!canEdit" placeholder="例如：bi bi-qq" />
            </div>
          </div>

          <div class="form-item">
            <label class="form-label">按钮链接</label>
            <FormInput v-model="button.url" :disabled="!canEdit" placeholder="输入按钮链接" />
          </div>
          <div class="form-item">
            <label class="form-label">按钮简介</label>
            <FormInput v-model="button.tooltip" :disabled="!canEdit" placeholder="鼠标悬停时显示" />
          </div>
          <div class="form-item">
            <label class="form-label">悬浮图片</label>
            <FormInput v-model="button.image_url" :disabled="!canEdit" placeholder="鼠标移到此处的图片地址" />
            <div class="image-actions">
              <button type="button" class="btn btn-sm" :disabled="!canEdit || uploading" @click="pickButtonImage(button.id)">
                <i class="bi bi-upload" /> {{ uploading ? '上传中…' : '上传图片' }}
              </button>
              <button type="button" class="btn btn-sm" :disabled="!canEdit" @click="openButtonLibrary(button.id)">
                <i class="bi bi-folder2-open" /> 附件库
              </button>
              <button v-if="button.image_url" type="button" class="btn btn-sm" :disabled="!canEdit" @click="button.image_url = ''">
                移除
              </button>
            </div>
            <p class="form-hint">设置悬浮图片后，按钮链接将失效（点击改为预览图片）</p>
          </div>
        </div>
      </template>

      <div class="functions-foot">
        <button type="button" class="btn btn-primary" :disabled="loading || saving || !canEdit" @click="save">
          <i class="bi bi-check2" /> {{ saving ? '保存中…' : '保存设置' }}
        </button>
      </div>
    </section>

    <AttachmentLibrary
      v-model:visible="showLibrary"
      title="选择悬浮按钮图片"
      accept="image"
      @select="onLibrarySelect"
    />
    <input ref="buttonFileRef" type="file" accept="image/*" hidden @change="onButtonImageChange" />
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { storeToRefs } from 'pinia'
import FormCheckbox from '@/components/form/FormCheckbox.vue'
import FormInput from '@/components/form/FormInput.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import FormTextarea from '@/components/form/FormTextarea.vue'
import AttachmentLibrary from '@/components/AttachmentLibrary.vue'
import { useSiteStore } from '@/stores/site'
import { useUserStore } from '@/stores/user'
import { isAdmin } from '@/utils/helper'
import { saveConfig } from '@/api/config'
import { uploadAttachments } from '@/api/attachment'
import { toast } from '@/utils/toast'
import {
  SIDEBAR_TYPES,
  createSidebarModule,
  defaultSidebarConfig,
  normalizeSidebarConfig,
  sidebarModuleIcon,
  sidebarModuleTitle,
  sidebarTypeMeta
} from '@/utils/sidebar'

/**
 * Mellow 内置的站点功能设置（/manage/functions）
 *
 * 原 admin「主题管理 → Mellow 设置」里的个性侧边栏与右侧悬浮按钮，
 * 现在直接由 Mellow 自己维护，仍读写 config 表的 Mellow_functions，
 * 因此侧边栏（SidebarRight）与悬浮按钮（FloatButtons）的渲染逻辑无需改动。
 * 仅站点管理员可见与保存（后端 config/save 同样校验 root 权限）。
 */
const THEME_KEY = 'Mellow_functions'
const TARGET_OPTIONS = [
  { value: 'internal', label: '站内' },
  { value: 'external', label: '站外' }
]
const STYLE_OPTIONS = [
  { value: 'rounded', label: '圆角按钮' },
  { value: 'square', label: '方形按钮' }
]
const POSITION_OPTIONS = [
  { value: 'center', label: '右侧居中' },
  { value: 'bottom', label: '右侧底部' }
]
const SIDEBAR_TYPE_OPTIONS = SIDEBAR_TYPES.map((item) => ({ value: item.value, label: item.name }))

const siteStore = useSiteStore()
const userStore = useUserStore()
const { user } = storeToRefs(userStore)
const isAdminUser = computed(() => isAdmin(user.value))

const loading = ref(false)
const saving = ref(false)
const loadFailed = ref(false)
const canEdit = computed(() => isAdminUser.value && !loadFailed.value)
const editingId = ref(0)
const newModuleType = ref('html')

const sidebar = reactive(defaultSidebarConfig())
const floatButtons = ref(defaultFloatButtons())

function defaultFloatButtons() {
  return { enabled: true, style: 'rounded', position: 'center', show_back_to_top: true, buttons: [] }
}

async function load() {
  if (!isAdminUser.value) return
  loading.value = true
  loadFailed.value = false
  try {
    const raw = (await siteStore.loadRaw(THEME_KEY)) || {}
    const normalized = normalizeSidebarConfig(raw.sidebar)
    sidebar.enabled = normalized.enabled
    sidebar.modules = normalized.modules

    const fb = raw.float_buttons || {}
    floatButtons.value = {
      enabled: fb.enabled !== false,
      style: fb.style || 'rounded',
      position: fb.position || 'center',
      show_back_to_top: fb.show_back_to_top !== false,
      buttons: (Array.isArray(fb.buttons) ? fb.buttons : []).map((b) => ({ ...b }))
    }
  } catch {
    loadFailed.value = true
    toast.error('站点功能配置读取失败')
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!canEdit.value || saving.value) return
  saving.value = true
  try {
    // 以该 key 的最新完整 JSON 为基底合并，避免覆盖主题其它配置
    const latest = (await siteStore.loadRaw(THEME_KEY)) || {}
    await saveConfig(THEME_KEY, {
      ...latest,
      sidebar: { enabled: sidebar.enabled, modules: sidebar.modules },
      float_buttons: floatButtons.value
    })
    await siteStore.invalidate()
    toast.success('站点功能设置已保存')
  } catch (err) {
    toast.error(err?.msg || '站点功能设置保存失败')
  } finally {
    saving.value = false
  }
}

/* ===== 侧边栏模块 ===== */
function moduleTitle(module) {
  return sidebarModuleTitle(module)
}
function moduleIcon(module) {
  return sidebarModuleIcon(module)
}
function supportsField(type, key) {
  return sidebarTypeMeta(type).fields.includes(key)
}
function moduleTypeMeta(type) {
  return sidebarTypeMeta(type)
}
function moduleTypeDefaults(type) {
  return sidebarTypeMeta(type).defaults || {}
}

function toggleEditor(id) {
  if (!canEdit.value) return
  editingId.value = editingId.value === id ? 0 : id
}
function toggleVisible(module) {
  module.visible = module.visible === false
}
function moveModule(index, delta) {
  const target = index + delta
  const list = sidebar.modules
  if (target < 0 || target >= list.length) return
  const temp = list[index]
  list[index] = list[target]
  list[target] = temp
}
function removeModule(index) {
  const removed = sidebar.modules[index]
  sidebar.modules.splice(index, 1)
  if (editingId.value === removed?.id) editingId.value = 0
}
function addModule() {
  const module = createSidebarModule(newModuleType.value, sidebar.modules)
  sidebar.modules.push(module)
  editingId.value = module.id
}
function resetSidebar() {
  const fresh = defaultSidebarConfig()
  sidebar.enabled = fresh.enabled
  sidebar.modules = fresh.modules
  editingId.value = 0
}
function changeModuleType(module, type) {
  const fresh = createSidebarModule(type, sidebar.modules)
  Object.assign(module, { ...fresh, id: module.id })
}
function addLink(module) {
  module.items.push({ id: Date.now(), name: '', icon: 'bi bi-link-45deg', url: '', target: 'internal' })
}
function removeLink(module, index) {
  module.items.splice(index, 1)
}

/* ===== 悬浮按钮 ===== */
const showLibrary = ref(false)
const libraryButtonId = ref(0)
const buttonFileRef = ref(null)
const uploading = ref(false)
const uploadingButtonId = ref(0)

function addButton() {
  const buttons = floatButtons.value.buttons
  const newId = buttons.reduce((max, b) => Math.max(max, Number(b.id) || 0), 0) + 1
  buttons.push({ id: newId, name: '新按钮', icon: 'bi bi-link', url: '', tooltip: '', image_url: '', enabled: true })
}
function removeButton(index) {
  floatButtons.value.buttons.splice(index, 1)
}
function moveButton(index, delta) {
  const list = floatButtons.value.buttons
  const target = index + delta
  if (target < 0 || target >= list.length) return
  const temp = list[index]
  list[index] = list[target]
  list[target] = temp
}
function openButtonLibrary(buttonId) {
  libraryButtonId.value = Number(buttonId) || 0
  showLibrary.value = true
}
function onLibrarySelect(urls = []) {
  const url = urls[0]
  if (!url) return
  const button = floatButtons.value.buttons.find((b) => b.id === libraryButtonId.value)
  if (button) button.image_url = url
  libraryButtonId.value = 0
  toast.success('图片已应用，记得点「保存设置」')
}
function pickButtonImage(buttonId) {
  uploadingButtonId.value = Number(buttonId) || 0
  buttonFileRef.value?.click()
}
async function onButtonImageChange(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  if (!file.type.startsWith('image/')) {
    toast.warning('请选择图片文件')
    return
  }
  if (file.size > 5 * 1024 * 1024) {
    toast.warning('图片不能超过 5MB')
    return
  }
  uploading.value = true
  try {
    const fd = new FormData()
    fd.append('files', file)
    const res = await uploadAttachments(fd)
    const url = res.data?.results?.[0]?.full_url || res.data?.results?.[0]?.url || ''
    if (!url) throw new Error('empty')
    const button = floatButtons.value.buttons.find((b) => b.id === uploadingButtonId.value)
    if (button) button.image_url = url
    toast.success('图片已上传，记得点「保存设置」')
  } catch {
    toast.error('图片上传失败')
  } finally {
    uploading.value = false
    uploadingButtonId.value = 0
  }
}

onMounted(load)
</script>

<style scoped>
.functions-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
  max-width: 980px;
  margin: 0 auto;
  padding: 20px 16px 40px;
}
.functions-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}
.functions-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  color: var(--text);
}
.functions-desc {
  margin: 6px 0 0;
  font-size: 13px;
  color: var(--text-muted);
}
.functions-actions {
  display: flex;
  gap: 8px;
}
.functions-notice {
  margin: 0;
  padding: 10px 14px;
  border-radius: var(--radius-sm, 8px);
  background: color-mix(in srgb, var(--warning) 12%, transparent);
  color: var(--warning);
  font-size: 13px;
}
.functions-notice.is-inline {
  margin-bottom: 14px;
}
.functions-card {
  padding: 20px;
}
.card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
}
.card-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  color: var(--text);
}
.card-desc {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--text-muted);
}
.form-label {
  display: block;
  margin-bottom: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-soft);
}
.form-hint {
  margin: 5px 0 0;
  font-size: 12px;
  color: var(--text-muted);
}
.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 12px;
}
.form-item {
  min-width: 0;
}
.icon-field {
  display: flex;
  align-items: center;
  gap: 6px;
}
.icon-field-preview {
  width: 34px;
  height: 34px;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs, 6px);
  color: var(--primary);
  background: var(--bg-muted);
}
.icon-field-link {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex-shrink: 0;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs, 6px);
  color: var(--text-muted);
}
.icon-field-link:hover {
  color: var(--primary);
}

.side-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.side-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm, 8px);
  background: var(--bg-muted);
}
.side-card.is-hidden {
  opacity: 0.6;
}
.side-card.is-editing {
  border-color: var(--primary);
}
.side-card-main {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  cursor: pointer;
  flex: 1;
}
.side-card-main > i {
  width: 32px;
  height: 32px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-xs, 6px);
  color: var(--primary);
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  font-size: 15px;
  flex-shrink: 0;
}
.side-card-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.side-card-text strong {
  font-size: 13px;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.side-card-text span {
  font-size: 11px;
  color: var(--text-muted);
}
.side-card-actions,
.float-btn-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}
.side-card-actions button,
.icon-btn {
  width: 30px;
  height: 30px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs, 6px);
  background: var(--bg-card);
  color: var(--text-muted);
  cursor: pointer;
}
.side-card-actions button:hover:not(:disabled),
.icon-btn:hover:not(:disabled) {
  color: var(--primary);
  border-color: var(--primary);
}
.side-card-actions button.is-danger:hover:not(:disabled),
.icon-btn.is-danger:hover:not(:disabled) {
  color: var(--danger);
  border-color: var(--danger);
}
button:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.module-editor {
  margin: -4px 0 8px;
  padding: 16px;
  border: 1px solid color-mix(in srgb, var(--primary) 30%, var(--border));
  border-radius: var(--radius-sm, 8px);
  background: var(--bg-muted);
}
.links-box {
  margin: 12px 0;
}
.links-head,
.manager-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 10px;
}
.links-head .form-label,
.manager-head .form-label {
  margin-bottom: 0;
}
.link-row {
  display: grid;
  grid-template-columns: 1fr 1fr 1.4fr 110px 30px;
  gap: 6px;
  margin-bottom: 6px;
}
.flags {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  margin-top: 12px;
}
.flag {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--text-soft);
  cursor: pointer;
}
.side-add {
  display: flex;
  gap: 8px;
  margin-top: 14px;
  flex-wrap: wrap;
}
.side-add :deep(.form-select) {
  min-width: 180px;
}

.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin: 12px 0;
}
.switch-row.is-compact {
  margin: 8px 0;
}
.switch-row .form-label {
  margin-bottom: 0;
}
.float-btn-item {
  padding: 14px;
  margin-bottom: 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm, 8px);
  background: var(--bg-muted);
}
.float-btn-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 8px;
}
.float-btn-head strong {
  font-size: 13px;
  color: var(--text);
}
.image-actions {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 8px;
}
.functions-foot {
  display: flex;
  justify-content: flex-end;
  margin-top: 18px;
}

@media (max-width: 720px) {
  .form-grid,
  .link-row {
    grid-template-columns: 1fr;
  }
}
</style>
