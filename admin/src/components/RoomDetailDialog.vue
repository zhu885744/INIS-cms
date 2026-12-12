<template>
  <Teleport to="body">
    <Transition name="rd-fade">
      <div v-if="visible" class="rd-mask" @click.self="close">
        <div class="rd-box card" role="dialog" aria-modal="true" :aria-label="`群聊详情 · ${title}`">
          <header class="rd-head">
            <span class="rd-avatar">
              <img v-if="detail?.avatar" :src="fullUrl(detail.avatar)" alt="" loading="lazy" />
              <i v-else :class="isOfficial ? 'bi bi-people-fill' : 'bi bi-chat-square-text'" aria-hidden="true" />
            </span>

            <div class="rd-head-main">
              <div class="rd-title">
                <strong>{{ title }}</strong>
                <span v-if="isOfficial" class="rd-tag is-official">大厅</span>
                <span class="rd-tag">{{ joinTypeName(detail?.join_type) }}</span>
                <span v-if="detail && Number(detail.status) !== 1" class="rd-tag is-danger">已关闭</span>
                <span class="rd-id">#{{ detail?.id }}</span>
              </div>
              <p class="rd-sub">
                {{ detail ? `创建于 ${formatTime(detail.create_time)}` : '加载中…' }}
              </p>
            </div>

            <button class="btn btn-ghost btn-sm" type="button" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <div class="rd-body">
            <!-- ==================== 基本信息 ==================== -->
            <section class="rd-section">
              <h4 class="rd-section-title">基本信息</h4>

              <dl class="rd-info">
                <div>
                  <dt>群主</dt>
                  <dd>{{ isOfficial ? '官方（全员开放）' : (ownerName || `用户 #${detail?.owner_uid}`) }}</dd>
                </div>
                <div>
                  <dt>成员</dt>
                  <dd>{{ Number(detail?.member_count) || 0 }}{{ detail?.max_members ? ` / ${detail.max_members}` : '' }} 人</dd>
                </div>
                <div>
                  <dt>入群方式</dt>
                  <dd>{{ joinTypeName(detail?.join_type) }}</dd>
                </div>
                <div>
                  <dt>状态</dt>
                  <dd>{{ Number(detail?.status) === 1 ? '正常' : '已关闭' }}</dd>
                </div>
                <div class="is-wide">
                  <dt>简介</dt>
                  <dd>{{ detail?.description || '未填写' }}</dd>
                </div>
              </dl>

              <!-- 公告：就地编辑，避免再套一层弹窗 -->
              <div class="rd-notice">
                <div class="rd-notice-head">
                  <span class="rd-notice-label"><i class="bi bi-megaphone" aria-hidden="true" /> 群公告</span>
                  <button v-if="!noticeEditing" class="btn btn-ghost btn-sm" type="button" @click="startEditNotice">
                    <i class="bi bi-pencil" /> {{ detail?.notice ? '修改' : '发布' }}
                  </button>
                </div>

                <template v-if="noticeEditing">
                  <FormTextarea
                    ref="noticeInput"
                    v-model="noticeDraft"
                    class="rd-notice-input"
                    rows="4"
                    maxlength="500"
                    placeholder="最多 500 字，留空即清除公告" />
                  <div class="rd-notice-foot">
                    <span class="rd-meta">{{ noticeDraft.length }} / 500</span>
                    <div class="rd-notice-actions">
                      <button class="btn btn-ghost btn-sm" type="button" :disabled="noticeSaving" @click="cancelNotice">
                        取消
                      </button>
                      <button class="btn btn-primary btn-sm" type="button" :disabled="noticeSaving" @click="saveNotice">
                        {{ noticeSaving ? '保存中…' : '保存' }}
                      </button>
                    </div>
                  </div>
                </template>
                <p v-else class="rd-notice-text" :class="{ 'is-empty': !detail?.notice }">
                  {{ detail?.notice || '暂无公告' }}
                </p>

                <p v-if="!noticeEditing && detail?.notice && detail?.notice_time" class="rd-meta">
                  发布于 {{ formatTime(detail.notice_time) }}
                </p>
              </div>

              <div class="rd-actions">
                <RouterLink :to="`/chat/room/${detail?.id || 1}`" class="btn btn-ghost btn-sm" target="_blank">
                  <i class="bi bi-box-arrow-up-right" /> 前台查看
                </RouterLink>
                <button
                  v-if="!isOfficial"
                  class="btn btn-ghost btn-sm is-danger"
                  type="button"
                  @click="emit('dissolve', detail)"
                >
                  <i class="bi bi-trash3" /> 解散群聊
                </button>
              </div>
            </section>

            <!-- ==================== 群管理（群号 / 全群禁言 / 发言频率 / 人数上限） ==================== -->
            <section class="rd-section">
              <header class="rd-section-head">
                <h4 class="rd-section-title">群管理</h4>
                <span class="rd-meta">改动即时生效，并广播给正在聊天的成员</span>
              </header>

              <dl class="rd-info">
                <div>
                  <dt>群号</dt>
                  <dd>{{ detail?.room_no || '—' }}</dd>
                </div>
                <div>
                  <dt>人数</dt>
                  <dd>{{ isOfficial || !detail?.max_members ? '不限' : `${detail?.member_count || 0} / ${detail.max_members} 人` }}</dd>
                </div>
                <div>
                  <dt>群主等级</dt>
                  <dd>
                    {{ isOfficial ? '—' : `${limits.level} 级${detail?.max_members ? `（可解锁 ${limits.allowed} 人）` : '（当前不限人数）'}` }}
                  </dd>
                </div>
              </dl>

              <div class="rd-form">
                <label v-if="!isOfficial" class="rd-field">
                  <span class="rd-field-label">手动设置人数上限<span class="rd-field-hint">0 = 不限；可越过等级档位</span></span>
                  <div class="rd-inline">
                    <FormInput v-model="membersDraft" type="number" min="0" :max="limits.hardCap" />
                    <button class="btn btn-primary btn-sm" type="button" :disabled="membersSaving" @click="saveMembers">
                      {{ membersSaving ? '保存中…' : '保存' }}
                    </button>
                  </div>
                </label>

                <label class="rd-field">
                  <span class="rd-field-label">全群禁言<span class="rd-field-hint">开启后仅群主与管理员可发言</span></span>
                  <button
                    class="rd-switch"
                    :class="{ 'is-on': Number(detail?.mute_all) === 1 }"
                    type="button"
                    :disabled="limitsSaving"
                    @click="toggleMuteAll"
                  >
                    <span class="rd-switch-dot" aria-hidden="true" />
                    {{ Number(detail?.mute_all) === 1 ? '已开启：仅群主与管理员可发言' : '已关闭：所有人可发言' }}
                  </button>
                </label>

                <label class="rd-field">
                  <span class="rd-field-label">每分钟发言上限<span class="rd-field-hint">0 = 不限制</span></span>
                  <FormSelect v-model="rateDraft" :options="rateLimitOptions" placeholder="选择发言频率" @change="saveRate" />
                </label>
              </div>
            </section>

            <!-- ==================== 大厅设置（仅公共大厅） ==================== -->
            <!-- 原「群聊设置」页并入这里：它本来就只改 id=1 的大厅，没必要单开一个标签 -->
            <section v-if="isOfficial" class="rd-section">
              <header class="rd-section-head">
                <h4 class="rd-section-title">大厅设置</h4>
                <span class="rd-meta">只作用于公共大厅；资料改动会实时广播给正在聊天的用户</span>
              </header>

              <div class="rd-form">
                <label class="rd-field">
                  <span class="rd-field-label">名称<span class="rd-field-hint">最多 30 字</span></span>
                  <FormInput v-model="hall.name" type="text" maxlength="30" placeholder="公共聊天室" />
                </label>

                <label class="rd-field">
                  <span class="rd-field-label">头像地址<span class="rd-field-hint">留空使用默认图标，仅支持 http(s) 或站内附件地址</span></span>
                  <div class="rd-avatar-field">
                    <img class="rd-avatar-preview" :src="hall.avatar || defaultRoomAvatar" alt="大厅头像预览" />
                    <FormInput v-model="hall.avatar" type="text" placeholder="https://… 或 /attachment/…" />
                  </div>
                </label>

                <label class="rd-field">
                  <span class="rd-field-label">简介<span class="rd-field-hint">最多 200 字</span></span>
                  <FormTextarea v-model="hall.description" rows="2" maxlength="200" />
                </label>

                <div class="rd-form-actions">
                  <button class="btn btn-primary btn-sm" type="button" :disabled="hallSaving" @click="saveHall">
                    <i class="bi bi-check2" /> {{ hallSaving ? '保存中…' : '保存资料' }}
                  </button>
                  <span class="rd-meta">
                    创建于 {{ detail?.create_time ? formatTime(detail.create_time) : '—' }} · 更新于
                    {{ detail?.update_time ? formatTime(detail.update_time) : '—' }}
                  </span>
                </div>
              </div>

              <div class="rd-clear">
                <div class="rd-clear-head">
                  <span class="rd-clear-title">
                    <i class="bi bi-clock-history" aria-hidden="true" /> 自动清空
                  </span>
                  <FormSelect
                    v-model="hall.days"
                    variant="pill"
                    :options="dayOptions"
                    icon="bi bi-calendar3"
                    placeholder="选择间隔"
                    :disabled="clearSaving"
                    @change="saveClear" />
                </div>

                <div class="rd-clear-stats">
                  <div class="rd-clear-item">
                    <span class="rd-clear-label">上次清空</span>
                    <span class="rd-clear-value">{{ hall.last_time ? formatTime(hall.last_time) : '尚未清空' }}</span>
                  </div>
                  <div class="rd-clear-item">
                    <span class="rd-clear-label">清理条数</span>
                    <span class="rd-clear-value">{{ hall.last_time ? `${hall.last_count} 条` : '—' }}</span>
                  </div>
                  <div class="rd-clear-item">
                    <span class="rd-clear-label">下次清空</span>
                    <span class="rd-clear-value">{{ hall.next_time ? formatTime(hall.next_time) : '待服务端开始计时' }}</span>
                  </div>
                </div>

                <p class="rd-hint is-tip">
                  由服务端定时任务执行（app/timer/room.go）：从「上次清空」起算，到期后清理大厅聊天记录，不影响私信与用户自建群；
                  首次运行会把上次清空时间设为当前时间，避免一上线就误删历史
                </p>
              </div>
            </section>

            <!-- ==================== 成员 ==================== -->
            <section class="rd-section">
              <header class="rd-section-head">
                <h4 class="rd-section-title">成员</h4>
                <span v-if="!isOfficial && members.length" class="rd-meta">{{ members.length }} 人</span>
              </header>

              <p v-if="isOfficial" class="rd-hint">
                公共大厅不维护成员名单：所有登录用户都可发言，实时在线成员请在聊天室或后台「概览」查看
              </p>
              <p v-else-if="memberError" class="rd-hint is-danger">{{ memberError }}</p>
              <div v-else-if="memberLoading" class="rd-hint">加载中…</div>
              <ul v-else-if="members.length" class="rd-members">
                <li v-for="item in members" :key="item.uid" class="rd-member">
                  <img class="rd-member-avatar" :src="item.user?.avatar || defaultAvatar" alt="" loading="lazy" />
                  <span class="rd-member-name">{{ item.user?.nickname || `用户 #${item.uid}` }}</span>
                  <span class="rd-member-uid">#{{ item.uid }}</span>
                  <span class="rd-member-role" :class="{ 'is-owner': Number(item.role) === 2 }">
                    {{ item.role_name || '成员' }}
                  </span>
                </li>
              </ul>
              <p v-else class="rd-hint">还没有成员</p>
            </section>

            <!-- ==================== 消息 ==================== -->
            <section class="rd-section">
              <header class="rd-section-head">
                <h4 class="rd-section-title">最近消息</h4>
                <div class="rd-msg-tools">
                  <FormInput
                    v-model="keyword"
                    class="rd-search"
                    type="search"
                    placeholder="搜索内容或昵称…"
                    aria-label="搜索消息内容或发送者昵称" />
                  <button class="btn btn-ghost btn-sm" type="button" :disabled="msgLoading" @click="loadMessages">
                    <i class="bi bi-arrow-clockwise" :class="{ 'is-spin': msgLoading }" /> 刷新
                  </button>
                </div>
              </header>

              <p class="rd-hint is-tip">
                发现违规可直接撤回，撤回后所有人都会看到「已撤回」；消息只读，不提供「对自己隐藏」这类对管理无意义的操作
              </p>

              <div v-if="msgLoading" class="rd-hint">加载中…</div>

              <div v-else-if="!filteredMessages.length" class="rd-empty">
                <EmptyState
                  :icon="keyword ? 'bi bi-search' : 'bi bi-chat-dots'"
                  :text="keyword ? '没有匹配的消息' : '这个群还没有消息'"
                />
              </div>

              <ul v-else class="rd-msgs">
                <li
                  v-for="item in filteredMessages"
                  :key="item.id"
                  class="rd-msg"
                  :class="{ 'is-revoked': Number(item.is_revoked) === 1 }"
                >
                  <div class="rd-msg-main">
                    <div class="rd-msg-head">
                      <img class="rd-msg-avatar" :src="item.user?.avatar || defaultAvatar" alt="" loading="lazy" />
                      <span class="rd-msg-name">{{ item.user?.nickname || `用户 #${item.uid}` }}</span>
                      <span class="rd-meta">#{{ item.uid }}</span>
                      <span v-if="item.quote" class="rd-quote" :title="item.quote.content">
                        引用 {{ item.quote.uid === item.uid ? '自己' : `#${item.quote.uid}` }}：{{ quotePreview(item.quote) }}
                      </span>
                      <span class="rd-msg-time">{{ formatTime(item.create_time) }}</span>
                    </div>

                    <div class="rd-msg-content">
                      <template v-if="Number(item.is_revoked) === 1">
                        <span class="rd-revoked">该消息已撤回</span>
                      </template>
                      <template v-else-if="item.msg_type === 'image'">
                        <a :href="fullUrl(item.content)" target="_blank" rel="noopener noreferrer">
                          <img class="rd-msg-image" :src="fullUrl(item.content)" alt="图片消息" loading="lazy" />
                        </a>
                      </template>
                      <template v-else-if="item.msg_type === 'share'">
                        <span class="rd-msg-text">[分享] {{ item.share?.title || '内容卡片' }}</span>
                      </template>
                      <template v-else>
                        <span class="rd-msg-text">{{ item.content }}</span>
                      </template>
                    </div>
                  </div>

                  <div class="rd-msg-actions">
                    <button
                      v-if="Number(item.is_revoked) !== 1"
                      class="btn btn-ghost btn-sm is-danger"
                      type="button"
                      :disabled="revoking === item.id"
                      title="撤回消息"
                      aria-label="撤回消息"
                      @click="askRevoke(item)"
                    >
                      <i class="bi bi-arrow-counterclockwise" /> {{ revoking === item.id ? '撤回中…' : '撤回' }}
                    </button>
                  </div>
                </li>
              </ul>

              <div v-if="hasMore && !keyword" class="rd-more">
                <button class="btn btn-sm" type="button" :disabled="msgLoadingMore" @click="loadMore">
                  <i class="bi bi-clock-history" />
                  {{ msgLoadingMore ? '加载中…' : '加载更早的消息' }}
                </button>
              </div>
            </section>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>

  <ConfirmDialog
    v-model:visible="confirm.visible"
    :title="confirm.title"
    :message="confirm.message"
    :confirm-text="confirm.confirmText"
    :danger="true"
    :loading="confirm.loading"
    @confirm="runConfirm"
  />
