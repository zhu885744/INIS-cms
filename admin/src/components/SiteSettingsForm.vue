<template>
  <div class="site-settings">
    <!-- 附件库（站点 LOGO / favicon 选择已有图片） -->
    <AttachmentLibrary
      v-model:visible="showLibrary"
      :title="libraryTitle"
      accept="image"
      @select="onLibrarySelect"
    />

    <!-- 网站基本信息 -->
    <section class="card card-pad">
      <header class="config-head">
        <div>
          <h3 class="config-title">网站基本信息</h3>
          <p class="config-desc">标题、描述、LOGO、图标与建站日期，前台头部与浏览器标签均取用这里的值</p>
        </div>
      </header>

      <div class="form-grid">
        <div class="form-item">
          <label class="form-label">网站标题</label>
          <FormInput v-model="globalConfig.title" placeholder="输入您的网站标题" />
          <p class="form-hint">显示在前台左栏顶部、浏览器标签与页脚版权处</p>
        </div>
        <div class="form-item">
          <label class="form-label">网站关键词</label>
          <FormInput v-model="globalConfig.keyword" placeholder="输入关键词，用逗号分隔" />
          <p class="form-hint">写入页面 meta keywords，多个关键词用逗号分隔</p>
        </div>
      </div>

      <div class="form-item">
        <label class="form-label">网站描述</label>
        <FormInput v-model="globalConfig.description" placeholder="输入您的网站描述" />
        <p class="form-hint">写入页面 meta description，同时显示在前台左栏标题下方</p>
      </div>

      <div class="form-item">
        <label class="form-label">网站 LOGO</label>
        <div class="input-group">
          <FormInput v-model="globalConfig.avatar" placeholder="输入 LOGO URL" />
          <button type="button" class="btn btn-sm" title="从附件库选择" @click="openLibrary('avatar')">
            <i class="bi bi-folder2-open" /> 附件库
          </button>
        </div>
        <p class="form-hint">
          显示在前台左栏顶部（标题上方）、登录页与手机端顶栏；建议用透明底的方形或横向图片，留空则不显示
        </p>
      </div>

      <div class="form-item">
        <label class="form-label">网站图标</label>
        <div class="input-group">
          <FormInput v-model="globalConfig.favicon" placeholder="输入 favicon URL" />
          <button type="button" class="btn btn-sm" title="从附件库选择" @click="openLibrary('favicon')">
            <i class="bi bi-folder2-open" /> 附件库
          </button>
        </div>
        <p class="form-hint">
          浏览器标签页图标（favicon，支持 .ico / .png / .svg），留空则用主题默认的 /favicon.ico；
          改完刷新一次页面即可看到
        </p>
      </div>

      <div class="form-item">
        <label class="form-label">建站日期</label>
        <FormInput type="date" :value="formatDate(globalConfig.date)" @change="handleDateChange" />
        <p class="form-hint">网站的建立日期</p>
      </div>
    </section>

    <!-- 备案信息 -->
    <section class="card card-pad">
      <header class="config-head">
        <div>
          <h3 class="config-title">备案信息</h3>
          <p class="config-desc">页脚展示的 ICP 与公安联网备案信息</p>
        </div>
      </header>
      <div class="form-grid">
        <div class="form-item">
          <label class="form-label">ICP 备案编号</label>
          <FormInput v-model="globalConfig.copy.code" placeholder="输入 ICP 备案编号" />
        </div>
        <div class="form-item">
          <label class="form-label">ICP 备案链接</label>
          <FormInput v-model="globalConfig.copy.link" placeholder="输入备案链接" />
        </div>
        <div class="form-item">
          <label class="form-label">公安联网备案编号</label>
          <FormInput v-model="globalConfig.police.code" placeholder="输入公安联网备案编号" />
        </div>
        <div class="form-item">
          <label class="form-label">公安备案链接</label>
          <FormInput v-model="globalConfig.police.link" placeholder="输入公安备案链接" />
        </div>
      </div>
    </section>

    <!-- 登录协议 -->
    <section class="card card-pad">
      <header class="config-head">
        <div>
          <h3 class="config-title">登录协议提示配置</h3>
          <p class="config-desc">登录 / 注册 / 找回密码弹窗中的协议勾选提示</p>
        </div>
      </header>
      <div class="switch-row">
        <div>
          <div class="form-label">启用登录协议提示</div>
          <p class="form-hint">在登录/注册/找回密码弹窗中显示协议同意提示</p>
        </div>
        <FormCheckbox variant="switch" v-model="globalConfig.auth_dialog_agreement.enabled" />
      </div>
      <template v-if="globalConfig.auth_dialog_agreement.enabled">
        <div class="form-item">
          <label class="form-label">用户协议内容</label>
          <FormTextarea v-model="globalConfig.auth_dialog_agreement.user_agreement_content" rows="4" />
        </div>
        <div class="form-item">
          <label class="form-label">隐私协议内容</label>
          <FormTextarea v-model="globalConfig.auth_dialog_agreement.privacy_agreement_content" rows="4" />
        </div>
      </template>
    </section>

    <!-- 保存 -->
    <section class="card card-pad">
      <div class="config-foot">
        <span class="save-hint">
          修改后需点击保存才会写入配置，前台会立即读取最新值；导航菜单与个性侧边栏分别在系统配置的「菜单设置」「个性侧边栏」里调整
        </span>
        <button class="btn" :disabled="saving" @click="resetGlobalConfig">重置</button>
        <button class="btn btn-primary" :disabled="saving" @click="saveGlobalConfig">
          {{ saving ? '保存中...' : '保存网站设置' }}
        </button>
      </div>
    </section>
  </div>
