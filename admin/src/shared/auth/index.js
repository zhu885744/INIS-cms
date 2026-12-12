// 认证能力的公共出口
//
// 主题开发者只需要认这一个入口：
//
//   1) 想「零界面」内置登录 / 注册 / 找回密码：
//      - 在 App.vue 挂一次 <AuthDialog />
//      - 需要时调 useAuth().openAuth('login' | 'register' | 'forgot')
//
//   2) 想保留独立页面：
//      - 在路由里 spread authPages（父路由用 @/shared/layouts/AuthLayout.vue）
//
//   3) 想自己写界面、只复用逻辑：
//      - useLogin / useRegister / useResetPassword 提供全部表单状态与提交动作
//
//   4) 想单独用现成表单：
//      - LoginPanel / RegisterPanel / ForgotPanel（inline 模式下成功后只发 success 事件）
//
//   setAppRouter(router) 会自动安装 installAuthRouteFallback：
//   主题只实现了一部分认证页时，点缺失的页面会整页交给后端回退内置主题。
export { AUTH_MODES, useAuth, openAuth, closeAuth, switchAuth } from './useAuth.js'
export { useLogin, LOGIN_TABS } from './useLogin.js'
export { useRegister } from './useRegister.js'
export { useResetPassword } from './useResetPassword.js'
export { AUTH_PATHS } from './paths.js'
export { installAuthRouteFallback } from './routeGuard.js'
export { authPages } from './routes.js'
export { default as AuthDialog } from './AuthDialog.vue'
export { default as LoginPanel } from './panels/LoginPanel.vue'
export { default as RegisterPanel } from './panels/RegisterPanel.vue'
export { default as ForgotPanel } from './panels/ForgotPanel.vue'
