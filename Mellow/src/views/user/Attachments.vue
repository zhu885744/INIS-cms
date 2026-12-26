<template>
  <div class="attachments-page">
    <SectionTitle title="我的附件">
      <template #extra>
        <span v-if="!loading">共 {{ total }} 个附件</span>
      </template>
    </SectionTitle>

    <div class="card card-pad attachments-toolbar">
      <p class="attachments-tip">
        这里展示你上传过的全部附件，可以预览、重命名或删除。删除后附件会从列表中移除，已发布内容里已引用的地址仍然可以访问。
      </p>
      <button type="button" class="btn btn-sm" :disabled="loading" @click="load()">
        <i class="bi bi-arrow-clockwise" :class="{ 'is-spin': loading }" /> 刷新
      </button>
    </div>

    <div v-if="loading" class="attachments-loading">
      <span class="spinner" /> 加载中...
    </div>

    <div v-else-if="!list.length" class="card card-pad">
      <EmptyState
        icon="bi bi-paperclip"
        text="还没有上传过附件，写文章、发布动态或修改头像时会自动保存到这里" />
    </div>

    <template v-else>
      <div class="attachments-grid">
        <article v-for="item in list" :key="item.id" class="card attachments-card">
          <button
            type="button"
            class="attachments-preview-btn"
            :title="`预览 ${item.original_name}`"
            :aria-label="`预览 ${item.original_name}`"
            @click="openPreview(item)"
          >
            <img
              v-if="isImage(item)"
              :src="imageSrc(item, 480)"
              class="attachments-thumb"
              :alt="item.original_name"
              loading="lazy"
              decoding="async"
            />
            <span v-else class="attachments-file">
              <i :class="typeIcon(item)" class="attachments-file-icon" aria-hidden="true" />
              <em class="attachments-file-ext">{{ extOf(item) || 'FILE' }}</em>
            </span>
            <span v-if="isVideo(item)" class="attachments-play" aria-hidden="true">
              <i class="bi bi-play-fill" />
            </span>
            <span v-if="item.live_video" class="attachments-live">LIVE</span>
            <span class="attachments-type">{{ typeText(item) }}</span>
          </button>

          <div class="attachments-card-body">
            <h3 class="attachments-name" :title="item.original_name">{{ item.original_name }}</h3>
            <div class="attachments-meta">
              <span>{{ formatFileSize(item.file_size) }}</span>
              <span class="attachments-meta-dot" aria-hidden="true">·</span>
              <time :title="formatTime(item.create_time)">{{ fromNow(item.create_time) }}</time>
            </div>
            <div class="attachments-actions">
              <button type="button" class="btn btn-sm btn-ghost" @click="openPreview(item)">
                <i class="bi bi-eye" /> 预览
              </button>
              <button type="button" class="btn btn-sm btn-ghost" @click="openRename(item)">
                <i class="bi bi-pencil" /> 重命名
              </button>
              <button type="button" class="btn btn-sm btn-ghost attachments-delete" @click="openRemove(item)">
                <i class="bi bi-trash3" /> 删除
              </button>
            </div>
          </div>
        </article>
      </div>

      <Pagination
        :current="page"
        :total="total"
        :page-size="PAGE_SIZE"
        @update:current="changePage"
      />
    </template>

    <!-- 重命名弹窗 -->
    <ConfirmDialog
      v-model:visible="rename.visible"
      title="重命名附件"
      message="重命名只修改附件库中的显示名称，文件访问地址不会改变。"
      confirm-text="保存"
      cancel-text="取消"
      loading-text="保存中..."
      :loading="rename.loading"
      @confirm="submitRename"
    >
      <div class="attachments-rename-field">
        <FormInput
          v-model="rename.name"
          placeholder="请输入文件名"
          maxlength="200"
          @keyup.enter="submitRename"
        />
        <p v-if="rename.error" class="form-error">{{ rename.error }}</p>
      </div>
    </ConfirmDialog>

    <!-- 删除确认 -->
    <ConfirmDialog
      v-model:visible="removal.visible"
      title="删除附件"
      :message="removalMessage"
      confirm-text="确认删除"
      cancel-text="取消"
      loading-text="删除中..."
      danger
      :loading="removal.loading"
      @confirm="submitRemove"
    />

    <!-- 视频 / 音频预览：默认不自动播放，用户点击播放器按钮后才播放 -->
    <Teleport to="body">
      <Transition name="attachments-preview-fade">
        <div v-if="preview" class="attachments-preview-mask" @click.self="closePreview">
          <div
            class="attachments-preview-box"
            role="dialog"
            aria-modal="true"
            :aria-label="`预览 ${preview.original_name}`"
          >
            <header class="attachments-preview-head">
              <span class="attachments-preview-name" :title="preview.original_name">{{ preview.original_name }}</span>
              <button
                type="button"
                class="attachments-preview-close"
                title="关闭"
                aria-label="关闭预览"
                @click="closePreview"
              >
                <i class="bi bi-x-lg" />
              </button>
            </header>

            <div class="attachments-preview-body">
              <video
                v-if="isVideo(preview)"
                :src="preview.full_url"
                class="attachments-preview-media"
                controls
                preload="metadata"
                playsinline
              />
              <audio
                v-else-if="isAudio(preview)"
                :src="preview.full_url"
                class="attachments-preview-audio"
                controls
                preload="metadata"
              />
            </div>

            <footer class="attachments-preview-foot">
              <span class="attachments-preview-meta">
                {{ typeText(preview) }} · {{ formatFileSize(preview.file_size) }} · {{ formatTime(preview.create_time) }}
              </span>
              <a :href="preview.full_url" target="_blank" rel="noopener" class="btn btn-sm btn-ghost">
                <i class="bi bi-box-arrow-up-right" /> 打开原文件
              </a>
            </footer>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup>
