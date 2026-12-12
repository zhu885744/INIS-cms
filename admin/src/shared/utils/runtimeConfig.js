/**
 * 运行时后端地址解析
 *
 * 取值优先级（从高到低）：
 * 1. window.__INIS_CONFIG__ —— 由 public/runtime-config.js 提供，
 *    部署到后端 public 目录后可直接修改，无需重新打包；
 * 2. 打包时的 Vite 环境变量（VITE_API_URI / VITE_SOCKET）；
 * 3. 同源（空字符串）—— 主题由后端托管时，/api 就是后端自身的地址。
 *
 * 约定：runtime-config.js 中显式写 '' 表示「强制同源」；
 *       不写该字段（undefined）才回落到打包时的 .env。
 */
const RUNTIME = (typeof window !== 'undefined' && window.__INIS_CONFIG__) || {}

/** 取值：运行时优先，未声明该字段时回落到打包时的值 */
const pick = (key, buildTime) => {
  const value = Object.prototype.hasOwnProperty.call(RUNTIME, key) ? RUNTIME[key] : buildTime
  return typeof value === 'string' ? value.trim() : ''
}

/** 去掉结尾多余的 / */
const trimEnd = (url) => url.replace(/\/+$/, '')

/**
 * 是否运行在后台产物里（后端把后台固定托管在 /admin）
 *
 * 后台永远由后端自己托管，所以接口默认同源；打包时的 VITE_API_URI 是给
 * 「站点静态托管在别处」用的，后台照抄会变成跨域：CORS 拦掉 check-token / admin-check 后，
 * 守卫会判定「没有后台会话」并直接回首页，用户连密码框都看不到。
 * 运行时配置里显式写了 apiUri / socketUri 仍以它为准（后台反代到别的后端时用）。
 */
const IS_ADMIN_PANEL = typeof window !== 'undefined' && /^\/admin(\/|$)/.test(window.location.pathname)

/** 后端根地址，空字符串表示与当前站点同源 */
export const API_URI = trimEnd(
  pick('apiUri', IS_ADMIN_PANEL ? '' : import.meta.env.VITE_API_URI)
)

/** 接口基址（统一 /api 前缀），空 API_URI 时退化为同源相对路径 */
export const API_BASE_URL = API_URI ? `${API_URI}/api` : '/api'

/** 不带 /api 前缀的接口基址（如 /dev/info/time） */
export const API_ROOT_URL = API_URI

/** socket 地址，空字符串表示同源（后台与接口同样默认同源） */
export const SOCKET_URI = pick(
  'socketUri',
  IS_ADMIN_PANEL ? '' : import.meta.env.VITE_SOCKET
)

/**
 * 把后端返回的相对地址补全为可直接访问的完整地址
 * （表情包、附件等静态资源用）
 */
export const getFullUrl = (url) => {
  if (!url) return ''
  if (/^https?:\/\//.test(url)) return url
  if (url.startsWith('//')) return `${typeof location !== 'undefined' ? location.protocol : 'https:'}${url}`
  return `${API_URI}${url.startsWith('/') ? url : `/${url}`}`
}