</template>

<script setup>
import FormCheckbox from '@/components/form/FormCheckbox.vue'
import FormTextarea from '@/components/form/FormTextarea.vue'
import FormInput from '@/components/form/FormInput.vue'
import { ref, onMounted, computed } from 'vue'
import AttachmentLibrary from '@/components/AttachmentLibrary.vue'
import { useSiteStore } from '@/stores/site'
import { toast } from '@/utils/toast'

const siteStore = useSiteStore()

// 附件库：选择已上传图片作为站点 LOGO / favicon
const showLibrary = ref(false)
const libraryKey = ref('avatar')
const libraryTitle = computed(() => (libraryKey.value === 'favicon' ? '选择网站图标' : '选择网站 LOGO'))

function openLibrary(key) {
  libraryKey.value = key
  showLibrary.value = true
}

function onLibrarySelect(urls = []) {
  const url = urls[0]
  if (!url) return
  globalConfig.value[libraryKey.value] = url
  toast.success('图片已应用，记得点「保存」')
}

// 全局配置
const globalConfig = ref(defaultConfig())

function defaultConfig() {
  return {
    title: '',
    description: '',
    keyword: '',
    avatar: '',
    favicon: '',
    date: Math.floor(Date.now() / 1000).toString(),
    copy: { code: '', link: 'https://beian.miit.gov.cn/#/Integrated/index' },
    police: { code: '', link: 'https://beian.mps.gov.cn/#/query/webSearch' },
    auth_dialog_agreement: {
      enabled: true,
      user_agreement_content: '用户协议\n\n欢迎使用我们的服务！请仔细阅读以下用户协议。\n\n1. 服务条款\n您必须年满13周岁才能使用本服务。\n\n2. 账户安全\n您有责任维护账户密码的安全性。\n\n3. 用户行为规范\n请勿发布违法或侵犯他人权益的内容。',
      privacy_agreement_content: '隐私协议\n\n我们重视您的隐私。\n\n1. 收集的信息\n我们可能收集您的账户信息和使用数据。\n\n2. 信息使用\n用于提供和改进服务。\n\n3. 信息共享\n我们不会向第三方出售您的个人信息。'
    }
  }
}

const saving = ref(false)

// 格式化日期
function formatDate(timestamp) {
  if (!timestamp) return ''
  const date = new Date(parseInt(timestamp) * 1000)
  return date.toISOString().split('T')[0]
}

function handleDateChange(event) {
  const dateStr = event.target.value
  globalConfig.value.date = dateStr
    ? Math.floor(new Date(dateStr).getTime() / 1000).toString()
    : Math.floor(Date.now() / 1000).toString()
}