</template>

<script setup>
import FormInput from '@/shared/components/form/FormInput.vue'
import FormTextarea from '@/shared/components/form/FormTextarea.vue'
/**
 * 群聊详情（后台「群聊管理」的卡片点击后打开）
 *
 * 把原来独立的「群聊消息」页并进来：一个群的资料、成员、最近消息、公告与解散入口
 * 集中在一处，避免管理员在两个标签页之间来回找群。
 *
 * 后端接口（都已在 room 控制器里对超级管理员放开）：
 * - GET  room/info    房间资料（游客都能读，这里用来拿最新值）
 * - GET  room/members 成员列表（大厅返回空 + public_room，非成员仅超级管理员可读）
 * - GET  room/messages 历史消息（before_id 往前翻；超级管理员可读任意群）
 * - POST chat-admin/revoke（scene=chat）撤回
 * - PUT  room/update 公共大厅资料（名称 / 简介 / 头像）
 * - GET/PUT room/auto-clear 公共大厅自动清空（只改间隔，实际清理在 app/timer/room.go）
 * - POST room/announce 公告、room/dissolve 解散由父组件处理（解散要二次确认并刷新列表）
 */
import { computed, nextTick, reactive, ref, watch } from 'vue'
import EmptyState from '@/shared/components/EmptyState.vue'
import ConfirmDialog from '@/shared/components/ConfirmDialog.vue'
import FormSelect from '@/shared/components/form/FormSelect.vue'
import {
  announceRoom,
  getRoomAutoClear,
  getRoomInfo,
  getRoomLimits,
  listRoomMembers,
  listRoomMessages,
  saveRoomAutoClear,
  saveRoomRateLimit,
  setRoomMaxMembers,
  setRoomMuteAll,
  updateRoom
} from '@/shared/api/room'
import { revokeAdminChatMessage } from '@/api/chat-admin.js'
import { getFullUrl } from '@/shared/utils/emoji'
import { formatTime } from '@/shared/utils/time'
import { toast } from '@/shared/utils/toast'

