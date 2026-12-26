<template>
  <article class="feed-article">
    <!-- 头部：作者信息（头像 / 昵称 / 等级 / 头衔 / 置顶），与动态卡片保持一致 -->
    <div class="feed-head">
      <!-- 作者头像 + 装扮头像框（与侧栏 / 作者主页同一套渲染参数） -->
      <AvatarFrame
        class="feed-avatar"
        :src="author?.avatar"
        :frame="author?.json?.frame"
        :frame-hole="frameRender.hole"
        :frame-offset-x="frameRender.offsetX"
        :frame-offset-y="frameRender.offsetY"
        :animated="frameRender.animated"
        :fallback="defaultAvatar"
        :alt="author?.nickname"
        :verified="author?.cert"
        size="40px"
        @click="goAuthor"
      />
      <div class="feed-info">
        <div class="feed-name">
          <router-link v-if="authorLink" :to="authorLink" class="feed-name-link">{{ author?.nickname || '匿名' }}</router-link>
          <span v-else class="feed-name-link">{{ author?.nickname || '匿名' }}</span>
          <span v-if="authorLevel" class="level-tag">Lv.{{ authorLevel }}</span>
          <TitleBadge
            v-if="authorTitle || authorTitlePayload"
            :payload="authorTitlePayload || {}"
            :text="authorTitle"
            size="sm"
          />
          <span v-else-if="authorTitle" :class="['title-tag', authorTitleClass]">{{ authorTitle }}</span>
          <!-- 佩戴中的勋章（作者信息带 users.json） -->
          <WearingBadge v-if="author?.json?.wearing_badge" :badge="author.json.wearing_badge" />
          <span v-if="article.top" class="feed-top">置顶</span>
        </div>
        <div class="feed-time">
          <span>{{ fromNow(article.publish_time || article.create_time) }}</span>
          <!-- 发布端：老数据没有该字段（空串）时不显示 -->
          <template v-if="article.device">
            <span class="feed-dot">·</span>
            <span>{{ article.device === 'mobile' ? '手机端' : '电脑端' }}</span>
          </template>
          <!-- 发布后修改过（草稿期间的保存不计） -->
          <template v-if="Number(article.edit_count) > 0">
            <span class="feed-dot">·</span>
            <span>已编辑</span>
          </template>
          <!-- 当前可见范围：仅未登录访客显示 -->
          <ScopeBadge
            v-if="showScopeNotice"
            :scope="article.scope"
            :integral="article.scope_integral"
          />
        </div>
      </div>
      <!-- 右上角三点菜单：分享 / 打赏 / 举报，卡片底部只留互动按钮 -->
      <CardActionMenu :items="actionMenuItems" @select="onActionMenu" />
    </div>

    <!-- 标题：文章比动态多的信息，点击进详情 -->
    <h3 class="feed-title"><router-link :to="`/archives/${article.id}`">{{ article.title }}</router-link></h3>

    <!-- 正文片段：只展示前面一部分，超出给「查看更多」入口 -->
    <p v-if="previewText" class="feed-body">
      <EmojiText :text="previewText" :size="15" />
    </p>

    <button v-if="hasMore" class="feed-more" type="button" @click="goDetail">
      查看更多
      <i class="bi bi-arrow-right" aria-hidden="true" />
    </button>

    <!-- 首页不展示封面图：列表里只保留标题 + 正文片段，图片全部交给动态卡片 -->

    <!-- 底部互动：左侧「类型 + 分类」，右侧点赞 / 评论 / 阅读
         （分享、打赏、举报在右上角三点菜单）。分组是为了窄屏换行时仍然左标签右按钮，不会错位 -->
    <div class="feed-actions">
      <div class="action-tags">
        <span class="kind-tag"><i class="bi bi-file-text" /> 长文</span>
        <DeclarationBadge v-if="Number(article.declaration) > 0" :declaration="article.declaration" compact />
        <span v-if="groupName" class="kind-group" :title="groupName">{{ groupName }}</span>
      </div>
      <div class="action-btns">
        <button
          ref="likeBtn"
          class="feed-action like-btn"
          :class="{ 'is-liked': liked }"
          type="button"
          title="点赞"
          @click="toggleLike"
        >
          <i ref="likeIcon" class="bi" :class="liked ? 'bi-heart-fill' : 'bi-heart'" />
          <span>{{ likeCount }}</span>
        </button>
        <button
          v-if="showComment"
          class="feed-action"
          type="button"
          title="查看评论"
          @click="goDetail"
        >
          <i class="bi bi-chat-dots" />
          <span>{{ commentCount }}</span>
        </button>
        <span class="feed-action is-static" title="阅读量">
          <i class="bi bi-eye" />
          <span>{{ article.views || 0 }}</span>
        </span>
      </div>
    </div>

    <ReportDialog
      :visible="reportVisible"
      target-type="article"
      :target-id="article.id"
      :target-label="reportLabel"
      :loading="reporting"
      @update:visible="(v) => (reportVisible = v)"
      @confirm="submitReport"
    />

    <!-- 打赏：积分打赏（自己的文章不显示入口） -->
    <RewardDialog
      v-model:visible="rewardVisible"
      bind-type="article"
      :bind-id="article.id"
      :to-uid="authorUid"
      :to-name="author?.nickname || ''"
    />

    <!-- 分享：二维码海报 + 链接 -->
    <ShareDialog
      v-model:visible="shareOpen"
      :url="shareUrl"
      :title="shareTitle"
      subtitle="文章"
      :desc="shareDesc"
      :meta="author?.nickname ? `作者：${author.nickname}` : ''"
      kind="article"
      :target-id="props.article.id"
    />
  </article>
