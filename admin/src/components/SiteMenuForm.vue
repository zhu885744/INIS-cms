<template>
  <div class="menu-form">
    <!-- ============ 工具条 ============ -->
    <section class="card card-pad toolbar">
      <div class="toolbar-main">
        <span class="toolbar-badge"><i class="bi bi-menu-button-wide" /></span>
        <div>
          <h3 class="toolbar-title">菜单设置</h3>
          <p class="toolbar-desc">
            管理站点上的导航菜单组与菜单项。可创建多个菜单组，把其中一个设置为主菜单；
            主菜单会同步写入 <code>custom_menus</code> 供前台主题读取，实际展示位置由主题决定。
          </p>
        </div>
      </div>
      <div class="toolbar-side">
        <span v-if="dirty" class="pill is-warn"><i class="bi bi-dot" /> 有未保存改动</span>
        <button class="btn btn-sm" :disabled="loading || saving" @click="openGroupDialog()">
          <i class="bi bi-plus-lg" /> 新建菜单组
        </button>
        <button class="btn btn-primary btn-sm" :disabled="loading || saving" @click="save">
          <i class="bi bi-check2" /> {{ saving ? '保存中…' : '保存菜单' }}
        </button>
      </div>
    </section>

    <div v-if="loading" class="card card-pad tip-line"><span class="spinner" /> 正在读取菜单配置…</div>

    <div v-else class="menu-workspace">
      <!-- ============ 左侧：菜单组 ============ -->
      <section class="card group-panel">
        <header class="panel-head">
          <span>菜单组 <em>{{ groups.length }}</em></span>
          <button type="button" class="mini-btn" title="新建菜单组" @click="openGroupDialog()">
            <i class="bi bi-plus-lg" />
          </button>
        </header>

        <p v-if="!groups.length" class="empty-hint">还没有菜单组，点右上角新建。</p>

        <div class="group-list">
          <div
            v-for="group in groups"
            :key="group.id"
            class="group-item"
            :class="{ 'is-active': group.id === activeGroupId }"
            @click="selectGroup(group.id)"
          >
            <i class="group-icon bi" :class="group.icon || 'bi bi-list'" />
            <div class="group-info">
              <div class="group-name">
                {{ group.name || '未命名菜单' }}
                <span v-if="group.primary" class="tag tag-primary">主菜单</span>
              </div>
              <div class="group-meta">{{ group.items.length }} 个菜单项</div>
            </div>
            <div class="row-actions">
              <button type="button" title="操作" @click.stop="toggleActions(`group:${group.id}`)">
                <i class="bi bi-three-dots" />
              </button>
              <div v-if="openActions === `group:${group.id}`" class="action-menu" @click.stop>
                <button type="button" @click="setPrimary(group)">
                  <i class="bi bi-check2-circle" /> 设置为主菜单
                </button>
                <button type="button" @click="cloneGroup(group)">
                  <i class="bi bi-files" /> 克隆
                </button>
                <button type="button" @click="openGroupDialog(group)">
                  <i class="bi bi-pencil" /> 编辑
                </button>
                <button type="button" class="is-danger" @click="confirmRemoveGroup(group)">
                  <i class="bi bi-trash3" /> 删除
                </button>
              </div>
            </div>
          </div>
        </div>

        <p class="panel-hint">
          主菜单会在网站导航栏中显示（具体需要以主题的实现为准）；其它菜单组可供主题按 key 取用。
        </p>
      </section>

      <!-- ============ 右侧：菜单项 ============ -->
      <section class="card item-panel">
        <template v-if="activeGroup">
          <header class="panel-head">
            <span>{{ activeGroup.name }} · 菜单项 <em>{{ activeGroup.items.length }}</em></span>
            <button type="button" class="btn btn-sm btn-primary" @click="openItemDialog()">
              <i class="bi bi-plus-lg" /> 新建
            </button>
          </header>

          <p v-if="!itemTree.length" class="empty-hint">
            还没有菜单项。点「新建」添加，或把其它菜单组的项拖进来。
          </p>

          <div class="item-list">
            <template v-for="node in itemTree" :key="node.item.id">
              <div
                class="item-row"
                :class="{
                  'is-over': dropHint.id === node.item.id,
                  'is-before': dropHint.id === node.item.id && dropHint.position === 'before',
                  'is-after': dropHint.id === node.item.id && dropHint.position === 'after',
                  'is-inside': dropHint.id === node.item.id && dropHint.position === 'inside'
                }"
                :style="{ paddingLeft: `${10 + node.depth * 20}px` }"
                @dragover.prevent="onItemDragOver(node.item, $event)"
                @dragleave="clearDropHint(node.item.id)"
                @drop.prevent="onItemDrop(node.item)"
              >
                <span
                  class="item-grip"
                  title="按住拖动调整层级和顺序"
                  draggable="true"
                  @dragstart="onItemDragStart(node.item, $event)"
                  @dragend="resetDrag"
                >
                  <i class="bi bi-grip-vertical" />
                </span>
                <i class="item-icon bi" :class="typeIcon(node.item.type)" />
                <div class="item-info">
                  <div class="item-name">
                    {{ node.item.name || '未命名菜单项' }}
                    <span v-if="node.item.badge" class="tag tag-badge" :class="`tone-${node.item.badge_tone || 'green'}`">{{ node.item.badge }}</span>
                    <span class="tag">{{ typeLabel(node.item.type) }}</span>
                  </div>
                  <div class="item-url">{{ node.item.url || '未设置链接' }}</div>
                </div>
                <span class="tag tag-quiet">{{ node.item.target === '_blank' ? '新窗口' : '当前窗口' }}</span>
                <div class="row-actions">
                  <button type="button" title="操作" @click.stop="toggleActions(`item:${node.item.id}`)">
                    <i class="bi bi-three-dots" />
                  </button>
                  <div v-if="openActions === `item:${node.item.id}`" class="action-menu" @click.stop>
                    <button type="button" @click="openItemDialog(node.item)">
                      <i class="bi bi-pencil" /> 编辑
                    </button>
                    <button type="button" @click="openItemDialog(null, node.item.id)">
                      <i class="bi bi-node-plus" /> 新增子菜单项
                    </button>
                    <button type="button" class="is-danger" @click="confirmRemoveItem(node.item)">
                      <i class="bi bi-trash3" /> 删除
                    </button>
                  </div>
                </div>
              </div>
            </template>
          </div>

          <div
            class="root-drop"
            :class="{ 'is-over': dropHint.id === '__root__' }"
            @dragover.prevent="onRootDragOver"
            @dragleave="clearDropHint('__root__')"
            @drop.prevent="onRootDrop"
          >
            <i class="bi bi-arrow-up-left" /> 拖到此处设为顶级菜单项
          </div>
        </template>

        <div v-else class="empty-panel">
          <i class="bi bi-menu-button-wide" />
          <p>选一个菜单组，或新建菜单组开始配置。</p>
        </div>
      </section>
    </div>

    <!-- ============ 菜单组编辑 ============ -->
    <AdminFormDialog
      v-model:visible="groupDialog.visible"
      :title="groupDialog.id ? '编辑菜单组' : '新建菜单组'"
      icon="bi bi-list"
      width="460px"
      :loading="saving"
      @confirm="saveGroupDialog"
    >
      <div class="form-grid">
        <div class="form-item">
          <label class="form-label">名称 *</label>
          <FormInput v-model="groupDialog.name" placeholder="如：顶部导航菜单 / 页脚菜单" />
        </div>
        <div class="form-item">
          <label class="form-label">标识 key（可选）</label>
          <FormInput v-model="groupDialog.key" placeholder="如：main / footer" />
          <p class="form-hint">仅字母、数字、中划线、下划线；设为 <code>main</code> 的菜单组会作为前台导航栏</p>
        </div>
        <div class="form-item">
          <label class="form-label">图标类名（可选）</label>
          <FormInput v-model="groupDialog.icon" placeholder="如：bi bi-list" />
          <p class="form-hint">供后台列表展示；主题是否使用取决于其实现。</p>
        </div>
      </div>
    </AdminFormDialog>

    <!-- ============ 菜单项编辑 ============ -->
    <AdminFormDialog
      v-model:visible="itemDialog.visible"
      :title="itemDialog.id ? '编辑菜单项' : '新建菜单项'"
      icon="bi bi-link-45deg"
      width="560px"
      :loading="saving"
      @confirm="saveItemDialog"
    >
      <div class="form-grid">
        <div class="form-item">
          <label class="form-label">上级菜单项</label>
          <FormSelect v-model="itemDialog.parent_id" :options="parentOptions" placeholder="顶级菜单项" />
          <p class="form-hint">拖动菜单项前的手柄也可以调整层级与顺序。</p>
        </div>
        <div class="form-item">
          <label class="form-label">类型</label>
          <FormSelect v-model="itemDialog.type" :options="TYPE_OPTIONS" @change="onTypeChange" />
        </div>
        <div v-if="itemDialog.type !== 'link'" class="form-item">
          <label class="form-label">选择{{ typeLabel(itemDialog.type) }} *</label>
          <FormSelect
            v-model="itemDialog.ref_id"
            :options="refOptions"
            :placeholder="`请选择${typeLabel(itemDialog.type)}`"
            :loading="optionLoading"
            @change="applyRef"
          />
        </div>
        <div class="form-item">
          <label class="form-label">名称 *</label>
          <FormInput
            v-model="itemDialog.name"
            :disabled="itemDialog.type !== 'link'"
            placeholder="请输入菜单名称"
          />
          <p v-if="itemDialog.type !== 'link'" class="form-hint">选择内容后自动生成，也可在保存前微调。</p>
        </div>
        <div class="form-item">
          <label class="form-label">链接地址 *</label>
          <FormInput
            v-model="itemDialog.url"
            :disabled="itemDialog.type !== 'link'"
            :placeholder="itemDialog.type === 'link' ? '如：/about 或 https://example.com' : '选择内容后自动生成'"
          />
        </div>
        <div class="form-item">
          <label class="form-label">打开方式</label>
          <FormSelect v-model="itemDialog.target" :options="TARGET_OPTIONS" />
        </div>
        <div class="form-item">
          <label class="form-label">图标类名（可选）</label>
          <FormInput v-model="itemDialog.icon" placeholder="如：bi bi-house" />
        </div>
        <div class="form-item">
          <label class="form-label">角标文字（可选）</label>
          <FormInput v-model="itemDialog.badge" placeholder="如：NEW / HOT，留空不显示" />
          <p class="form-hint">用于顶部下拉菜单项的彩色标签。</p>
        </div>
        <div class="form-item">
          <label class="form-label">角标配色</label>
          <FormSelect v-model="itemDialog.badge_tone" :options="BADGE_TONE_OPTIONS" />
        </div>
        <div class="form-item">
          <label class="form-label">项前分隔线</label>
          <FormCheckbox v-model="itemDialog.divider" variant="switch" />
          <p class="form-hint">开启后在该菜单项上方画一条分隔线，用于分组。</p>
        </div>
      </div>
    </AdminFormDialog>

    <ConfirmDialog
      v-model:visible="confirmState.visible"
      :title="confirmState.title"
      :message="confirmState.message"
      confirm-text="删除"
      danger
      :loading="saving"
      @confirm="runConfirm"
    />
  </div>