const props = defineProps({
  visible: { type: Boolean, default: false },
  // 列表里的群记录（含 name / notice / owner 等），打开后会被 room/info 的最新值覆盖
  room: { type: Object, default: null },
  // 打开后要聚焦的区域：目前只有 'notice'（从列表的「公告」快捷按钮进来时直接展开编辑）
  focus: { type: String, default: '' }
})

const emit = defineEmits(['update:visible', 'dissolve', 'changed'])

const PAGE_SIZE = 50

const defaultAvatar =
  'data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 80"><circle cx="40" cy="40" r="40" fill="%23e8e6dd"/><text x="50%25" y="55%25" text-anchor="middle" font-size="36" fill="%238a8a82" font-family="serif">用</text></svg>'

const detail = ref(null)
const memberLoading = ref(false)
const memberError = ref('')
const members = ref([])

const msgLoading = ref(false)
const msgLoadingMore = ref(false)
const messages = ref([])
const hasMore = ref(false)
const keyword = ref('')
const revoking = ref(0)

const noticeEditing = ref(false)
const noticeDraft = ref('')
const noticeSaving = ref(false)
const noticeInput = ref(null)

// 大厅设置（原「群聊设置」页）：只作用于公共大厅 id=1
const defaultRoomAvatar =
  'data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 80"><circle cx="40" cy="40" r="40" fill="%23e8e6dd"/><path d="M22 32h36v22H22z" fill="%238a8a82"/><path d="M14 30l26-12 26 12" stroke="%238a8a82" stroke-width="4" fill="none"/></svg>'

