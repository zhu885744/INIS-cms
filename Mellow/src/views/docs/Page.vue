<template>
  <article v-if="loading" class="docs-state">加载中…</article>

  <!-- 需要访问密码：正文不下发，先让访客解锁 -->
  <article v-else-if="needPassword" class="docs-pass">
    <i class="bi bi-shield-lock" aria-hidden="true" />
    <h1 class="docs-pass-title">{{ needPassword.label }}需要访问密码</h1>
    <p class="docs-pass-desc">验证后 7 天内免输入</p>

    <form class="docs-pass-form" @submit.prevent="submitPassword">
      <input
        v-model="passwordInput"
        type="password"
        class="docs-pass-input"
        placeholder="请输入访问密码"
        autocomplete="current-password"
        aria-label="访问密码"
      />
      <button type="submit" class="btn btn-primary btn-sm" :disabled="unlocking">
        {{ unlocking ? '验证中…' : '解锁' }}
      </button>
    </form>

    <p v-if="passwordError" class="docs-pass-error">{{ passwordError }}</p>
  </article>

  <article v-else-if="!page" class="docs-state">
    <h1 class="docs-state-title">文档不存在</h1>
    <p class="docs-state-desc">这篇文档可能已下线，或需要登录后查看。</p>
  </article>

  <article v-else class="docs-page">
    <!-- 面包屑：目录层级 -->
    <nav v-if="page.breadcrumb?.length" class="docs-breadcrumb" aria-label="面包屑">
      <RouterLink :to="versionPath">文档</RouterLink>
      <template v-for="item in page.breadcrumb" :key="item.id">
        <i class="bi bi-chevron-right" aria-hidden="true" />
        <span>{{ item.name }}</span>
      </template>
    </nav>

    <div class="docs-page-layout">
      <div class="docs-page-body">
        <header class="docs-page-head">
          <h1 class="docs-page-title">{{ page.title }}</h1>
          <div class="docs-page-meta">
            <span>更新于 {{ formatDate(page.update_time || page.publish_time || page.create_time) }}</span>
            <span v-if="page.views">· {{ page.views }} 次阅读</span>
          </div>
        </header>

        <!-- 始终用 Markdown 原文 + 前端渲染器（服务端不认单换行，会出现「内容不换行」） -->
        <div ref="contentRef" class="markdown-body" v-html="contentHtml" @click="onContentClick" />

        <!-- 反馈 -->
        <div class="docs-feedback">
          <template v-if="!feedbackDone">
            <span class="docs-feedback-text">这篇文档有帮助吗？</span>
            <button type="button" class="btn btn-sm" @click="sendFeedback(1)">
              <i class="bi bi-hand-thumbs-up" aria-hidden="true" /> 有帮助
            </button>
            <button type="button" class="btn btn-sm" @click="sendFeedback(0)">
              <i class="bi bi-hand-thumbs-down" aria-hidden="true" /> 没帮助
            </button>
          </template>
          <span v-else class="docs-feedback-done">
            <i class="bi bi-check2-circle" aria-hidden="true" /> 感谢反馈
          </span>
        </div>

        <!-- 上一篇 / 下一篇 -->
        <nav v-if="page.prev || page.next" class="docs-pager" aria-label="翻页">
          <RouterLink v-if="page.prev?.path" :to="page.prev.path" class="docs-pager-item">
            <span class="docs-pager-label"><i class="bi bi-arrow-left" /> 上一篇</span>
            <span class="docs-pager-title">{{ page.prev.title }}</span>
          </RouterLink>
          <span v-else class="docs-pager-item is-empty" />

          <RouterLink v-if="page.next?.path" :to="page.next.path" class="docs-pager-item is-next">
            <span class="docs-pager-label">下一篇 <i class="bi bi-arrow-right" /></span>
            <span class="docs-pager-title">{{ page.next.title }}</span>
          </RouterLink>
        </nav>
      </div>

      <!-- 右侧页内目录 -->
      <aside v-if="toc.length" class="docs-toc">
        <div class="docs-toc-title">本页目录</div>
        <a
          v-for="item in toc"
          :key="item.id"
          :href="`#${item.id}`"
          class="docs-toc-link"
          :class="[`is-lv${item.level}`, { 'is-active': activeTocId === item.id }]"
        >{{ item.text }}</a>
      </aside>
    </div>

    <!-- 评论：由项目设置里的「启用评论」控制，后端返回 comment.{show,allow,count} -->
    <section v-if="commentShow" class="docs-comments">
      <div class="docs-comments-head">
        <h2 class="docs-comments-title">
          评论
          <span v-if="commentAllow" class="docs-comments-count">{{ commentsCount }} 条</span>
          <span v-else class="docs-comments-count">评论已关闭</span>
        </h2>
      </div>

      <CommentTree
        :bind-id="page.id"
        bind-type="docs"
        :author-id="page.uid || null"
        :allow-comment="commentAllow"
        :highlight-id="route.query.comment"
        @loaded="(n) => (commentsCount = n)"
      />
    </section>
  </article>
