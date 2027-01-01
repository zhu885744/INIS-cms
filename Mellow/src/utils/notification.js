/**
 * 通知跳转：把通知的 bind_type / bind_id 翻译成前台路由地址
 *
 * 各类型的 bind 语义并不统一（见 app/model/notification.go、app/model/tip.go）：
 *   article / moments / page  → 内容 id，直接进详情页
 *   comment                   → 评论 id，需要先查评论拿到所属内容再跳（本站评论通知也走这里）
 *   user                      → 用户 uid，进用户主页 /author/:id
 *   user-certification        → 认证记录 id，进「我的认证」查看资料与审核状态
 *   links / integral-card / decoration → 固定页面
 *
 * 消息中心（views/community/notifications/Index.vue）与侧栏最新消息（components/SidebarRight.vue）
 * 共用本模块，避免两处维护两份跳转规则。
 */
import { getArticle } from '@/api/article'
import { getComment } from '@/api/comment'
import { getMoment } from '@/api/moments'
import { getPage } from '@/api/pages'
import { authorPath } from '@/utils/author'

const typeLabels = {
  comment: '评论',
  // @ 提及：文章 / 动态 / 独立页 / 评论里被 @ 到（见 app/model/mention.go）
  mention: '@我的',
  like: '点赞',
  follow: '关注',
  collect: '收藏',
  article: '文章',
  page: '页面',
  links: '友链',
  moments: '动态',
  // 装扮：获得 / 续期 / 被回收 / 即将过期 / 已过期
  decoration: '装扮',
  // 勋章：限定勋章即将到期（见 model.BadgeExpireWarn）
  badge: '勋章',
  // 兑换：别人消耗积分兑换了你的付费内容（见 model.SendUnlockNotify）
  unlock: '兑换',
  // 打赏：别人给你送了积分（见 model.SendTipNotify）
  tip: '打赏',
  system: '系统'
}

/** 通知类型中文名 */
export function notificationTypeLabel(t) {
  return typeLabels[t] || '通知'
}

/** 通知类型图标 */
export function notificationIcon(t) {
  return ({
    comment: 'bi bi-chat-dots',
    mention: 'bi bi-at',
    like: 'bi bi-hand-thumbs-up',
    follow: 'bi bi-people',
    collect: 'bi bi-star',
    article: 'bi bi-file-text',
    page: 'bi bi-file-earmark',
    links: 'bi bi-link-45deg',
    moments: 'bi bi-chat-square-text',
    decoration: 'bi bi-gem',
    badge: 'bi bi-award',
    unlock: 'bi bi-coin',
    tip: 'bi bi-gift',
    system: 'bi bi-megaphone'
  })[t] || 'bi bi-bell'
}

/** 通知类型配色分组（对应 tone-* 样式，全部由主题语义色派生） */
export function notificationTone(t) {
  return ({
    comment: 'reply',
    mention: 'reply',
    moments: 'reply',
    like: 'like',
    follow: 'follow',
    collect: 'mark',
    article: 'doc',
    page: 'doc',
    links: 'doc',
    decoration: 'gift',
    badge: 'gift',
    unlock: 'gift',
    tip: 'gift',
    system: 'system'
  })[t] || 'system'
}

/**
 * 内容类型 → 详情地址
 * @param {string} bindType article / moments / page
 * @param {number|string} bindId 内容 id
 * @param {number|string} commentId 可选：评论 id，带上 ?comment= 让详情页高亮该评论
 * @returns {string} 未知类型或 id 非法时返回空串
 */
export function contentLink(bindType, bindId, commentId = 0) {
  const id = Number(bindId) || 0
  if (!id) return ''

  const highlight = Number(commentId) > 0 ? `?comment=${Number(commentId)}` : ''

  switch (String(bindType || '').toLowerCase()) {
    case 'article':
      return `/archives/${id}${highlight}`
    case 'moments':
    case 'moment':
      return `/moments/${id}${highlight}`
    case 'page':
      return `/page/${id}${highlight}`
    default:
      return ''
  }
}

/**
 * 评论 id → 所属内容地址（评论区 / 打赏评论的通知 bind_id 是评论 id）
 * 查不到（评论已删除 / 待审核对当前用户不可见）时返回空串。
 */
export async function commentLink(commentId) {
  const id = Number(commentId) || 0
  if (!id) return ''

  try {
    const res = await getComment(id)
    const data = res?.data || {}
    return contentLink(data.bind_type, data.bind_id, id)
  } catch {
    return ''
  }
}

/**
 * 通知 → 跳转地址
 * @param {{ bind_type?: string, bind_id?: number }} n 通知对象
 * @returns {Promise<string>} 没有可跳转目标时返回空串（调用方自行决定兜底页）
 */
export async function notificationLink(n) {
  const bindType = String(n?.bind_type || '').toLowerCase()
  const bindId = Number(n?.bind_id) || 0

  switch (bindType) {
    case 'links':
      // 友链审核结果：去「我的友链」看状态与驳回原因
      return '/manage/links'
    case 'integral-card':
      // 管理员绑定的积分卡密：去「我的积分 → 卡密兑换」
      return '/user/integral'
    case 'decoration':
      // 装扮（获得 / 续期 / 回收 / 过期）
      return '/user/decorations'
    case 'badge':
      // 勋章（限定勋章即将到期）：去「我的勋章」看进度并佩戴
      return '/user/badges'
    case 'user-certification':
      // 认证（审核结果 / 后台改资料）：去「我的认证」看状态与最新资料
      return '/user/verification'
    case 'user':
      // 用户主页打赏 / 关注 / 提及：通知里带了用户对象就优先用用户号
      return authorPath(n?.user) || (bindId ? `/author/${bindId}` : '')
    case 'comment':
      return commentLink(bindId)
    default:
      return contentLink(bindType, bindId)
  }
}

/**
 * 通知关联内容（跳转地址 + 内容标题）
 *
 * 历史通知正文可能没写内容标题（如旧版审核通过通知），详情弹窗按 bind_type / bind_id
 * 补查一次真实标题；查不到（已删除 / 无权限）时静默降级，不影响弹窗其它信息。
 */
export async function notificationTarget(n) {
  const link = await notificationLink(n)
  const bindType = String(n?.bind_type || '').toLowerCase()
  const bindId = Number(n?.bind_id) || 0
  if (!bindId) return { link, title: '' }

  let kind = bindType
  let id = bindId
  let fallback = ''

  if (kind === 'comment') {
    try {
      const res = await getComment(bindId, 'id,bind_type,bind_id,content')
      const data = res?.data || {}
      kind = String(data.bind_type || '').toLowerCase()
      id = Number(data.bind_id) || 0
      fallback = String(data.content || '').trim().slice(0, 60)
    } catch {
      return { link, title: '' }
    }
  }

  let title = ''
  try {
    if (kind === 'article') {
      const res = await getArticle(id)
      title = String(res?.data?.title || '').trim()
    } else if (kind === 'moments' || kind === 'moment') {
      const res = await getMoment(id)
      title = String(res?.data?.content || '').replace(/<[^>]*>/g, '').trim().slice(0, 60)
    } else if (kind === 'page') {
      const res = await getPage({ id })
      title = String(res?.data?.title || '').trim()
    }
  } catch {
    title = ''
  }

  return { link, title: title || fallback }
}