const hall = reactive({
  name: '',
  description: '',
  avatar: '',
  days: 3,
  last_time: 0,
  last_count: 0,
  next_time: 0,
  options: []
})
const hallSaving = ref(false)
const clearSaving = ref(false)

// 群管理：人数上限 / 全群禁言 / 发言频率
const limits = reactive({ level: 0, allowed: 0, hardCap: 10000 })
const membersDraft = ref('')
const rateDraft = ref(0)
const membersSaving = ref(false)
const limitsSaving = ref(false)

// 与后端 model.RoomRateLimitOptions() 对齐
const rateLimitOptions = [
  { value: 0, label: '不限制' },
  { value: 5, label: '每分钟 5 条' },
  { value: 10, label: '每分钟 10 条' },
  { value: 20, label: '每分钟 20 条' },
  { value: 50, label: '每分钟 50 条' }
]

const confirm = reactive({
  visible: false,
  title: '撤回消息',
  message: '',
  confirmText: '撤回',
  loading: false,
  target: null
})

const title = computed(() => detail.value?.name || props.room?.name || '群聊')
const isOfficial = computed(() => Number(detail.value?.owner_uid || 0) === 0)
const ownerName = computed(() => props.room?.owner?.nickname || '')

// 自动清空间隔：后端会给出可选档位（1/3/7/30/182/365），拿不到时用同一套兜底
const dayOptions = computed(() => {
  const source = Array.isArray(hall.options) && hall.options.length ? hall.options : [1, 3, 7, 30, 182, 365]
  return source.map((days) => ({ value: Number(days), label: dayLabel(Number(days)) }))
})