</template>

<script setup>
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { call } from '@/api/request'
import CommentTree from '@/components/CommentTree.vue'
import { renderMarkdown } from '@/utils/markdown'
import { openLightbox } from '@/utils/lightbox'
import { formatDate } from '@/utils/time'
import { setRouteTitle } from '@/utils/pageTitle'

const props = defineProps({
  version: { type: String, default: 'latest' },
  group: { type: String, default: '' },
  slug: { type: String, default: '' }
})

const route = useRoute()

const page = ref(null)
const loading = ref(true)
const feedbackDone = ref(false)

const contentRef = ref(null)
const toc = ref([])
const activeTocId = ref('')

// 访问密码：后端返回 need_password 时，正文不渲染，先展示解锁卡片
const needPassword = ref(null)
const passwordInput = ref('')
const passwordError = ref('')
const unlocking = ref(false)

/** 后端用 403 + data.need_password 标记「需要密码」，两种返回路径（正常响应 / reject）都要认 */
function isNeedPassword(payload) {
  return payload?.code === 403 && payload?.data?.need_password
}

function applyNeedPassword(data) {
  needPassword.value = {
    label: data?.label || '该内容',
    scope: data?.scope || ''
  }
  page.value = null
}

async function submitPassword() {
  const password = passwordInput.value.trim()
  if (!password) {
    passwordError.value = '请输入访问密码'
    return
  }

  unlocking.value = true
  passwordError.value = ''
  try {
    const res = await call('docs', 'unlock', {
      method: 'POST',
      // 密码错误在卡片里提示，不要额外弹一个全局 toast
      config: { silent: true },
      data: { version: props.version, password }
    })
    if (res?.code !== 200) {
      passwordError.value = res?.msg || '访问密码不正确'
      return
    }

    // 解锁成功后服务端已写好 cookie，重新拉一次正文
    await load()
    await afterRender()
  } catch (err) {
    passwordError.value = err?.msg || '访问密码不正确'
  } finally {
    unlocking.value = false
  }
}

const commentsCount = ref(0)

// 评论开关：show 决定整块是否展示，allow 只隐藏发表框（与文章详情页口径一致）
const commentAllow = computed(() => Number(page.value?.comment?.allow ?? 1) !== 2)
const commentShow = computed(() => Number(page.value?.comment?.show ?? 1) !== 2)

const versionPath = computed(() => `/docs/${props.version}`)

// 始终用 Markdown 原文在前端渲染（项目内置 markdown-it，breaks 打开，单换行也会生效）
const contentHtml = computed(() => renderMarkdown(page.value?.content || ''))

// 渲染完成后：给 h2/h3 补锚点 id、生成 TOC、外链新窗口打开
async function afterRender() {
  await nextTick()

  const root = contentRef.value
  if (!root) {
    toc.value = []
    return
  }

  // 优先用后端生成的 TOC：h2~h4、锚点稳定、中文标题也能用。
  // 前端只负责按文档顺序把 id 贴到对应级别的标题上，不再自己猜锚点。
  const serverToc = Array.isArray(page.value?.toc) ? page.value.toc : []
  const headings = Array.from(root.querySelectorAll('h2, h3, h4'))

  if (serverToc.length) {
    let cursor = 0
    headings.forEach((el) => {
      const level = Number(el.tagName.slice(1))
      const expect = serverToc[cursor]

      // 级别对得上才消费一条，避免正文里混入的非标题 h 元素把顺序带偏
      if (expect && Number(expect.level) === level) {
        if (expect.id) el.id = expect.id
        cursor += 1
      } else if (!el.id) {
        el.id = `docs-heading-${cursor + 1}`
      }
    })

    toc.value = serverToc.map((item) => ({
      level: Number(item.level) || 2,
      id: item.id,
      text: item.text
    }))
  } else {
    toc.value = headings.map((el, index) => {
      if (!el.id) el.id = `docs-heading-${index + 1}`
      return {
        level: Number(el.tagName.slice(1)),
        id: el.id,
        text: (el.textContent || '').trim()
      }
    })
  }

  root.querySelectorAll('a[href^="http"]').forEach((link) => {
    link.target = '_blank'
    link.rel = 'noopener noreferrer'
  })
  nextTick(updateActiveToc)
}

