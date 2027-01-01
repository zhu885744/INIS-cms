import { onUnmounted, ref, unref } from 'vue'
import { useRoute } from 'vue-router'
import { login, signCode, signCodeSend } from '@/api/comm'
import { twoFactorVerify } from '@/api/two-factor'
import { useUserStore } from '@/stores/user'
import { toast } from '@/utils/toast'
import { finishPendingBind } from '@/utils/oauth'
import { adminEntryUrl, isAdminPath } from './paths.js'
import { isInternalPath } from '@/utils/url'

// LOGIN_TABS - 登录方式切换项（页面 / 弹层共用同一套文案）
export const LOGIN_TABS = [
  { value: 'password', label: '密码登录' },
  { value: 'code', label: '验证码登录' }
]

// resolveRedirect - redirect 允许传字符串、ref 或 getter，取值时统一解包
function resolveRedirect(value) {
  if (typeof value === 'function') return value()
  return unref(value) || ''
}

// useLogin - 登录逻辑（密码登录 + 验证码免密登录 + 2FA 挑战 / 强制绑定引导）
//
// options:
//   redirect  登录成功后的回跳地址；不传时依次取 route.query.redirect、'/'
//   onSuccess 登录成功回调；传了就不再自动跳转（弹层用它来关闭弹层）
//
// 返回的表单状态与动作都是响应式引用，主题可以自己写模板，
// 也可以直接用 <LoginPanel /> 现成的界面。
export function useLogin(options = {}) {
  const { redirect = '', onSuccess = null } = options

  const route = useRoute()
  const userStore = useUserStore()

  // 登录方式：password 账号密码 / code 验证码（免密）
  const loginMode = ref('password')
  const tabs = LOGIN_TABS

  // 密码登录
  const account = ref('')
  const password = ref('')
  const loading = ref(false)

  // 验证码登录
  const codeForm = ref({ social: '', code: '' })
  const sending = ref(false)
  const countdown = ref(0)
  let timer = null

  // 2FA 登录挑战：'' 凭据阶段 / 'verify' 二因子验证 / 'setup' 强制绑定引导
  const twoFactorStage = ref('')
  const twoFactorTicket = ref('')
  const twoFactorTrustedDays = ref(30)
  const twoFactorLoading = ref(false)
  const trustDevice = ref(false)

  function startCountdown() {
    countdown.value = 60
    clearInterval(timer)
    timer = setInterval(() => {
      countdown.value -= 1
      if (countdown.value <= 0) clearInterval(timer)
    }, 1000)
  }

  // 登录成功后的统一收尾：持久化 token / 用户信息 → 刷新登录态 → 回跳
  async function afterLogin(data, message) {
    const validTime = Number(data.valid_time) > 0 ? Number(data.valid_time) : 15 * 24 * 60 * 60
    // 关键：持久化 token（cookie + localStorage），后续请求拦截器注入 Authorization 才能通过鉴权
    if (data.token) {
      userStore.persistToken(data.token, validTime)
    }
    userStore.setUser(data.user, validTime)
    // 用 check-token 的权威结构刷新用户信息（确保 result.auth 等字段完整）
    userStore.checkLoginState()
    // 登录前若发起过第三方登录但未绑定，这里自动补上绑定（票据来自 /auth/oauth 回调页）
    await finishPendingBind()
    toast.success(message)

    if (typeof onSuccess === 'function') {
      onSuccess(data)
      return
    }

    const requested =
      resolveRedirect(redirect) ||
      (typeof route?.query?.redirect === 'string' ? route.query.redirect : '') ||
      '/'
    // 只接受站内路径，杜绝 /auth/login?redirect=https://evil.com 这类开放重定向
    const target = isInternalPath(requested) ? requested : '/'
    // 认证页可能是系统产物，登录后的目标属于另一个 bundle（后台或当前启用主题），
    // 必须整页加载：否则 SPA 内继续渲染认证页自带的主题资源，会短暂显示默认主题。
    window.location.assign(isAdminPath(target) ? adminEntryUrl(target) : target)
  }

  // 第一因子通过后的统一分流：
  // 需要 2FA 挑战 / 强制绑定 → 进入对应阶段且不签发本地登录态；
  // 自愿绑定未开启 → 正常登录并给出绑定引导文案。
  async function handleLoginResult(data) {
    if (data.need_2fa) {
      twoFactorStage.value = 'verify'
      twoFactorTicket.value = data.ticket || ''
      twoFactorTrustedDays.value = Number(data.trusted_days) > 0 ? Number(data.trusted_days) : 30
      return
    }
    if (data.need_2fa_setup && !data.token) {
      twoFactorStage.value = 'setup'
      twoFactorTicket.value = data.ticket || ''
      twoFactorTrustedDays.value = Number(data.trusted_days) > 0 ? Number(data.trusted_days) : 30
      return
    }
    await afterLogin(
      data,
      data.need_2fa_setup ? '登录成功，建议前往「账号安全」开启双因素认证' : '登录成功'
    )
  }

  // 提交 6 位 TOTP 动态码或一次性恢复码
  async function verifyTwoFactor(code) {
    if (!code) {
      toast.warning('请输入验证码或恢复码')
      return false
    }
    twoFactorLoading.value = true
    try {
      const res = await twoFactorVerify({
        ticket: twoFactorTicket.value,
        code,
        trust_device: trustDevice.value
      })
      if (res.code === 200 && res.data?.token) {
        await afterLogin(res.data, '登录成功')
        return true
      }
      return false
    } finally {
      twoFactorLoading.value = false
    }
  }

  // 强制绑定引导完成后直接拿到最终登录态（完成件事由绑定向导提交）
  async function afterTwoFactorSetup(data) {
    await afterLogin(data, '双因素认证已开启，登录成功')
  }

  async function loginByPassword() {
    if (!account.value || !password.value) {
      toast.warning('请输入账号和密码')
      return
    }

    loading.value = true
    try {
      const res = await login(account.value, password.value)
      if (res.code === 200 || res.code === 201) {
        await handleLoginResult(res.data || {})
      }
    } catch (e) {
      // toast 已显示
    } finally {
      loading.value = false
    }
  }

  // 发送验证码（此阶段不校验账号是否注册，后端统一返回发送成功）
  async function sendCode() {
    if (!codeForm.value.social) {
      toast.warning('请输入邮箱或手机号')
      return
    }

    sending.value = true
    try {
      const res = await signCodeSend(codeForm.value.social)
      toast.success(res.msg || '验证码已发送，请注意查收')
      startCountdown()
    } catch (e) {
      // toast 已显示（如未开启邮箱/短信服务、发送过于频繁）
    } finally {
      sending.value = false
    }
  }

  async function loginByCode() {
    if (!codeForm.value.social) {
      toast.warning('请输入邮箱或手机号')
      return
    }
    if (!codeForm.value.code) {
      toast.warning('请输入验证码')
      return
    }

    loading.value = true
    try {
      // 注意：验证码一经校验即失效，失败需重新发送，因此不做自动重试
      const res = await signCode(codeForm.value.social, codeForm.value.code)
      if (res.code === 200) {
        await handleLoginResult(res.data || {})
      }
    } catch (e) {
      // toast 已显示
    } finally {
      loading.value = false
    }
  }

  onUnmounted(() => clearInterval(timer))

  return {
    loginMode,
    tabs,
    account,
    password,
    codeForm,
    loading,
    sending,
    countdown,
    twoFactorStage,
    twoFactorTicket,
    twoFactorTrustedDays,
    twoFactorLoading,
    trustDevice,
    loginByPassword,
    sendCode,
    loginByCode,
    verifyTwoFactor,
    afterTwoFactorSetup
  }
}
