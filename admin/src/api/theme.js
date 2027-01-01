import { call } from '@/api/request.js'

/**
 * 主题配色（设计 token）
 *
 * 后端实现见 app/transport/api/controller/theme.go 与 app/model/theme.go：
 * - config：token 表 / 分组 / 内置预设 / 当前配色 / 当前 CSS（公开）
 * - save  ：保存配色，/theme-custom.css 立即生效
 * - reset ：恢复默认预设
 */

// 主题配色配置
export const getThemeConfig = () => call('theme', 'config', { method: 'GET' })

/**
 * 保存主题配色
 * @param {{preset: string, light: Record<string, string>, dark: Record<string, string>}} data
 */
export const saveThemeConfig = (data) => call('theme', 'save', { method: 'POST', data })

// 恢复默认配色
export const resetThemeConfig = () => call('theme', 'reset', { method: 'POST' })

// ===== 主题包（多主题）=====
// 后端实现见 app/transport/api/controller/theme.go + inis/theme（themes/<key>/theme.json）

// 主题列表（内置主题 + themes/ 下已安装的主题）
export const getThemePacks = () => call('theme', 'packs', { method: 'GET' })

/** 启用主题（key 为目录名，内置主题固定 mellow） */
export const activateThemePack = (key) => call('theme', 'pack-activate', { method: 'POST', data: { key } })

/**
 * 安装主题包（FormData：file / overwrite）
 * 不要手动设置 Content-Type，request 拦截器会移除，由浏览器补 boundary
 */
export const installThemePack = (formData) => call('theme', 'pack-install', { method: 'POST', data: formData })

// 卸载主题（正在使用的主题不允许直接删）
export const removeThemePack = (key) => call('theme', 'pack-remove', { method: 'POST', data: { key } })
