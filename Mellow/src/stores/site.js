import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getConfig } from '@/api/config'
import { cache } from '@/utils/cache'

/**
 * 站点配置全局单例
 *
 * 多个 config key 合并成一份 config 对外暴露，消费组件（导航/备案/协议/悬浮按钮/侧栏）无需改动：
 *   - SITE_INFO        站点通用信息（标题/描述/关键词/LOGO/favicon/建站日期、备案、登录协议）
 *   - SITE_MENUS       站点菜单（menu_groups / custom_menus），跨主题共用
 *   - Mellow_functions 主题专属（侧栏/布局/悬浮按钮/上传设置等）。
 *
 * 并发去重 + 本地缓存（30 分钟），整站只请求一次。
 */
const SITE_INFO_KEY = 'SITE_INFO'
const SITE_MENUS_KEY = 'SITE_MENUS'
const THEME_KEY = 'Mellow_functions'
const CACHE_MINUTES = 30

// 进行中的请求（模块级，保证跨组件/跨 store 调用共享同一 Promise）
let pending = null

export const useSiteStore = defineStore('site', () => {
  const config = ref({})
  const loaded = ref(false)

  async function loadRaw(key) {
    try {
      const res = await getConfig(key, { silent: true })
      const info = res?.data?.json ?? res?.data ?? {}
      return info && typeof info === 'object' ? info : {}
    } catch {
      return {}
    }
  }

  /**
   * 读取站点配置
   * @param {boolean} force 为 true 时忽略缓存强制刷新
   */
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
        // 通用 key 优先（后端迁移后 Mellow_functions 已无这些字段；此处再兜一层兼容旧库）
        const data = { ...theme, ...site, ...menus }
        config.value = data
        cache.set(THEME_KEY, theme, CACHE_MINUTES)
        cache.set(SITE_INFO_KEY, site, CACHE_MINUTES)
        cache.set(SITE_MENUS_KEY, menus, CACHE_MINUTES)
        return data
      } catch {
        // 请求失败：保留已有配置（可能是内存中的旧值）
        return config.value
      } finally {
        loaded.value = true
        pending = null
      }
    })()
    return pending
  }

  /** 保存后使缓存失效并刷新（供后台配置页调用） */
  function invalidate() {
    cache.del(THEME_KEY)
    cache.del(SITE_INFO_KEY)
    cache.del(SITE_MENUS_KEY)
    return load(true)
  }

  /**
   * 按 key 取菜单组（后台「菜单设置」里每组可设 key，供主题多态取用）
   * @param {string} key 菜单组标识，如 main / footer / mobile
   * @returns {object|null} 菜单组（含 items 扁平数组，parent_id 表达层级），无匹配返回 null
   */
  function getMenuGroup(key) {
    if (!key) return null
    const groups = config.value?.menu_groups
    if (!Array.isArray(groups)) return null
    return groups.find((g) => g && String(g.key || '').trim() === String(key).trim()) || null
  }

  return { config, loaded, load, invalidate, loadRaw, getMenuGroup }
})
