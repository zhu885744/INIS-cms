import { call } from '@/api/request.js'

/**
 * MCP 工具调用日志（后台「查看日志 → MCP 调用日志」）
 *
 * 后端：app/transport/api/controller/mcp-log.go
 *   GET  mcp-log/all / count / stats
 *   DEL  mcp-log/remove / clear
 */

// DELETE 走 query 传参，数组会被序列化成 ids[]= 导致后端取不到，统一转逗号分隔字符串
const toIdsString = (ids) =>
  (Array.isArray(ids) ? ids : [ids])
    .map((item) => Number(item))
    .filter((item) => item > 0)
    .join(',')

/** 调用记录列表（tool / uid / status / keyword / start_time / end_time / page / limit） */
export const listMcpLogs = (params = {}) =>
  call('mcp-log', 'all', { method: 'GET', params: { page: 1, limit: 20, ...params } })

/** 调用记录总数 */
export const countMcpLogs = (params = {}) =>
  call('mcp-log', 'count', { method: 'GET', params })

/** 调用概览统计（总数 / 成功 / 失败 / 平均耗时 / 热门工具） */
export const getMcpLogStats = () =>
  call('mcp-log', 'stats', { method: 'GET', config: { dedupe: false } })

/** 删除指定日志 */
export const removeMcpLogs = (ids) =>
  call('mcp-log', 'remove', { method: 'DELETE', params: { ids: toIdsString(ids) } })

/** 清空全部日志 */
export const clearMcpLogs = () =>
  call('mcp-log', 'clear', { method: 'DELETE' })