const filteredMessages = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return messages.value
  return messages.value.filter((item) => {
    const name = String(item.user?.nickname || '').toLowerCase()
    const text = item.msg_type === 'image'
      ? '[图片]'
      : item.msg_type === 'share'
        ? `[分享] ${item.share?.title || ''}`.toLowerCase()
        : String(item.content || '').toLowerCase()
    return name.includes(kw) || text.includes(kw)
  })
})

function fullUrl(url) {
  return getFullUrl(url || '')
}

function joinTypeName(value) {
  return ['自由加入', '需要审批', '仅邀请'][Number(value)] || '自由加入'
}

function dayLabel(days) {
  if (days === 1) return '每天'
  if (days === 7) return '每周'
  if (days === 30) return '每月'
  if (days === 182) return '每半年'
  if (days === 365) return '每年'
  return `每 ${days} 天`
}

function quotePreview(quote) {
  if (!quote) return ''
  if (quote.msg_type === 'image') return '[图片]'
  const text = String(quote.content || '')
  return text.length > 20 ? `${text.slice(0, 20)}…` : text
}

function close() {
  emit('update:visible', false)
}

/** 只取最新资料：列表里的数据可能已经过期（改名 / 成员数变化） */
async function loadInfo() {
  const roomId = Number(props.room?.id)
  if (!roomId) return
  try {
    const res = await getRoomInfo(roomId)
    if (res?.code === 200 && res.data?.room) {
      detail.value = { ...detail.value, ...res.data.room }
    }
  } catch {
    /* 拦截器已提示；保留列表里的兜底数据 */
  }
}

async function loadMembers() {
  if (isOfficial.value) {
    members.value = []
    return
  }

  memberLoading.value = true
  memberError.value = ''
  try {
    const res = await listRoomMembers(detail.value.id)
    if (res?.code !== 200) {
      memberError.value = res?.msg || '成员列表读取失败'
      return
    }
    members.value = res.data?.data || []
  } catch {
    memberError.value = '成员列表读取失败'
  } finally {
    memberLoading.value = false
  }
}

async function loadMessages() {
  if (!detail.value?.id) return

  msgLoading.value = true
  try {
    const res = await listRoomMessages(detail.value.id, { limit: PAGE_SIZE })
    const rows = res.data?.data || []
    // 接口返回正序（旧 → 新），后台按「最新在上」展示
    messages.value = rows.slice().reverse()
    hasMore.value = !!res.data?.has_more
  } catch {
    messages.value = []
    hasMore.value = false
  } finally {
    msgLoading.value = false
  }
}

async function loadMore() {
  const last = messages.value[messages.value.length - 1]
  if (!last || msgLoadingMore.value) return

  msgLoadingMore.value = true
  try {
    const res = await listRoomMessages(detail.value.id, { limit: PAGE_SIZE, before_id: last.id })
    const rows = (res.data?.data || []).slice().reverse()
    const seen = new Set(messages.value.map((item) => Number(item.id)))
    messages.value.push(...rows.filter((item) => !seen.has(Number(item.id))))
    hasMore.value = !!res.data?.has_more
  } catch {
    /* 拦截器已提示 */
  } finally {
    msgLoadingMore.value = false
  }
}

/** 大厅设置：资料直接取 detail，自动清空间隔单独拉（仅超管，非超管 403 时静默用默认档位） */
async function loadHall() {
  hall.name = detail.value?.name || ''
  hall.description = detail.value?.description || ''
  hall.avatar = detail.value?.avatar || ''

  try {
    const res = await getRoomAutoClear()
    if (res?.code !== 200) return
    const data = res.data || {}
    hall.days = Number(data.days) || 3
    hall.last_time = Number(data.last_time) || 0
    hall.last_count = Number(data.last_count) || 0
    hall.next_time = Number(data.next_time) || 0
    hall.options = Array.isArray(data.options) ? data.options.map(Number) : []
  } catch {
    /* 拦截器已提示；保留默认档位，不影响其它区块 */
  }
}

async function saveHall() {
  if (hallSaving.value) return
  if (!hall.name.trim()) {
    toast.warning('大厅名称不能为空')
    return
  }

  hallSaving.value = true
  try {
    const res = await updateRoom(1, {
      name: hall.name.trim(),
      description: hall.description.trim(),
      avatar: hall.avatar.trim()
    })
    if (res?.code !== 200) return

    const room = res.data || {}
    detail.value.name = room.name || hall.name.trim()
    detail.value.description = room.description || ''
    detail.value.avatar = room.avatar || ''
    detail.value.update_time = Number(room.update_time) || detail.value.update_time
    hall.name = detail.value.name
    hall.description = detail.value.description
    hall.avatar = detail.value.avatar

    toast.success('大厅资料已更新')
    // 列表卡片的标题也要跟着变
    emit('changed', { id: detail.value.id, name: detail.value.name })
  } catch {
    /* 拦截器已提示（名称超长 / 头像地址不合法等） */
  } finally {
    hallSaving.value = false
  }
}

