// AUTH_PATHS - 前后台统一的认证入口
//
// 登录 / 注册 / 找回密码由 admin 工程提供（系统级页面），不依赖前台主题。
// 前台主题可以自带自己的认证页 / 弹窗，但不能覆盖这些地址。
export const AUTH_PATHS = {
  login: '/auth/login',
  register: '/auth/register',
  forgot: '/auth/forgot'
}

// isAdminPath - 是否后台地址
export function isAdminPath(path) {
  return typeof path === 'string' && /^\/admin(\/|$)/.test(path)
}

// authEntryUrl - 认证入口地址（带 redirect）
//
// 认证页现在就由 admin 产物提供，同域下直接返回；本地开发站点 / 后台分端口时，
// 从站点侧进认证页才需要跨端口（由站点工程自己的 paths.js 处理）。
export function authEntryUrl(path, redirect = '') {
  const query = redirect ? `?redirect=${encodeURIComponent(redirect)}` : ''
  return `${path}${query}`
}

// siteEntryUrl - 从后台跳到站点页面的地址
//
// 主题设置里的 link 字段指向站点页面（如 Cardify 的 /functions），
// 生产同域直接返回；本地开发需从后台 5174 跨到站点 5173。
export function siteEntryUrl(path) {
  if (typeof window !== 'undefined' && import.meta.env?.DEV && window.location.port === '5174') {
    return `${import.meta.env.VITE_SITE_URL || 'http://localhost:5173'}${path}`
  }
  return path
}

// adminEntryUrl - 从认证页回后台的地址
export function adminEntryUrl(path) {
  if (typeof window !== 'undefined' && import.meta.env?.DEV && window.location.port === '5173') {
    return `http://localhost:5174${path}`
  }
  return path
}
