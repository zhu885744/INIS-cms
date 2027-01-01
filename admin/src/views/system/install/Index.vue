<template>
  <div class="install-page">
    <div class="install-box">
      <header class="install-head">
        <span class="install-logo">INIS</span>
        <div class="install-head-text">
          <h1 class="install-title">安装向导</h1>
          <p class="install-sub">INIS-CMS系统 · 按提示完成初始化即可开始使用</p>
        </div>
      </header>

      <!-- 已安装 / 刚装完：只给出入口 -->
      <div v-if="finished" class="card card-pad install-done">
        <i class="bi bi-check-circle-fill install-done-icon" />
        <p class="install-done-title">{{ installed ? '系统已完成安装' : '安装完成，可以开始使用了' }}</p>
        <p class="install-done-hint">
          {{
            installed
              ? '如需重新安装，请把 config/app.toml 的 installed 改为 false 后重启服务。'
              : '安装完成。请使用你在「初始化数据」步骤里创建的管理员账号登录，密码即当时填写的那个。'
          }}
        </p>
        <div class="install-done-actions">
          <a class="btn btn-primary" href="/">进入首页</a>
          <a class="btn" href="/auth/login">登录后台</a>
        </div>
      </div>

      <template v-else>
        <!-- 步骤条 -->
        <ol class="install-steps">
          <li
            v-for="item in steps"
            :key="item.step"
            class="install-steps-item"
            :class="{ 'is-done': current > item.step, 'is-active': current === item.step }"
          >
            <span class="install-steps-dot">
              <i v-if="current > item.step" class="bi bi-check-lg" />
              <template v-else>{{ item.step }}</template>
            </span>
            <span class="install-steps-label">{{ item.label }}</span>
          </li>
        </ol>

        <div class="card card-pad install-panel">
          <!-- 1. 环境检查 -->
          <section v-if="current === 1" class="install-step">
            <p class="install-desc">
              先确认运行环境与安装状态：安装状态取 <code>config/app.toml</code> 的 <code>installed</code> 开关，<code>false</code> 表示尚未安装（同时要求 <code>config/database.toml</code> 已生成）。
            </p>

            <ul class="install-env">
              <li v-for="item in envList" :key="item.label">
                <span class="install-env-label">{{ item.label }}</span>
                <b class="install-env-value">{{ item.value }}</b>
              </li>
            </ul>

            <div class="form-item">
              <span class="form-label">安装令牌</span>
              <FormInput
                v-model="installToken"
                type="password"
                placeholder="服务端启动日志里打印的 install_token"
                autocomplete="off" />
            </div>

            <div class="install-actions">
              <button
                class="btn"
                :class="{ 'is-load': loading }"
                type="button"
                :disabled="loading"
                @click="check(true)"
              >
                <i class="bi bi-arrow-clockwise" /> 重新检测
              </button>
              <button class="btn btn-primary" type="button" :disabled="loading || installed" @click="current = 2">
                下一步：配置数据库 <i class="bi bi-arrow-right" />
              </button>
            </div>
          </section>

          <!-- 2. 数据库配置 -->
          <section v-else-if="current === 2" class="install-step">
            <p class="install-desc">
              填写 MySQL 连接信息（数据库需提前创建好空库），验证通过后会写入
              <code>config/database.toml</code>。
            </p>

            <form class="install-form" @submit.prevent="connectDB">
              <label class="form-item">
                <span class="form-label">主机地址</span>
                <FormInput v-model="form.hostname" type="text" required placeholder="localhost" />
              </label>
              <label class="form-item">
                <span class="form-label">端口</span>
                <FormInput v-model="form.hostport" type="number" required placeholder="3306" />
              </label>
              <label class="form-item">
                <span class="form-label">数据库名</span>
                <FormInput v-model="form.database" type="text" required placeholder="需提前创建" />
              </label>
              <label class="form-item">
                <span class="form-label">用户名</span>
                <FormInput v-model="form.username" type="text" required autocomplete="off" />
              </label>
              <label class="form-item">
                <span class="form-label">密码</span>
                <FormInput
                  v-model="form.password"
                  type="password"
                  required
                  autocomplete="new-password" />
              </label>
              <!-- 用 div 而不是 label：SelectMenu 的触发器是 button，
                   label 会把点击再转发一次，导致下拉刚打开就被关掉 -->
              <div class="form-item">
                <span class="form-label">字符集</span>
                <FormSelect v-model="form.charset" :options="CHARSET_OPTIONS" />
              </div>

              <button
                class="btn btn-primary btn-block"
                :class="{ 'is-load': loading }"
                type="submit"
                :disabled="loading"
              >
                连接数据库并保存配置
              </button>
            </form>
          </section>

          <!-- 3. 初始化数据 + 创建管理员 -->
          <section v-else-if="current === 3" class="install-step">
            <p class="install-desc">
              接下来会创建全部数据表，并按你填写的账号密码创建超级管理员；邮箱必填，昵称可选。账号密码请务必记住，系统不会再次显示。
            </p>

            <form class="install-form" @submit.prevent="initDB">
              <label class="form-item">
                <span class="form-label">管理员账号</span>
                <FormInput
                  v-model="admin.account"
                  type="text"
                  required
                  autocomplete="off"
                  placeholder="4-32 位字母或数字" />
              </label>
              <label class="form-item">
                <span class="form-label">管理员昵称（可选）</span>
                <FormInput
                  v-model="admin.nickname"
                  type="text"
                  maxlength="32"
                  autocomplete="off"
                  placeholder="留空默认「系统管理员」" />
              </label>
              <label class="form-item">
                <span class="form-label">管理员邮箱 *</span>
                <FormInput
                  v-model="admin.email"
                  type="email"
                  required
                  maxlength="128"
                  autocomplete="off"
                  placeholder="请输入管理员邮箱" />
              </label>
              <label class="form-item">
                <span class="form-label">管理员密码</span>
                <FormInput
                  v-model="admin.password"
                  type="password"
                  required
                  autocomplete="new-password"
                  placeholder="8-32 位，含字母和数字" />
              </label>
              <label class="form-item is-full">
                <span class="form-label">确认密码</span>
                <FormInput
                  v-model="admin.confirm"
                  type="password"
                  required
                  autocomplete="new-password"
                  placeholder="再输入一次管理员密码" />
              </label>

              <ul class="install-tips is-full">
                <li><i class="bi bi-person-badge" /> 这个账号拥有全部后台权限，请勿与他人共用</li>
                <li><i class="bi bi-database-add" /> 已存在的表不会重复创建，可放心执行</li>
                <li><i class="bi bi-clock-history" /> 首次初始化可能需要十几秒，请勿关闭页面</li>
              </ul>

              <button
                class="btn btn-primary btn-block"
                :class="{ 'is-load': loading }"
                type="submit"
                :disabled="loading"
              >
                创建管理员并初始化数据库
              </button>
            </form>
          </section>

          <!-- 4. 完成安装 -->
          <section v-else class="install-step">
            <p class="install-desc">
              最后一步：把 <code>config/app.toml</code> 的 <code>installed</code> 置为 <code>true</code>，完成后即可正常访问站点。
            </p>
            <ul class="install-tips">
              <li><i class="bi bi-shield-lock" /> 写入后安装接口会自动关闭（返回 412），无需再手动处理</li>
            </ul>
            <button
              class="btn btn-success btn-block"
              :class="{ 'is-load': loading }"
              type="button"
              :disabled="loading"
              @click="lock"
            >
              完成安装
            </button>
          </section>

          <p v-if="message.text" class="install-message" :class="`is-${message.type}`">
            <i :class="message.icon" /> {{ message.text }}
          </p>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