/**
 * 用户中心「我的附件」
 *
 * 展示当前用户上传过的附件（GET /api/attachment/list），支持：
 *   - 列表预览：图片走全局灯箱（含实况图「播放实况」按钮），视频 / 音频弹层预览，不自动播放；
 *     其它文件卡片展示类型图标并可在新窗口打开原文件；
 *   - 重命名：PUT /api/attachment/update，只改 original_name，不影响访问地址；
 *   - 删除：DELETE /api/attachment/remove，软删除自己的附件（已发布内容里的地址仍可访问）。
 */
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import SectionTitle from '@/components/SectionTitle.vue'
import EmptyState from '@/components/EmptyState.vue'
import Pagination from '@/components/Pagination.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import FormInput from '@/components/form/FormInput.vue'
import { listMyAttachments, updateAttachment, removeAttachments } from '@/api/attachment'
import { formatFileSize } from '@/utils/attachment'
import { extOf, isImageFile, VIDEO_EXTS, AUDIO_EXTS } from '@/utils/attachmentFilter'
import { previewUrl, thumbUrl } from '@/utils/image'
import { openLightbox } from '@/utils/lightbox'
import { formatTime, fromNow } from '@/utils/time'
import { toast } from '@/utils/toast'

const PAGE_SIZE = 12

const loading = ref(false)
const list = ref([])
const total = ref(0)
const page = ref(1)
let requestSeq = 0

const isImage = isImageFile

function mimeOf(item) {
  return String(item?.mime_type || '').toLowerCase()
}

function isVideo(item) {
  const mime = mimeOf(item)
  if (mime) return mime.startsWith('video/')
  return VIDEO_EXTS.includes(extOf(item))
}

function isAudio(item) {
  const mime = mimeOf(item)
  if (mime) return mime.startsWith('audio/')
  return AUDIO_EXTS.includes(extOf(item))
}

function typeText(item) {
  if (isImage(item)) return '图片'
  if (isVideo(item)) return '视频'
  if (isAudio(item)) return '音频'
  const ext = extOf(item)
  return ext ? ext.toUpperCase() : '文件'
}

function typeIcon(item) {
  if (isImage(item)) return 'bi bi-file-earmark-image'
  if (isVideo(item)) return 'bi bi-file-earmark-play'
  if (isAudio(item)) return 'bi bi-file-earmark-music'
  const ext = extOf(item)
  if (ext === 'pdf') return 'bi bi-file-earmark-pdf'
  if (['zip', 'rar', '7z', 'tar', 'gz', 'tgz', 'bz2', 'xz'].includes(ext)) return 'bi bi-file-earmark-zip'
  if (['doc', 'docx'].includes(ext)) return 'bi bi-file-earmark-word'
  if (['xls', 'xlsx', 'csv'].includes(ext)) return 'bi bi-file-earmark-excel'
  if (['ppt', 'pptx'].includes(ext)) return 'bi bi-file-earmark-ppt'
  if (['txt', 'md'].includes(ext)) return 'bi bi-file-earmark-text'
  return 'bi bi-file-earmark'
}

