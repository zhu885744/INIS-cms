/**
 * Mellow 内置独立页面注册表
 *
 * 机制：后台「独立页面」新建一条 key = 下表的页面记录（并审核通过）后，
 * 前台访问 /<key> 或 /page/<id> 时会加载这里注册的专属页面组件（而不是通用 Markdown 渲染）。
 * 删除 / 下架 / 待审核该独立页面，即可隐藏对应专属页面 —— 显示与否完全由后端页面记录控制。
 *
 * 约定：
 *  - key 小写、短横线/字母数字；不能与 Mellow 已有固定路由冲突（articles / topics / links / search / badges / user 等）。
 *  - 专属页面组件会收到 `page`（后台独立页面完整数据，含 title / remark / content / id / json 等），
 *    可以用 title、remark 作为页面标题与说明，用 id 做评论/点赞等页内交互的绑定对象。
 *  - 新增一个页面只需：在 special/ 下新建 .vue 组件，并在 SPECIAL_PAGES 里加一条。
 */
import { defineAsyncComponent } from 'vue'

export const SPECIAL_PAGES = {
  guestbook: {
    name: '留言板',
    description: '把页面评论做成留言板：顶部展示标题与说明，下方直接留言',
    component: defineAsyncComponent(() => import('./Guestbook.vue'))
  },
  photowall: {
    name: '照片墙',
    description: '自动汇总全站带图动态，按瀑布流展示最近的照片',
    component: defineAsyncComponent(() => import('./PhotoWall.vue'))
  }
}

/** 按后台独立页面的 key 解析专属页面组件；未注册返回 null（走通用 Markdown 页面） */
export function resolveSpecialPage(key) {
  const normalized = String(key || '').trim().toLowerCase()
  if (!normalized) return null
  return SPECIAL_PAGES[normalized]?.component || null
}

/** 给后台/文档使用的 key 列表 */
export const SPECIAL_PAGE_KEYS = Object.keys(SPECIAL_PAGES)
