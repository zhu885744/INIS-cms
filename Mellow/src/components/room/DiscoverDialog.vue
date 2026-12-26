<template>
  <Teleport to="body">
    <Transition name="dg-fade">
      <div v-if="visible" class="dg-mask" @click.self="close">
        <div class="dg-box" role="dialog" aria-modal="true" aria-label="发现群聊">
          <header class="dg-head">
            <div class="dg-head-main">
              <h3 class="dg-title">发现群聊</h3>
              <p class="dg-desc">
                输入 6 位群号或群名搜索，或点「随机看看」换一批；仅「自由加入」与「需要审批」的群会出现在这里
              </p>
            </div>
            <button class="dg-close" type="button" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <div class="dg-search">
            <label class="dg-input">
              <i class="bi bi-search" aria-hidden="true" />
              <FormInput
                ref="searchInput"
                v-model="keyword"
                variant="bare"
                type="search"
                placeholder="群号 / 群名"
                aria-label="搜索群号或群名"
                @keyup.enter="load()" />
            </label>
            <button class="btn btn-primary btn-sm" type="button" :disabled="loading" @click="load()">搜索</button>
            <button class="btn btn-ghost btn-sm" type="button" :disabled="loading" @click="shuffle">
              <i class="bi bi-shuffle" aria-hidden="true" /> 随机看看
            </button>
            <button v-if="keyword" class="btn btn-ghost btn-sm" type="button" :disabled="loading" @click="reset">
              清空
            </button>
          </div>

          <div class="dg-body">
            <div v-if="loading" class="dg-state">
              <span class="spinner" /> 加载中...
            </div>

            <div v-else-if="!list.length" class="dg-state is-empty">
              <i :class="keyword ? 'bi bi-search' : 'bi bi-people'" aria-hidden="true" />
              <span>{{ keyword ? '没有找到匹配的群聊，换个群号或群名试试' : '暂时没有可加入的群聊' }}</span>
            </div>

            <ul v-else class="dg-list">
              <li v-for="item in list" :key="item.id" class="dg-item">
                <span class="dg-avatar">
                  <img v-if="item.avatar" :src="fullUrl(item.avatar)" alt="" loading="lazy" />
                  <i v-else class="bi bi-people-fill" aria-hidden="true" />
                </span>

                <div class="dg-main">
                  <div class="dg-name-row">
                    <strong class="dg-name">{{ item.name }}</strong>
                    <span class="dg-tag">{{ joinTypeName(item.join_type) }}</span>
                    <span v-if="item.joined" class="dg-tag is-joined">已加入</span>
                  </div>

                  <p class="dg-meta">
                    <span>群号 {{ item.room_no || '—' }}</span>
                    <span>{{ item.member_count || 0 }}{{ item.max_members ? ` / ${item.max_members}` : '' }} 人</span>
                  </p>

                  <p v-if="item.description" class="dg-item-desc">{{ item.description }}</p>
                </div>

                <div class="dg-actions">
                  <RouterLink
                    v-if="item.joined"
                    :to="`/chat/room/${item.id}`"
                    class="btn btn-ghost btn-sm"
                    @click="close">
                    进入
                  </RouterLink>
                  <span v-else-if="pendingIds.includes(item.id)" class="dg-pending">等待审批</span>
                  <button
                    v-else
                    type="button"
                    class="btn btn-primary btn-sm"
                    :disabled="busy === item.id"
                    @click="startJoin(item)">
                    {{ joinButtonText(item) }}
                  </button>
                </div>

                <!-- 需要验证消息 / 回答问题：就地在条目下方展开，不再套一层弹窗 -->
                <div v-if="activeId === item.id" class="dg-join-form">
                  <FormInput
                    v-if="Number(item.join_type) === 3"
                    v-model="joinMessage"
                    maxlength="120"
                    placeholder="验证消息（必填，至少 2 个字）" />

                  <template v-else>
                    <p class="dg-question">{{ item.join_question || '群主还没有设置入群问题' }}</p>
                    <FormInput v-model="joinAnswer" maxlength="100" placeholder="在此填写你的回答" />
                  </template>

                  <div class="dg-join-actions">
                    <button class="btn btn-ghost btn-sm" type="button" @click="cancelJoin">取消</button>
                    <button
                      class="btn btn-primary btn-sm"
                      type="button"
                      :disabled="busy === item.id"
                      @click="submitJoin(item)">
                      {{ busy === item.id ? '处理中…' : Number(item.join_type) === 5 ? '提交答案' : '提交申请' }}
                    </button>
                  </div>
                </div>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import FormInput from '@/components/form/FormInput.vue'