async function saveClear(value) {
  if (clearSaving.value) return

  // FormSelect 的 change 会把新值带出来；拿不到时才回退到 v-model
  const days = Number(value ?? hall.days)
  clearSaving.value = true
  try {
    const res = await saveRoomAutoClear(days)
    if (res?.code !== 200) return

    const data = res.data || {}
    hall.days = Number(data.days) || days
    hall.last_time = Number(data.last_time) || 0
    hall.last_count = Number(data.last_count) || 0
    hall.next_time = Number(data.next_time) || 0
    toast.success(`已改为${dayLabel(hall.days)}清空一次`)
  } catch {
    /* 拦截器已提示 */
  } finally {
    clearSaving.value = false
  }
}

/** 群管理：人数上限与群主等级（room/info 里没有等级，单独拉一次 limits） */
async function loadManage() {
  membersDraft.value = String(detail.value?.max_members ?? 0)
  rateDraft.value = Number(detail.value?.rate_limit) || 0

  try {
    const res = await getRoomLimits(detail.value.id)
    if (res?.code !== 200) return
    limits.level = Number(res.data?.level) || 0
    limits.allowed = Number(res.data?.allowed) || 0
    if (Number(res.data?.max_members) >= 0) {
      detail.value.max_members = Number(res.data.max_members) || 0
      membersDraft.value = String(detail.value.max_members)
    }
  } catch {
    /* 拦截器已提示；不影响其它区块 */
  }
}

async function saveMembers() {
  if (membersSaving.value) return

  membersSaving.value = true
  try {
    const res = await setRoomMaxMembers(detail.value.id, Number(membersDraft.value))
    if (res?.code !== 200) return

    detail.value.max_members = Number(res.data?.max_members) || 0
    membersDraft.value = String(detail.value.max_members)
    toast.success(`人数上限已设为 ${detail.value.max_members || '不限'}`)
    emit('changed', { id: detail.value.id })
  } catch {
    /* 拦截器已提示 */
  } finally {
    membersSaving.value = false
  }
}

async function toggleMuteAll() {
  if (limitsSaving.value) return

  const next = Number(detail.value?.mute_all) !== 1
  limitsSaving.value = true
  try {
    const res = await setRoomMuteAll(detail.value.id, next)
    if (res?.code !== 200) return

    detail.value.mute_all = Number(res.data?.mute_all) || (next ? 1 : 0)
    toast.success(next ? '已开启全群禁言' : '已关闭全群禁言')
    emit('changed', { id: detail.value.id })
  } catch {
    /* 拦截器已提示 */
  } finally {
    limitsSaving.value = false
  }
}

async function saveRate(value) {
  const limit = Number(value ?? rateDraft.value)
  try {
    const res = await saveRoomRateLimit(detail.value.id, limit)
    if (res?.code !== 200) return

    detail.value.rate_limit = Number(res.data?.rate_limit) || limit
    toast.success(limit > 0 ? `已限制为每分钟 ${limit} 条` : '已取消发言频率限制')
  } catch {
    /* 拦截器已提示 */
  }
}

function askRevoke(item) {
  const preview = item.msg_type === 'image'
    ? '[图片]'
    : item.msg_type === 'share'
      ? `[分享] ${item.share?.title || '内容卡片'}`
      : String(item.content || '').slice(0, 40)
  confirm.title = '撤回消息'
  confirm.message = `确定撤回「${item.user?.nickname || `用户 #${item.uid}`}」的这条消息吗？撤回后所有人都会看到「已撤回」。\n\n${preview}`
  confirm.confirmText = '撤回'
  confirm.target = item
  confirm.visible = true
}

async function runConfirm() {
  const item = confirm.target
  if (!item) {
    confirm.visible = false
    return
  }

  confirm.loading = true
  revoking.value = item.id
  try {
    // 必须带上 room_id：否则后端按公共大厅定位，自建群的消息撤不到、还可能撤错
    const res = await revokeAdminChatMessage(item.id, 'chat', detail.value.id)
    if (res?.code !== 200) return
    item.is_revoked = 1
    item.content = ''
    confirm.visible = false
    toast.success('已撤回')
  } catch {
    /* 拦截器已提示，保持弹窗 */
  } finally {
    confirm.loading = false
    revoking.value = 0
  }
}

async function startEditNotice() {
  noticeDraft.value = String(detail.value?.notice || '')
  noticeEditing.value = true
  await nextTick()
  // FormTextarea 内部是原生 textarea，这里直接聚焦即可
  noticeInput.value?.$el?.focus?.()
}

function cancelNotice() {
  noticeEditing.value = false
  noticeDraft.value = ''
}