import FormSelect from '@/components/form/FormSelect.vue'
import FormInput from '@/components/form/FormInput.vue'
/**
 * 安装向导（/install）
 *
 * 未安装时后端 Install 中间件会把首页 302 到这里（见 app/common/middleware/install.go）。
 * 本页只调用 /dev/install/*，**不使用任何 /api 接口**：
 * 未安装时 /api 会被中间件整体拦住（412），加载站点数据只会产生无意义的报错
 * （所以 App.vue 也在本路由跳过 siteStore.load）。
 *
 * 与老版 public/install.html 的步骤完全一致：检查 → 连接数据库 → 初始化 → 完成。
 */
import { computed, onMounted, reactive, ref } from 'vue'
import { installCheck, installConnectDB, installInfo, installInitDB, installLock } from '@/api/install'
import { useUserStore } from '@/stores/user'
import { clearLocalAuthData } from '@/utils/authDialog'

// 新站点安装前后可能是同一浏览器：本地残留旧站的 token 会在装完第一次进首页时
// 被 check-token 判成「登录态异常」，弹 require manual clear 的框。安装完成即清掉。
function clearStaleSession() {
  useUserStore().clear()
  clearLocalAuthData()
}

const steps = [
  { step: 1, label: '环境检查' },
  { step: 2, label: '数据库配置' },
  { step: 3, label: '初始化数据' },
  { step: 4, label: '完成安装' }
]

