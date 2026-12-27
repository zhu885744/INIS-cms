import { call } from './request'

/**
 * 私聊 / 群聊消息通知（独立接口 /api/chat-notification）
 *
 * 与站内通知（notification）完全隔离：好友通知、群通知走聊天联系人面板的两个入口，
 * 数据落在独立的 inis_chat_notification 表，由 chat-notification 控制器提供。
 */

const toIds = (ids) =>
  (Array.isArray(ids) ? ids : [ids])
    .map((id) => Number(id))
    .filter((id) => id > 0)
    .join(',')

// 列表：kind = friend | group，留空查全部
export const listChatNotifications = (params = {}) =>
  call('chat-notification', 'list', {
    method: 'GET',
    params: { page: 1, limit: 30, order: 'create_time desc', ...params }
  })

// 未读数：返回 { count, friend, group }
export const getChatNotificationUnread = (kind = '') =>
  call('chat-notification', 'unread-count', {
    method: 'GET',
    params: kind ? { kind } : {}
  })

export const readChatNotification = (id) =>
  call('chat-notification', 'read', { method: 'PUT', data: { id: Number(id) } })

export const readAllChatNotifications = (kind = '') =>
  call('chat-notification', 'read-all', {
    method: 'PUT',
    data: kind ? { kind } : {}
  })

export const removeChatNotification = (id, kind = '') =>
  call('chat-notification', 'remove', {
    method: 'DELETE',
    params: { ids: toIds(id), ...(kind ? { kind } : {}) }
  })

export const clearChatNotifications = (kind = '') =>
  call('chat-notification', 'clear', {
    method: 'DELETE',
    params: kind ? { kind } : {}
  })
