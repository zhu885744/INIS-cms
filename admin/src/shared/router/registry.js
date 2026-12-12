/**
 * 应用路由注册表
 *
 * 站点与后台现在是两个独立构建：同一个 `@/api/request`、`@/stores/user` 会被两边复用，
 * 但它们必须使用各自的路由实例（站点跳站点、后台跳后台）。这里用一个很薄的注册表，
 * 由各自入口在创建 router 后调用 setAppRouter()，业务代码统一通过 getAppRouter() 取。
 *
 * 注意：不要在这里 import 任何具体 router，否则又会把另一端的页面拖进当前构建。
 */

import { installAuthRouteFallback } from '../auth/routeGuard.js'

let appRouter = null

/** 注册当前应用的路由实例（每个入口只调用一次） */
export function setAppRouter(router, options = {}) {
  appRouter = router

  // 站点默认安装认证页整页兜底（主题没实现的 /auth/* 交给后端内置主题）；
  // 后台的 /auth/* 有自己的整页跳转逻辑，入口可传 { authFallback: false } 关掉。
  if (options.authFallback !== false) {
    installAuthRouteFallback(router)
  }
}

/** 取当前应用的路由实例；尚未注册时返回 null，调用方需自行判空 */
export function getAppRouter() {
  return appRouter
}
