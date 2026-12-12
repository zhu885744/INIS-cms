import { AUTH_PATHS } from './paths.js'

// AUTH_ROUTE_NAMES - 认证路径 → 内置主题约定的路由名
//
// 主题只要注册了同名路由，就认为它自己实现了这个认证页；
// 没注册则整页交给后端（/auth/* 的 NoRoute 回退内置主题）。
const AUTH_ROUTE_NAMES = {
  [AUTH_PATHS.login]: 'login',
  [AUTH_PATHS.register]: 'register',
  [AUTH_PATHS.forgot]: 'forgot',
  '/auth/oauth': 'auth-oauth'
}

// MARK - 防止「主题声明了 auth_pages 但实际没实现」时无限整页刷新
const MARK = 'inis_auth_fallback'

// installAuthRouteFallback - 认证页整页兜底
//
// 背景：后端只对「整页加载」的 /auth/* 生效。主题若自己带登录页、但没写注册 / 找回密码，
// 点「注册」只是主题内部的前端路由跳转，不会请求后端，于是永远看不到内置页面。
//
// 这里在路由切换时检查目标认证页是否真的存在：不存在就整页跳到同一个地址，
// 由后端按「当前启用主题」决定给主题自己的页面还是内置主题的页面。
// 主题使用的是自己命名的路由也没关系：整页后会交给它自己的路由匹配；
// 仍然匹配不到时用 sessionStorage 标记跳过，避免死循环刷新。
export function installAuthRouteFallback(router) {
  if (!router || typeof router.beforeEach !== 'function' || router.__inisAuthFallback) {
    return
  }
  router.__inisAuthFallback = true

  router.beforeEach((to) => {
    // 兼容 /auth/login/ 这类末尾多斜杠的写法
    const path = to.path.length > 1 ? to.path.replace(/\/+$/, '') : to.path
    const name = AUTH_ROUTE_NAMES[path]
    if (!name) return true
    // 主题自己实现了这个认证页，交给它渲染
    if (typeof router.hasRoute === 'function' && router.hasRoute(name)) return true

    const target = to.fullPath
    try {
      if (sessionStorage.getItem(MARK) === target) {
        // 已经整页过一次还是匹配不到：放行，让主题自己显示 404，避免无限刷新
        sessionStorage.removeItem(MARK)
        return true
      }
      sessionStorage.setItem(MARK, target)
    } catch (e) {
      // 隐私模式等 sessionStorage 不可用：仍然整页一次，由后端兜底
    }

    if (typeof window !== 'undefined') {
      window.location.assign(target)
    }
    return false
  })
}
