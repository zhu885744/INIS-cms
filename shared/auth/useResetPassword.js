import { onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { resetPasswordSendCode, resetPassword } from '@shared/api/comm'
import { toast } from '@shared/utils/toast'

// useResetPassword - 找回密码逻辑（验证身份 → 设置新密码）
//
// options:
//   onSuccess 重置成功回调；传了就不再自动回登录页（弹层用它切回登录表单）
//   loginPath 重置成功后跳转的登录页路径（后台在自己工程里传 /admin/login）
export function useResetPassword(options = {}) {
  const { onSuccess = null, loginPath = '/auth/login' } = options

  const router = useRouter()

  const step = ref(1)
  const sending = ref(false)
  const loading = ref(false)
  const countdown = ref(0)
  let timer = null

  const form = ref({
    social: '',
    code: '',
    password: '',
    password2: ''
  })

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
      await resetPasswordSendCode(form.value.social)
      toast.success('验证码已发送，请注意查收')
      startCountdown()
    } catch {
      // toast 已显示
    } finally {
      sending.value = false
    }
  }

  // 第一步提交：只校验验证码是否填写，真正的校验在后端重置接口
  function nextStep() {
    if (!form.value.social) {
      toast.warning('请输入邮箱或手机号')
      return
    }
    if (!form.value.code) {
      toast.warning('请输入验证码')
      return
    }
    step.value = 2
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
      await resetPassword(form.value.social, form.value.code, form.value.password)
      toast.success('密码重置成功，请重新登录')

      if (typeof onSuccess === 'function') {
        onSuccess()
        return
      }
      router?.replace(loginPath)
    } catch {
      // toast 已显示
    } finally {
      loading.value = false
    }
  }

  onUnmounted(() => clearInterval(timer))

  return { step, form, sending, loading, countdown, sendCode, nextStep, submit }
}
