<template>
  <div class="backup-admin">
    <!-- 概览 -->
    <section class="card card-pad panel">
      <header class="panel-head">
        <div>
          <h2 class="block-title">站点备份与迁移</h2>
          <p class="block-desc">
            导出数据库分卷包与本地附件，或校验 / 恢复既有备份。
            <code>config/*.toml</code> 只列出清单，不会自动覆盖，恢复后需人工比对。
          </p>
        </div>
        <div class="head-actions">
          <button class="btn btn-sm" :disabled="loadingPreview" title="刷新预览" @click="loadPreview">
            <i class="bi bi-arrow-clockwise" /> 刷新
          </button>
        </div>
      </header>

      <div v-if="loadingPreview" class="is-loading"><span class="spinner" /> 加载中...</div>

      <template v-else>
        <div class="stat-grid">
          <div class="stat-card">
            <span class="stat-icon"><i class="bi bi-table" /></span>
            <span class="stat-body">
              <span class="stat-value">{{ preview.tables?.length || 0 }}</span>
              <span class="stat-label">数据表</span>
            </span>
          </div>
          <div class="stat-card">
            <span class="stat-icon"><i class="bi bi-list-ol" /></span>
            <span class="stat-body">
              <span class="stat-value">{{ totalRows }}</span>
              <span class="stat-label">总行数</span>
            </span>
          </div>
          <div class="stat-card">
            <span class="stat-icon"><i class="bi bi-paperclip" /></span>
            <span class="stat-body">
              <span class="stat-value">{{ preview.attachment_count || 0 }}</span>
              <span class="stat-label">附件（本地 {{ preview.local_attachments || 0 }} / 云端 {{ preview.cos_only || 0 }}）</span>
            </span>
          </div>
          <div class="stat-card">
            <span class="stat-icon"><i class="bi bi-hdd-stack" /></span>
            <span class="stat-body">
              <span class="stat-value small">{{ preview.storage_driver || '—' }}</span>
              <span class="stat-label">当前存储驱动</span>
            </span>
          </div>
        </div>

        <div class="table-wrap">
          <table class="backup-table">
            <thead>
              <tr><th>表名</th><th class="cell-num">行数</th></tr>
            </thead>
            <tbody>
              <tr v-for="t in preview.tables || []" :key="t.name">
                <td><code>{{ t.name }}</code></td>
                <td class="cell-num">{{ formatNumber(t.rows) }}</td>
              </tr>
              <tr v-if="!(preview.tables || []).length">
                <td colspan="2" class="empty-cell">暂无数据表</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-if="(preview.config_files || []).length" class="config-note">
          <strong><i class="bi bi-exclamation-triangle" /> 配置文件需人工比对：</strong>
          <span v-for="(cf, i) in preview.config_files" :key="cf.path">
            <code>{{ cf.path }}</code><template v-if="i < preview.config_files.length - 1">、</template>
          </span>
        </div>
      </template>
    </section>

    <!-- 导出 -->
    <section class="card card-pad">
      <header class="panel-head">
        <div>
          <h2 class="block-title">导出备份</h2>
          <p class="block-desc">生成 zip：manifest.json + volumes/*.json.gz + attachments/*</p>
        </div>
      </header>
      <div class="form-row">
        <label class="field">
          <span class="field-label">脱敏敏感字段</span>
          <span class="checkbox-line">
            <input v-model="masked" type="checkbox" aria-label="脱敏敏感字段" />
            <span class="field-hint">勾选后邮箱/手机/密码/密钥等被掩码，该备份不可用于完整迁移</span>
          </span>
        </label>
        <label class="field narrow">
          <span class="field-label">单卷大小（MB）</span>
          <input v-model.number="volume" class="text-input" type="number" min="1" max="200" aria-label="单卷大小 MB" />
        </label>
      </div>
      <div class="actions">
        <button class="btn btn-primary" :disabled="exporting" @click="doExport">
          <i class="bi bi-download" /> {{ exporting ? '生成中…' : '导出备份' }}
        </button>
      </div>
    </section>

    <!-- 校验 -->
    <section class="card card-pad">
      <header class="panel-head">
        <div>
          <h2 class="block-title">上传并校验</h2>
          <p class="block-desc">只校验格式版本、SHA256 与卷完整性，不会写入数据库</p>
        </div>
      </header>
      <div class="form-row">
        <label class="field grow">
          <span class="field-label">备份包（.zip）</span>
          <input ref="validateFile" class="file-input" type="file" accept=".zip,application/zip" aria-label="选择备份包用于校验" />
        </label>
        <div class="actions inline">
          <button class="btn" :disabled="validating" @click="doValidate">
            <i class="bi bi-shield-check" /> {{ validating ? '校验中…' : '校验' }}
          </button>
        </div>
      </div>
      <div v-if="validateResult" class="result-box">
        <div class="result-head">
          <span class="badge" :class="validateResult.sha256_ok ? 'ok' : 'bad'">
            {{ validateResult.sha256_ok ? 'SHA256 通过' : '校验未通过' }}
          </span>
          <span v-if="validateResult.masked" class="badge warn">已脱敏</span>
        </div>
        <div class="result-grid">
          <span>格式版本：{{ validateResult.format_version || '—' }}</span>
          <span>备份版本：{{ validateResult.inis_version || '—' }}</span>
          <span>数据表：{{ validateResult.table_count || 0 }} 张</span>
          <span>数据行：{{ formatNumber(validateResult.row_count || 0) }}</span>
          <span>卷数：{{ validateResult.volume_count || 0 }}</span>
          <span>附件：{{ validateResult.attachment_count || 0 }}（云端 {{ validateResult.cos_only || 0 }}）</span>
        </div>
        <ul v-if="(validateResult.warnings || []).length" class="warn-list">
          <li v-for="(w, i) in validateResult.warnings" :key="i"><i class="bi bi-exclamation-circle" /> {{ w }}</li>
        </ul>
      </div>
    </section>

    <!-- 恢复（危险操作） -->
    <section class="card card-pad danger-zone">
      <header class="panel-head">
        <div>
          <h2 class="block-title danger-title"><i class="bi bi-exclamation-octagon" /> 恢复备份（危险操作）</h2>
          <p class="block-desc">
            仅超级管理员可用；恢复会<strong>清空相关表后按备份写回</strong>并覆盖本地附件，操作不可撤销。
            数据库写入走事务，失败自动回滚；config/*.toml 不会被覆盖。
          </p>
        </div>
      </header>
      <div class="form-row">
        <label class="field grow">
          <span class="field-label">备份包（.zip）</span>
          <input ref="restoreFile" class="file-input" type="file" accept=".zip,application/zip" aria-label="选择备份包用于恢复" />
        </label>
        <label class="field narrow">
          <span class="field-label">输入 <code>yes</code> 确认</span>
          <input v-model="confirmText" class="text-input" type="text" placeholder="yes" autocomplete="off" aria-label="输入 yes 确认恢复" />
        </label>
      </div>
      <div class="actions">
        <button
          class="btn btn-danger"
          :disabled="restoring || confirmText.trim() !== 'yes'"
          @click="doRestore"
        >
          <i class="bi bi-arrow-counterclockwise" /> {{ restoring ? '恢复中…' : '确认恢复' }}
        </button>
        <span v-if="confirmText.trim() !== 'yes'" class="field-hint">必须输入 yes 才能执行恢复</span>
      </div>
      <div v-if="restoreResult" class="result-box">
        <div class="result-grid">
          <span>恢复表：{{ restoreResult.tables_restored || 0 }} 张</span>
          <span>恢复行：{{ formatNumber(restoreResult.rows_restored || 0) }}</span>
          <span>恢复附件：{{ restoreResult.attachments_restored || 0 }}</span>
        </div>
        <ul v-if="(restoreResult.warnings || []).length" class="warn-list">
          <li v-for="(w, i) in restoreResult.warnings" :key="i"><i class="bi bi-exclamation-circle" /> {{ w }}</li>
        </ul>
      </div>
    </section>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { toast } from '@/utils/toast'
import { backupPreview, exportBackup, validateBackup, restoreBackup } from '@/api/backup.js'

const loadingPreview = ref(false)
const preview = ref({})
const totalRows = computed(() =>
  (preview.value.tables || []).reduce((sum, t) => sum + Number(t.rows || 0), 0)
)

const masked = ref(true)
const volume = ref(20)
const exporting = ref(false)

const validateFile = ref(null)
const validating = ref(false)
const validateResult = ref(null)

const restoreFile = ref(null)
const confirmText = ref('')
const restoring = ref(false)
const restoreResult = ref(null)

function formatNumber(n) {
  return Number(n || 0).toLocaleString('zh-CN')
}

async function loadPreview() {
  loadingPreview.value = true
  try {
    const res = await backupPreview()
    preview.value = res?.data || {}
  } catch {
    preview.value = {}
  } finally {
    loadingPreview.value = false
  }
}

function pickFile(input) {
  return input?.files?.[0] || null
}

async function doExport() {
  if (exporting.value) return
  const size = Math.min(200, Math.max(1, Number(volume.value) || 20))
  exporting.value = true
  try {
    await exportBackup({ masked: masked.value, volume: size })
    toast.success('备份已开始下载')
  } catch (e) {
    toast.error(e?.message || '导出失败')
  } finally {
    exporting.value = false
  }
}

async function doValidate() {
  if (validating.value) return
  const file = pickFile(validateFile.value)
  if (!file) {
    toast.error('请先选择备份包')
    return
  }
  validating.value = true
  validateResult.value = null
  try {
    const res = await validateBackup(file)
    validateResult.value = res?.data || null
    toast.success('校验通过')
  } catch (e) {
    validateResult.value = e?.data || null
    toast.error(e?.msg || '校验失败')
  } finally {
    validating.value = false
  }
}

async function doRestore() {
  if (restoring.value || confirmText.value.trim() !== 'yes') return
  const file = pickFile(restoreFile.value)
  if (!file) {
    toast.error('请先选择备份包')
    return
  }
  restoring.value = true
  restoreResult.value = null
  try {
    const res = await restoreBackup(file, 'yes')
    restoreResult.value = res?.data || null
    toast.success('恢复完成，请人工比对配置文件并重新登录核对数据')
    await loadPreview()
  } catch (e) {
    toast.error(e?.msg || '恢复失败')
  } finally {
    restoring.value = false
    confirmText.value = ''
  }
}

onMounted(loadPreview)
</script>

<style scoped>
.backup-admin {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.panel-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}
.block-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}
.block-desc {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-muted);
}
.block-desc strong {
  color: var(--text-soft);
}
code {
  padding: 1px 5px;
  font-size: 12px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  background: var(--bg-muted);
  border-radius: calc(var(--radius-xs) / 2);
}
.head-actions {
  flex-shrink: 0;
}
.danger-title {
  color: var(--danger);
}
.is-loading {
  padding: 40px;
  text-align: center;
  color: var(--text-muted);
}

.stat-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 12px;
}
.stat-card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px;
  background: var(--bg-muted);
  border-radius: var(--radius);
}
.stat-icon {
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-lg);
  background: var(--bg-card);
  font-size: 18px;
  color: var(--primary);
}
.stat-body {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.stat-value {
  font-size: 18px;
  font-weight: 700;
  line-height: 1.2;
}
.stat-value.small {
  font-size: 14px;
}
.stat-label {
  font-size: 12px;
  color: var(--text-muted);
}

.table-wrap {
  max-height: 320px;
  overflow: auto;
  margin-top: 14px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
}
.backup-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.backup-table th,
.backup-table td {
  padding: 8px 10px;
  text-align: left;
  border-bottom: 1px dashed var(--border-soft);
}
.backup-table th {
  position: sticky;
  top: 0;
  background: var(--bg-muted);
  font-weight: 500;
  color: var(--text-muted);
}
.backup-table tr:last-child td {
  border-bottom: none;
}
.cell-num {
  text-align: right;
  width: 120px;
}
.empty-cell {
  text-align: center;
  color: var(--text-muted);
}

.config-note {
  margin-top: 12px;
  padding: 10px 12px;
  font-size: 12px;
  line-height: 1.8;
  color: var(--warning);
  background: var(--gold-wash, var(--bg-muted));
  border-radius: var(--radius);
}
.config-note strong {
  margin-right: 6px;
}

.form-row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 16px;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.field.grow {
  flex: 1 1 260px;
}
.field.narrow {
  flex: 0 0 180px;
}
.field-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--text-soft);
}
.field-hint {
  font-size: 12px;
  color: var(--text-muted);
}
.checkbox-line {
  display: flex;
  align-items: center;
  gap: 8px;
}
.checkbox-line input {
  width: 16px;
  height: 16px;
  accent-color: var(--primary);
  cursor: pointer;
}
.text-input,
.file-input {
  height: var(--control-h-sm, 34px);
  padding: 0 10px;
  font-size: 13px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--bg-card);
  color: var(--text);
  outline: none;
}
.text-input:focus,
.file-input:focus {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px var(--accent-ring);
}
.file-input {
  width: 100%;
  padding: 6px 10px;
  height: auto;
}
.actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 16px;
}
.actions.inline {
  margin-top: 0;
}

.result-box {
  margin-top: 16px;
  padding: 12px;
  background: var(--bg-muted);
  border-radius: var(--radius);
}
.result-head {
  display: flex;
  gap: 8px;
  margin-bottom: 10px;
}
.badge {
  display: inline-block;
  padding: 2px 8px;
  font-size: 12px;
  border-radius: 999px;
}
.badge.ok {
  color: var(--success);
  background: color-mix(in srgb, var(--success) 12%, transparent);
}
.badge.bad {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 12%, transparent);
}
.badge.warn {
  color: var(--warning);
  background: var(--gold-wash, rgba(220, 160, 40, 0.12));
}
.result-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 24px;
  font-size: 13px;
  color: var(--text-soft);
}
.warn-list {
  margin: 10px 0 0;
  padding-left: 0;
  list-style: none;
  font-size: 12px;
  color: var(--warning);
}
.warn-list li {
  margin-top: 4px;
}
.danger-zone {
  border-color: var(--danger);
}

@media (max-width: 768px) {
  .field.grow,
  .field.narrow {
    flex: 1 1 100%;
  }
  .stat-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}
</style>