/**
 * 发现群聊（消息页搜索框旁的罗盘按钮打开）
 *
 * 原先是 /chat/discover 独立页，占满右栏且信息密度低；改成弹窗后
 * 不打断当前会话，搜完直接加入并进入群聊。
 *
 * 后端：GET room/list?scope=discover&keyword=…
 *   - 群号精确匹配 + 群名模糊匹配（见 model.RoomList）；
 *   - 排除公共大厅与「仅邀请」的群；
 *   - 带关键词时不排除已加入的群，用 joined 标记显示「已加入」。
 */
import { nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { joinRoom, listRooms } from '@/api/room'
import { getFullUrl } from '@/utils/emoji'
import { toast } from '@/utils/toast'

const props = defineProps({
  visible: { type: Boolean, default: false }
})

const emit = defineEmits(['update:visible'])

const router = useRouter()

const keyword = ref('')
const list = ref([])
const loading = ref(false)
const busy = ref(0)
const searchInput = ref(null)
// 需要额外信息才能入群的条目：展开的群 id + 输入内容
const activeId = ref(0)
const joinMessage = ref('')
const joinAnswer = ref('')
// 本次打开后已提交申请、还在等审批的群
const pendingIds = ref([])

function fullUrl(url) {
  return getFullUrl(url || '')
}

function joinTypeName(value) {
  return ['自由加入', '需要审批', '仅邀请'][Number(value)] || '自由加入'
}

function close() {
  emit('update:visible', false)
}

/**
 * 拉取可加入的群
 *
 * scope=discover 按活跃度排序（关键词为空时就是「全部可加入的群」），
 * scope=random 范围一致但顺序由数据库打乱，用于「随机看看」。
 */
async function load(scope = 'discover') {
  loading.value = true
  try {
    const res = await listRooms({
      scope,
      keyword: scope === 'random' ? '' : keyword.value.trim(),
      page: 1,
      size: 50
    })
    if (res?.code !== 200) {
      list.value = []
      return
    }
    list.value = res.data?.data || []
  } catch {
    list.value = []
  } finally {
    loading.value = false
  }
}

/** 随机看看：清空关键词，随机取一批还没加入的群 */
function shuffle() {
  keyword.value = ''
  load('random')
}

function reset() {
  keyword.value = ''
  load()
}

/** 点「加入」：需要额外信息的方式先展开输入区，其余的直接提交 */
function startJoin(item) {
  const type = Number(item.join_type)
  if (type === 3 || type === 4 || type === 5) {
    activeId.value = item.id
    joinMessage.value = ''
    joinAnswer.value = ''
    return
  }
  submitJoin(item)
}

function cancelJoin() {
  activeId.value = 0
}

/** 按钮文案按入群方式区分，避免所有群都写「加入」 */
function joinButtonText(item) {
  if (busy.value === item.id) return '处理中…'

  switch (Number(item.join_type)) {
    case 5:
      return '答题加入'
    case 4:
    case 3:
    case 1:
      return '申请加入'
    default:
      return '加入'
  }
}

async function submitJoin(item) {
  if (busy.value) return

  const type = Number(item.join_type)
  if (type === 3 && joinMessage.value.trim().length < 2) {
    toast.warning('请填写验证消息（至少 2 个字）')
    return
  }
  if ((type === 4 || type === 5) && !joinAnswer.value.trim()) {
    toast.warning('请先回答问题')
    return
  }

  busy.value = item.id
  try {
    const res = await joinRoom(item.id, joinMessage.value.trim(), joinAnswer.value.trim())
    if (res?.code !== 200) return

    if (res.data?.pending) {
      pendingIds.value = [...pendingIds.value, item.id]
      activeId.value = 0
      toast.success('已提交申请，等待群主或管理员审批')
      return
    }

    toast.success('已加入群聊')
    close()
    router.push(`/chat/room/${item.id}`)
  } catch {
    /* 错误已由 request.js 提示（回答不正确 / 人数已满 / 仅邀请 等） */
  } finally {
    busy.value = 0
  }
}

watch(
  () => props.visible,
  async (value) => {
    if (!value) return

    keyword.value = ''
    pendingIds.value = []
    await load()
    await nextTick()
    // 打开即聚焦搜索框：多数人进来就是为了搜群号
    searchInput.value?.$el?.focus?.()
  }
)
</script>

<style scoped>
.dg-mask {
  position: fixed;
  inset: 0;
  z-index: 3000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.dg-box {
  display: flex;
  flex-direction: column;
  width: min(560px, 100%);
  max-height: min(84vh, 720px);
  overflow: hidden;
  background: var(--bg-card);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow, 0 18px 48px rgba(0, 0, 0, 0.2));
}

.dg-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px 12px;
  border-bottom: 1px solid var(--border-soft);
}