</template>

<script setup>
import { openAuth } from '@/auth/useAuth'
/**
 * 首页「发现」流里的文章卡片（动态风格）
 *
 * 与 ArticleCard（列表页用的通栏文章行）不同：这里头部是作者信息，正文是文章内容的
 * 纯文本片段，超出部分用「查看更多」引导到详情页，整体观感与 MomentItem 对齐。
 * 只在首页使用，列表页 / 搜索页仍用 ArticleCard。
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { fromNow } from '@/utils/time'
import { authorPath } from '@/utils/author'
import {
  truncate,
  pickUserLevel,
  pickUserTitle,
  pickUserTitlePayload,
  getTitleColorClass,
  stripArticleMarkup
} from '@/utils/helper'
import ShareDialog from '@/components/ShareDialog.vue'
import { useUserStore } from '@/stores/user'
import { toast } from '@/utils/toast'
import TitleBadge from '@/components/TitleBadge.vue'
import WearingBadge from './WearingBadge.vue'
import EmojiText from '@/components/EmojiText.vue'
import ScopeBadge from '@/components/ScopeBadge.vue'
import DeclarationBadge from './DeclarationBadge.vue'
import AvatarFrame from './AvatarFrame.vue'
import CardActionMenu from './CardActionMenu.vue'
import ReportDialog from './ReportDialog.vue'
import RewardDialog from './RewardDialog.vue'
import { like, unlike, isLiked, likesCount } from '@/api/tags'
import { createReport } from '@/api/report'
import { popIcon, popOut, burstHeart } from '@/utils/likeFx'
import { resolveFrameRender } from '@/utils/frameRender'

const props = defineProps({
  article: { type: Object, required: true },
  // 正文片段的最大字符数（超出显示「查看更多」）
  textLimit: { type: Number, default: 240 },
  /**
   * 列表页批量带下来的点赞状态：{ is_liked, count }
   *
   * 有值时不再自己请求 is-liked / counts —— 首页一页十几张卡片各查一次，
   * 滚动几屏就是上百个请求。不传（其它页面单独使用本组件）时保持原有单条查询。
   */
  likeState: { type: Object, default: null }
})

