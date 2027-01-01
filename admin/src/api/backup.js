import { call } from '@/api/request.js'
import { API_BASE_URL } from '@/utils/runtimeConfig'
import { getCookie } from '@/utils/cookie'
import { TOKEN_NAME } from '@/api/request.js'

/**
 * 站点备份与迁移接口封装
 *
 * 后端见 app/transport/api/controller/backup.go（路由 /api/backup/<method>）：
 *   - preview ：只读预览（表/行数、附件、驱动）
 *   - export  ：流式 zip 下载（manifest.json + volumes/*.json.gz + attachments/*）
 *   - validate：上传备份包校验完整性与 SHA256，不写库
 *   - restore ：上传备份包 + confirm=yes 二次确认，事务恢复（仅超管）
 *
 * export 走原生 fetch + blob：call()/axios 拦截器期望 JSON，直接下载二进制会拿到坏包。
 */

// 只读预览：{ tables, attachment_count, local_attachments, cos_only, storage_driver, inis_version, config_files }
export const backupPreview = () =>
  call('backup', 'preview', { method: 'GET', config: { dedupe: false } })

/**
 * 导出备份包（二进制下载）
 * @param {object} options
 * @param {boolean} options.masked 是否脱敏敏感字段（默认 true）
 * @param {number}  options.volume 单卷大小 MB（默认 20）
 */
export async function exportBackup({ masked = true, volume = 20 } = {}) {
  const query = new URLSearchParams({
    masked: masked ? '1' : '0',
    volume: String(volume)
  }).toString()

  const token = getCookie(TOKEN_NAME) || localStorage.getItem('mellow_token') || ''
  const res = await fetch(`${API_BASE_URL}/backup/export?${query}`, {
    method: 'GET',
    credentials: 'include',
    headers: token ? { Authorization: token } : {}
  })

  // 权限不足 / 生成失败时后端返回 JSON（HTTP 200），直接下载会得到坏 zip
  if (!(res.headers.get('content-type') || '').includes('zip')) {
    let message = '导出失败'
    try {
      message = (await res.json())?.msg || message
    } catch {
      /* 非 JSON 就保留默认文案 */
    }
    throw new Error(message)
  }

  // 优先用后端 Content-Disposition 提供的文件名（含版本号与时间戳）
  const disposition = res.headers.get('content-disposition') || ''
  const matched = disposition.match(/filename="?([^";]+)"?/i)
  const fallback = `inis-backup-${new Date().toISOString().slice(0, 10)}.zip`
  const filename = matched?.[1] || fallback

  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

/**
 * 上传并校验备份包（不写库）
 * @param {File} file 备份 zip
 */
export const validateBackup = (file) => {
  const form = new FormData()
  form.append('file', file)
  return call('backup', 'validate', {
    method: 'POST',
    data: form,
    config: { timeout: 0 }
  })
}

/**
 * 恢复备份（危险操作，仅超管）
 *
 * confirm 必须是字符串 'yes'；后端会二次校验，缺失直接 400，
 * 因此这里不提供「默认确认」，由页面让用户输入后再传。
 * @param {File} file 备份 zip
 * @param {string} confirm 用户输入的确认串（必须为 yes）
 */
export const restoreBackup = (file, confirm) => {
  const form = new FormData()
  form.append('file', file)
  form.append('confirm', confirm)
  return call('backup', 'restore', {
    method: 'POST',
    data: form,
    config: { timeout: 0 }
  })
}