</template>

<script setup>
/**
 * 菜单设置（系统配置 → 菜单设置，/admin/system?tab=siteLayout）
 *
 * 数据存 config 表 Mellow_functions 的 JSON：
 * - menu_groups：[{ id, name, icon, primary, items: [...] }]
 *   items 为扁平数组，用 parent_id 表达层级，数组顺序即同级顺序；
 * - 主菜单组的项另外拍平写入 custom_menus（{name,icon,url,target}），
 *   兼容现有 Mellow 主题（见 Mellow/src/layouts/MainLayout.vue）。
 *
 * 内容类型（文章 / 页面 / 分类 / 标签）只保存 ref_id + 生成后的 name/url，
 * 不依赖对方接口的字段顺序；列表加载失败时仍可编辑已有的名称与链接。
 */
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import FormInput from '@/components/form/FormInput.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import FormCheckbox from '@/components/form/FormCheckbox.vue'
import AdminFormDialog from '@/components/AdminFormDialog.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import { getArticles, getArticleGroups } from '@/api/article'
import { listPages } from '@/api/pages'
import { listAllTags } from '@/api/tags'
import { useSiteStore } from '@/stores/site'
import { toast } from '@/utils/toast'

const CONFIG_KEY = 'Mellow_functions'

const TYPE_OPTIONS = [
  { value: 'link', label: '自定义链接' },
  { value: 'article', label: '文章' },
  { value: 'page', label: '自定义页面' },
  { value: 'category', label: '分类' },
  { value: 'tag', label: '标签' }
]
const TARGET_OPTIONS = [
  { value: '_self', label: '当前窗口' },
  { value: '_blank', label: '新窗口' }
]
// 下拉菜单项角标配色（与 Mellow 顶部下拉一致）
const BADGE_TONE_OPTIONS = [
  { value: 'green', label: '绿色（NEW）' },
  { value: 'red', label: '红色（HOT）' },
  { value: 'blue', label: '蓝色' },
  { value: 'orange', label: '橙色' },
  { value: 'dot', label: '小红点（无文字）' }
]