async function saveNotice() {
  if (!detail.value?.id || noticeSaving.value) return

  noticeSaving.value = true
  try {
    const res = await announceRoom(detail.value.id, noticeDraft.value.trim())
    if (res?.code !== 200) return

    detail.value.notice = res.data?.notice || ''
    detail.value.notice_time = res.data?.notice_time || 0
    noticeEditing.value = false
    toast.success(noticeDraft.value.trim() ? '公告已发布' : '公告已清除')
    // 列表需要同步这一行的公告，避免关掉弹窗后还显示旧值
    emit('changed', { id: detail.value.id, notice: detail.value.notice })
  } catch {
    /* 拦截器已提示 */
  } finally {
    noticeSaving.value = false
  }
}

/** 打开（或切换到另一个群）时全量加载一次 */
async function load() {
  const roomId = Number(props.room?.id)
  if (!roomId) return

  detail.value = { ...props.room }
  keyword.value = ''
  messages.value = []
  hasMore.value = false
  members.value = []
  memberError.value = ''
  noticeEditing.value = false
  noticeDraft.value = ''

  await loadInfo()
  // 资料拿回来才知道是不是大厅（大厅没有成员表，但多了资料与自动清空设置）
  await Promise.all([
    loadMembers(),
    loadMessages(),
    loadManage(),
    isOfficial.value ? loadHall() : Promise.resolve()
  ])

  if (props.focus === 'notice') {
    await startEditNotice()
  }
}

watch(
  () => [props.visible, props.room?.id],
  ([visible]) => {
    if (visible) load()
  },
  { immediate: true }
)
</script>

<style scoped>
/* 层级：普通页面弹窗 3000，确认弹窗 3600 —— 详情里的撤回确认要能盖在详情之上 */
.rd-mask {
  position: fixed;
  inset: 0;
  z-index: 3000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.rd-box {
  display: flex;
  flex-direction: column;
  width: min(780px, 100%);
  max-height: min(88vh, 900px);
  overflow: hidden;
}

.rd-head {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 16px 18px 14px;
  border-bottom: 1px solid var(--border-soft);
}

.rd-avatar {
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  flex-shrink: 0;
  overflow: hidden;
  font-size: 19px;
  color: var(--text-light);
  background: var(--bg-muted);
  border-radius: 11px;
}

.rd-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.rd-head-main {
  flex: 1;
  min-width: 0;
}

.rd-title {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.rd-title strong {
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.rd-tag {
  padding: 0 6px;
  font-size: 10.5px;
  line-height: 17px;
  color: var(--text-light);
  background: var(--bg-muted);
  border-radius: 4px;
}

.rd-tag.is-official {
  color: var(--primary);
  background: var(--accent-wash);
}

.rd-tag.is-danger {
  color: var(--danger);
}

.rd-id {
  font-size: 11px;
  color: var(--text-light);
}

.rd-sub {
  margin: 5px 0 0;
  font-size: 12px;
  color: var(--text-light);
}

.rd-body {
  padding: 16px 18px 18px;
  overflow-y: auto;
}

.rd-section + .rd-section {
  margin-top: 20px;
  padding-top: 18px;
  border-top: 1px solid var(--border-soft);
}

.rd-section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}

.rd-section-title {
  margin: 0 0 10px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.rd-section-head .rd-section-title {
  margin: 0;
}

.rd-meta {
  font-size: 11.5px;
  color: var(--text-light);
  font-variant-numeric: tabular-nums;
}

.rd-hint {
  margin: 0;
  padding: 10px 12px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-light);
  background: var(--bg-muted);
  border-radius: var(--radius);
}

.rd-hint.is-danger {
  color: var(--danger);
}

.rd-hint.is-tip {
  margin-bottom: 12px;
}

.rd-empty {
  padding: 8px 0;
}

/* ---------- 基本信息 ---------- */
.rd-info {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 10px 18px;
  margin: 0;
}

.rd-info div {
  min-width: 0;
}

.rd-info .is-wide {
  grid-column: 1 / -1;
}

.rd-info dt {
  font-size: 11.5px;
  color: var(--text-light);
}

.rd-info dd {
  margin: 3px 0 0;
  font-size: 13px;
  line-height: 1.65;
  color: var(--text-soft);
  word-break: break-word;
}

.rd-notice {
  margin-top: 14px;
  padding: 12px;
  background: var(--bg-muted);
  border-radius: var(--radius);
}

.rd-notice-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.rd-notice-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 600;
  color: var(--text);
}

.rd-notice-text {
  margin: 8px 0 0;
  font-size: 12.5px;
  line-height: 1.75;
  color: var(--text-soft);
  white-space: pre-wrap;
  word-break: break-word;
}

.rd-notice-text.is-empty {
  color: var(--text-light);
}

.rd-notice-input {
  width: 100%;
  margin-top: 8px;
}

.rd-notice-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 8px;
}

.rd-notice-actions {
  display: flex;
  gap: 6px;
}

.rd-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 14px;
}

.rd-actions .is-danger {
  color: var(--danger);
}

/* ---------- 大厅设置 ---------- */
.rd-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.rd-inline {
  display: flex;
  align-items: center;
  gap: 8px;
}