// 数据库字符集（统一走 SelectMenu，不用浏览器原生 select）
const CHARSET_OPTIONS = [
  { value: 'utf8mb4', label: 'utf8mb4（推荐）' },
  { value: 'utf8', label: 'utf8' },
  { value: 'gbk', label: 'gbk' }
]

const current = ref(1)
const loading = ref(false)
// installed：后端告诉我们「已经装过了」；locked：本次刚刚完成安装
const installed = ref(false)
const locked = ref(false)
// installToken：安装令牌（服务端启动日志里打印，安装页必填）
const installToken = ref('')
// admin：安装时由用户自行创建的管理员账号与密码（不随机生成、不回显）
const admin = reactive({ account: '', nickname: '', email: '', password: '', confirm: '' })

const form = reactive({
  hostname: 'localhost',
  hostport: 3306,
  database: '',
  username: '',
  password: '',
  charset: 'utf8mb4'
})

const message = reactive({ type: '', text: '', icon: '' })

// 运行环境信息（第一步展示用，不参与安装流程；取不到就显示 —）
const env = reactive({ goos: '', goarch: '', go: '', inis: '', cpu: 0 })
const checked = ref(false)

/** finished - 结束态（已安装或刚装完）：不再显示步骤 */
const finished = computed(() => installed.value || locked.value)

/** 第一步展示的环境清单 */
const envList = computed(() => [
  { label: '操作系统', value: env.goos || '—' },
  { label: '系统架构', value: env.goarch || '—' },
  { label: 'Go 版本', value: env.go || '—' },
  { label: '程序版本', value: env.inis || '—' },
  { label: 'CPU 核数', value: env.cpu ? String(env.cpu) : '—' },
  {
    label: '安装状态',
    value: !checked.value
      ? '检测中…'
      : installed.value
        ? '已完成安装'
        : '待安装（installed = false）'
  }
])

/** 读取运行环境信息（后端 /dev/install 的 INDEX，返回 system 字段） */
async function loadEnv() {
  try {
    const res = await installInfo(installToken.value)
    const system = res?.data?.system || {}
    env.goos = system.GOOS || ''
    env.goarch = system.GOARCH || ''
    env.go = system.go || ''
    env.inis = system.inis || ''
    env.cpu = Number(system.NumCPU || 0)
  } catch {
    // 只是展示信息，失败不影响安装流程
  }
}

function showMessage(text, type = 'info') {
  const icons = {
    success: 'bi bi-check-circle',
    danger: 'bi bi-exclamation-triangle',
    info: 'bi bi-info-circle'
  }
  message.type = type
  message.text = text
  message.icon = icons[type] || icons.info
}

