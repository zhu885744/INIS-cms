/**
 * 分享海报：用 Canvas 画成「一张图」，可保存 / 长按转发
 *
 * 为什么不用 DOM 截图（html2canvas 之类）：
 *   - 多一个几十 KB 的依赖，且要处理字体、跨域图片、transform 等兼容问题；
 *   - 海报版式是固定的（品牌区 + 标题 + 摘要 + 二维码），直接用 Canvas 画
 *     更可控，产物体积也更小（750 宽的 PNG 通常 100~200KB）。
 *
 * 所有素材都是 dataURL / 纯文本，不涉及跨域图片，canvas 不会被污染。
 */

const FONT_FAMILY =
  'system-ui, -apple-system, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'

const POSTER_WIDTH = 750
const PADDING = 52

// 品牌区 / 内容区 / 底部的固定高度
const BRAND_HEIGHT = 210
const FOOT_HEIGHT = 190

const FALLBACK_COLOR = {
  bg: '#ffffff',
  text: '#1f2328',
  soft: '#4b5563',
  light: '#8b95a1',
  line: '#e8eaee',
  brandFrom: '#c7482a',
  brandTo: '#a5371c',
  brandContrast: '#ffffff'
}

// 画布不认 CSS 变量：生成前从 :root 读主题 token，取首个纯色值（渐变取第一个色标）
function readThemeColor(name, fallback) {
  if (typeof document === 'undefined') return fallback
  const raw = getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  if (!raw) return fallback
  const hex = raw.match(/#[0-9a-fA-F]{3,8}\b/)
  if (hex) return hex[0]
  const rgb = raw.match(/rgba?\([^)]*\)/)
  if (rgb) return rgb[0]
  if (/^[a-z]+$/i.test(raw)) return raw
  return fallback
}

function posterColors() {
  return {
    bg: readThemeColor('--paper-0', FALLBACK_COLOR.bg),
    text: readThemeColor('--ink-900', FALLBACK_COLOR.text),
    soft: readThemeColor('--ink-700', FALLBACK_COLOR.soft),
    light: readThemeColor('--ink-500', FALLBACK_COLOR.light),
    line: readThemeColor('--line-soft', FALLBACK_COLOR.line),
    brandFrom: readThemeColor('--cinnabar', FALLBACK_COLOR.brandFrom),
    brandTo: readThemeColor('--cinnabar-deep', FALLBACK_COLOR.brandTo),
    brandContrast: readThemeColor('--primary-contrast', FALLBACK_COLOR.brandContrast)
  }
}

function colorWithAlpha(color, alpha) {
  const text = String(color || '').trim()
  const hex = text.match(/^#([0-9a-f]{3}|[0-9a-f]{6})$/i)
  if (!hex) return text
  let value = hex[1]
  if (value.length === 3) value = value.split('').map((char) => char + char).join('')
  const number = parseInt(value, 16)
  return `rgba(${(number >> 16) & 0xff}, ${(number >> 8) & 0xff}, ${number & 0xff}, ${alpha})`
}

function loadImage(src) {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = reject
    img.src = src
  })
}

/**
 * 按宽度折行，最多 maxLines 行，超出部分补省略号
 *
 * 逐字符测量而不是按空格切：中文没有空格，按单词折行整段会溢出。
 */
function wrapLines(ctx, text, maxWidth, maxLines) {
  const source = String(text || '')
    .replace(/\s+/g, ' ')
    .trim()
  if (!source) return []

  const lines = []
  let line = ''
  let overflow = false

  for (const char of source) {
    const next = line + char
    if (line && ctx.measureText(next).width > maxWidth) {
      lines.push(line)
      line = char
      if (lines.length === maxLines) {
        // 还有字符没排上，标记溢出（只有真的截断才补省略号）
        overflow = true
        break
      }
    } else {
      line = next
    }
  }

  if (!overflow && lines.length < maxLines && line) {
    lines.push(line)
  }

  if (overflow && lines.length) {
    let last = lines[maxLines - 1] || ''
    while (last.length > 1 && ctx.measureText(`${last}…`).width > maxWidth) {
      last = last.slice(0, -1)
    }
    lines[maxLines - 1] = `${last}…`
  }

  return lines
}

/**
 * 生成分享海报
 *
 * @param {object} options
 * @param {string} options.title     主标题（文章标题 / 动态摘要 / 昵称 + 的主页）
 * @param {string} [options.desc]    摘要，最多 3 行
 * @param {string} [options.meta]    一行小字（作者 / 板块 / 用户号）
 * @param {string} [options.kind]    类型标签：文章 / 动态 / 主页
 * @param {string} options.qrDataUrl 二维码（QRCode.toDataURL 的产物）
 * @param {string} [options.siteName] 站点名，默认 INIS
 * @param {string} [options.siteHost] 域名，默认取 location.host
 * @returns {Promise<string>} PNG 的 dataURL
 */