// 缩略图：已知图床按宽度取图；浏览器不能直显的 HEIC / TIFF 走 imageView2 转 JPEG
function imageSrc(item, width = 480) {
  const url = String(item?.full_url || '')
  if (!url) return ''
  if (/\.(heic|heif|tif|tiff)(?:[?#]|$)/i.test(url)) return previewUrl(url, width)
  return thumbUrl(url, width)
}

async function load() {
  const seq = ++requestSeq
  loading.value = true
  try {
    const res = await listMyAttachments({ page: page.value, limit: PAGE_SIZE })
    if (seq !== requestSeq) return
    list.value = res?.data?.data || []
    total.value = Number(res?.data?.count || 0)
  } catch {
    /* 请求失败由拦截器统一提示，保留当前列表 */
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

function changePage(next) {
  if (next < 1 || next === page.value || loading.value) return
  page.value = next
  load()
}

// ---------- 预览 ----------
const imageItems = computed(() =>
  list.value
    .filter((item) => isImage(item) && item.full_url)
    .map((item) => ({ image: item.full_url, video: item.live_video || '' }))
)

const preview = ref(null)

function openPreview(item) {
  if (isImage(item)) {
    const idx = imageItems.value.findIndex((entry) => entry.image === item.full_url)
    if (idx > -1) openLightbox(imageItems.value, idx)
    else openLightbox([{ image: item.full_url, video: item.live_video || '' }], 0)
    return
  }
  if (isVideo(item) || isAudio(item)) {
    preview.value = item
    return
  }
  if (item?.full_url) {
    window.open(item.full_url, '_blank', 'noopener,noreferrer')
  }
}

function closePreview() {
  preview.value = null
}

let bodyOverflow = ''
watch(preview, (val) => {
  if (val) {
    bodyOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
  } else {
    document.body.style.overflow = bodyOverflow || ''
  }
})

function onKeydown(e) {
  if (e.key === 'Escape' && preview.value) closePreview()
}

// ---------- 重命名 ----------
const rename = ref({
  visible: false,
  loading: false,
  id: 0,
  original: '',
  name: '',
  error: ''
})

function openRename(item) {
  rename.value = {
    visible: true,
    loading: false,
    id: Number(item.id),
    original: item.original_name || '',
    name: item.original_name || '',
    error: ''
  }
}

async function submitRename() {
  if (rename.value.loading) return
  const name = String(rename.value.name || '').trim()
  if (!name) {
    rename.value.error = '文件名不能为空'
    return
  }
  if ([...name].length > 200) {
    rename.value.error = '文件名不能超过 200 个字符'
    return
  }
  if (name === rename.value.original) {
    rename.value.visible = false
    return
  }
  rename.value.error = ''
  rename.value.loading = true
  try {
    await updateAttachment({ id: rename.value.id, original_name: name })
    const target = list.value.find((row) => Number(row.id) === rename.value.id)
    if (target) target.original_name = name
    rename.value.visible = false
    toast.success('已重命名')
  } catch {
    /* 请求失败由拦截器统一提示，弹窗保持打开便于修改后重试 */
  } finally {
    rename.value.loading = false
  }
}

// ---------- 删除 ----------
const removal = ref({ visible: false, loading: false, id: 0, name: '' })

const removalMessage = computed(() =>
  removal.value.name
    ? `确定删除「${removal.value.name}」吗？删除后会从附件库中移除，已发布内容中已引用的地址仍然可以访问。`
    : ''
)

function openRemove(item) {
  removal.value = {
    visible: true,
    loading: false,
    id: Number(item.id),
    name: item.original_name || `附件 #${item.id}`
  }
}

async function submitRemove() {
  if (removal.value.loading) return
  removal.value.loading = true
  try {
    await removeAttachments([removal.value.id])
    list.value = list.value.filter((row) => Number(row.id) !== removal.value.id)
    total.value = Math.max(0, total.value - 1)
    removal.value.visible = false
    toast.success('附件已删除')
    // 当前页被删空且不是第一页：回上一页重新加载，避免停在空白页
    if (!list.value.length && page.value > 1) {
      page.value -= 1
      await load()
    }
  } catch {
    /* 请求失败由拦截器统一提示 */
  } finally {
    removal.value.loading = false
  }
}

onMounted(() => {
  document.addEventListener('keydown', onKeydown)
  load()
})

onUnmounted(() => {
  document.removeEventListener('keydown', onKeydown)
  document.body.style.overflow = bodyOverflow || ''
})
</script>

<style scoped>
.attachments-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.attachments-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.attachments-tip {
  flex: 1;
  min-width: 220px;
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--text-muted);
}
.attachments-toolbar .bi.is-spin {
  animation: attachments-spin 0.8s linear infinite;
}
@keyframes attachments-spin {
  to {
    transform: rotate(360deg);
  }
}

.attachments-loading {
  padding: 48px 16px;
  text-align: center;
  font-size: 13px;
  color: var(--text-muted);
}

.attachments-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 16px;
}

.attachments-card {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--border-soft);
}

.attachments-preview-btn {
  position: relative;
  display: block;
  width: 100%;
  aspect-ratio: 4 / 3;
  padding: 0;
  border: none;
  background: var(--bg-muted);
  color: var(--text-muted);
  cursor: pointer;
  overflow: hidden;
}
.attachments-preview-btn:focus-visible {
  outline: 2px solid var(--primary);
  outline-offset: -2px;
}
.attachments-thumb {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
  transition: transform var(--dur) var(--ease);
}
.attachments-preview-btn:hover .attachments-thumb {
  transform: scale(1.03);
}

.attachments-file {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
}
.attachments-file-icon {
  font-size: 38px;
  color: var(--text-light);
}
.attachments-file-ext {
  font-style: normal;
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.06em;
  color: var(--text-muted);
  text-transform: uppercase;
}

.attachments-play {
  position: absolute;
  inset: 0;
  margin: auto;
  width: 42px;
  height: 42px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.5);
  color: #fff;
  font-size: 22px;
  transition: background-color var(--dur) var(--ease);
}
.attachments-preview-btn:hover .attachments-play {
  background: rgba(0, 0, 0, 0.68);
}

.attachments-live {
  position: absolute;
  top: 8px;
  left: 8px;
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  background: color-mix(in srgb, var(--primary) 90%, transparent);
  color: var(--primary-contrast, #fff);
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 0.05em;
}
.attachments-type {
  position: absolute;
  right: 8px;
  bottom: 8px;
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  background: rgba(0, 0, 0, 0.55);
  color: #fff;
  font-size: 11px;
  line-height: 1.5;
}

.attachments-card-body {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px;
  min-width: 0;
}
.attachments-name {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.attachments-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.attachments-meta-dot {
  color: var(--text-light);
}
.attachments-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-wrap: wrap;
  margin-top: 2px;
}
.attachments-actions .btn {
  padding-left: 8px;
  padding-right: 8px;
}
.attachments-delete {
  color: var(--danger);
}
.attachments-delete:hover {
  color: var(--danger);
  background: var(--accent-wash);
}

.attachments-rename-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 4px;
}

/* 视频 / 音频预览 */
.attachments-preview-mask {
  position: fixed;
  inset: 0;
  z-index: 3500;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.62);
}
.attachments-preview-box {
  width: min(760px, 100%);
  max-height: 92vh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border-radius: var(--radius-xl);
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  box-shadow: var(--shadow-md);
}
.attachments-preview-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border-bottom: 1px solid var(--border-soft);
}
.attachments-preview-name {
  min-width: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.attachments-preview-close {
  flex-shrink: 0;
  width: 32px;
  height: 32px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}
.attachments-preview-close:hover {
  background: var(--bg-muted);
  color: var(--text);
}
.attachments-preview-body {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: #111;
  min-height: 160px;
}
.attachments-preview-media {
  max-width: 100%;
  max-height: 68vh;
  border-radius: var(--radius-sm);
  background: #000;
}
.attachments-preview-audio {
  width: 100%;
  max-width: 520px;
}
.attachments-preview-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 14px;
  border-top: 1px solid var(--border-soft);
}
.attachments-preview-meta {
  font-size: 12px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

.attachments-preview-fade-enter-active,
.attachments-preview-fade-leave-active {
  transition: opacity var(--dur) var(--ease);
}
.attachments-preview-fade-enter-from,
.attachments-preview-fade-leave-to {
  opacity: 0;
}

@media (max-width: 640px) {
  .attachments-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .attachments-card-body {
    padding: 10px;
  }
  .attachments-actions {
    gap: 0;
  }
  .attachments-actions .btn {
    padding-left: 6px;
    padding-right: 6px;
    font-size: 12px;
  }
}
</style>