.rd-inline :deep(.input) {
  flex: 1;
  min-width: 0;
}

.rd-switch {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 9px 12px;
  font-size: 12.5px;
  text-align: left;
  color: var(--text-soft);
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  cursor: pointer;
  transition: color 0.2s, border-color 0.2s, background 0.2s;
}

.rd-switch.is-on {
  color: var(--danger);
  border-color: color-mix(in srgb, var(--danger) 45%, transparent);
  background: color-mix(in srgb, var(--danger) 8%, transparent);
}

.rd-switch:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.rd-switch-dot {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--text-light);
}

.rd-switch.is-on .rd-switch-dot {
  background: var(--danger);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--danger) 18%, transparent);
}

.rd-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.rd-field-label {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--text-muted);
}

.rd-field-hint {
  font-size: 11px;
  color: var(--text-light);
}

.rd-avatar-field {
  display: flex;
  align-items: center;
  gap: 10px;
}

.rd-avatar-preview {
  width: 40px;
  height: 40px;
  flex-shrink: 0;
  border-radius: 50%;
  object-fit: cover;
  background: var(--bg-muted);
  border: 1px solid var(--border-soft);
}

.rd-form-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
}

.rd-clear {
  margin-top: 16px;
  padding: 12px;
  background: var(--bg-muted);
  border-radius: var(--radius);
}

.rd-clear-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.rd-clear-title {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 600;
  color: var(--text);
}

.rd-clear-stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 10px;
  margin-top: 10px;
}

.rd-clear-item {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.rd-clear-label {
  font-size: 11.5px;
  color: var(--text-light);
}

.rd-clear-value {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}

/* ---------- 成员 ---------- */
.rd-members {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
  max-height: 176px;
  overflow-y: auto;
}

.rd-member {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  padding: 6px 8px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
}

.rd-member-avatar {
  width: 24px;
  height: 24px;
  flex-shrink: 0;
  border-radius: 50%;
  object-fit: cover;
  background: var(--bg-muted);
}

.rd-member-name {
  flex: 1;
  min-width: 0;
  font-size: 12.5px;
  color: var(--text);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.rd-member-uid {
  font-size: 10.5px;
  color: var(--text-light);
}

.rd-member-role {
  flex-shrink: 0;
  font-size: 10.5px;
  color: var(--text-light);
}

.rd-member-role.is-owner {
  color: var(--primary);
}

/* ---------- 消息 ---------- */
.rd-msg-tools {
  display: flex;
  align-items: center;
  gap: 8px;
}

.rd-search {
  width: 200px;
  height: var(--control-h-sm, 32px);
  font-size: 12.5px;
}

.rd-msgs {
  margin: 0;
  padding: 0;
  list-style: none;
}

.rd-msg {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 11px 8px;
  border-bottom: 1px dashed var(--border-soft);
}

.rd-msg:last-child {
  border-bottom: none;
}

.rd-msg:hover {
  background: var(--bg-muted);
}

.rd-msg-main {
  flex: 1;
  min-width: 0;
}

.rd-msg-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 6px;
}

.rd-msg-avatar {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  object-fit: cover;
  background: var(--bg-muted);
}

.rd-msg-name {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
}

.rd-msg-time {
  margin-left: auto;
  font-size: 11px;
  color: var(--text-light);
}

.rd-quote {
  max-width: 240px;
  padding: 1px 6px;
  font-size: 11px;
  color: var(--text-soft);
  background: var(--bg-muted);
  border-left: 2px solid var(--primary);
  border-radius: 3px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.rd-msg-content {
  font-size: 12.5px;
  line-height: 1.7;
  color: var(--text-soft);
  word-break: break-word;
}

.rd-msg-text {
  white-space: pre-wrap;
}

.rd-revoked {
  font-size: 12px;
  color: var(--text-light);
}

.rd-msg.is-revoked .rd-msg-text {
  color: var(--text-light);
  text-decoration: line-through;
}

.rd-msg-image {
  max-width: 160px;
  max-height: 160px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
}

.rd-msg-actions {
  flex-shrink: 0;
}

.rd-msg-actions .is-danger:hover:not(:disabled) {
  color: var(--danger);
  border-color: var(--danger);
}

.rd-more {
  display: flex;
  justify-content: center;
  padding-top: 12px;
}

.is-spin {
  animation: rd-spin 0.9s linear infinite;
}

@keyframes rd-spin {
  to {
    transform: rotate(360deg);
  }
}

/* ---------- 过渡 ---------- */
.rd-fade-enter-active,
.rd-fade-leave-active {
  transition: opacity 0.18s ease;
}

.rd-fade-enter-active .rd-box,
.rd-fade-leave-active .rd-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.rd-fade-enter-from,
.rd-fade-leave-to {
  opacity: 0;
}

.rd-fade-enter-from .rd-box,
.rd-fade-leave-to .rd-box {
  opacity: 0;
  transform: translateY(-10px) scale(0.985);
}

@media (max-width: 720px) {
  .rd-box {
    max-height: 92vh;
  }

  .rd-search {
    width: 100%;
  }

  .rd-msg-tools {
    width: 100%;
  }
}
</style>
