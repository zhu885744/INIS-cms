/**
 * 用户主页路径
 *
 * 优先用用户号（`/author/n10001`），拿不到时回退主键（`/author/12`）。
 *
 * 为什么要 n 前缀：用户号从 10001 起（10000 + id），和自增 id 完全可能落在
 * 同一段数字上，纯数字分不清是哪种。路由对两种形式都支持，所以回退也能打开；
 * 进入后 `Author.vue` 还会把地址栏里残留的主键形式 replace 成用户号。
 *
 * @param {object} user 含 user_no / id 的用户对象（user_no 缺失时回退 id）
 * @returns {string} 形如 `/author/n10001`，都拿不到时返回空串
 */
export function authorPath(user) {
  if (!user) return ''

  const userNo = Number(user.user_no || user.userNo || 0)
  if (userNo > 0) return `/author/n${userNo}`

  const id = Number(user.id || user.uid || 0)
  return id > 0 ? `/author/${id}` : ''
}