export async function renderSharePoster(options = {}) {
  const {
    title = '',
    desc = '',
    meta = '',
    kind = '',
    qrDataUrl = '',
    siteName = 'INIS',
    siteHost = typeof window !== 'undefined' ? window.location.host : ''
  } = options

  // 先用一个临时画布量文字，量完再定最终高度（否则要么留白要么截断）
  const measureCanvas = document.createElement('canvas')
  const measureCtx = measureCanvas.getContext('2d')

  const contentWidth = POSTER_WIDTH - PADDING * 2

  measureCtx.font = `600 34px ${FONT_FAMILY}`
  const titleLines = wrapLines(measureCtx, title || '扫码查看', contentWidth, 3)

  measureCtx.font = `24px ${FONT_FAMILY}`
  const descLines = desc ? wrapLines(measureCtx, desc, contentWidth, 3) : []

  const titleHeight = titleLines.length * 50
  const metaHeight = meta ? 36 : 0
  const descHeight = descLines.length ? descLines.length * 38 + 18 : 0
  const contentHeight = titleHeight + metaHeight + descHeight + (descHeight ? 8 : 0)

  // 多留 30px，避免内容最后一行的基线正好压在底部分割线上
  const totalHeight = BRAND_HEIGHT + PADDING + contentHeight + FOOT_HEIGHT + 30

  const canvas = document.createElement('canvas')
  canvas.width = POSTER_WIDTH
  canvas.height = totalHeight

  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('当前浏览器不支持 Canvas')

  const color = posterColors()

  // 背景
  ctx.fillStyle = color.bg
  ctx.fillRect(0, 0, canvas.width, canvas.height)

  // ---------- 品牌区 ----------
  const gradient = ctx.createLinearGradient(0, 0, POSTER_WIDTH, BRAND_HEIGHT)
  gradient.addColorStop(0, color.brandFrom)
  gradient.addColorStop(1, color.brandTo)
  ctx.fillStyle = gradient
  ctx.fillRect(0, 0, POSTER_WIDTH, BRAND_HEIGHT)

  // 右上角装饰圆
  ctx.fillStyle = colorWithAlpha(color.brandContrast, 0.12)
  ctx.beginPath()
  ctx.arc(POSTER_WIDTH - 40, 40, 96, 0, Math.PI * 2)
  ctx.fill()
  ctx.beginPath()
  ctx.arc(POSTER_WIDTH - 150, 150, 60, 0, Math.PI * 2)
  ctx.fill()

  ctx.textAlign = 'center'
  ctx.textBaseline = 'alphabetic'

  if (kind) {
    ctx.fillStyle = colorWithAlpha(color.brandContrast, 0.82)
    ctx.font = `22px ${FONT_FAMILY}`
    ctx.fillText(kind, POSTER_WIDTH / 2, 64)
  }

  // 站点标题可能很长（中文十个字就 440px），超宽时逐步缩小字号而不是溢出画布
  let brandSize = 44
  ctx.font = `700 ${brandSize}px ${FONT_FAMILY}`
  while (brandSize > 24 && ctx.measureText(siteName).width > POSTER_WIDTH - 120) {
    brandSize -= 2
    ctx.font = `700 ${brandSize}px ${FONT_FAMILY}`
  }
  ctx.fillStyle = color.brandContrast
  ctx.fillText(siteName, POSTER_WIDTH / 2, BRAND_HEIGHT / 2 + 14)

  ctx.fillStyle = colorWithAlpha(color.brandContrast, 0.7)
  ctx.font = `20px ${FONT_FAMILY}`
  ctx.fillText(siteHost, POSTER_WIDTH / 2, BRAND_HEIGHT / 2 + 52)

  // ---------- 内容区 ----------
  ctx.textAlign = 'left'
  let cursorY = BRAND_HEIGHT + PADDING + 36

  ctx.fillStyle = color.text
  ctx.font = `600 34px ${FONT_FAMILY}`
  for (const line of titleLines) {
    ctx.fillText(line, PADDING, cursorY)
    cursorY += 50
  }

  if (meta) {
    ctx.fillStyle = color.light
    ctx.font = `22px ${FONT_FAMILY}`
    ctx.fillText(meta, PADDING, cursorY + 6)
    cursorY += 36
  }

  if (descLines.length) {
    // 分割线
    ctx.strokeStyle = color.line
    ctx.lineWidth = 1
    ctx.beginPath()
    ctx.moveTo(PADDING, cursorY + 10)
    ctx.lineTo(POSTER_WIDTH - PADDING, cursorY + 10)
    ctx.stroke()

    cursorY += 26
    ctx.fillStyle = color.soft
    ctx.font = `24px ${FONT_FAMILY}`
    for (const line of descLines) {
      ctx.fillText(line, PADDING, cursorY + 24)
      cursorY += 38
    }
  }

  // ---------- 底部：二维码 ----------
  const footTop = totalHeight - FOOT_HEIGHT
  ctx.strokeStyle = color.line
  ctx.beginPath()
  ctx.moveTo(PADDING, footTop)
  ctx.lineTo(POSTER_WIDTH - PADDING, footTop)
  ctx.stroke()

  const qrSize = 128
  const qrX = PADDING
  const qrY = footTop + (FOOT_HEIGHT - qrSize) / 2

  if (qrDataUrl) {
    try {
      const qrImage = await loadImage(qrDataUrl)
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(qrX - 6, qrY - 6, qrSize + 12, qrSize + 12)
      ctx.drawImage(qrImage, qrX, qrY, qrSize, qrSize)
    } catch {
      /* 二维码加载失败就留空，不影响文字部分 */
    }
  }

  const textX = qrX + qrSize + 28
  ctx.fillStyle = color.text
  ctx.font = `600 26px ${FONT_FAMILY}`
  ctx.fillText('扫码查看详情', textX, qrY + 48)

  ctx.fillStyle = color.light
  ctx.font = `20px ${FONT_FAMILY}`
  ctx.fillText(siteHost, textX, qrY + 86)

  return canvas.toDataURL('image/png')
}
