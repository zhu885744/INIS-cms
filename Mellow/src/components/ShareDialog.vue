<template>
  <Teleport to="body">
    <Transition name="sd-fade">
      <div v-if="visible" class="sd-mask" @click.self="close">
        <div class="sd-box" role="dialog" aria-modal="true" aria-label="分享">
          <header class="sd-head">
            <h3 class="sd-title">分享{{ subtitle ? ` · ${subtitle}` : '' }}</h3>
            <button class="sd-close" type="button" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <div v-if="loading" class="sd-state"><span class="spinner" aria-hidden="true" /> 生成二维码...</div>

          <div v-else-if="error || !posterUrl" class="sd-state is-empty">
            <i class="bi bi-image" aria-hidden="true" />
            <span>海报生成失败，可直接复制下方链接</span>
          </div>

          <!-- 海报：整张是图片，可保存 / 长按转发 -->
          <div v-else class="sd-poster">
            <img class="sd-poster-img" :src="posterUrl" alt="分享海报" />
            <p class="sd-poster-tip">长按图片可保存或转发给朋友</p>
          </div>

          <div class="sd-actions">
            <!-- 站内分享：以卡片形式发给互关好友或已加入的群聊 -->
            <button
              v-if="canShareToChat"
              class="btn btn-primary btn-sm"
              type="button"
              @click="chatOpen = true"
            >
              <i class="bi bi-send" aria-hidden="true" />发送给好友或群聊
            </button>
            <button
              class="btn btn-sm"
              type="button"
              :disabled="loading || !posterUrl"
              @click="savePoster"
            >
              <i class="bi bi-download" aria-hidden="true" />保存海报
            </button>
            <button class="btn btn-sm" type="button" @click="copy">
              {{ copied ? '已复制' : '复制链接' }}
            </button>
          </div>

          <p class="sd-url" :title="url">{{ url }}</p>
        </div>
      </div>
    </Transition>

    <!-- 二级弹窗：选好友 / 群聊（层级高于海报弹窗） -->
    <ShareToChatDialog
      v-model:visible="chatOpen"
      :kind="kind"
      :target-id="targetId"
      @sent="close"
    />
  </Teleport>
</template>

<script setup>
/**
 * 分享弹窗（二维码 + 复制链接）
 *
 * 二维码用前端 qrcode 库现画，不走服务端图片接口：
 * 内容是纯文本 URL，没必要为它增加一次请求与一份缓存。
 */
import QRCode from 'qrcode'
import { computed, ref, watch } from 'vue'
import ShareToChatDialog from '@/components/chat/ShareToChatDialog.vue'
import { renderSharePoster } from '@/utils/poster'
import { useSiteStore } from '@/shared/stores/site'
import { toast } from '@/shared/utils/toast'

const props = defineProps({
  visible: { type: Boolean, default: false },
  url: { type: String, default: '' },
  // 海报主标题（文章标题 / 动态摘要 / 昵称 + 的主页）
  title: { type: String, default: '' },
  // 类型标签：文章 / 动态 / 主页
  subtitle: { type: String, default: '' },
  // 摘要（可选），文章简介或动态正文前几十字
  desc: { type: String, default: '' },
  // 海报里的一行小字：作者 / 板块 / 用户号
  meta: { type: String, default: '' },
  // 海报顶部的站点名；留空则取后台配置的站点标题
  siteName: { type: String, default: '' },
  // 站内分享卡片用：article / page / moment / user + 对应内容 id
  kind: { type: String, default: '' },
  targetId: { type: [Number, String], default: 0 }
})

const emit = defineEmits(['update:visible'])

const qrDataUrl = ref('')
const posterUrl = ref('')
const loading = ref(false)
const error = ref(false)
const copied = ref(false)

// 站内分享（私信 / 群聊）弹窗
const chatOpen = ref(false)
const canShareToChat = computed(() => !!props.kind && Number(props.targetId) > 0)

// 海报底部显示站点域名（纯展示，取不到就不显示）
const host = computed(() => {
  try {
    return new URL(props.url).host
  } catch {
    return ''
  }
})

