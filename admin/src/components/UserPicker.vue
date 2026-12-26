<template>
  <div class="user-picker">
    <!-- 已选成员 -->
    <div v-if="selected.length" class="up-selected">
      <span v-for="user in selected" :key="user.id" class="up-chip">
        <img v-if="user.avatar" :src="user.avatar" alt="" loading="lazy" />
        <i v-else class="bi bi-person-circle" aria-hidden="true" />
        <span class="up-chip-name">{{ labelOf(user) }}</span>
        <button
          type="button"
          class="up-chip-remove"
          :title="`移除 ${labelOf(user)}`"
          :aria-label="`移除 ${labelOf(user)}`"
          @click="remove(user.id)"
        >
          <i class="bi bi-x" aria-hidden="true" />
        </button>
      </span>
    </div>
    <p v-else class="up-empty">还没有成员，搜索昵称或直接输入用户 ID 添加</p>

    <!-- 搜索 -->
    <div class="up-search">
      <FormInput v-model="keyword" type="text" placeholder="搜索昵称，或直接输入用户 ID" />
    </div>

    <div v-if="loading" class="up-state">
      <span class="spinner" aria-hidden="true" /> 搜索中…
    </div>

    <ul v-else-if="results.length" class="up-list">
      <li v-for="user in results" :key="user.id">
        <button type="button" class="up-item" :class="{ 'is-picked': isPicked(user.id) }" @click="toggle(user)">
          <img v-if="user.avatar" :src="user.avatar" alt="" loading="lazy" />
          <i v-else class="bi bi-person-circle" aria-hidden="true" />
          <span class="up-item-name">{{ labelOf(user) }}</span>
          <span v-if="user.user_no" class="up-item-no">{{ user.user_no }}</span>
          <i class="bi" :class="isPicked(user.id) ? 'bi-check-circle-fill' : 'bi-plus-circle'" aria-hidden="true" />
        </button>
      </li>
    </ul>

    <p v-else-if="searched" class="up-state">没有找到用户</p>

    <!-- 纯数字：不查昵称也能直接按 ID 添加 -->
    <button v-if="directId" type="button" class="up-direct" @click="addDirect">
      <i class="bi bi-plus-lg" aria-hidden="true" />
      添加用户 ID = {{ directId }}
    </button>
  </div>
</template>

<script setup>
/**
 * 用户选择器（后台用）
 *
 * 以前「添加成员」要手输一串用户 ID，管理员得先去用户列表查到 ID 再回来粘贴。
 * 这里改成搜索选择：按昵称搜（后端 like 只支持单字段），纯数字则额外给一个
 * 「按 ID 直接添加」的入口，既不用记 ID，也不至于只能靠昵称。
 *
 * v-model 绑定的是 uid 数组（number[]），与后端的 uids 管道串互转由调用方负责。
 */
import { computed, ref, watch } from 'vue'
import FormInput from '@/components/form/FormInput.vue'
import { getUsersBatch, listUsers } from '@/api/users'

const props = defineProps({
  modelValue: { type: Array, default: () => [] }
})

const emit = defineEmits(['update:modelValue'])

const keyword = ref('')
const results = ref([])
const loading = ref(false)
const searched = ref(false)
// 已知用户资料：搜索结果与批量回填都会写进来，避免已选项只剩一个「用户 12」
const known = ref(new Map())

const ids = computed(() => (props.modelValue || []).map(Number).filter((id) => id > 0))
const selected = computed(() => ids.value.map((id) => known.value.get(id) || { id }))

// 输入的是纯数字时，额外提供「按 ID 添加」——管理员手里往往只有一串 ID
const directId = computed(() => {
  const value = keyword.value.trim()
  if (!/^\d+$/.test(value)) return 0

  const id = Number(value)
  return id > 0 && !ids.value.includes(id) ? id : 0
})

function labelOf(user) {
  return user?.nickname || user?.account || `用户 ${user?.id ?? ''}`
}

function isPicked(id) {
  return ids.value.includes(Number(id))
}

function remember(user) {
  if (!user?.id) return
  const map = new Map(known.value)
  map.set(Number(user.id), user)
  known.value = map
}

