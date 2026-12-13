import { onUnmounted, ref, unref } from 'vue'
import { register, registerSendCode } from '@/api/comm'
import { useUserStore } from '@/stores/user'
import { toast } from '@/utils/toast'
import { finishPendingBind } from '@/utils/oauth'
import { adminEntryUrl, isAdminPath } from './paths.js'
import { isInternalPath } from '@/utils/url'

function resolveRedirect(value) {
  if (typeof value === 'function') return value()
  return unref(value) || ''
}

// useRegister - 注册逻辑（邮箱 / 手机号 + 验证码 + 密码）
//
// options:
//   redirect  注册成功后的落地地址，默认 '/'
//   onSuccess 注册成功回调；传了就不再自动跳转（弹层用它来关闭弹层）
//
// 协议勾选属于界面层，留在 <RegisterPanel /> 里校验；这里只负责接口与用户态。
export function useRegister(options = {}) {
  const { redirect = '/', onSuccess = null } = options

  const userStore = useUserStore()

  const form = ref({
    social: '',
    code: '',
    password: '',
    password2: ''
  })

  const loading = ref(false)
  const sending = ref(false)
  const countdown = ref(0)
  let timer = null

  // 注册结果需要后续确认时的提示（后台开启「人工审核」才会出现）
  const notice = ref(null)

  function startCountdown() {
    countdown.value = 60
    clearInterval(timer)
    timer = setInterval(() => {
      countdown.value -= 1
      if (countdown.value <= 0) clearInterval(timer)
    }, 1000)
  }

  async function sendCode() {
    if (!form.value.social) {
      toast.warning('请输入邮箱或手机号')
      return
    }

    sending.value = true
    try {
      await registerSendCode(form.value.social)
      toast.success('验证码已发送，请注意查收')
      startCountdown()
    } catch {
      // toast 已显示
    } finally {
      sending.value = false
    }
  }

  async function submit() {
    if (!form.value.password || form.value.password.length < 6) {
      toast.warning('密码至少 6 位')
      return
    }
    if (form.value.password !== form.value.password2) {
      toast.warning('两次密码不一致')
      return
    }

    loading.value = true
    try {
      const res = await register(form.value.social, form.value.code, form.value.password)
      if (res.code === 200) {
        const data = res.data || {}

        // 后台开启「人工审核」：账号进入待审核，管理员通过后才能登录
        if (data.need_audit) {
          notice.value = {
            message: res.msg || '注册成功，请等待管理员审核通过后再登录！'
          }
          return
        }

        const validTime = Number(data.valid_time) > 0 ? Number(data.valid_time) : 15 * 24 * 60 * 60
        if (data.token) {
          userStore.persistToken(data.token, validTime)
        }
        userStore.setUser(data.user, validTime)
        // 注册前若发起过第三方登录但未绑定，这里自动补上绑定（票据来自 /auth/oauth 回调页）
        await finishPendingBind()
        toast.success('注册成功，已自动登录')

        if (typeof onSuccess === 'function') {
          onSuccess(data)
          return
        }
        // 整页加载，确保后端按当前启用主题下发站点资源；只接受站内路径
        const requested = resolveRedirect(redirect) || '/'
        const target = isInternalPath(requested) ? requested : '/'
        window.location.assign(isAdminPath(target) ? adminEntryUrl(target) : target)
      }
    } catch {
      // toast 已显示
    } finally {
      loading.value = false
    }
  }

  onUnmounted(() => clearInterval(timer))

  return { form, loading, sending, countdown, notice, sendCode, submit }
}
