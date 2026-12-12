// AUTH_PATHS - 前后台统一的认证入口
//
// 登录 / 注册 / 找回密码只有这三个地址，前台主题与后台共用：
// - 站点工程提供页面与路由；
// - 后台工程不再有自己的登录页，需要登录时整页跳到这里的 /auth/login，
//   登录成功后凭 redirect 回到 /admin/...。
export const AUTH_PATHS = {
  login: '/auth/login',
  register: '/auth/register',
  forgot: '/auth/forgot'
}

// isAdminPath - 是否后台地址
export function isAdminPath(path) {
  return typeof path === 'string' && /^\/admin(\/|$)/.test(path)
}

// authEntryUrl - 认证入口的完整地址（带 redirect）
//
// 生产环境站点与后台同域，直接返回 /auth/...；
// 本地开发两个 Vite 服务分端口（站点 5173 / 后台 5174），需要跨端口跳转，
// 否则整页跳到当前 dev server 会命中自己的 SPA 兜底并来回重定向。
export function authEntryUrl(path, redirect = '') {
  let origin = ''
  if (typeof window !== 'undefined' && import.meta.env?.DEV && window.location.port === '5174') {
    origin = import.meta.env.VITE_SITE_URL || 'http://localhost:5173'
  }
  const query = redirect ? `?redirect=${encodeURIComponent(redirect)}` : ''
  return `${origin}${path}${query}`
}

// adminEntryUrl - 从统一认证页回后台的地址
//
// 生产同域直接返回；本地开发从站点 5173 跳到后台 5174。
export function adminEntryUrl(path) {
  if (typeof window !== 'undefined' && import.meta.env?.DEV && window.location.port === '5173') {
    return `http://localhost:5174${path}`
  }
  return path
}