/** 本页目录高亮：按滚动位置找到当前标题 */
function updateActiveToc() {
  if (!toc.value.length) return
  const y = window.scrollY + 140
  let current = toc.value[0]?.id || ''
  for (const item of toc.value) {
    const el = document.getElementById(item.id)
    if (el && el.offsetTop <= y) current = item.id
  }
  activeTocId.value = current
}

onMounted(() => {
  window.addEventListener('scroll', updateActiveToc, { passive: true })
})
onUnmounted(() => {
  window.removeEventListener('scroll', updateActiveToc)
})

/**
 * 点击正文里的图片打开灯箱
 *
 * 用事件委托：正文是 v-html 渲染的，没法给每个 img 单独绑事件。
 * 图片列表取正文内全部 img，灯箱里可以左右翻（与文章详情页 / 独立页面同一套交互）。
 */
function onContentClick(e) {
  const img = e.target.closest('img')
  if (!img || !img.src) return

  const srcs = Array.from(contentRef.value?.querySelectorAll('img') || [])
    .map((el) => el.src)
    .filter(Boolean)
  const index = srcs.indexOf(img.src)
  openLightbox(srcs, index < 0 ? 0 : index)
}

async function load() {
  if (!props.slug) {
    page.value = null
    loading.value = false
    return
  }

  loading.value = true
  feedbackDone.value = false
  commentsCount.value = 0

  try {
    const res = await call('docs', 'one', {
      method: 'GET',
      // 需要密码不算错误：由页面展示解锁卡片，别弹全局 toast。
      // 解锁后要重新请求同一个 URL，关掉 GET 去重，避免拿到上一轮的 403。
      config: { silent: true, dedupe: false },
      params: {
        version: props.version,
        group: props.group,
        slug: props.slug
      }
    })

    if (isNeedPassword(res)) {
      applyNeedPassword(res.data)
      return
    }

    needPassword.value = null
    page.value = res?.data || null
    // 评论数先取详情里的口径，CommentTree 加载完会再覆盖一次
    commentsCount.value = Number(page.value?.comment?.count) || 0
  } catch (err) {
    // 拦截器对 code=403 是 reject，密码标记只能从错误对象里取
    if (isNeedPassword(err)) {
      applyNeedPassword(err.data)
      return
    }

    needPassword.value = null
    page.value = null
  } finally {
    loading.value = false
    setRouteTitle(page.value?.title || '文档')
  }
}

async function sendFeedback(useful) {
  if (!page.value) return

  try {
    await call('docs', 'feedback', {
      method: 'POST',
      data: { docs_id: page.value.id, useful }
    })
  } finally {
    feedbackDone.value = true
  }
}

watch(
  () => [props.version, props.group, props.slug],
  async () => {
    await load()
    await afterRender()
  },
  { immediate: true }
)
</script>

<style scoped>
.docs-breadcrumb {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 16px;
  font-size: 12.5px;
  color: var(--text-light);
}
.docs-breadcrumb a {
  color: var(--text-muted);
  text-decoration: none;
}
.docs-breadcrumb a:hover {
  color: var(--primary);
}
.docs-breadcrumb i {
  font-size: 10px;
}

.docs-page-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 168px;
  gap: 28px;
  align-items: start;
}