/** 检查安装状态：data 为 true 表示已安装（config/app.toml 的 installed 为 true） */
async function check(manual = false) {
  if (loading.value) return

  // 顺带刷新环境信息：填好安装令牌后点「重新检测」，环境面板也能一起更新
  loadEnv()

  loading.value = true
  try {
    const res = await installCheck(installToken.value)
    checked.value = true

    // 远程安装未填 / 填错令牌：后端返回 code=403 + 提示，不是「环境检查失败」
    if (res?.code === 403) {
      showMessage(res?.msg || '远程安装需要安装令牌', 'danger')
      return
    }

    if (res?.data) {
      clearStaleSession()
      installed.value = true
      showMessage('系统已完成安装', 'success')
      return
    }

    // 停在第一步：让用户看清环境与安装状态，点「下一步」再进入数据库配置
    current.value = 1
    showMessage(manual ? '安装状态正常，可以继续安装' : '环境检测完成，可以继续安装', 'success')
  } catch (err) {
    showMessage(err?.msg || '检查失败：请确认服务已正常启动后重试', 'danger')
  } finally {
    loading.value = false
  }
}

/** 连接数据库并写入 config/database.toml */
async function connectDB() {
  if (loading.value) return

  loading.value = true
  showMessage('')
  try {
    const res = await installConnectDB({ ...form }, installToken.value)
    if (res?.code === 200) {
      current.value = 3
      showMessage('数据库连接成功，配置已保存', 'success')
      return
    }
    showMessage(res?.msg || '数据库连接失败', 'danger')
  } catch (err) {
    showMessage(err?.msg || '数据库连接失败，请检查填写的信息', 'danger')
  } finally {
    loading.value = false
  }
}

/** 初始化数据表 + 创建安装页指定的超级管理员 */
async function initDB() {
  if (loading.value) return

  const account = admin.account.trim()
  if (!/^[A-Za-z0-9]{4,32}$/.test(account)) {
    showMessage('管理员账号需为 4-32 位字母或数字', 'danger')
    return
  }
  const nickname = admin.nickname.trim() || '系统管理员'
  if (nickname.length > 32) {
    showMessage('管理员昵称不能超过 32 字符', 'danger')
    return
  }
  const email = admin.email.trim()
  if (!email) {
    showMessage('请填写管理员邮箱', 'danger')
    return
  }
  if (email.length > 128 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    showMessage('管理员邮箱格式不正确或超过 128 字符', 'danger')
    return
  }
  if (admin.password.length < 8 || admin.password.length > 32) {
    showMessage('管理员密码长度需为 8-32 位', 'danger')
    return
  }
  if (!/[A-Za-z]/.test(admin.password) || !/[0-9]/.test(admin.password)) {
    showMessage('管理员密码需同时包含字母和数字', 'danger')
    return
  }
  if (admin.password !== admin.confirm) {
    showMessage('两次输入的密码不一致', 'danger')
    return
  }

  loading.value = true
  showMessage('正在初始化，请稍候…', 'info')
  try {
    const res = await installInitDB(
      {
        admin_account: account,
        admin_password: admin.password,
        admin_email: email,
        admin_nickname: nickname
      },
      installToken.value
    )
    if (res?.code === 200) {
      current.value = 4
      showMessage('数据库初始化成功，管理员账号已创建', 'success')
      return
    }
    showMessage(res?.msg || '数据库初始化失败', 'danger')
  } catch (err) {
    showMessage(err?.msg || '数据库初始化失败，请查看服务端日志', 'danger')
  } finally {
    loading.value = false
  }
}

/** 写入安装状态（installed = true），完成安装 */
async function lock() {
  if (loading.value) return

  loading.value = true
  showMessage('')
  try {
    const res = await installLock(installToken.value)
    if (res?.code === 200) {
      clearStaleSession()
      locked.value = true
      showMessage('安装完成', 'success')
      return
    }
    showMessage(res?.msg || '写入安装状态失败', 'danger')
  } catch (err) {
    showMessage(err?.msg || '写入安装状态失败，请查看服务端日志', 'danger')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  loadEnv()
  check()
})
</script>

