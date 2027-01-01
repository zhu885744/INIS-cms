import { call } from './request'

/**
 * 人工审核留痕与待审工作台（后台）
 *
 * 后端：app/transport/api/controller/audit-queue.go
 *   GET  audit-queue/all      留痕历史（target_type / status / uid / action 筛选）
 *   GET  audit-queue/count    留痕条数
 *   GET  audit-queue/pending  待审内容（四张内容表 audit=0/3 合并）
 *   POST audit-queue/review   处置：pass / reject / reviewing（写留痕 + 回写内容表）
 *   DEL  audit-queue/cancel   软删留痕
 */

/** 审核动作（与 model.AuditAction* 同源） */
export const AUDIT_ACTIONS = [
  { value: 'pass', label: '通过' },
  { value: 'reject', label: '驳回' },
  { value: 'reviewing', label: '转复审' }
]

/** 审核状态（与 model.AuditStatus* 同源） */
export const AUDIT_STATUSES = [
  { value: '', label: '全部状态' },
  { value: '0', label: '待审核' },
  { value: '1', label: '审核通过' },
  { value: '2', label: '审核未通过' },
  { value: '3', label: '复审中' }
]

/** 内容类型（与后端 auditQueueTargets 同源） */
export const AUDIT_TARGETS = [
  { value: '', label: '全部类型' },
  { value: 'article', label: '文章' },
  { value: 'moment', label: '动态' },
  { value: 'comment', label: '评论' },
  { value: 'pages', label: '独立页面' }
]

// ids 归一化：DELETE 走 query，数组会被序列化成 ids[]=，统一转逗号分隔字符串
const toIdsString = (ids) =>
  (Array.isArray(ids) ? ids : [ids])
    .map((i) => Number(i))
    .filter((i) => i > 0)
    .join(',')

/** 审核留痕历史 */
export const listAuditQueue = (params = {}) =>
  call('audit-queue', 'all', { method: 'GET', params: { page: 1, limit: 20, ...params } })

/** 留痕条数 */
export const countAuditQueue = (params = {}) =>
  call('audit-queue', 'count', { method: 'GET', params })

/** 待审内容列表（audit=0 待审核 / audit=3 复审中） */
export const listPendingAudit = (params = {}) =>
  call('audit-queue', 'pending', { method: 'GET', params: { page: 1, limit: 20, ...params } })

/**
 * 审核处置
 * @param {{target_type: string, target_id: number, action: 'pass'|'reject'|'reviewing', reason?: string}} data
 */
export const reviewAudit = (data) =>
  call('audit-queue', 'review', { method: 'POST', data })

/** 软删留痕（误操作撤销，不改内容审核状态） */
export const cancelAudit = (ids) =>
  call('audit-queue', 'cancel', { method: 'DELETE', params: { ids: toIdsString(ids) } })
