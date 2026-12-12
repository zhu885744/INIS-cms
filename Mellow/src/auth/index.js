// 认证能力的公共出口
//
// Mellow 的认证体验只有一种：<AuthDialog /> 弹窗。
// - App.vue 挂一次 <AuthDialog />；
// - 需要时调 useAuth().openAuth('login' | 'register' | 'forgot')；
// - 401 / 退出登录也会由 api/request.js 自动打开弹窗。
//
// /auth/* 与 /install 是 admin 提供的系统页，前台主题不再注册同名路由。
export { AUTH_MODES, useAuth, openAuth, closeAuth, switchAuth } from './useAuth.js'
export { useLogin, LOGIN_TABS } from './useLogin.js'
export { useRegister } from './useRegister.js'
export { useResetPassword } from './useResetPassword.js'
export { AUTH_PATHS } from './paths.js'
export { default as AuthDialog } from './AuthDialog.vue'
export { default as LoginPanel } from './panels/LoginPanel.vue'
export { default as RegisterPanel } from './panels/RegisterPanel.vue'
export { default as ForgotPanel } from './panels/ForgotPanel.vue'
