import { call } from '@/api/request.js'

/**
 * 多实例一致性审计（只读）
 *
 * 展示 session / 验证码 / 限流 / 在线状态等 key 在缓存与进程内存间的分布，
 * 数据来自 facade.Consistency 的只读快照，不改动任何状态。
 */
export const consistencySnapshot = () =>
  call('audit-consistency', 'snapshot', { method: 'GET' })

export const consistencyDriver = () =>
  call('audit-consistency', 'driver', { method: 'GET' })