const router = useRouter()
const userStore = useUserStore()

const defaultAvatar =
  'data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><circle cx="20" cy="20" r="20" fill="%23e8e6dd"/></svg>'

// 头像加载失败的回退由 AvatarFrame 内部处理（fallback 属性），这里不再需要手动兜底

const author = computed(() => props.article.result?.author || props.article.user || null)
const authorLink = computed(() => {
  // 作者对象里带 user_no（后端已补）：优先 /author/n10001，缺失时回退主键
  const user = author.value || { id: props.article.uid }
  return authorPath(user)
})
const authorLevel = computed(() => pickUserLevel(author.value))
const authorTitle = computed(() => pickUserTitle(author.value))
const authorTitleClass = computed(() => getTitleColorClass(authorTitle.value))
const authorTitlePayload = computed(() => pickUserTitlePayload(author.value))
// 头像框渲染参数（洞大小 / 偏移 / 动效）：以装扮 payload 为准，users.json 副本兜底
const frameRender = computed(() => resolveFrameRender(author.value?.json))

const groupName = computed(() => {
  const g = props.article.result?.group
  if (!g) return ''
  return (Array.isArray(g) ? g[0] : g)?.name || ''
})

const commentCount = computed(() => props.article.result?.comment?.count || 0)
// json.comment.show 为 2（不显示评论）时，列表里也不展示评论数
const showComment = computed(() => Number(props.article.result?.comment?.show ?? 1) !== 2)

// 可见范围：受限时后端会清空 content（abstract 保留），这里按访客身份提示范围
const scopeLocked = computed(() => {
  const state = props.article.scope_state
  return state === 'login' || state === 'pay'
})
const showScopeNotice = computed(
  () => !userStore.isLogged && Number(props.article.scope) > 1
)

// 正文转纯文本（列表摘要用）：媒体短代码 / 图片 / 链接 / 残留标签都在
// utils/helper.js 的 stripArticleMarkup 里统一清掉，这里不再重复实现
const plainText = computed(() => {
  const raw = stripArticleMarkup(props.article.abstract || props.article.text || props.article.content || '')
  const title = String(props.article.title || '').trim()
  // 摘要通常从正文第一行（也就是标题）开始，和卡片上方的大标题重复，去掉
  if (!title || !raw.startsWith(title)) return raw
  return raw.slice(title.length).replace(/^[\s，。、,.：:·\-—]+/, '')
})

// truncate 会自动去掉残留标签并补 "..."
const previewText = computed(() => truncate(plainText.value, props.textLimit))
const hasMore = computed(
  () =>
    scopeLocked.value ||
    plainText.value.length > props.textLimit ||
    String(props.article.content || '').length > props.textLimit
)

function goDetail() {
  router.push(`/archives/${props.article.id}`)
}

function goAuthor() {
  if (authorLink.value) router.push(authorLink.value)
}

// 分享：弹窗展示二维码海报 + 链接（复制在弹窗里做）
const shareOpen = ref(false)
const shareUrl = computed(() => `${window.location.origin}/archives/${props.article.id}`)
const shareTitle = computed(() => props.article.title || '文章')
const shareDesc = computed(() =>
  truncate(stripArticleMarkup(props.article.abstract || props.article.content || ''), 60)
)

function openShare() {
  shareOpen.value = true
}

/* ===== 底部互动：点赞 / 评论 / 阅读 =====
 * 列表接口的 result.like 是点赞用户 id 数组，用长度当点赞数；
 * 是否已点赞仍需按卡片查一次 is-liked（与动态卡片一致），换卡片状态即时。
 */
const likeBtn = ref(null)
const likeIcon = ref(null)
const liked = ref(false)
// 先用列表里自带的点赞数组兜个数，避免首帧显示 0 再跳变
const likeCount = ref(Number(props.article.result?.like?.length || props.article.likes || 0))

/**
 * 应用列表批量下发的点赞状态
 * @returns {boolean} 是否真的应用了（false 表示没有带来状态，调用方应自行查询）
 */