<style scoped>
/* 安装页独立于所有布局：自己撑满视口并居中 */
.install-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px 16px;
  background: var(--bg);
}
.install-box {
  width: 100%;
  max-width: 560px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

/* ---------- 头部品牌 ---------- */
.install-head {
  display: flex;
  align-items: center;
  gap: 14px;
}
.install-logo {
  flex-shrink: 0;
  width: 52px;
  height: 52px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-lg);
  background: linear-gradient(135deg, var(--primary), var(--primary-deep));
  color: var(--primary-deep-contrast, #fff);
  font-family: var(--font-serif);
  font-size: 15px;
  font-weight: 700;
  letter-spacing: 0.5px;
}
.install-title {
  margin: 0;
  font-family: var(--font-serif);
  font-size: 20px;
  font-weight: 700;
  color: var(--text);
}
.install-sub {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--text-muted);
}

/* ---------- 步骤条 ---------- */
.install-steps {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  align-items: center;
  gap: 6px;
}
.install-steps-item {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  color: var(--text-muted);
  font-size: 12px;
}
.install-steps-dot {
  flex-shrink: 0;
  width: 24px;
  height: 24px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  border: 1px solid var(--border);
  background: var(--bg-card);
  font-size: 12px;
  font-weight: 600;
  transition: color 0.2s, background-color 0.2s, border-color 0.2s;
}
.install-steps-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.install-steps-item.is-active {
  color: var(--primary-deep);
}
.install-steps-item.is-active .install-steps-dot {
  border-color: var(--primary);
  background: var(--primary);
  color: var(--primary-contrast, #fff);
}
.install-steps-item.is-done .install-steps-dot {
  border-color: var(--primary-soft);
  background: var(--accent-soft);
  color: var(--primary-deep);
}

/* ---------- 步骤内容 ---------- */
.install-panel {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.install-step {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.install-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.8;
  color: var(--text-soft);
}
.install-desc code,
.install-tips code {
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  background: var(--bg-muted);
  font-size: 12px;
}

.install-form {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.form-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}
.form-label {
  font-size: 12px;
  color: var(--text-muted);
}
.install-form .btn-block,
.install-form .is-full {
  grid-column: 1 / -1;
}

/* 第一步：环境信息清单 */
.install-env {
  margin: 0;
  padding: 0;
  list-style: none;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 8px;
}
.install-env li {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 12px;
  border-radius: var(--radius);
  background: var(--bg-muted);
  min-width: 0;
}
.install-env-label {
  font-size: 12px;
  color: var(--text-muted);
}
.install-env-value {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 步骤内的按钮行：主次按钮并排，窄屏堆叠 */
.install-actions {
  display: flex;
  gap: 10px;
}
.install-actions .btn {
  flex: 1;
}
@media (max-width: 560px) {
  .install-actions {
    flex-direction: column-reverse;
  }
}

.install-tips {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.install-tips li {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-soft);
}
.install-tips .bi {
  color: var(--primary);
}

/* ---------- 提示信息 ---------- */
.install-message {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius);
  font-size: 13px;
  background: var(--bg-muted);
  color: var(--text-soft);
}
.install-message.is-success {
  background: var(--accent-soft);
  color: var(--primary-deep);
}
.install-message.is-danger {
  background: color-mix(in srgb, var(--danger) 12%, transparent);
  color: var(--danger);
}

/* ---------- 完成态 ---------- */
.install-done {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 10px;
}
.install-done-icon {
  font-size: 40px;
  color: var(--success);
}
.install-done-title {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  color: var(--text);
}
.install-done-hint {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--text-muted);
}
.install-done-actions {
  display: flex;
  gap: 10px;
  margin-top: 6px;
}

/* 窄屏：表单改单列 */
@media (max-width: 560px) {
  .install-form {
    grid-template-columns: 1fr;
  }
  .install-steps-label {
    display: none;
  }
  .install-steps-item {
    justify-content: center;
  }
}
</style>
