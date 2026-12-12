import { createRouter, createWebHistory } from 'vue-router'
import adminRoutes from '@/router/admin-routes.js'
import { canEnterAdmin } from '@/shared/utils/helper'
import { toast } from '@/shared/utils/toast'
import { progressStart, progressDone } from '@/shared/utils/progress'
import { applyRouteTitle } from '@/shared/utils/pageTitle'
import { closeLightbox } from '@/shared/utils/lightbox'
import { AUTH_PATHS, authEntryUrl } from '@/shared/auth/paths.js'

/**
 * 后台独立路由
 *
 * - 后台路由全部以 /admin 开头，保持原有绝对链接、菜单、书签不变；
 * - **不再有自己的登录页**：登录 / 注册 / 找回密码统一使用站点的 /auth/* 三个入口，
 *   需要登录时整页跳过去，带 redirect 回到原后台地址；
 * - 后台会话过期时仍由接口 401 + 密码弹窗兜底（不是独立登录入口）。
 */
const routes = [
  // 老书签兼容：统一转到站点认证页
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

router.beforeEach(async (to, from, next) => {
  // /auth/* 属于站点应用，整页交给站点（本地开发跨端口时用 authEntryUrl）
  if (to.path.startsWith('/auth/')) {
    const redirect = typeof to.query.redirect === 'string' ? to.query.redirect : ''
    window.location.assign(authEntryUrl(to.path, redirect))
    return
  }

  progressStart()

  // 需要登录：本地没有登录态就跳统一登录入口，登录成功后凭 redirect 回后台
  if (to.matched.some((r) => r.meta?.auth)) {
    const userStr = localStorage.getItem('blog_user')
    if (!userStr || userStr === 'null') {
      window.location.assign(authEntryUrl(AUTH_PATHS.login, to.fullPath))
      return
    }
  }

  // 需要后台权限：以服务端返回的用户权限为准，不能用 localStorage 里的旧快照
  if (to.matched.some((r) => r.meta?.requiresAdmin)) {
    const entering = !from.matched.some((r) => r.meta?.requiresAdmin)

    let allowed = false
    try {
      const { useUserStore } = await import('@/shared/stores/user')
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
      // 后台是独立应用，直接整页回站点首页，避免在 admin 路由里绕圈
      window.location.assign('/')
      return
    }

    // 后台管理会话（cookie INIS_ADMIN_TOKEN）不再在进入时预检：
    // 统一登录入口登录时已一并签发；过期后才需要重新验证，
    // 由接口返回 { code: 401, auth: 'admin' } → 密码弹窗兜底（见 shared/api/request.js）。
  }

  next()
})

router.afterEach((to) => {
  progressDone()
  applyRouteTitle(to)
  closeLightbox()
})

export default router
