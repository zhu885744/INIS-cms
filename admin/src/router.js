import { createRouter, createWebHistory } from 'vue-router'
import adminRoutes from '@/router/admin-routes.js'
import { canEnterAdmin } from '@shared/utils/helper'
import { toast } from '@shared/utils/toast'
import { progressStart, progressDone } from '@shared/utils/progress'
import { applyRouteTitle } from '@shared/utils/pageTitle'
import { closeLightbox } from '@shared/utils/lightbox'

/**
 * 后台独立路由
 *
 * 与站点入口的 router/index.js 完全分开：
 * - 后台路由全部以 /admin 开头，保持原有绝对链接、菜单、书签不变；
 * - 登录页也在后台应用内（/admin/login），这样会话失效时不会跳回站点 SPA；
 * - 站点侧的 /auth/forgot、/auth/register 等页面仍属于站点应用，这里整页跳过去。
 */
const routes = [
  {
    path: '/admin/login',
    component: () => import('@shared/layouts/AuthLayout.vue'),
    children: [
      // meta.panel = 'admin'：登录页是后台入口，后端在同一次登录请求里签发后台管理会话
      { path: '', name: 'login', component: () => import('@shared/views/auth/Login.vue'), meta: { title: '登录', panel: 'admin' } }
    ]
  },
  {
    // 找回密码也放在后台工程内：/auth/forgot 属于站点，整页跳过去会丢后台上下文，
    // 开发态（vite 单页兜底）还会被反复重定向
    path: '/admin/forgot',
    component: () => import('@shared/layouts/AuthLayout.vue'),
    children: [
      {
        path: '',
        name: 'forgot',
        component: () => import('@shared/auth/pages/ForgotPage.vue'),
        props: { loginPath: '/admin/login' },
        meta: { title: '找回密码' }
      }
    ]
  },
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
  // 站点侧的登录辅助页（忘记密码 / 注册 / 第三方回调）不在后台构建里，整页交给站点
  if (to.path.startsWith('/auth/')) {
    window.location.assign(to.fullPath)
    return
  }

  progressStart()

  // 需要登录：本地没有登录态就直接去后台登录页（后端仍会再校验 token）
  if (to.matched.some((r) => r.meta?.auth)) {
    const userStr = localStorage.getItem('blog_user')
    if (!userStr || userStr === 'null') {
      next({ name: 'login', query: { redirect: to.fullPath } })
      return
    }
  }

  // 需要后台权限：以服务端返回的用户权限为准，不能用 localStorage 里的旧快照
  if (to.matched.some((r) => r.meta?.requiresAdmin)) {
    const entering = !from.matched.some((r) => r.meta?.requiresAdmin)

    let allowed = false
    try {
      const { useUserStore } = await import('@shared/stores/user')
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
    // 后台登录页登录时已一并签发，之后只有会话过期（默认 2 小时）才需要重新验证，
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