const siteStore = useSiteStore()

const groups = ref([])
const activeGroupId = ref('')
const loading = ref(true)
const saving = ref(false)
const dirty = ref(false)
const openActions = ref('')
const dropHint = reactive({ id: '', position: '' })
const drag = reactive({ id: '' })

const groupDialog = reactive({ visible: false, id: '', name: '', key: '', icon: '' })
const itemDialog = reactive({
  visible: false,
  id: '',
  parent_id: '',
  type: 'link',
  ref_id: '',
  name: '',
  url: '',
  target: '_self',
  icon: '',
  badge: '',
  badge_tone: 'green',
  divider: false,
  ref_label: '',
  ref_key: ''
})
const confirmState = reactive({ visible: false, title: '', message: '', action: null })

const refOptions = ref([])
const optionLoading = ref(false)
const optionCache = reactive({ article: null, page: null, category: null, tag: null })

const activeGroup = computed(() => groups.value.find((item) => item.id === activeGroupId.value) || null)

function typeLabel(type) {
  return TYPE_OPTIONS.find((item) => item.value === type)?.label || '自定义链接'
}

function typeIcon(type) {
  return {
    link: 'bi bi-link-45deg',
    article: 'bi bi-file-earmark-text',
    page: 'bi bi-window',
    category: 'bi bi-collection',
    tag: 'bi bi-tag'
  }[type] || 'bi bi-link-45deg'
}

