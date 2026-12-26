<template>
  <div class="float-buttons-form">
    <AttachmentLibrary
      v-model:visible="showLibrary"
      title="选择悬浮按钮图片"
      accept="image"
      @select="onLibrarySelect"
    />
    <input ref="buttonFileRef" type="file" accept="image/*" hidden @change="onButtonImageChange" />

    <div class="switch-row">
      <div>
        <div class="form-label">启用悬浮按钮</div>
        <p class="form-hint">在网站右侧显示悬浮按钮</p>
      </div>
      <FormCheckbox variant="switch" v-model="config.enabled" />
    </div>

    <template v-if="config.enabled">
      <div class="switch-row compact">
        <label class="form-label">显示返回顶部按钮</label>
        <FormCheckbox variant="switch" v-model="config.show_back_to_top" />
      </div>
      <div class="form-grid">
        <div class="form-item">
          <label class="form-label">按钮样式</label>
          <FormSelect v-model="config.style" :options="styleOptions" />
        </div>
        <div class="form-item">
          <label class="form-label">显示位置</label>
          <FormSelect v-model="config.position" :options="positionOptions" />
        </div>
      </div>

      <div class="float-btn-manager">
        <div class="manager-head">
          <span class="form-label">悬浮按钮管理</span>
          <button type="button" class="btn btn-sm" @click="addButton">
            <i class="bi bi-plus-lg" /> 添加
          </button>
        </div>
        <p v-if="!config.buttons.length" class="manager-empty">还没有自定义按钮，点击「添加」创建第一个。</p>
        <div v-for="(button, index) in config.buttons" :key="button.id" class="float-btn-item">
          <div class="float-btn-head">
            <strong>{{ button.name }}</strong>
            <div class="float-btn-actions">
              <button type="button" class="btn btn-sm" :disabled="index === 0" title="上移" @click="moveButton(index, 'up')">
                <i class="bi bi-arrow-up" />
              </button>
              <button
                type="button"
                class="btn btn-sm"
                :disabled="index === config.buttons.length - 1"
                title="下移"
                @click="moveButton(index, 'down')"
              ><i class="bi bi-arrow-down" /></button>
              <button type="button" class="btn btn-sm btn-danger" @click="removeButton(index)">删除</button>
            </div>
          </div>
          <div class="switch-row compact">
            <label class="form-label">启用</label>
            <FormCheckbox variant="switch" v-model="button.enabled" />
          </div>
          <div class="form-grid">
            <div class="form-item">
              <label class="form-label">按钮名称</label>
              <FormInput v-model="button.name" />
            </div>
            <div class="form-item">
              <label class="form-label">按钮图标</label>
              <FormInput v-model="button.icon" placeholder="例如：bi bi-qq" />
            </div>
          </div>
          <div class="form-item">
            <label class="form-label">按钮链接</label>
            <FormInput v-model="button.url" placeholder="输入按钮链接" />
          </div>
          <div class="form-item">
            <label class="form-label">按钮简介</label>
            <FormInput v-model="button.tooltip" placeholder="鼠标悬停时显示" />
          </div>
          <div class="form-item">
            <label class="form-label">悬浮图片</label>
            <FormInput v-model="button.image_url" placeholder="鼠标移到此处的图片" />
            <div class="image-actions">
              <button
                type="button"
                class="btn btn-sm"
                :disabled="uploading"
                @click="pickButtonImage(button.id)"
              ><i class="bi bi-upload" /> {{ uploading ? '上传中...' : '上传图片' }}</button>
              <button type="button" class="btn btn-sm" title="从附件库选择" @click="openButtonLibrary(button.id)">
                <i class="bi bi-folder2-open" /> 附件库
              </button>
              <button
                v-if="button.image_url"
                type="button"
                class="btn btn-sm btn-ghost"
                @click="button.image_url = ''"
              >移除</button>
            </div>
            <p class="form-hint">设置此处后，按钮链接将失效</p>
          </div>
        </div>
      </div>
    </template>

    <div v-if="!embedded" class="config-foot">
      <button type="button" class="btn btn-primary btn-sm" :disabled="saving" @click="save">
        <i class="bi bi-check2" /> {{ saving ? '保存中…' : '保存' }}
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import FormCheckbox from '@/components/form/FormCheckbox.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import FormInput from '@/components/form/FormInput.vue'
import AttachmentLibrary from '@/components/AttachmentLibrary.vue'
import { uploadAttachments } from '@/api/attachment'
import { useSiteStore } from '@/stores/site'
import { toast } from '@/utils/toast'

