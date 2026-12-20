<template>
  <div v-if="show" ref="panelRef" class="emoji-picker-panel" :class="{ 'is-inline': inline, 'drop-up': dropUp }">
    <!-- 分类导航：单行横向滑动，切换后当前分类自动居中 -->
    <div ref="catsRef" class="emoji-cats">
      <button
        v-for="cat in allCategories"
        :key="cat.key"
        type="button"
        :class="['emoji-cat', { 'is-active': activeCategory === cat.key }]"
        @click="activeCategory = cat.key"
      >{{ cat.label }}</button>
    </div>

    <!-- 表情网格：等宽网格对齐（颜文字列宽统一，图片表情一行排满） -->
    <div ref="gridRef" class="emoji-grid" :class="{ 'is-text-grid': currentCategoryType === 'local' }">
      <p v-if="!currentEmojis.length" class="emoji-tip">{{ loading ? '正在加载表情…' : '该分类暂无表情' }}</p>
      <!-- 本地颜文字 -->
      <template v-if="currentCategoryType === 'local'">
        <button
          v-for="(emoji, idx) in currentEmojis"
          :key="idx"
          type="button"
          class="emoji-item text-emoji"
          :title="emoji.text || emoji"
          @click="selectEmoji(emoji.text || emoji)"
        >{{ emoji.text || emoji }}</button>
      </template>
      <!-- API 表情图片 -->
      <template v-else>
        <button
          v-for="(emoji, idx) in currentEmojis"
          :key="idx"
          type="button"
          class="emoji-item img-emoji"
          :title="emoji.name"
          @click="selectApiEmoji(emoji)"
        >
          <span v-if="broken.has(emoji.url)" class="emoji-broken">{{ (emoji.name || '?').slice(0, 1) }}</span>
          <img
            v-else
            :src="getFullUrl(emoji.url)"
            :alt="emoji.name"
            loading="lazy"
            @error="onImgError(emoji.url)"
          />
        </button>
      </template>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { fetchEmojiCategories, getFullUrl } from '@/utils/emoji'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  // 内联模式：表情面板以文档流方式展开（撑大父容器），用于弹窗等需要自适应高度的场景
  inline: { type: Boolean, default: false }
})

const emit = defineEmits(['update:modelValue', 'select'])

const show = ref(props.modelValue)
const apiCategories = ref([])
const panelRef = ref(null)
const catsRef = ref(null)
const gridRef = ref(null)
// API 表情加载中：网格里显示占位文案，避免「一片空白」
const loading = ref(true)
// 加载失败的表情图：降级成名称首字占位，不再留破图
const broken = ref(new Set())
// 下方空间不足时向上展开（移动端编辑器常位于屏幕下半部，向下展开会超出视口）
const dropUp = ref(false)

// 展开后检测面板是否超出视口底部，超出则改为向上展开
async function checkDropDirection() {
  if (props.inline) return
  await nextTick()
  const el = panelRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  dropUp.value = rect.bottom > window.innerHeight - 8 && rect.top > rect.height
}

// 颜文字兜底：正常由后端 /api/attachment/emoji 下发，这里只留极小一份应对接口失败。
// 新增/修改颜文字请改后端 app/facade/emoji-text.go，不要在这里扩充。
const FALLBACK_KAOMOJI = ['(＾▽＾)', '(≧∇≦)', '(◕‿◕)', '(╯°□°）╯', '(╥_╥)', '(￣ε￣)', '(・∀・)', '(´・ω・`)', '(⊙_⊙)', '(¬‿¬)']
const LOCAL_EMOJIS = {
  '颜文字': { type: 'text', items: FALLBACK_KAOMOJI }
}

const allCategories = computed(() => {
  // 后端已下发颜文字分类时不再显示本地 fallback，避免出现两个「颜文字」
  const hasApiKaomoji = apiCategories.value.some((c) => c.name === '颜文字')
  const local = hasApiKaomoji ? [] : Object.keys(LOCAL_EMOJIS).map((key) => ({
    key: `local_${key}`,
    label: key,
    type: 'local'
  }))
  const api = apiCategories.value.map((cat) => ({
    key: `api_${cat.name}`,
    label: cat.name,
    // 后端 text 类（颜文字）按纯文本渲染
    type: cat.type === 'text' ? 'local' : 'api'
  }))
  return [...local, ...api]
})