/* 正文里的第一个 h1 与页面上方的文档标题重复，隐藏掉 */
.docs-page-body :deep(.markdown-body > h1:first-child) {
  display: none;
}
.docs-page-head {
  padding-bottom: 18px;
  margin-bottom: 22px;
  border-bottom: 1px solid var(--border-soft);
}
.docs-page-title {
  margin: 0;
  font-family: var(--font-serif);
  font-size: 26px;
  font-weight: 700;
  line-height: 1.4;
  color: var(--text);
  letter-spacing: 0.5px;
}
.docs-page-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
  font-size: 12px;
  color: var(--text-light);
}

/* 右侧页内目录 */
.docs-toc {
  position: sticky;
  top: 88px;
  padding-left: 14px;
  border-left: 1px solid var(--border-soft);
}
.docs-toc-title {
  margin-bottom: 10px;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-muted);
  letter-spacing: 1px;
}
.docs-toc-link {
  display: block;
  padding: 3px 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--text-light);
  text-decoration: none;
  transition: color 0.2s;
}
.docs-toc-link:hover,
.docs-toc-link.is-active {
  color: var(--primary);
}
.docs-toc-link.is-active {
  font-weight: 600;
  box-shadow: -2px 0 0 var(--primary);
}
.docs-toc-link.is-lv3 {
  padding-left: 12px;
}
/* 后端 TOC 现在到 h4，多一级缩进 */
.docs-toc-link.is-lv4 {
  padding-left: 24px;
  font-size: 12px;
}

/* 反馈 */
.docs-feedback {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 40px;
  padding: 16px 18px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  font-size: 13px;
  color: var(--text-muted);
}
.docs-feedback-text {
  margin-right: 4px;
}
.docs-feedback-done {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--primary);
}

/* 上一篇 / 下一篇 */
.docs-pager {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-top: 28px;
}
.docs-pager-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 14px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
  text-decoration: none;
  transition: border-color 0.2s;
}
.docs-pager-item:hover {
  border-color: var(--primary-soft);
}
.docs-pager-item.is-next {
  text-align: right;
}
.docs-pager-label {
  font-size: 12px;
  color: var(--text-light);
}
.docs-pager-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.docs-state {
  padding: 40px 0;
  text-align: center;
  color: var(--text-muted);
}

/* 访问密码解锁卡片 */
.docs-pass {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  max-width: 380px;
  margin: 48px auto;
  padding: 28px 24px;
  text-align: center;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
}
.docs-pass > .bi {
  font-size: 30px;
  color: var(--primary);
}
.docs-pass-title {
  margin: 4px 0 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
}
.docs-pass-desc {
  margin: 0;
  font-size: 12.5px;
  color: var(--text-light);
}
.docs-pass-form {
  display: flex;
  gap: 8px;
  width: 100%;
  margin-top: 10px;
}
.docs-pass-input {
  flex: 1;
  min-width: 0;
  height: 36px;
  padding: 0 10px;
  font-family: inherit;
  font-size: 13px;
  color: var(--text);
  background: var(--bg-muted);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  outline: none;
}
.docs-pass-input:focus {
  border-color: var(--primary-soft);
}
.docs-pass-error {
  margin: 0;
  font-size: 12px;
  color: var(--danger);
}
.docs-state-title {
  margin: 0 0 8px;
  font-size: 18px;
  color: var(--text);
}
.docs-state-desc {
  margin: 0;
  font-size: 13px;
  color: var(--text-light);
}

/* 评论 */
.docs-comments {
  padding-top: 22px;
  margin-top: 26px;
  border-top: 1px solid var(--border-soft);
}
.docs-comments-title {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin: 0 0 14px;
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}
.docs-comments-count {
  font-size: 12px;
  font-weight: 400;
  color: var(--text-light);
}

@media (max-width: 1100px) {
  .docs-page-layout {
    grid-template-columns: 1fr;
  }
  .docs-toc {
    display: none;
  }
}
@media (max-width: 640px) {
  .docs-page-title {
    font-size: 22px;
  }
  .docs-page-head {
    padding-bottom: 14px;
    margin-bottom: 18px;
  }
  .docs-breadcrumb {
    gap: 4px;
    font-size: 12px;
  }
  .docs-feedback {
    padding: 12px 14px;
    margin-top: 28px;
  }
  .docs-pager {
    grid-template-columns: 1fr;
    margin-top: 20px;
  }
}
</style>
