import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getConfig, saveConfig as apiSaveConfig } from '@/api/config'
import { cache } from '@/utils/cache'

/**
 * 站点配置全局单例
 *
 * 配置按职责拆成多个 config key，但本 store 把它们合并成一份 config 对外暴露，
 * 这样所有读取字段的组件（导航 / 备案 / 协议 / 悬浮按钮 / 侧栏等）无需改动。
 *
 *   - SITE_INFO      站点通用信息：标题/描述/关键词/LOGO/favicon/建站日期、备案、登录协议
 *   - SITE_MENUS     站点菜单：menu_groups / custom_menus / custom_nav_links（跨主题）
 *   - Mellow_functions 主题专属：侧栏、布局、悬浮按钮、上传设置、主题设置等
 *
 * 写入请用 store.save(key, patch)：它会以该 key 的**原始数据**为基底合并，
 * 并剔除不属于该 key 的字段，避免把通用字段写回 Mellow_functions。
 */
const SITE_INFO_KEY = 'SITE_INFO'
const SITE_MENUS_KEY = 'SITE_MENUS'
const THEME_KEY = 'Mellow_functions'
const CACHE_MINUTES = 30

// 属于 SITE_INFO 的字段
const SITE_INFO_FIELDS = [
  'title', 'keyword', 'description', 'avatar', 'favicon', 'date',
  'copy', 'police', 'auth_dialog_agreement'
]
// 属于 SITE_MENUS 的字段；其余一律归主题 key
const SITE_MENUS_FIELDS = ['menu_groups', 'custom_menus', 'custom_nav_links']

// 进行中的请求（模块级，保证跨组件/跨 store 调用共享同一 Promise）
let pending = null

function ownerKey(field) {
  if (SITE_INFO_FIELDS.includes(field)) return SITE_INFO_KEY
  if (SITE_MENUS_FIELDS.includes(field)) return SITE_MENUS_KEY
  return THEME_KEY
}

function pickFields(data, key) {
  const out = {}
  Object.entries(data || {}).forEach(([field, v]) => {
    if (ownerKey(field) === key) out[field] = v
  })
  return out
}

export const useSiteStore = defineStore('site', () => {
  const config = ref({})
  const loaded = ref(false)

  /** 读取单个 key 的原始配置（不合并、不缓存） */
  async function loadRaw(key) {
    try {
      const res = await getConfig(key, { silent: true })
      const info = res?.data?.json ?? res?.data ?? {}
      return info && typeof info === 'object' ? info : {}
    } catch {
      return {}
    }
  }

  /** 读取合并后的站点配置 */
  function load(force = false) {
    if (pending) return pending
    if (!force) {
      const cachedTheme = cache.get(THEME_KEY)
      const cachedSite = cache.get(SITE_INFO_KEY)
      const cachedMenus = cache.get(SITE_MENUS_KEY)
      if (cachedTheme && typeof cachedTheme === 'object' &&
          cachedSite && typeof cachedSite === 'object' &&
          cachedMenus && typeof cachedMenus === 'object') {
        config.value = { ...cachedTheme, ...cachedSite, ...cachedMenus }
        loaded.value = true
        return Promise.resolve(config.value)
      }
    }
    pending = (async () => {
      try {
        const [theme, site, menus] = await Promise.all([
          loadRaw(THEME_KEY),
          loadRaw(SITE_INFO_KEY),
          loadRaw(SITE_MENUS_KEY)
        ])
        // 通用 key 优先：后端迁移后 Mellow_functions 里已无这些字段，
        // 这里再以它们为准，兼容尚未迁移的旧库 / 旧缓存。
        const data = { ...theme, ...site, ...menus }
        config.value = data
        cache.set(THEME_KEY, theme, CACHE_MINUTES)
        cache.set(SITE_INFO_KEY, site, CACHE_MINUTES)
        cache.set(SITE_MENUS_KEY, menus, CACHE_MINUTES)
        return data
      } finally {
        loaded.value = true
        pending = null
      }
    })()
    return pending
  }

  /**
   * 按 key 保存配置（只写该 key 所属字段，自动剔除其它 key 的字段）
   * @param {string} key SITE_INFO 或 Mellow_functions
   * @param {object} patch 要写入的字段（其余字段保持原值）
   */
  async function save(key, patch = {}) {
    const latest = await loadRaw(key)
    const payload = pickFields({ ...latest, ...patch }, key)
    await apiSaveConfig(key, payload)
    await invalidate()
  }

  /** 保存后使缓存失效并刷新 */
  function invalidate() {
    cache.del(THEME_KEY)
    cache.del(SITE_INFO_KEY)
    cache.del(SITE_MENUS_KEY)
    return load(true)
  }

  return { config, loaded, load, loadRaw, save, invalidate }
})
