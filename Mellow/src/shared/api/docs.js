import { call } from './request'
import { API_BASE_URL } from '@/shared/utils/runtimeConfig'

// ===== 文档项目（docs-project）=====
// 一个项目 = 一套独立文档站，前台通过 /docs/:slug 访问，slug 同时也是 docs.version

// 前台项目列表（只返回启用中且当前访客可见的项目，带文档数）
export const listDocsProjects = (params = {}) =>
  call('docs-project', 'list', { method: 'GET', params: { limit: 100, ...params } })

// 后台项目列表（含草稿 / 禁用）
export const listAllDocsProjects = (params = {}) =>
  call('docs-project', 'all', {
    method: 'GET',
    params: { page: 1, limit: 100, order: 'sort asc, id asc', ...params }
  })

export const getDocsProject = (params = {}) =>
  call('docs-project', 'one', { method: 'GET', params })

export const saveDocsProject = (data) =>
  call('docs-project', 'save', { method: 'POST', data })

export const removeDocsProjects = (ids) =>
  call('docs-project', 'remove', {
    method: 'DELETE',
    params: { ids: (Array.isArray(ids) ? ids : [ids]).join(',') }
  })

// 回收站：恢复 / 彻底删除
// restore 走 PUT + ids 数组（与 users / banner 等模块一致），delete 走 DELETE + ids 逗号串
export const restoreDocsProjects = (ids) =>
  call('docs-project', 'restore', { method: 'PUT', data: { ids: Array.isArray(ids) ? ids : [ids] } })

export const deleteDocsProjects = (ids) =>
  call('docs-project', 'delete', {
    method: 'DELETE',
    params: { ids: (Array.isArray(ids) ? ids : [ids]).join(',') }
  })

export const clearDocsProjectRecycle = () =>
  call('docs-project', 'clear', { method: 'DELETE' })

// ===== 文档目录（docs-group）=====

export const docsGroupTree = (params = {}) =>
  call('docs-group', 'tree', {
    method: 'GET',
    params: { version: 'latest', with_docs: 1, admin: 1, ...params }
  })

export const docsGroupVersions = () =>
  call('docs-group', 'versions', { method: 'GET' })

export const saveDocsGroup = (data) =>
  call('docs-group', 'save', { method: 'POST', data })

export const removeDocsGroup = (ids) =>
  call('docs-group', 'remove', {
    method: 'DELETE',
    params: { ids: (Array.isArray(ids) ? ids : [ids]).join(',') }
  })

export const sortDocsGroup = (items) =>
  call('docs-group', 'sort', { method: 'POST', data: { items } })

export const moveDocsGroup = (data) =>
  call('docs-group', 'move', { method: 'POST', data })

export const copyDocsVersion = (data) =>
  call('docs-group', 'copy-version', { method: 'POST', data })

// ===== 文档页面（docs）=====

export const listDocs = (params = {}) =>
  call('docs', 'all', {
    method: 'GET',
    params: { version: 'latest', page: 1, limit: 100, admin: 1, order: 'sort asc, id asc', ...params }
  })

export const getDocs = (params = {}) =>
  call('docs', 'one', { method: 'GET', params })

/** 最近更新的文档（跨项目）：标题 + 项目 + 前台路径 */
export const recentDocs = (params = {}) =>
  call('docs', 'recent', { method: 'GET', params: { limit: 6, ...params } })

/**
 * 文档搜索（标题 + 正文）
 *
 * 返回项含 title_hit（是否标题命中）、snippet（命中摘要纯文本），
 * 高亮由前端按关键词切分，接口不下发 HTML。
 */
export const searchDocs = (params = {}) =>
  call('docs', 'search', { method: 'GET', params: { version: 'latest', limit: 8, ...params } })

/**
 * 下载导出包（Markdown + 目录结构的 zip）
 *
 * 走 fetch 而不是 axios：要拿二进制，且需要自己带 Authorization
 * （后端校验的是裸 token，不加 Bearer 前缀）。
 */
export async function downloadDocs(params = {}) {
  const query = new URLSearchParams({ version: 'latest', ...params }).toString()

  const cookie = document.cookie.match(/(?:^|;\s*)INIS_LOGIN_TOKEN=([^;]+)/)?.[1]
  const token = cookie ? decodeURIComponent(cookie) : localStorage.getItem('mellow_token') || ''

  const res = await fetch(`${API_BASE_URL}/docs/export?${query}`, {
    method: 'GET',
    credentials: 'include',
    headers: token ? { Authorization: token } : {}
  })

  // 权限不足 / 项目不存在时后端返回的是 JSON（HTTP 200），直接下载会得到一个坏 zip
  if (!(res.headers.get('content-type') || '').includes('zip')) {
    let message = '导出失败'
    try {
      message = JSON.parse(await res.text())?.msg || message
    } catch {
      /* 非 JSON 就保留默认文案 */
    }
    throw new Error(message)
  }

  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `${params.version || 'docs'}.zip`
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

export const saveDocs = (data) =>
  call('docs', 'save', { method: 'POST', data })

export const removeDocs = (ids) =>
  call('docs', 'remove', {
    method: 'DELETE',
    params: { ids: (Array.isArray(ids) ? ids : [ids]).join(',') }
  })

// 回收站：恢复 / 彻底删除
export const restoreDocs = (ids) =>
  call('docs', 'restore', { method: 'PUT', data: { ids: Array.isArray(ids) ? ids : [ids] } })

export const deleteDocs = (ids) =>
  call('docs', 'delete', {
    method: 'DELETE',
    params: { ids: (Array.isArray(ids) ? ids : [ids]).join(',') }
  })

// 清空回收站：带 version 时只清该项目
export const clearDocsRecycle = (params = {}) =>
  call('docs', 'clear', { method: 'DELETE', params })

export const sortDocs = (items) =>
  call('docs', 'sort', { method: 'POST', data: { items } })

export const moveDocs = (data) =>
  call('docs', 'move', { method: 'POST', data })

export const docsHistory = (docs_id, params = {}) =>
  call('docs', 'history', {
    method: 'GET',
    params: { docs_id, page: 1, limit: 20, ...params }
  })

export const rollbackDocs = (history_id) =>
  call('docs', 'rollback', { method: 'POST', data: { history_id } })

// 导入 Markdown（FormData：file / version / gid / overwrite）
// 不要手动设置 Content-Type，request 拦截器会移除，由浏览器补 boundary
export const importDocs = (formData) =>
  call('docs', 'import', { method: 'POST', data: formData })