.dg-head-main {
  min-width: 0;
}

.dg-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
}

.dg-desc {
  margin: 5px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-light);
}

.dg-close {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  font-size: 13px;
  color: var(--text-light);
  background: transparent;
  border: none;
  border-radius: var(--radius-xs);
  cursor: pointer;
}

.dg-close:hover {
  color: var(--text);
  background: var(--bg-muted);
}

.dg-search {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 18px;
}

.dg-input {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 6px;
  min-width: 0;
  height: var(--control-h-sm, 34px);
  padding: 0 12px;
  background: var(--bg-muted);
  border: 1px solid var(--border);
  border-radius: var(--radius);
}

.dg-input:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px var(--accent-ring);
}

.dg-input .bi {
  font-size: 13px;
  color: var(--text-light);
}

.dg-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 14px 14px;
  scrollbar-width: thin;
}

.dg-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 48px 0;
  font-size: 12px;
  color: var(--text-light);
}

.dg-state.is-empty {
  flex-direction: column;
  gap: 10px;
}

.dg-state.is-empty .bi {
  font-size: 26px;
  color: var(--text-light);
}

.dg-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.dg-item {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 10px;
  padding: 12px;
  background: var(--bg-muted);
  border: 1px solid transparent;
  border-radius: var(--radius);
  transition: border-color 0.2s, background 0.2s;
}

/* 验证消息 / 答题区：整行展开，跟条目分隔开 */
.dg-join-form {
  flex: 1 1 100%;
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 8px;
  padding-top: 10px;
  border-top: 1px dashed var(--border-soft);
}

.dg-question {
  margin: 0;
  padding: 7px 10px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text);
  background: var(--bg-card);
  border-radius: var(--radius-sm);
}

.dg-join-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.dg-item:hover {
  border-color: var(--border);
  background: var(--bg-card);
}

.dg-avatar {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  overflow: hidden;
  font-size: 16px;
  color: var(--text-light);
  background: var(--bg-card);
  border-radius: var(--radius);
}

.dg-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.dg-main {
  flex: 1;
  min-width: 0;
}

.dg-name-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.dg-name {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  max-width: 220px;
}

.dg-tag {
  padding: 0 6px;
  font-size: 10.5px;
  line-height: 17px;
  color: var(--text-light);
  background: var(--bg-card);
  border-radius: var(--radius-xs);
}

.dg-tag.is-joined {
  color: var(--success);
}

.dg-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin: 5px 0 0;
  font-size: 11.5px;
  color: var(--text-light);
  font-variant-numeric: tabular-nums;
}

.dg-item-desc {
  margin: 5px 0 0;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--text-soft);
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
}

.dg-actions {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  padding-top: 2px;
}

.dg-pending {
  font-size: 11.5px;
  color: var(--text-light);
}

.dg-fade-enter-active,
.dg-fade-leave-active {
  transition: opacity 0.18s ease;
}

.dg-fade-enter-active .dg-box,
.dg-fade-leave-active .dg-box {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.dg-fade-enter-from,
.dg-fade-leave-to {
  opacity: 0;
}

.dg-fade-enter-from .dg-box,
.dg-fade-leave-to .dg-box {
  opacity: 0;
  transform: translateY(-10px) scale(0.985);
}

@media (max-width: 640px) {
  .dg-box {
    max-height: 90vh;
  }

  .dg-name {
    max-width: 140px;
  }

  .dg-search {
    flex-wrap: wrap;
  }
}
</style>
