/**
 * 正文卡片自动填充
 *
 * 短代码只写 ID（@[user](12) / @[article](34)），渲染器给出占位节点，
 * 这里按 ID 批量拉取真实数据后填进卡片：用户显示头像 / 昵称 / 简介，
 * 文章显示标题 / 摘要。这样作者不用手填文案，资料变更后卡片也会跟着更新。
 *
 * 用法：在 v-html 渲染完成后的地方调用 hydrateCards(el)
 * （文章 / 页面详情 onMounted + watch，编辑器预览 watch）
 */

import { getUsersBatch } from '@/shared/api/users'
import { listArticles } from '@/shared/api/article'
import { getFullUrl } from '@/shared/utils/runtimeConfig'
import { escapeHtml, safeEmojiUrl } from '@/shared/utils/emoji'
import { formatDate } from '@/shared/utils/time'

const escape = (value) => escapeHtml(String(value ?? ''))

/** 摘要里的 [emoji:url] 渲染成小图，其余按纯文本转义 */
function renderAbstract(text, size = 20) {
  const source = String(text ?? '')
  let html = escape(source)
  html = html.replace(/\[emoji:\s*([^\]]+)\]/g, (match, url) => {
    const safe = safeEmojiUrl(url)
    if (!safe) return match
    return `<img src="${safe}" alt="emoji" style="width:${size}px;height:${size}px;vertical-align:middle;object-fit:contain;">`
  })
  return html
}

function userCardHtml(user, id) {
  const name = escape(user.nickname || `用户 #${id}`)
  const avatar = user.avatar
    ? `<img class="md-card-avatar" src="${escape(getFullUrl(user.avatar))}" alt="" loading="lazy">`
    : `<i class="bi bi-person-circle md-card-avatar is-placeholder" aria-hidden="true"></i>`
  const desc = escape(user.description || user.remarks || user.title || '')
  return (
    `<span class="md-card-avatar-wrap">${avatar}</span>` +
    `<span class="md-card-main"><strong class="md-card-title">${name}</strong>` +
    (desc ? `<small class="md-card-desc">${desc}</small>` : '') +
    `</span>`
  )
}

function articleCardHtml(article, id) {
  const title = escape(article.title || `文章 #${id}`)
  const rawAbstract = String(article.abstract || '').replace(/<[^>]*>/g, ' ').trim()
  const abstract = rawAbstract ? renderAbstract(rawAbstract.slice(0, 120)) : ''

  // 底部：作者 · 日期
  const author = article.result?.author
  const authorName = escape(author?.nickname || '匿名')
  const date = formatDate(article.publish_time || article.create_time)
  const metaParts = [authorName]
  if (date) metaParts.push(escape(date))
  const metaHtml = `<span class="md-card-meta">${metaParts.join(' · ')}</span>`

  return (
    `<span class="md-card-main md-card-main-full">` +
    `<strong class="md-card-title">${title}</strong>` +
    (abstract ? `<small class="md-card-desc">${abstract}</small>` : '') +
    metaHtml +
    `</span>`
  )
}

/**
 * 填充容器内所有未处理的卡片占位节点（幂等：已填充的会被跳过）
 * @param {HTMLElement|null} root 正文容器
 */
export async function hydrateCards(root) {
  if (!root?.querySelectorAll) return
  const cards = Array.from(root.querySelectorAll('[data-card-kind][data-card-id]:not([data-card-loaded])'))
  if (!cards.length) return

  const userIds = []
  const articleIds = []
  cards.forEach((el) => {
    const id = Number(el.dataset.cardId)
    if (!Number.isFinite(id) || id <= 0) return
    if (el.dataset.cardKind === 'user') {
      if (!userIds.includes(id)) userIds.push(id)
    } else if (!articleIds.includes(id)) {
      articleIds.push(id)
    }
  })

  const users = new Map()
  const articles = new Map()

  const tasks = []
  if (userIds.length) {
    tasks.push(
      getUsersBatch(userIds, 'id,nickname,avatar,description,title')
        .then((res) => {
          const list = res?.data?.data || res?.data || []
          if (Array.isArray(list)) list.forEach((u) => users.set(Number(u.id), u))
        })
        .catch(() => {})
    )
  }
  if (articleIds.length) {
    // 用 all 批量取（不会像 one 那样刷浏览量）；field 带上 result，
    // AfterFind 会算好 result.author（昵称 / 头像）
    tasks.push(
      listArticles({
        ids: articleIds.join(','),
        field: 'id,title,abstract,publish_time,create_time,result',
        limit: 50,
        where: { audit: 1, status: 1 }
      })
        .then((res) => {
          const list = res?.data?.data || res?.data || []
          if (Array.isArray(list)) list.forEach((a) => articles.set(Number(a.id), a))
        })
        .catch(() => {})
    )
  }
  await Promise.all(tasks)

  cards.forEach((el) => {
    const id = Number(el.dataset.cardId)
    if (!Number.isFinite(id) || id <= 0) return
    const isUser = el.dataset.cardKind === 'user'
    const data = isUser ? users.get(id) : articles.get(id)
    // 拉不到数据（删号 / 删文 / 未审核）时保留链接，只显示 ID，不要空白卡片
    el.innerHTML = data
      ? isUser
        ? userCardHtml(data, id)
        : articleCardHtml(data, id)
      : `<span class="md-card-main"><strong class="md-card-title">${isUser ? '用户' : '文章'} #${id}</strong><small class="md-card-desc">内容已不可访问</small></span>`
    el.setAttribute('data-card-loaded', '1')
  })
}