// 获取全局配置（force 保证进入后台时拿到的是最新值，避免覆盖后台刚改的内容）
async function getGlobalConfig() {
  try {
    const config = (await siteStore.load(true)) || {}
    const base = defaultConfig()
    globalConfig.value = {
      title: config.title || '',
      description: config.description || '',
      keyword: config.keyword || '',
      avatar: config.avatar || '',
      favicon: config.favicon || '',
      date: config.date || base.date,
      copy: { code: config.copy?.code || '', link: config.copy?.link || base.copy.link },
      police: { code: config.police?.code || '', link: config.police?.link || base.police.link },
      auth_dialog_agreement: {
        enabled: config.auth_dialog_agreement?.enabled !== false,
        user_agreement_content: config.auth_dialog_agreement?.user_agreement_content || base.auth_dialog_agreement.user_agreement_content,
        privacy_agreement_content: config.auth_dialog_agreement?.privacy_agreement_content || base.auth_dialog_agreement.privacy_agreement_content
      }
      // 悬浮按钮 / 个性侧边栏已内置在 Mellow 的 /manage/functions，导航菜单由 SiteMenuForm 管理，
      // 本表单不再读写，保存时靠各 key 的原始数据合并原样保留
    }
  } catch {
    toast.error('获取网站设置失败')
  }
}

// 保存全局配置
async function saveGlobalConfig() {
  saving.value = true
  try {
    // 站点通用信息（跨主题）与主题专属配置分开存：
    // store.save 会以各 key 的原始数据为基底合并，并剔除不属于该 key 的字段，
    // 不会把 SITE_INFO 字段写回 Mellow_functions，也不会抹掉别的后台页面写入的键。
    const siteFields = [
      'title', 'description', 'keyword', 'avatar', 'favicon', 'date',
      'copy', 'police', 'auth_dialog_agreement'
    ]
    const sitePatch = {}
    siteFields.forEach((key) => { sitePatch[key] = globalConfig.value[key] })
    await siteStore.save('SITE_INFO', sitePatch)
    toast.success('网站设置保存成功')
  } catch {
    toast.error('网站设置保存失败')
  } finally {
    saving.value = false
  }
}

// 重置为默认值（仅本地，需保存才生效）
function resetGlobalConfig() {
  globalConfig.value = defaultConfig()
}

onMounted(getGlobalConfig)
</script>

<style scoped>
.site-settings {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

/* 卡片头（与 /admin/system 其它模块保持一致） */
.config-head {
  margin-bottom: 16px;
}
.config-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}
.config-desc {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--text-muted);
}
.config-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 0;
}
.save-hint {
  margin-right: auto;
  font-size: 12px;
  color: var(--text-muted);
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0 12px;
}
.form-hint {
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-muted);
}
.form-hint code {
  background: var(--bg-muted);
  padding: 1px 5px;
  border-radius: calc(var(--radius-xs) / 2);
  color: var(--primary-deep);
  font-size: 11px;
}

/* 输入框 + 附件库按钮同行 */
.input-group {
  display: flex;
  align-items: center;
  gap: 8px;
}
.input-group .input {
  flex: 1;
  min-width: 0;
}
.input-group .btn {
  flex-shrink: 0;
}

/* 图片字段下方的操作按钮（上传 / 附件库 / 移除） */
.image-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 8px;
}

.code-textarea {
  font-family: var(--font-mono);
  font-size: 12px;
}

/* 开关 */
.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 14px;
  background: var(--bg-muted);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  margin-bottom: 14px;
}
.switch-row .form-label {
  margin-bottom: 0;
}
.switch-row .form-hint {
  margin-top: 2px;
}
.switch-row.compact {
  padding: 8px 14px;
  min-height: auto;
}
.switch {
  position: relative;
  display: inline-block;
  width: 40px;
  height: 22px;
  flex-shrink: 0;
  cursor: pointer;
}
.switch input {
  opacity: 0;
  width: 0;
  height: 0;
}
.switch-slider {
  position: absolute;
  inset: 0;
  background: var(--border);
  border-radius: 999px;
  transition: 0.2s;
}
.switch-slider::before {
  content: '';
  position: absolute;
  width: 16px;
  height: 16px;
  left: 3px;
  top: 3px;
  background: var(--switch-knob, #fff);
  border-radius: 50%;
  transition: 0.2s;
}
.switch input:checked + .switch-slider {
  background: var(--primary);
}
.switch input:checked + .switch-slider::before {
  transform: translateX(18px);
}
.switch input:focus-visible + .switch-slider {
  outline: 2px solid var(--primary-soft);
  outline-offset: 2px;
}

@media (max-width: 720px) {
  .form-grid {
    grid-template-columns: 1fr;
  }
  .config-foot {
    flex-wrap: wrap;
  }
  .save-hint {
    width: 100%;
    margin-right: 0;
  }
}
</style>