function applyLikeState(state) {
  if (!state || typeof state !== 'object') return false
  liked.value = !!state.is_liked
  likeCount.value = Number(state.count) || 0
  return true
}

async function loadLikeState() {
  try {
    if (userStore.isLogged) {
      const res = await isLiked('article', props.article.id)
      liked.value = !!(res?.data?.is_liked ?? res?.data)
      likeCount.value = res?.data?.count ?? 0
    } else {
      const res = await likesCount('article', [props.article.id])
      const counts = res?.data?.counts || res?.data?.data?.counts || {}
      likeCount.value = counts[props.article.id] || 0
    }
  } catch {
    /* 保持初值 */
  }
}

function requireLogin() {
  if (!userStore.isLogged) {
    toast.warning('请先登录')
    openAuth('login', { redirect: router.currentRoute.value.fullPath })
    return false
  }
  return true
}

async function toggleLike() {
  if (!requireLogin()) return

  const prevLiked = liked.value
  const prevCount = likeCount.value
  liked.value = !prevLiked
  likeCount.value = Math.max(0, prevCount + (liked.value ? 1 : -1))

  if (liked.value) {
    popIcon(likeIcon.value)
    burstHeart(likeBtn.value)
    toast.success('点赞成功')
  } else {
    popOut(likeIcon.value)
    toast.info('已取消点赞')
  }

  try {
    if (liked.value) await like('article', props.article.id)
    else await unlike('article', props.article.id)
  } catch {
    liked.value = prevLiked
    likeCount.value = prevCount
    toast.error('操作失败，请重试')
  }
}

/* ===== 打赏 / 举报 ===== */
const authorUid = computed(() => Number(props.article.uid || author.value?.id || 0))
const rewardVisible = ref(false)
// 自己的文章不打赏（后端同样会拒绝）
const canReward = computed(() => authorUid.value > 0 && Number(userStore.user?.id) !== authorUid.value)

function openReward() {
  rewardVisible.value = true
}

// 「编辑」只在作者本人看到时出现：走前台创作中心，不跳后台
const canEdit = computed(() => {
  const me = Number(userStore.user?.id) || 0
  if (!me) return false
  return authorUid.value === me
})

const reportVisible = ref(false)
const reporting = ref(false)
// 未登录不显示入口；自己的文章也不显示（后端同样拒绝「举报自己」）
const canReport = computed(() => {
  const me = userStore.user?.id
  if (!me) return false
  return String(props.article.uid || author.value?.id || '') !== String(me)
})

// 弹窗里显示「文章「标题」」，避免在信息流里点错条目
const reportLabel = computed(() => `文章「${String(props.article.title || '').slice(0, 20)}」`)

async function submitReport({ reason, detail, images }) {
  reporting.value = true
  try {
    await createReport({ target_type: 'article', target_id: props.article.id, reason, detail, images })
    reportVisible.value = false
    toast.success('举报已提交，我们会尽快处理')
  } catch {
    /* 拦截器已提示（重复举报 / 超过每日上限等） */
  } finally {
    reporting.value = false
  }
}

/* ===== 右上角三点菜单 ===== */
// 低频操作收进菜单，底部只留点赞、评论、阅读
const actionMenuItems = computed(() => {
  const items = [{ key: 'share', label: '分享', icon: 'bi bi-share' }]

  if (canEdit.value) items.push({ key: 'edit', label: '编辑', icon: 'bi bi-pencil' })
  if (canReward.value) items.push({ key: 'reward', label: '打赏', icon: 'bi bi-coin' })
  if (canReport.value) items.push({ key: 'report', label: '举报', icon: 'bi bi-flag' })

  return items
})

