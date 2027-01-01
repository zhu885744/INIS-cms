import { createRouter, createWebHistory } from 'vue-router'
import adminRoutes from '@/router/admin-routes.js'
import { canEnterAdmin } from '@/utils/helper'
import { toast } from '@/utils/toast'
import { progressStart, progressDone } from '@/utils/progress'
import { applyRouteTitle } from '@/utils/pageTitle'
import { closeLightbox } from '@/utils/lightbox'
import { AUTH_PATHS } from '@/auth/paths.js'

/**
 * 后台工程提供的系统页路由
 *
 * - /admin/**            管理后台
 * - /auth/login|register|forgot|oauth  前后台统一认证页
 * - /install             安装向导
 *
 * 这些页面随后端产物一起发布，不受前台主题影响；主题自带的认证页 / 弹窗
 * 只能走自己的前端路径，不能覆盖这些系统地址。
 */
const routes = [
  // 系统认证页：与后台同构建，但不需要后台会话
  {
    path: '/auth',
    component: () => import('@/layouts/AuthLayout.vue'),
    redirect: AUTH_PATHS.login,
    children: [
      { path: 'login', name: 'login', component: () => import('@/views/system/auth/Login.vue'), meta: { title: '登录' } },
      { path: 'register', name: 'register', component: () => import('@/auth/pages/RegisterPage.vue'), meta: { title: '注册' } },
      { path: 'forgot', name: 'forgot', component: () => import('@/auth/pages/ForgotPage.vue'), meta: { title: '找回密码' } },
      { path: 'oauth', name: 'auth-oauth', component: () => import('@/views/system/auth/OAuth.vue'), meta: { title: '第三方登录' } }
    ]
  },
  // 安装向导：未安装时由后端放行的系统页
  { path: '/install', name: 'install', component: () => import('@/views/system/install/Index.vue'), meta: { title: '安装向导' } },

  // 老书签兼容：统一转到系统认证页
  {
    path: '/admin/login',
    redirect: () => ({ path: AUTH_PATHS.login, query: { redirect: '/admin/dashboard' } })
  },
  { path: '/admin/forgot', redirect: () => ({ path: AUTH_PATHS.forgot }) },
  // 必须展开：admin-routes 导出的是「路由数组」，直接写成 adminRoutes 会变成
  // routes 里的一个嵌套数组元素（vue-router 不会拍平），结果 /admin 系列路由根本没有注册，
  // 所有地址都落到下面的兜底重定向 → 兜底再重定向回 /admin/dashboard → 无限递归
  // （浏览器报 Maximum call stack size exceeded）
  ...adminRoutes,
  { path: '/', redirect: '/admin/dashboard' },
  { path: '/:pathMatch(.*)*', redirect: '/admin/dashboard' }
]

const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior(_to, _from, saved) {
    if (saved) return saved
    return { top: 0 }
  }
})

router.beforeEach(async (to, from) => {
  progressStart()

  // 需要登录：本地没有登录态就跳统一登录入口，登录成功后凭 redirect 回后台
  if (to.matched.some((r) => r.meta?.auth)) {
    const userStr = localStorage.getItem('blog_user')
    if (!userStr || userStr === 'null') {
      return { name: 'login', query: { redirect: to.fullPath } }
    }
  }

  // 需要后台权限：以服务端返回的用户权限为准，不能用 localStorage 里的旧快照
  if (to.matched.some((r) => r.meta?.requiresAdmin)) {
    const entering = !from.matched.some((r) => r.meta?.requiresAdmin)

    let allowed = false
    try {
      const { useUserStore } = await import('@/stores/user')
      const userStore = useUserStore()

      // 从后台外部进来时刷新一次权限；后台内部切页不重复请求
      if (entering || !userStore.user) {
        await userStore.checkLoginState().catch(() => null)
      }
      allowed = canEnterAdmin(userStore.user)
    } catch {
      allowed = false
    }

    if (!allowed) {
      toast.warning('当前账号没有后台权限')
      // 不能 window.location.assign('/')：admin 的 '/' 会重定向回 /admin/dashboard，
      // guard 会再次执行并形成死循环；直接中止当前导航即可。
      progressDone()
      return false
    }

    // 后台管理会话（cookie INIS_ADMIN_TOKEN）不再在进入时预检：
    // 统一登录入口登录时已一并签发；过期后才需要重新验证，
    // 由接口返回 { code: 401, auth: 'admin' } → 密码弹窗兜底（见 api/request.js）。
  }

  return true
})

router.afterEach((to) => {
  progressDone()
  applyRouteTitle(to)
  closeLightbox()
})

export default router
