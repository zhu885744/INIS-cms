import { call } from '@/api/request.js'

/**
 * 出站 Webhook 订阅管理（后台）
 *
 * 后端：app/transport/api/controller/webhook.go
 *   GET  webhook/all / count / deliveries
 *   POST webhook/create / test
 *   PUT  webhook/update / restore
 *   DEL  webhook/remove / delete / clear
 */

// ids 归一化：DELETE 走 query 传参，数组会被序列化成 ids[]= 导致后端取不到，统一转逗号分隔字符串
const toIdsString = (ids) =>
  (Array.isArray(ids) ? ids : [ids])
    .map((i) => Number(i))
    .filter((i) => i > 0)
    .join(',')

// PUT/POST 走 JSON body，直接传数组即可
const toIdsArray = (ids) =>
  (Array.isArray(ids) ? ids : [ids])
    .map((i) => Number(i))
    .filter((i) => i > 0)

/** 订阅列表 */
export const listWebhooks = (params = {}) =>
  call('webhook', 'all', { method: 'GET', params: { page: 1, limit: 20, ...params } })

/** 订阅数量 */
export const countWebhooks = (params = {}) =>
  call('webhook', 'count', { method: 'GET', params })

/** 投递日志（按 webhook_id / status / event 筛选） */
export const listWebhookDeliveries = (params = {}) =>
  call('webhook', 'deliveries', { method: 'GET', params: { page: 1, limit: 20, ...params } })

/**
 * 新建订阅
 * @param {{name: string, url: string, events: string, secret?: string, status?: 0|1, remark?: string}} data
 *        events 为逗号分隔的事件名；secret 留空时后端自动生成
 */
export const createWebhook = (data) =>
  call('webhook', 'create', { method: 'POST', data })

/** 立即投递一条示例 payload（同步返回订阅方响应，用于联调） */
export const testWebhook = (data) =>
  call('webhook', 'test', { method: 'POST', data })

/** 更新订阅（只改提交的字段） */
export const updateWebhook = (data) =>
  call('webhook', 'update', { method: 'PUT', data })

/** 软删除（移入回收站） */
export const removeWebhooks = (ids) =>
  call('webhook', 'remove', { method: 'DELETE', params: { ids: toIdsString(ids) } })

/** 彻底删除（不可恢复） */
export const forceDeleteWebhooks = (ids) =>
  call('webhook', 'delete', { method: 'DELETE', params: { ids: toIdsString(ids) } })

/** 从回收站恢复 */
export const restoreWebhooks = (ids) =>
  call('webhook', 'restore', { method: 'PUT', data: { ids: toIdsArray(ids) } })

/** 清空回收站 */
export const clearWebhookRecycle = () =>
  call('webhook', 'clear', { method: 'DELETE' })