// embedded=true 时不显示自己的保存按钮，由外层（主题设置弹窗）调用 save()
const props = defineProps({ embedded: { type: Boolean, default: false } })

const siteStore = useSiteStore()
const THEME_KEY = 'Mellow_functions'

const styleOptions = [
  { value: 'rounded', label: '圆角按钮' },
  { value: 'square', label: '方形按钮' }
]
const positionOptions = [
  { value: 'center', label: '右侧居中' },
  { value: 'bottom', label: '右侧底部' }
]

function defaultConfig() {
  return { enabled: true, style: 'rounded', position: 'center', show_back_to_top: true, buttons: [] }
}

const config = ref(defaultConfig())
const saving = ref(false)

async function load() {
  const all = (await siteStore.load(true)) || {}
  const raw = all.float_buttons || {}
  config.value = {
    enabled: raw.enabled !== false,
    style: raw.style || 'rounded',
    position: raw.position || 'center',
    show_back_to_top: raw.show_back_to_top !== false,
    buttons: (raw.buttons || []).map((b) => ({ ...b }))
  }
}

async function save() {
  saving.value = true
  try {
    await siteStore.save(THEME_KEY, { float_buttons: config.value })
    toast.success('悬浮按钮已保存')
  } catch {
    toast.error('悬浮按钮保存失败')
  } finally {
    saving.value = false
  }
}

defineExpose({ save, load })

// 附件库 / 上传（共用隐藏 input，靠 id 定位按钮）
const showLibrary = ref(false)
const libraryButtonId = ref(0)
const buttonFileRef = ref(null)
const uploading = ref(false)
const uploadingButtonId = ref(0)

function openButtonLibrary(buttonId) {
  libraryButtonId.value = Number(buttonId) || 0
  showLibrary.value = true
}

function onLibrarySelect(urls = []) {
  const url = urls[0]
  if (!url) return
  const button = config.value.buttons.find((item) => item.id === libraryButtonId.value)
  if (button) button.image_url = url
  libraryButtonId.value = 0
  toast.success('图片已应用，记得点「保存」')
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
    const button = config.value.buttons.find((item) => item.id === uploadingButtonId.value)
    if (button) button.image_url = url
    toast.success('图片已上传，记得点「保存」')
  } catch {
    toast.error('图片上传失败')
  } finally {
    uploading.value = false
    uploadingButtonId.value = 0
  }
}

function addButton() {
  const buttons = config.value.buttons
  const newId = buttons.length > 0 ? Math.max(...buttons.map((b) => b.id)) + 1 : 1
  buttons.push({ id: newId, name: '新按钮', icon: 'bi bi-link', url: '', tooltip: '', enabled: true, content: '' })
}
function removeButton(index) { config.value.buttons.splice(index, 1) }
function moveButton(index, direction) {
  const buttons = config.value.buttons
  const target = direction === 'up' ? index - 1 : index + 1
  if (target < 0 || target >= buttons.length) return
  const temp = buttons[index]
  buttons[index] = buttons[target]
  buttons[target] = temp
}

onMounted(load)
</script>

<style scoped>
.float-buttons-form { display: flex; flex-direction: column; gap: 16px; }
.switch-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.switch-row.compact { padding: 4px 0; }
.form-label { display: block; margin-bottom: 6px; font-size: 13px; font-weight: 600; color: var(--text-soft); }
.form-hint { margin: 5px 0 0; font-size: 12px; color: var(--text-muted); }
.form-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.form-item { min-width: 0; }
.image-actions { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 8px; }
.float-btn-manager { margin-top: 8px; }
.manager-head { display: flex; justify-content: space-between; align-items: center; margin-bottom: 10px; }
.manager-head .form-label { margin-bottom: 0; }
.manager-empty { margin: 0 0 12px; font-size: 12px; color: var(--text-muted); }
.float-btn-item { background: var(--bg-muted); border: 1px solid var(--border-soft); border-radius: var(--radius); padding: 14px; margin-bottom: 12px; }
.float-btn-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 10px; }
.float-btn-head strong { font-size: 13px; }
.float-btn-actions { display: flex; gap: 4px; }
.config-foot { display: flex; justify-content: flex-end; }
@media (max-width: 720px) { .form-grid { grid-template-columns: 1fr; } }
</style>
