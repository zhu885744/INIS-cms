/**
 * 公告类型（placard.type）：notice 公告 / warning 警告 / info 提示
 *
 * 后台「公告类型」下拉与列表圆点/标签（views/admin/Placard.vue）、首页轮播圆点与
 * 公告内容弹窗的类型标签（views/content/home/Index.vue）全部读这里，改文案或配色只动一处。
 *
 * 配色说明：三者的色相刻意拉开，避免「公告」和「警告」看起来是同一个颜色
 * （历史上公告用主题朱砂 --primary、警告用 #d9544d，两个红色几乎无法区分）：
 *   公告 → 主题朱砂（品牌色，正式发布）
 *   警告 → 主题琥珀（--warning，警示语义，浅色/暗色主题各自适配）
 *   提示 → 天蓝（信息语义）
 *
 * color 用于文字/圆点，bg 是同色淡底：用 color-mix 从同一个 CSS 变量派生，
 * 换主题主色 / 警告色时淡底会一起跟随，不再写死朱砂 / 琥珀的 rgba。
 */
export const PLACARD_TYPES = [
  {
    value: 'notice',
    label: '公告',
    color: 'var(--primary)',
    bg: 'color-mix(in srgb, var(--primary) 12%, transparent)'
  },
  {
    value: 'warning',
    label: '警告',
    color: 'var(--warning)',
    bg: 'color-mix(in srgb, var(--warning) 16%, transparent)'
  },
  {
    value: 'info',
    label: '提示',
    color: 'var(--primary-deep)',
    bg: 'color-mix(in srgb, var(--primary-deep) 14%, transparent)'
  }
]

/** 归一化类型值：未知或空值回退 notice（与后端默认类型一致） */
export function placardTypeKey(type) {
  return PLACARD_TYPES.some((item) => item.value === type) ? type : 'notice'
}

/** 取类型定义（含 label / color / bg） */
export function placardTypeOf(type) {
  const key = placardTypeKey(type)
  return PLACARD_TYPES.find((item) => item.value === key) || PLACARD_TYPES[0]
}

/** 类型文案，如「公告」「警告」「提示」 */
export function placardTypeLabel(type) {
  return placardTypeOf(type).label
}

/** 类型主色（圆点 / 文字用） */
export function placardTypeColor(type) {
  return placardTypeOf(type).color
}

/** 类型标签的行内样式：文字用类型色、底色用同色淡底 */
export function placardTypeStyle(type) {
  const item = placardTypeOf(type)
  return { color: item.color, background: item.bg }
}

/**
 * 公告单行摘要：把后台富文本压成纯文本，保证首页横幅无论什么内容都只占一行。
 * 列表 / 换行 / 图片 / 表格等块级结构在横幅里一律展平，完整富文本留在详情弹窗中渲染。
 */
export function placardPreview(html) {
  if (!html) return ''
  const doc = new DOMParser().parseFromString(String(html), 'text/html')
  doc.querySelectorAll('script, style').forEach((node) => node.remove())
  return (doc.body.textContent || '').replace(/\s+/g, ' ').trim()
}