function onActionMenu(key) {
  switch (key) {
    case 'share':
      openShare()
      break
    case 'edit':
      // 前台创作中心的文章编辑器（后台 /admin/edit/:id 需要重新验证后台密码，不该从这里进）
      router.push({ name: 'manage-post-edit', params: { id: props.article.id } })
      break
    case 'reward':
      openReward()
      break
    case 'report':
      reportVisible.value = true
      break
  }
}

onMounted(() => {
  // 列表页已经批量下发状态时不要再单独查一次（否则优化就白做了）
  if (!applyLikeState(props.likeState)) loadLikeState()
})

// 批量结果可能比卡片晚到（例如首屏先渲染、接口稍后返回）
watch(
  () => props.likeState,
  (state) => {
    applyLikeState(state)
  }
)
</script>

<style scoped>
/* 与 MomentItem / 全站 .card 同款：浅描边 + 轻阴影
   描边用 --border-soft（主题里的「浅描边」），后台改配色时卡片边会跟着变 */
.feed-article {
  padding: 20px;
  margin-bottom: 16px;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-sm);
  transition: box-shadow 0.2s;
}
.feed-article:hover {
  box-shadow: var(--shadow);
}

.feed-head {
  display: flex;
  gap: 10px;
  align-items: flex-start;
}
/* 尺寸由 AvatarFrame 的 size 属性控制（inline width/height），这里只管布局与交互 */
.feed-avatar {
  flex-shrink: 0;
  cursor: pointer;
}
.feed-info {
  flex: 1;
  min-width: 0;
}
.feed-name {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
}
.feed-name-link {
  color: inherit;
  cursor: pointer;
}
a.feed-name-link:hover {
  color: var(--primary);
}
/* 等级 / 头衔：与 MomentItem 完全一致（scoped 样式不会跨组件生效，这里必须复制一份） */
.level-tag {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  background: var(--accent-soft);
  color: var(--primary-deep);
  flex-shrink: 0;
}
.title-tag {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  font-weight: 600;
  color: var(--primary-contrast, #fff);
  flex-shrink: 0;
}
/* 头衔配色（与 Profile 页 10 个头衔一致） */
.title-zhangmen { background: linear-gradient(135deg, var(--warning), color-mix(in srgb, var(--warning) 72%, var(--ink-900))); color: var(--warning-contrast, #fff); }
.title-zhanglao { background: linear-gradient(135deg, color-mix(in srgb, var(--warning) 78%, var(--ink-900)), color-mix(in srgb, var(--warning) 52%, var(--ink-900))); color: var(--warning-contrast, #fff); }
.title-hufa { background: linear-gradient(135deg, var(--primary), var(--primary-deep)); color: var(--primary-contrast, #fff); }
.title-neimen { background: linear-gradient(135deg, color-mix(in srgb, var(--primary) 82%, var(--ink-900)), var(--primary-deep)); color: var(--primary-contrast, #fff); }
.title-waimen { background: linear-gradient(135deg, var(--success), var(--bamboo-deep)); color: var(--success-contrast, #fff); }
.title-lianqi { background: linear-gradient(135deg, color-mix(in srgb, var(--success) 82%, var(--ink-900)), var(--bamboo-deep)); color: var(--success-contrast, #fff); }
.title-zhuji { background: linear-gradient(135deg, var(--success), color-mix(in srgb, var(--success) 62%, var(--ink-900))); color: var(--success-contrast, #fff); }
.title-jiedan { background: linear-gradient(135deg, var(--warning), color-mix(in srgb, var(--warning) 60%, var(--ink-900))); color: var(--warning-contrast, #fff); }
.title-yuanying { background: linear-gradient(135deg, var(--primary-deep), color-mix(in srgb, var(--primary-deep) 62%, var(--ink-900))); color: var(--primary-contrast, #fff); }
.title-huashen { background: linear-gradient(135deg, var(--warning), color-mix(in srgb, var(--warning) 60%, var(--ink-300))); color: var(--warning-contrast, #fff); text-shadow: 0 1px 2px rgba(0, 0, 0, 0.25); }
.title-xiake { background: linear-gradient(135deg, color-mix(in srgb, var(--success) 70%, var(--ink-900)), var(--bamboo-deep)); color: var(--success-contrast, #fff); }
.title-xuetu { background: linear-gradient(135deg, var(--text-muted), color-mix(in srgb, var(--text-muted) 70%, var(--ink-900))); color: var(--primary-contrast, #fff); }
.title-default { background: var(--text-muted); color: var(--primary-contrast, #fff); }

.feed-top {
  padding: 1px 6px;
  font-size: 11px;
  font-weight: 400;
  border-radius: calc(var(--radius-xs) / 2);
  background: var(--accent-soft);
  color: var(--accent);
}
.feed-time {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 2px;
  font-size: 12px;
  color: var(--text-muted);
}
/* 分隔点：flex 的 gap 会给它两侧各留 6px，收一下避免「3天前 · 电脑端」被拉太开 */
.feed-dot {
  margin: 0 -3px;
  color: var(--text-light);
}
/* 文章分类（分组名）：与「长文」同为胶囊，放在底部同行，过长省略 */
.kind-group {
  padding: 2px 8px;
  max-width: 8em;
  font-size: 11px;
  line-height: 1.6;
  color: var(--text-soft);
  background: var(--bg-muted);
  border-radius: 999px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.feed-title {
  margin: 12px 0 8px;
  font-size: 17px;
  font-weight: 600;
  line-height: 1.45;
  color: var(--text);
}
.feed-title a {
  color: inherit;
}
.feed-title a:hover {
  color: var(--primary);
}

.feed-body {
  margin: 0;
  font-size: 13px;
  line-height: 1.8;
  color: var(--text-soft);
  word-break: break-word;
}

/* 查看更多：轻量文字按钮，与正文左对齐 */
.feed-more {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-top: 8px;
  padding: 0;
  font-size: 12px;
  color: var(--primary);
  background: none;
  border: none;
  cursor: pointer;
}
.feed-more:hover {
  color: var(--primary-deep);
}
.feed-more i {
  font-size: 11px;
}

/* 底部互动栏：点赞 / 评论 / 阅读，图标 + 数字，与动态卡片一致 */
.feed-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  column-gap: 12px;
  row-gap: 8px;
  margin-top: 12px;
  padding-top: 10px;
  /* 虚线属于「更弱的分隔」，取 --border-soft（--line-soft），与动态卡片一致 */
  border-top: 1px dashed var(--border-soft);
  font-size: 13px;
  color: var(--text-muted);
}
/* 左侧：类型 + 分类；右侧：互动。两组各自不换行，整体放不下时按钮组整体落到下一行 */
.action-tags,
.action-btns {
  display: flex;
  align-items: center;
  min-width: 0;
}
.action-tags {
  gap: 6px;
}
.action-btns {
  gap: 18px;
  margin-left: auto;
}
@media (max-width: 480px) {
  .action-btns {
    gap: 14px;
  }
}
/* 内容类型标注（动态 / 长文）：低对比度胶囊，靠左；互动按钮靠右 */
.kind-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  font-size: 11px;
  line-height: 1.6;
  color: var(--text-muted);
  background: var(--bg-muted);
  border-radius: 999px;
  white-space: nowrap;
}
.kind-tag i {
  font-size: 12px;
}
.push-right {
  margin-left: auto;
}
.feed-action {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 0;
  font: inherit;
  color: inherit;
  background: none;
  border: none;
  cursor: pointer;
  transition: color var(--dur) var(--ease);
}
.feed-action i {
  font-size: 15px;
}
.feed-action:hover {
  color: var(--primary);
}
/* 只读的阅读数：不要 hover 变色，避免看着像可点 */
.feed-action.is-static {
  cursor: default;
}
.feed-action.is-static:hover {
  color: inherit;
}
/* 点赞飘心的定位容器 */
.like-btn {
  position: relative;
}
.feed-action.is-liked {
  color: var(--accent);
}
</style>