function uid(prefix) {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`
}

function markDirty() {
  dirty.value = true
}

// ---------- 数据归一化 ----------
function normalizeItem(raw) {
  const type = TYPE_OPTIONS.some((item) => item.value === raw?.type) ? raw.type : 'link'
  return {
    id: String(raw?.id || uid('item')),
    parent_id: String(raw?.parent_id || ''),
    type,
    ref_id: raw?.ref_id ?? '',
    name: String(raw?.name || ''),
    url: String(raw?.url || ''),
    target: raw?.target === '_blank' ? '_blank' : '_self',
    icon: String(raw?.icon || ''),
    badge: String(raw?.badge || ''),
    badge_tone: BADGE_TONE_OPTIONS.some((item) => item.value === raw?.badge_tone) ? raw.badge_tone : 'green',
    divider: !!raw?.divider,
    ref_label: String(raw?.ref_label || ''),
    ref_key: String(raw?.ref_key || '')
  }
}

function itemsFromLegacy(config) {
  if (Array.isArray(config?.custom_menus)) {
    return config.custom_menus.map((item) =>
      normalizeItem({
        name: item.name,
        url: item.url,
        icon: item.icon,
        type: 'link',
        target: item.target === 'external' ? '_blank' : '_self'
      })
    )
  }
  // 更早的「名称||链接」格式
  if (Array.isArray(config?.custom_nav_links)) {
    return config.custom_nav_links
      .map((line) => String(line).split('||'))
      .filter((parts) => parts.length >= 2)
      .map((parts) =>
        normalizeItem({
          name: parts[0].trim(),
          url: parts[1].trim(),
          target: /^https?:\/\//i.test(parts[1]) ? '_blank' : '_self'
        })
      )
  }
  return []
}

function normalizeGroups(config) {
  if (Array.isArray(config?.menu_groups) && config.menu_groups.length) {
    const list = config.menu_groups
      .filter((group) => group && typeof group === 'object')
      .map((group) => ({
        id: String(group.id || uid('group')),
        key: String(group.key || ''),
        name: String(group.name || '未命名菜单'),
        icon: String(group.icon || ''),
        primary: !!group.primary,
        items: (Array.isArray(group.items) ? group.items : []).map(normalizeItem)
      }))
    if (!list.some((group) => group.primary) && list.length) list[0].primary = true
    return list
  }

  const legacy = itemsFromLegacy(config)
  if (legacy.length) {
    return [{ id: uid('group'), key: '', name: '主导航', icon: 'bi bi-list', primary: true, items: legacy }]
  }
  return [{ id: uid('group'), key: '', name: '主导航', icon: 'bi bi-list', primary: true, items: [] }]
}

// ---------- 树与顺序 ----------
function buildTree(items) {
  const children = new Map()
  for (const item of items) {
    const key = item.parent_id || ''
    if (!children.has(key)) children.set(key, [])
    children.get(key).push(item)
  }

  const result = []
  const walk = (parentId, depth, seen) => {
    for (const item of children.get(parentId) || []) {
      if (seen.has(item.id)) continue
      result.push({ item, depth })
      seen.add(item.id)
      walk(item.id, depth + 1, seen)
    }
  }
  walk('', 0, new Set())
  // 防御脏数据：parent_id 指向不存在 / 已删除项的节点也要显示出来
  for (const item of items) {
    if (!result.some((node) => node.item.id === item.id)) result.push({ item, depth: 0 })
  }
  return result
}

const itemTree = computed(() => (activeGroup.value ? buildTree(activeGroup.value.items) : []))

function flattenItems(items) {
  const children = new Map()
  for (const item of items) {
    const key = item.parent_id || ''
    if (!children.has(key)) children.set(key, [])
    children.get(key).push(item)
  }
  const result = []
  const seen = new Set()
  const walk = (parentId) => {
    for (const item of children.get(parentId) || []) {
      if (seen.has(item.id)) continue
      seen.add(item.id)
      result.push(item)
      walk(item.id)
    }
  }
  walk('')
  for (const item of items) if (!seen.has(item.id)) result.push(item)
  return result
}

function descendantIds(id, items) {
  const result = []
  const walk = (parentId) => {
    for (const item of items) {
      if ((item.parent_id || '') === parentId) {
        result.push(item.id)
        walk(item.id)
      }
    }
  }
  walk(id)
  return result
}

const parentOptions = computed(() => {
  if (!activeGroup.value || !itemDialog.id) return []
  const excluded = new Set([itemDialog.id, ...descendantIds(itemDialog.id, activeGroup.value.items)])
  return buildTree(activeGroup.value.items)
    .filter((node) => !excluded.has(node.item.id))
    .map((node) => ({
      value: node.item.id,
      label: `${'　'.repeat(node.depth)}${node.depth ? '└ ' : ''}${node.item.name || '未命名菜单项'}`
    }))
})

// ---------- 读取 / 保存 ----------
async function load() {
  loading.value = true
  try {
    const config = (await siteStore.load(true)) || {}
    groups.value = normalizeGroups(config)
    activeGroupId.value = groups.value[0]?.id || ''
    dirty.value = false
  } catch {
    toast.error('菜单配置读取失败')
  } finally {
    loading.value = false
  }
}

function themeMenus() {
  const primary = groups.value.find((group) => group.primary) || groups.value[0]
  if (!primary) return []
  return flattenItems(primary.items)
    .filter((item) => String(item.name || '').trim() && String(item.url || '').trim())
    .map((item) => ({
      id: item.id,
      name: item.name,
      icon: item.icon || typeIcon(item.type),
      url: item.url,
      // 主题只认 internal / external
      target: item.target === '_blank' ? 'external' : 'internal',
      badge: item.badge || '',
      badge_tone: item.badge_tone || 'green',
      divider: !!item.divider
    }))
}

async function save() {
  if (!groups.value.length) {
    toast.warning('至少创建一个菜单组')
    return
  }
  if (groups.value.some((group) => !String(group.name || '').trim())) {
    toast.warning('菜单组名称不能为空')
    return
  }
  saving.value = true
  try {
    // 菜单配置独立存 SITE_MENUS（跨主题），siteStore.save 以该 key 原始数据为基底合并
    await siteStore.save('SITE_MENUS', {
      menu_groups: groups.value.map((group) => ({
        id: group.id,
        key: String(group.key || ''),
        name: group.name,
        icon: group.icon,
        primary: !!group.primary,
        items: group.items.map((item) => ({ ...item }))
      })),
      custom_menus: themeMenus()
    })
    dirty.value = false
    toast.success('菜单已保存')
  } catch (err) {
    toast.error(err?.msg || '菜单保存失败')
  } finally {
    saving.value = false
  }
}

// ---------- 菜单组操作 ----------
function selectGroup(id) {
  activeGroupId.value = id
  openActions.value = ''
}

function openGroupDialog(group = null) {
  groupDialog.id = group?.id || ''
  groupDialog.name = group?.name || ''
  groupDialog.key = group?.key || ''
  groupDialog.icon = group?.icon || ''
  groupDialog.visible = true
  openActions.value = ''
}

function saveGroupDialog() {
  const name = String(groupDialog.name || '').trim()
  if (!name) {
    toast.warning('请输入菜单组名称')
    return
  }
  const key = String(groupDialog.key || '').trim()
  if (key && !/^[A-Za-z0-9_-]+$/.test(key)) {
    toast.warning('标识 key 只能包含字母、数字、中划线或下划线')
    return
  }
  if (key && groups.value.some((item) => item.id !== groupDialog.id && String(item.key || '').trim() === key)) {
    toast.warning('该标识 key 已被其它菜单组使用')
    return
  }
  if (groupDialog.id) {
    const group = groups.value.find((item) => item.id === groupDialog.id)
    if (group) {
      group.name = name
      group.key = key
      group.icon = String(groupDialog.icon || '').trim()
    }
  } else {
    const group = {
      id: uid('group'),
      key,
      name,
      icon: String(groupDialog.icon || '').trim(),
      primary: groups.value.length === 0,
      items: []
    }
    groups.value.push(group)
    activeGroupId.value = group.id
  }
  groupDialog.visible = false
  markDirty()
}

function setPrimary(group) {
  groups.value.forEach((item) => {
    item.primary = item.id === group.id
  })
  openActions.value = ''
  markDirty()
  toast.success(`已将「${group.name}」设置为主菜单`)
}

function cloneGroup(group) {
  const idMap = new Map(group.items.map((item) => [item.id, uid('item')]))
  const items = group.items.map((item) => ({
    ...item,
    id: idMap.get(item.id),
    parent_id: item.parent_id ? idMap.get(item.parent_id) || '' : ''
  }))
  const copy = {
    id: uid('group'),
    name: `${group.name} 副本`,
    icon: group.icon,
    primary: false,
    items
  }
  groups.value.splice(groups.value.indexOf(group) + 1, 0, copy)
  activeGroupId.value = copy.id
  openActions.value = ''
  markDirty()
  toast.success('菜单组已克隆')
}

function confirmRemoveGroup(group) {
  confirmState.title = '删除菜单组'
  confirmState.message = `确定删除「${group.name}」吗？该菜单下的所有菜单项会一并删除，且无法恢复。`
  confirmState.action = () => {
    const index = groups.value.indexOf(group)
    if (index >= 0) groups.value.splice(index, 1)
    if (group.primary && groups.value.length) groups.value[0].primary = true
    if (activeGroupId.value === group.id) activeGroupId.value = groups.value[0]?.id || ''
  }
  openActions.value = ''
  confirmState.visible = true
}

// ---------- 菜单项操作 ----------
async function ensureOptions(type) {
  if (type === 'link' || optionCache[type]) {
    refOptions.value = optionCache[type] || []
    return
  }
  optionLoading.value = true
  try {
    let res
    if (type === 'article') {
      res = await getArticles({ page: 1, limit: 200, field: 'id,title' })
    } else if (type === 'page') {
      res = await listPages({ page: 1, limit: 200, field: 'id,key,title' })
    } else if (type === 'category') {
      res = await getArticleGroups({ page: 1, limit: 200, field: 'id,pid,key,name' })
    } else {
      res = await listAllTags({ page: 1, limit: 200 })
    }
    const raw = res?.data?.data || []
    // 子分类 URL 需要父级 key：先建 id→key 映射
    const keyById = new Map(raw.map((item) => [item.id, item.key || '']))
    const list = raw.map((item) => ({
      value: type === 'tag' ? item.name : item.id,
      label: item.title || item.name || item.key || `#${item.id}`,
      key: item.key || '',
      pid: item.pid || 0,
      parentKey: Number(item.pid || 0) > 0 ? (keyById.get(item.pid) || '') : ''
    }))
    optionCache[type] = list
    refOptions.value = list
  } catch {
    toast.error(`${typeLabel(type)}列表加载失败，可先手动填写名称与链接`)
    refOptions.value = []
  } finally {
    optionLoading.value = false
  }
}

