/**
 * 分类层级 URL 生成
 *
 * 顶层：/category/父key（或 id）
 * 子级：/category/父key/子key
 *
 * 子分类对象若带 parent_key（文章卡片里后端补的父级 key），无需再传 parent；
 * 否则显式传 parent（分类列表 / 详情页的子分类导航）。
 */
export function categoryPath(category, parent = null) {
  if (!category) return '/categories'
  const key = category.key || category.id
  if (!key) return '/categories'

  const parentKey = parent?.key || parent?.id || category.parent_key
  if (parentKey && Number(category.pid || 0) > 0) {
    return `/category/${parentKey}/${key}`
  }
  return `/category/${key}`
}