const activeCategory = ref('')

const currentCategoryType = computed(() => {
  const cat = allCategories.value.find((c) => c.key === activeCategory.value)
  return cat?.type || 'local'
})

const currentEmojis = computed(() => {
  if (!activeCategory.value) return []
  // 按 key 前缀判断来源，而不是按渲染类型：后端下发的颜文字 type=text 但 key 是 api_*，
  // 只看 type 会误进去本地 fallback 分支，导致颜文字 tab 显示「该分类暂无表情」
  if (activeCategory.value.startsWith('local_')) {
    const localKey = activeCategory.value.slice('local_'.length)
    return LOCAL_EMOJIS[localKey]?.items || []
  }
  const apiName = activeCategory.value.replace('api_', '')
  const cat = apiCategories.value.find((c) => c.name === apiName)
  return cat?.items || []
})

function selectEmoji(emoji) {
  emit('select', emoji)
  close()
}

function selectApiEmoji(emoji) {
  const fullUrl = getFullUrl(emoji.url)
  // 存储格式: [emoji:URL]
  emit('select', `[emoji:${fullUrl}]`)
  close()
}

// 表情图加载失败：记录下来换成首字占位（破图比占位更刺眼）
function onImgError(url) {
  if (!url) return
  const next = new Set(broken.value)
  next.add(url)
  broken.value = next
}

function close() {
  show.value = false
  emit('update:modelValue', false)
}

async function loadApiEmojis() {
  loading.value = true
  try {
    apiCategories.value = await fetchEmojiCategories()
  } catch {
    apiCategories.value = []
  } finally {
    loading.value = false
  }
}

// 切换分类：网格滚回顶部，并把当前分类滑进分类栏视野（分类多时会横向溢出）
watch(allCategories, (cats) => {
  if (activeCategory.value && !cats.some((c) => c.key === activeCategory.value)) {
    activeCategory.value = cats[0]?.key || ''
  }
})

watch(activeCategory, async () => {
  await nextTick()
  if (gridRef.value) gridRef.value.scrollTop = 0
  const nav = catsRef.value
  const active = nav?.querySelector?.('.emoji-cat.is-active')
  if (nav && active) {
    const target = active.offsetLeft - (nav.clientWidth - active.offsetWidth) / 2
    nav.scrollTo({ left: Math.max(0, target), behavior: 'smooth' })
  }
})

function handleClickOutside(event) {
  const picker = event.target.closest('.emoji-picker-panel')
  const emojiButton = event.target.closest('[title="插入表情"]')
  if (!picker && !emojiButton) {
    close()
  }
}

watch(
  () => props.modelValue,
  (val) => {
    show.value = val
    if (val) checkDropDirection()
  }
)