function buildItemUrl(type, refId, option) {
  if (type === 'article') return `/archives/${refId}`
  if (type === 'page') return option?.key ? `/${option.key}` : `/page/${refId}`
  if (type === 'category') {
    const child = option?.key || refId
    return option?.parentKey ? `/category/${option.parentKey}/${child}` : `/category/${child}`
  }
  if (type === 'tag') return `/topic/${encodeURIComponent(refId)}`
  return ''
}

function applyRef() {
  const option = refOptions.value.find((item) => String(item.value) === String(itemDialog.ref_id))
  itemDialog.ref_label = option?.label || ''
  itemDialog.ref_key = option?.key || ''
  itemDialog.name = option?.label || ''
  itemDialog.url = buildItemUrl(itemDialog.type, itemDialog.ref_id, option)
}

async function onTypeChange() {
  itemDialog.ref_id = ''
  itemDialog.name = ''
  itemDialog.url = ''
  await ensureOptions(itemDialog.type)
}

async function openItemDialog(item = null, parentId = '') {
  if (!activeGroup.value) return
  Object.assign(itemDialog, {
    visible: true,
    id: item?.id || '',
    parent_id: item?.parent_id || parentId || '',
    type: item?.type || 'link',
    ref_id: item?.ref_id ?? '',
    name: item?.name || '',
    url: item?.url || '',
    target: item?.target || '_self',
    icon: item?.icon || '',
    badge: item?.badge || '',
    badge_tone: item?.badge_tone || 'green',
    divider: !!item?.divider,
    ref_label: item?.ref_label || '',
    ref_key: item?.ref_key || ''
  })
  openActions.value = ''
  await ensureOptions(itemDialog.type)
  // 老数据只存了 ref_id：列表加载后补回名称与链接
  if (item && item.type !== 'link' && item.ref_id && !item.url) applyRef()
}