// 站点标题：优先用调用方传入的，其次取后台「网站设置」里的标题
const siteStore = useSiteStore()
const posterSiteName = computed(() => props.siteName || siteStore.config?.title || 'INIS')

let copiedTimer = null

function close() {
  chatOpen.value = false
  emit('update:visible', false)
}

async function build() {
  if (!props.url) return

  loading.value = true
  error.value = false
  copied.value = false
  posterUrl.value = ''
  try {
    // 二维码按 320px 生成，贴到 750px 宽的海报里缩到 128px 也不会糊
    const qr = await QRCode.toDataURL(props.url, {
      width: 320,
      margin: 1,
      errorCorrectionLevel: 'M',
      color: { dark: '#1f2328', light: '#ffffff' }
    })
    qrDataUrl.value = qr

    posterUrl.value = await renderSharePoster({
      title: props.title,
      desc: props.desc,
      meta: props.meta,
      kind: props.subtitle,
      qrDataUrl: qr,
      siteName: posterSiteName.value,
      siteHost: host.value
    })
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}

/** 保存海报：用 a[download] 触发下载，移动端提示长按保存 */
function savePoster() {
  if (!posterUrl.value) return

  const link = document.createElement('a')
  link.href = posterUrl.value
  link.download = `share-${Date.now()}.png`
  document.body.appendChild(link)
  link.click()
  link.remove()
  toast.success('海报已保存')
}

async function copy() {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(props.url)
      copied.value = true
      toast.success('链接已复制')
      clearTimeout(copiedTimer)
      copiedTimer = setTimeout(() => {
        copied.value = false
      }, 2000)
      return
    }
  } catch {
    /* 非安全上下文（http 局域网）下 clipboard 不可用，走兜底 */
  }

  // 兜底：把链接显示出来让用户手动复制
  toast.info(`链接：${props.url}`)
}

// 站点配置是异步加载的：刚进站就点分享时标题可能还没到，到了要重画一次海报
watch(
  () => [props.visible, props.url, posterSiteName.value],
  ([visible]) => {
    if (visible) build()
    // 外层被关掉时，二级弹窗也要一起收起来
    else chatOpen.value = false
  }
)
</script>

<style scoped>
.sd-mask {
  position: fixed;
  inset: 0;
  z-index: 3400;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.sd-box {
  width: min(360px, 100%);
  max-height: min(92vh, 900px);
  overflow-y: auto;
  padding: 16px 18px 16px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: 0 18px 48px rgba(0, 0, 0, 0.2);
}

.sd-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.sd-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}

.sd-close {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  font-size: 12px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: 6px;
  cursor: pointer;
}

.sd-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}

/* 海报：整张图片（Canvas 生成），等比缩放 */
.sd-poster {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

.sd-poster-img {
  width: 100%;
  border-radius: var(--radius);
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.12);
}

.sd-poster-tip {
  margin: 0;
  font-size: 11px;
  color: var(--text-light);
}

.sd-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 48px 0;
  font-size: 12px;
  color: var(--text-light);
}

.sd-state.is-empty {
  flex-direction: column;
  gap: 10px;
}

.sd-state.is-empty .bi {
  font-size: 26px;
}

.sd-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 12px;
}

.sd-actions .btn {
  flex: 1;
  white-space: nowrap;
}

/* 站内分享是主操作：单独占一整行，下面两个是次级动作 */
.sd-actions .btn-primary {
  flex: 1 1 100%;
}

.sd-url {
  margin: 8px 0 0;
  font-size: 10.5px;
  line-height: 1.5;
  color: var(--text-light);
  word-break: break-all;
  user-select: all;
}

.sd-fade-enter-active,
.sd-fade-leave-active {
  transition: opacity 0.18s ease;
}

.sd-fade-enter-active .sd-box,
.sd-fade-leave-active .sd-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.sd-fade-enter-from,
.sd-fade-leave-to {
  opacity: 0;
}

.sd-fade-enter-from .sd-box,
.sd-fade-leave-to .sd-box {
  opacity: 0;
  transform: translateY(-8px) scale(0.985);
}
</style>
