import { readonly, reactive } from 'vue'

// AUTH_MODES - 认证弹层的三种形态，与 /auth/* 路由一一对应
export const AUTH_MODES = ['login', 'register', 'forgot']

// state - 全局单例：一个应用只挂一个 <AuthDialog />，任何组件都能打开它
const state = reactive({
  visible: false,
  mode: 'login',
  // 登录 / 注册成功后要回跳的地址（通常是打开弹层时的当前页）
  redirect: ''
})

function normalize(mode) {
  return AUTH_MODES.includes(mode) ? mode : 'login'
}

// openAuth - 打开认证弹层
//
// 用法：
//   const { openAuth } = useAuth()
//   openAuth('login', { redirect: route.fullPath })
//   openAuth('register')
//   openAuth('forgot')
export function openAuth(mode = 'login', options = {}) {
  state.mode = normalize(mode)
  state.redirect = typeof options.redirect === 'string' ? options.redirect : ''
  state.visible = true
}

// closeAuth - 关闭认证弹层
export function closeAuth() {
  state.visible = false
}

// switchAuth - 在弹层内切换形态（登录 ↔ 注册 ↔ 找回密码）
export function switchAuth(mode) {
  state.mode = normalize(mode)
}

// useAuth - 认证弹层入口（钩子）
//
// 主题只要在根组件挂一次 <AuthDialog />，导航栏的「登录 / 注册」直接调 openAuth()，
// 不需要自己实现表单，也不需要注册 /auth/* 路由。
export function useAuth() {
  return {
    state: readonly(state),
    openAuth,
    closeAuth,
    switchAuth
  }
}