function saveItemDialog() {
  const name = String(itemDialog.name || '').trim()
  const url = String(itemDialog.url || '').trim()
  if (!name) {
    toast.warning('请输入菜单项名称')
    return
  }
  if (!url) {
    toast.warning(itemDialog.type === 'link' ? '请输入链接地址' : '请选择对应的内容')
    return
  }
  const next = {
    id: itemDialog.id || uid('item'),
    parent_id: itemDialog.parent_id || '',
    type: itemDialog.type,
    ref_id: itemDialog.ref_id,
    ref_label: itemDialog.ref_label,
    ref_key: itemDialog.ref_key,
    name,
    url,
    target: itemDialog.target,
    icon: itemDialog.icon,
    badge: itemDialog.badge.trim(),
    badge_tone: itemDialog.badge_tone,
    divider: !!itemDialog.divider
  }
  const items = activeGroup.value.items
  const index = items.findIndex((item) => item.id === next.id)
  if (index >= 0) items.splice(index, 1, next)
  else items.push(next)
  itemDialog.visible = false
  markDirty()
}

function confirmRemoveItem(item) {
  const childCount = descendantIds(item.id, activeGroup.value.items).length
  confirmState.title = '删除菜单项'
  confirmState.message = childCount
    ? `确定删除「${item.name}」吗？它的 ${childCount} 个子菜单项会一并删除。`
    : `确定删除「${item.name}」吗？`
  confirmState.action = () => {
    const removed = new Set([item.id, ...descendantIds(item.id, activeGroup.value.items)])
    activeGroup.value.items = activeGroup.value.items.filter((row) => !removed.has(row.id))
  }
  openActions.value = ''
  confirmState.visible = true
}