function toggle(user) {
  const id = Number(user?.id)
  if (!id) return

  remember(user)
  const next = isPicked(id) ? ids.value.filter((item) => item !== id) : [...ids.value, id]
  emit('update:modelValue', next)
}

function remove(id) {
  emit('update:modelValue', ids.value.filter((item) => item !== Number(id)))
}

function addDirect() {
  const id = directId.value
  if (!id) return

  emit('update:modelValue', [...ids.value, id])
  keyword.value = ''
}

let timer = 0
watch(keyword, (value) => {
  window.clearTimeout(timer)
  results.value = []
  searched.value = false

  const word = value.trim()
  if (!word) return

  timer = window.setTimeout(() => runSearch(word), 300)
})

async function runSearch(word) {
  // like 是「字段名|值」格式，值里再出现 | 会被后端当成多字段，先剔掉
  const safe = word.replace(/[|,]/g, ' ').trim()

  loading.value = true
  try {
    const res = await listUsers({
      page: 1,
      limit: 8,
      field: 'id,nickname,avatar,account,user_no',
      like: `nickname|${safe}`
    })

    const list = res?.data?.data || res?.data || []
    const items = Array.isArray(list) ? list : []
    items.forEach(remember)

    results.value = items
    searched.value = true
  } catch {
    results.value = []
  } finally {
    loading.value = false
  }
}

/** 回填已有成员资料：uids 传进来时只有数字，批量取一次昵称头像 */
async function hydrate(list) {
  const missing = list.map(Number).filter((id) => id > 0 && !known.value.has(id))
  if (!missing.length) return

  try {
    const res = await getUsersBatch(missing, 'id,nickname,avatar,account,user_no')
    const users = res?.data?.data || res?.data || []
    if (Array.isArray(users)) users.forEach(remember)
  } catch {
    /* 取不到就显示「用户 ID」，不影响保存 */
  }
}

watch(ids, (value) => hydrate(value), { immediate: true })
</script>

<style scoped>
.user-picker {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.up-selected {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.up-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  padding: 2px 4px 2px 2px;
  font-size: 12px;
  color: var(--text-soft);
  background: var(--bg-muted);
  border: 1px solid var(--border-soft);
  border-radius: 999px;
}

.up-chip img,
.up-chip > .bi {
  width: 20px;
  height: 20px;
  flex-shrink: 0;
  border-radius: 50%;
  object-fit: cover;
  color: var(--text-light);
}

.up-chip > .bi {
  display: grid;
  place-items: center;
  font-size: 14px;
}

.up-chip-name {
  max-width: 140px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.up-chip-remove {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  padding: 0;
  font-size: 12px;
  color: var(--text-light);
  background: transparent;
  border: 0;
  border-radius: 50%;
  cursor: pointer;
}

.up-chip-remove:hover {
  color: var(--danger);
  background: var(--bg-card);
}

.up-empty {
  margin: 0;
  font-size: 12px;
  color: var(--text-light);
}

.up-list {
  margin: 0;
  padding: 0;
  max-height: 240px;
  overflow-y: auto;
  list-style: none;
}

.up-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 6px 8px;
  font-family: inherit;
  font-size: 12.5px;
  color: var(--text-soft);
  text-align: left;
  background: transparent;
  border: 0;
  border-radius: var(--radius-xs);
  cursor: pointer;
}

.up-item:hover {
  background: var(--bg-muted);
}

.up-item.is-picked {
  color: var(--primary);
}

.up-item img,
.up-item > .bi {
  width: 24px;
  height: 24px;
  flex-shrink: 0;
  border-radius: 50%;
  object-fit: cover;
  color: var(--text-light);
}

.up-item > .bi {
  display: grid;
  place-items: center;
  font-size: 16px;
}

.up-item-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.up-item-no {
  font-size: 11px;
  color: var(--text-light);
  font-variant-numeric: tabular-nums;
}

.up-state {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
  font-size: 12px;
  color: var(--text-light);
}

.up-direct {
  display: inline-flex;
  align-self: flex-start;
  align-items: center;
  gap: 4px;
  padding: 5px 10px;
  font-family: inherit;
  font-size: 12px;
  color: var(--primary);
  background: var(--accent-wash);
  border: 1px dashed var(--primary-soft);
  border-radius: var(--radius-xs);
  cursor: pointer;
}
</style>