onMounted(() => {
  // 接口加载后默认选中第一个分类（后端颜文字在最前）；失败时退回本地兜底
  const firstKey = Object.keys(LOCAL_EMOJIS)[0]
  if (firstKey) activeCategory.value = `local_${firstKey}`
  loadApiEmojis().then(() => {
    if (!activeCategory.value && allCategories.value.length) {
      activeCategory.value = allCategories.value[0].key
    }
  })
  document.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>

<style scoped>
.emoji-picker-panel {
  position: absolute;
  top: 100%;
  left: 0;
  z-index: 100;
  /* 固定宽度 + 上限：面板不再被工具栏（文章编辑器很宽）拉成整行，
     也不在窄容器里溢出屏幕 */
  width: min(360px, calc(100vw - 24px));
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-md);
  max-height: 300px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  animation: emojiFadeIn 0.2s ease-out;
  margin-top: 4px;
}
@keyframes emojiFadeIn {
  from { opacity: 0; transform: translateY(-5px); }
  to { opacity: 1; transform: translateY(0); }
}
/* 下方空间不足时向上展开 */
.emoji-picker-panel.drop-up {
  top: auto;
  bottom: 100%;
  margin-top: 0;
  margin-bottom: 4px;
}
/* 内联模式：占据文档流，撑大父容器（用于弹窗自适应高度） */
.emoji-picker-panel.is-inline {
  position: static;
  width: 100%;
  margin-top: 8px;
  box-shadow: none;
  border-color: var(--border-soft);
  /* 解除高度限制：面板与网格都不自己滚动，高度完全交给外层容器（弹窗 / 页面）撑开，
     这样表情能一次看全，而不是在面板内部出现滚动条 */
  max-height: none;
  overflow: visible;
}
.emoji-picker-panel.is-inline .emoji-grid {
  max-height: none;
  overflow-y: visible;
}
.emoji-cats {
  display: flex;
  /* 分类栏恒定单行横向滑动：换行会吃掉网格高度，分类多了（API 表情包）尤其明显 */
  flex-wrap: nowrap;
  align-items: center;
  gap: 4px;
  padding: 8px;
  border-bottom: 1px solid var(--border-soft);
  flex-shrink: 0;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
  -webkit-overflow-scrolling: touch;
}
.emoji-cats::-webkit-scrollbar { display: none; }
.emoji-cat {
  flex-shrink: 0;
  padding: 5px 12px;
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
  border: 1px solid transparent;
  color: var(--text-soft);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: all 0.2s;
}
.emoji-cat.is-active {
  background: var(--primary);
  color: var(--primary-contrast, #fff);
}
.emoji-grid {
  /* 等宽网格：列宽固定、行列对齐，不再因颜文字长短不一而参差 */
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(40px, 1fr));
  gap: 6px;
  padding: 10px;
  overflow-y: auto;
  max-height: 230px;
  align-content: start;
}
/* 颜文字更长：列加宽并允许截断（完整内容在 title 悬停可见） */
.emoji-grid.is-text-grid {
  grid-template-columns: repeat(auto-fill, minmax(88px, 1fr));
}
.emoji-tip {
  grid-column: 1 / -1;
  margin: 0;
  padding: 28px 8px;
  text-align: center;
  font-size: 12px;
  color: var(--text-light);
}
.emoji-item {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 0;
  min-height: 36px;
  padding: 4px 6px;
  border: none;
  background: var(--bg-muted);
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: all 0.15s;
  line-height: 1.2;
  overflow: hidden;
}
.emoji-item:hover {
  background: var(--accent-soft);
  transform: scale(1.08);
}
.emoji-item:active {
  transform: scale(0.95);
}
.text-emoji {
  font-size: 13px;
  color: var(--text);
  white-space: nowrap;
  text-overflow: ellipsis;
}
.img-emoji {
  padding: 2px;
}
.img-emoji img {
  width: 28px;
  height: 28px;
  object-fit: contain;
  pointer-events: none;
}
/* 图片加载失败：名称首字占位，避免破图 */
.emoji-broken {
  width: 28px;
  height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
  color: var(--text-light);
  font-size: 12px;
  line-height: 1;
}

@media (max-width: 768px) {
  /* 面板宽度严格跟随编辑器容器，绝不超出容器/屏幕 */
  .emoji-picker-panel {
    left: 0;
    right: 0;
    width: 100%;
    max-width: 100%;
    max-height: min(320px, 60vh);
  }
  .emoji-cats {
    padding: 6px 8px;
  }
  .emoji-cat {
    padding: 4px 10px;
  }
  .emoji-grid {
    flex: 1;
    max-height: none; /* 高度由面板整体约束 */
    gap: 4px;
    padding: 8px;
  }
  .emoji-item {
    min-height: 34px;
    padding: 4px 6px;
    font-size: 13px;
  }
  .img-emoji img { width: 26px; height: 26px; }
}

@media (max-width: 480px) {
  /* 不再使用 calc(100vw - 24px)：面板相对编辑器容器定位，
     按视口宽度计算会在容器偏右时溢出屏幕 */
  .emoji-grid { gap: 3px; padding: 6px; }
  .emoji-item { min-height: 32px; padding: 4px 4px; font-size: 12px; }
}
</style>