function runConfirm() {
  confirmState.action?.()
  confirmState.action = null
  confirmState.visible = false
  markDirty()
}

// ---------- 拖拽排序 ----------
function onItemDragStart(item, event) {
  drag.id = item.id
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', item.id)
}

function onItemDragOver(item, event) {
  if (!drag.id || drag.id === item.id) return
  const rect = event.currentTarget.getBoundingClientRect()
  const ratio = (event.clientY - rect.top) / Math.max(1, rect.height)
  const position = ratio < 0.28 ? 'before' : ratio > 0.72 ? 'after' : 'inside'
  dropHint.id = item.id
  dropHint.position = position
}

function clearDropHint(id) {
  if (dropHint.id === id) {
    dropHint.id = ''
    dropHint.position = ''
  }
}

function resetDrag() {
  drag.id = ''
  dropHint.id = ''
  dropHint.position = ''
}

function moveDragged(targetId, position) {
  const items = activeGroup.value?.items || []
  const dragged = items.find((item) => item.id === drag.id)
  if (!dragged || dragged.id === targetId) return
  const subtree = new Set([dragged.id, ...descendantIds(dragged.id, items)])
  if (position === 'inside' && subtree.has(targetId)) return

  const target = items.find((item) => item.id === targetId)
  const newParentId = position === 'inside' ? targetId : target?.parent_id || ''
  const moving = items.filter((item) => subtree.has(item.id))
  const rest = items.filter((item) => !subtree.has(item.id))
  moving.forEach((item) => {
    if (item.id === dragged.id) item.parent_id = newParentId
  })

  let insertAt = rest.length
  if (position !== 'inside') {
    const targetIndex = rest.findIndex((item) => item.id === targetId)
    insertAt = targetIndex < 0 ? rest.length : position === 'before' ? targetIndex : targetIndex + 1
  }
  rest.splice(insertAt, 0, ...moving)
  activeGroup.value.items = rest
  markDirty()
  resetDrag()
}

function onItemDrop(item) {
  moveDragged(item.id, dropHint.id === item.id ? dropHint.position : 'inside')
}

function onRootDragOver() {
  if (!drag.id) return
  dropHint.id = '__root__'
  dropHint.position = 'inside'
}

function onRootDrop() {
  if (!drag.id) return
  const items = activeGroup.value.items
  const dragged = items.find((item) => item.id === drag.id)
  if (!dragged) return resetDrag()
  const subtree = new Set([dragged.id, ...descendantIds(dragged.id, items)])
  const moving = items.filter((item) => subtree.has(item.id))
  const rest = items.filter((item) => !subtree.has(item.id))
  dragged.parent_id = ''
  activeGroup.value.items = [...rest, ...moving]
  markDirty()
  resetDrag()
}

function toggleActions(key) {
  openActions.value = openActions.value === key ? '' : key
}

function closeActions() {
  openActions.value = ''
}

onMounted(() => {
  document.addEventListener('click', closeActions)
  load()
})

onBeforeUnmount(() => document.removeEventListener('click', closeActions))
</script>

<style scoped>
.menu-form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.toolbar-main {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.toolbar-badge {
  display: inline-flex;
  width: 38px;
  height: 38px;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius);
  background: var(--accent-soft, var(--primary-soft));
  color: var(--primary-deep);
  font-size: 18px;
}
.toolbar-title {
  margin: 0 0 4px;
  font-size: 16px;
}
.toolbar-desc {
  margin: 0;
  max-width: 720px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-muted);
}
.toolbar-desc code {
  font-size: 11px;
}
.toolbar-side {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.tip-line {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-muted);
}
.menu-workspace {
  display: grid;
  grid-template-columns: 300px minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}
