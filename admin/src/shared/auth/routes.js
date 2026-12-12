// authPages - 认证页路由表（/auth 下的子路由）
//
// 主题想在站点里保留独立的登录 / 注册 / 找回密码页面时，直接把这份子路由表
// 塞进自己的 /auth 父路由即可（父路由通常用 @/shared/layouts/AuthLayout.vue）：
//
//   import { authPages } from '@/shared/auth'
//   import AuthLayout from '@/shared/layouts/AuthLayout.vue'
//
//   { path: '/auth', component: AuthLayout, children: [...authPages] }
//
// 路由名沿用 login / register / forgot：shared/api/request.js 在 401 时会用
// router.hasRoute('login') 判断是走整页登录还是打开 <AuthDialog /> 弹层。
export const authPages = [
  {
    path: 'login',
    name: 'login',
    component: () => import('../views/auth/Login.vue')
  },
  {
    path: 'register',
    name: 'register',
    component: () => import('./pages/RegisterPage.vue')
  },
  {
    path: 'forgot',
    name: 'forgot',
    component: () => import('./pages/ForgotPage.vue')
  }
]
