/**
 * 主题配色用的颜色计算
 *
 * 只服务后台「主题配色」页：主色派生（主色 → 按下态 / 浅调）与可读性检查（WCAG 对比度）。
 * 只解析 #hex（3 / 4 / 6 / 8 位）与 rgb() / rgba()，也就是 ColorPicker 会输出的形态；
 * 渐变与 CSS 颜色关键字返回 null，调用方自行降级（渐变先取首个色标）。
 *
 * 透明度不参与亮度计算：主题里的文字 / 背景都是实色，带 alpha 的值按实色估算即可，
 * 比强行按底色合成更简单，也不会因为叠层顺序不同得出相反结论。
 */

const HEX_PATTERN = /^#([0-9a-f]{3,8})$/i
const RGB_PATTERN = /^rgba?\(\s*([^)]*)\)$/i

function clampChannel(value) {
  return Math.min(255, Math.max(0, Math.round(value)))
}

function clampAlpha(value) {
  return Math.min(1, Math.max(0, value))
}

/** 解析 #hex（3 / 4 / 6 / 8 位），失败返回 null */
function parseHex(text) {
  let hex = text.slice(1)
  if (hex.length === 3 || hex.length === 4) {
    hex = hex
      .split('')
      .map((char) => char + char)
      .join('')
  }
  if (hex.length !== 6 && hex.length !== 8) return null

  const channel = (index) => parseInt(hex.slice(index, index + 2), 16)
  const red = channel(0)
  const green = channel(2)
  const blue = channel(4)
  if ([red, green, blue].some((item) => Number.isNaN(item))) return null

  return { r: red, g: green, b: blue, a: hex.length === 8 ? channel(6) / 255 : 1 }
}

/** 解析 rgb() / rgba()（支持百分比通道与空格分隔），失败返回 null */
function parseRgb(body) {
  const parts = body.split(/[\s,/]+/).filter(Boolean)
  if (parts.length < 3) return null

  const channel = (part) => {
    const value = parseFloat(part)
    if (!Number.isFinite(value)) return NaN
    return clampChannel(part.endsWith('%') ? value * 2.55 : value)
  }

  const [red, green, blue] = parts.slice(0, 3).map(channel)
  if ([red, green, blue].some((item) => Number.isNaN(item))) return null

  let alpha = 1
  if (parts[3]) {
    const value = parseFloat(parts[3])
    if (Number.isFinite(value)) alpha = parts[3].endsWith('%') ? value / 100 : value
  }

  return { r: red, g: green, b: blue, a: clampAlpha(alpha) }
}

/**
 * 解析颜色
 * @param {string} value #rgb / #rgba / #rrggbb / #rrggbbaa / rgb() / rgba()
 * @returns {{r: number, g: number, b: number, a: number} | null}
 */
export function parseColor(value) {
  const text = String(value ?? '')
    .trim()
    .toLowerCase()
  if (!text) return null

  if (HEX_PATTERN.test(text)) return parseHex(text)

  const match = text.match(RGB_PATTERN)
  if (match) return parseRgb(match[1])

  return null
}

/** RGB 转 #rrggbb（alpha 丢弃：派生色与主题里的其它颜色一样按实色存） */
export function toHex(color) {
  const hex = (value) => clampChannel(value).toString(16).padStart(2, '0')
  return `#${hex(color.r)}${hex(color.g)}${hex(color.b)}`
}

/**
 * 混色：ratio 为「向 to 靠拢的比例」，0 返回 from、1 返回 to
 * @returns {string} #rrggbb，解析失败返回空字符串
 */
export function mixColor(from, to, ratio) {
  const start = parseColor(from)
  const end = parseColor(to)
  if (!start || !end) return ''

  const weight = Math.min(1, Math.max(0, Number(ratio) || 0))
  const channel = (a, b) => a * (1 - weight) + b * weight

  return toHex({
    r: channel(start.r, end.r),
    g: channel(start.g, end.g),
    b: channel(start.b, end.b)
  })
}

/** WCAG 相对亮度；解析失败返回 null */
export function relativeLuminance(value) {
  const color = parseColor(value)
  if (!color) return null

  const channel = (input) => {
    const ratio = input / 255
    return ratio <= 0.03928 ? ratio / 12.92 : ((ratio + 0.055) / 1.055) ** 2.4
  }

  return 0.2126 * channel(color.r) + 0.7152 * channel(color.g) + 0.0722 * channel(color.b)
}

/**
 * WCAG 2.1 对比度（1:1 ~ 21:1）
 * @returns {number | null} 任一颜色无法解析时返回 null
 */
export function contrastRatio(foreground, background) {
  const first = relativeLuminance(foreground)
  const second = relativeLuminance(background)
  if (first === null || second === null) return null

  const lighter = Math.max(first, second)
  const darker = Math.min(first, second)
  return (lighter + 0.05) / (darker + 0.05)
}

/**
 * 对比度等级
 *
 * AAA ≥ 7、AA ≥ 4.5（正文）、偏低 ≥ 3（图标 / 大字），再低就是不足。
 * 用「偏低 / 不足」而不是「不达标」，是为了区分「勉强能看」与「确实看不清」。
 * @returns {{ key: string, label: string }}
 */
export function contrastLevel(ratio) {
  if (!Number.isFinite(ratio)) return { key: 'fail', label: '—' }
  if (ratio >= 7) return { key: 'aaa', label: 'AAA' }
  if (ratio >= 4.5) return { key: 'aa', label: 'AA' }
  if (ratio >= 3) return { key: 'low', label: '偏低' }
  return { key: 'fail', label: '不足' }
}

/**
 * 背景可能有多个（主色 + 渐变色标）时的文字色
 *
 * 按每个背景算一遍，取「最差一处」的对比度来比较：叠了渐变的按钮，
 * 文字要在整条渐变上都看得清。候选顺序即对比度相同时的优先级。
 */
export function bestContrastTextOn(backgrounds = [], candidates = []) {
  const list = candidates.filter(Boolean)
  if (!list.length) return '#ffffff'

  let best = list[0]
  let bestRatio = -1

  list.forEach((candidate) => {
    let worst = -1
    backgrounds.forEach((background) => {
      const ratio = contrastRatio(background, candidate)
      if (ratio === null) return
      if (worst < 0 || ratio < worst) worst = ratio
    })
    if (worst >= 0 && worst > bestRatio) {
      best = candidate
      bestRatio = worst
    }
  })

  return best
}

/**
 * 从渐变里抽出可参与亮度计算的色标（只认 #hex，rgb() 不解析亮度）
 * 与后端 themeColorTokens 一致，用于把渐变色标一并当作文字底色。
 */
export function extractColorTokens(value) {
  const text = String(value ?? '').trim()
  if (!/gradient\(/i.test(text)) return []

  const matches = text.match(/#[0-9a-f]{3,8}/gi) || []
  return matches.filter((item) => parseColor(item) !== null)
}