.group-panel,
.item-panel {
  padding: 14px;
}
.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--border-soft);
  font-size: 14px;
  font-weight: 600;
}
.panel-head em {
  margin-left: 4px;
  font-style: normal;
  font-size: 12px;
  color: var(--text-muted);
}
.group-list,
.item-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 10px;
}
.group-item,
.item-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 9px;
  min-height: 52px;
  padding: 8px 10px;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.group-item:hover,
.item-row:hover {
  background: var(--bg-muted);
}
.group-item.is-active {
  border-color: var(--primary);
  background: var(--accent-wash, var(--primary-soft));
}
.group-icon,
.item-icon {
  flex-shrink: 0;
  font-size: 16px;
  color: var(--primary-deep);
}
.group-info,
.item-info {
  flex: 1;
  min-width: 0;
}
.group-name,
.item-name {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}
.group-meta,
.item-url {
  overflow: hidden;
  margin-top: 3px;
  font-size: 11px;
  color: var(--text-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tag {
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--bg-muted);
  color: var(--text-muted);
  font-size: 10px;
  font-weight: 500;
}
.tag-primary {
  background: var(--accent-soft, var(--primary-soft));
  color: var(--primary-deep);
}
.tag-quiet {
  flex-shrink: 0;
}
/* 角标配色预览：与 Mellow 顶部下拉一致 */
.tag-badge { font-weight: 700; letter-spacing: 0.02em; }
.tag-badge.tone-green {
  background: color-mix(in srgb, var(--success) 12%, transparent);
  color: var(--success);
}
.tag-badge.tone-red {
  background: color-mix(in srgb, var(--danger) 12%, transparent);
  color: var(--danger);
}
.tag-badge.tone-blue {
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  color: var(--primary);
}
.tag-badge.tone-orange {
  background: color-mix(in srgb, var(--warning) 14%, transparent);
  color: var(--warning);
}
.tag-badge.tone-dot {
  background: var(--danger);
  color: transparent;
  width: 7px;
  height: 7px;
  padding: 0;
}
.item-grip {
  display: inline-flex;
  align-items: center;
  color: var(--text-muted);
  cursor: grab;
}
.item-grip:active {
  cursor: grabbing;
}
.item-row.is-over.is-before::before,
.item-row.is-over.is-after::after {
  position: absolute;
  right: 8px;
  left: 8px;
  height: 2px;
  background: var(--primary);
  content: '';
}
.item-row.is-before::before {
  top: -2px;
}
.item-row.is-after::after {
  bottom: -2px;
}
.item-row.is-over.is-inside {
  border-color: var(--primary);
  background: var(--accent-wash, var(--primary-soft));
}
.row-actions {
  position: relative;
  flex-shrink: 0;
}
.row-actions > button,
.mini-btn {
  display: inline-flex;
  width: 28px;
  height: 28px;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}
.row-actions > button:hover,
.mini-btn:hover {
  background: var(--bg-muted);
  color: var(--text);
}
.action-menu {
  position: absolute;
  z-index: 20;
  top: 30px;
  right: 0;
  min-width: 150px;
  padding: 4px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--bg-card);
  box-shadow: var(--shadow-md);
}
.action-menu button {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 8px;
  padding: 7px 9px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--text);
  font-size: 12px;
  text-align: left;
  cursor: pointer;
}
.action-menu button:hover {
  background: var(--bg-muted);
}
.action-menu button.is-danger {
  color: var(--danger);
}
.root-drop {
  margin-top: 10px;
  padding: 12px;
  border: 1px dashed var(--border);
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  font-size: 12px;
  text-align: center;
}
.root-drop.is-over {
  border-color: var(--primary);
  color: var(--primary-deep);
}
.empty-hint,
.panel-hint {
  margin: 12px 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-muted);
}
.empty-panel {
  display: flex;
  min-height: 220px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--text-muted);
  font-size: 13px;
}
.empty-panel i {
  font-size: 28px;
}
.form-grid {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.form-label {
  display: block;
  margin-bottom: 6px;
  font-size: 12px;
  font-weight: 600;
}
.form-hint {
  margin: 5px 0 0;
  font-size: 11px;
  color: var(--text-muted);
}
.pill {
  padding: 3px 8px;
  border-radius: 999px;
  background: var(--bg-muted);
  font-size: 11px;
}
.pill.is-warn {
  background: var(--gold-wash);
  color: var(--warning);
}
@media (max-width: 980px) {
  .toolbar {
    align-items: flex-start;
    flex-direction: column;
  }
  .menu-workspace {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
