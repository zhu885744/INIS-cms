<template>
  <Teleport to="body">
    <Transition name="rl-fade">
      <div v-if="visible" class="rl-mask" @click.self="close">
        <div class="rl-box card" role="dialog" aria-modal="true" aria-label="群聊人数门槛">
          <header class="rl-head">
            <div>
              <h3 class="rl-title">群聊人数门槛</h3>
              <p class="rl-desc">
                按群主的用户等级解锁单群人数上限。群主达到对应等级后，可在群设置里自助升级一次；
                后台也能在任意群详情里直接改上限
              </p>
            </div>
            <button class="btn btn-ghost btn-sm" type="button" title="关闭" aria-label="关闭" @click="close">
              <i class="bi bi-x-lg" />
            </button>
          </header>

          <div v-if="loading" class="rl-loading"><span class="spinner" /> 加载中...</div>

          <template v-else>
            <div class="rl-table">
              <div class="rl-row is-head">
                <span>等级</span>
                <span>人数上限</span>
                <span aria-hidden="true" />
              </div>

              <div v-for="(item, index) in rules" :key="index" class="rl-row">
                <FormInput v-model.number="item.level" type="number" min="0" max="999" />
                <FormInput v-model.number="item.members" type="number" :min="base" :max="hardCap" />
                <button
                  class="btn btn-ghost btn-sm rl-remove"
                  type="button"
                  :disabled="rules.length <= 1"
                  :title="rules.length <= 1 ? '至少要保留一档' : '删除这一档'"
                  @click="removeRule(index)">
                  <i class="bi bi-trash3" />
                </button>
              </div>
            </div>

            <div class="rl-actions">
              <button class="btn btn-ghost btn-sm" type="button" @click="addRule">
                <i class="bi bi-plus-lg" /> 添加档位
              </button>
              <span class="rl-tip">等级 0 是基础档（所有人都有）；同一等级以较大的上限为准</span>
            </div>

            <p v-if="maxLevel > 0" class="rl-level">
              站点当前最高等级是 <b>{{ maxLevel }}</b> 级，配置比它更高的档位不会生效
            </p>

            <p v-if="error" class="rl-error">
              <i class="bi bi-exclamation-triangle" aria-hidden="true" />
              <span>{{ error }}</span>
            </p>

            <footer class="rl-foot">
              <span class="rl-meta">人数范围 {{ base }} ~ {{ hardCap }}（等于 {{ hardCap }} 时按硬顶处理）</span>
              <div class="rl-foot-actions">
                <button class="btn btn-sm" type="button" :disabled="saving" @click="close">取消</button>
                <button class="btn btn-primary btn-sm" type="button" :disabled="saving" @click="save">
                  {{ saving ? '保存中…' : '保存门槛' }}
                </button>
              </div>
            </footer>
          </template>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import FormInput from '@/shared/components/form/FormInput.vue'
/**
 * 群聊人数门槛（后台「群聊管理」顶部入口）
 *
 * 后端：GET/PUT room/limit-rules（超级管理员）
 *   - rules: [{ level, members }]，level 是用户等级值（Level.value），members 是单群上限；
 *   - 保存时后端会做归一化：按等级排序、同等级取较大值、补一档 level=0、
 *     人数夹紧在 [200, 10000] 之间。
 */
import { reactive, ref, watch } from 'vue'
import { getRoomLimitRules, saveRoomLimitRules } from '@/shared/api/room'
import { toast } from '@/shared/utils/toast'

const props = defineProps({
  visible: { type: Boolean, default: false }
})

const emit = defineEmits(['update:visible', 'saved'])

const loading = ref(false)
const saving = ref(false)
const error = ref('')
const base = ref(200)
const hardCap = ref(10000)
// 站点最高等级：超过它的档位永远解锁不了，界面上直接提示
const maxLevel = ref(0)
const rules = reactive([])

function close() {
  emit('update:visible', false)
}

function addRule() {
  // 新行按「上一档 + 5 级、+200 人」预填：与默认档位（0/5/10）同一节奏，避免一加就是 +10 级
  const last = rules[rules.length - 1] || { level: 0, members: base.value }
  rules.push({
    level: Number(last.level) + 5,
    members: Math.min(Number(last.members) + 200, hardCap.value)
  })
}

function removeRule(index) {
  if (rules.length <= 1) return
  rules.splice(index, 1)
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await getRoomLimitRules()
    if (res?.code !== 200) {
      // 直接展示后端返回的原因，而不是一律归因成「不是超管」
      error.value = res?.msg || `读取失败（${res?.code ?? '未知'}）`
      return
    }

    base.value = Number(res.data?.base) || 200
    hardCap.value = Number(res.data?.hard_cap) || 10000
    maxLevel.value = Number(res.data?.max_level) || 0

    rules.splice(0, rules.length)
    for (const item of res.data?.rules || []) {
      rules.push({
        level: Number(item.level) || 0,
        members: Number(item.members) || base.value
      })
    }
  } catch (err) {
    // 接口不存在（后端没重启）与权限不足在这里是两种完全不同的原因，别混成一句
    error.value =
      err?.msg ||
      '读取失败：room/limit-rules 是本次新增接口，若刚更新过程序请重启后端后重试'
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value) return

  saving.value = true
  error.value = ''
  try {
    const payload = rules.map((item) => ({
      level: Number(item.level) || 0,
      members: Number(item.members) || base.value
    }))

    const res = await saveRoomLimitRules(payload)
    if (res?.code !== 200) {
      error.value = res?.msg || '保存失败'
      return
    }

    rules.splice(0, rules.length)
    for (const item of res.data?.rules || []) {
      rules.push({ level: Number(item.level) || 0, members: Number(item.members) || base.value })
    }

    toast.success('人数门槛已保存')
    emit('saved', res.data?.rules || [])
    close()
  } catch {
    error.value = '保存失败，请稍后重试'
  } finally {
    saving.value = false
  }
}

watch(
  () => props.visible,
  (value) => {
    if (value) load()
  }
)
</script>

<style scoped>
.rl-mask {
  position: fixed;
  inset: 0;
  z-index: 3200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(0, 0, 0, 0.45);
}

.rl-box {
  width: min(560px, 100%);
  max-height: min(88vh, 820px);
  padding: 20px 22px 18px;
  overflow-y: auto;
}

.rl-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--border-soft);
}

.rl-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
}

.rl-desc {
  margin: 6px 0 0;
  max-width: 46ch;
  font-size: 12px;
  line-height: 1.75;
  color: var(--text-light);
}

.rl-loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 40px 0;
  font-size: 12px;
  color: var(--text-light);
}

.rl-table {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  background: var(--bg-muted);
  border-radius: var(--radius);
}

.rl-row {
  display: grid;
  grid-template-columns: 1fr 1fr 32px;
  align-items: center;
  gap: 10px;
}

.rl-row.is-head {
  padding: 0 2px 2px;
  font-size: 11.5px;
  color: var(--text-light);
}

.rl-row :deep(.input) {
  height: var(--control-h-sm, 34px);
  font-size: 13px;
  background: var(--bg-card);
  font-variant-numeric: tabular-nums;
}

.rl-remove {
  color: var(--text-light);
  border: 1px solid transparent;
}

.rl-remove:hover:not(:disabled) {
  color: var(--danger);
  border-color: color-mix(in srgb, var(--danger) 35%, transparent);
  background: var(--bg-card);
}

.rl-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 12px;
}

.rl-tip {
  font-size: 11.5px;
  color: var(--text-light);
}

.rl-level {
  margin: 10px 0 0;
  padding: 8px 10px;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--warning, #b5761f);
  background: color-mix(in srgb, var(--warning, #b5761f) 10%, transparent);
  border-radius: var(--radius-sm);
}

.rl-error {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 12px 0 0;
  padding: 9px 11px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 8%, transparent);
  border-radius: var(--radius-sm);
}

.rl-error .bi {
  margin-top: 1px;
}

.rl-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px solid var(--border-soft);
}

.rl-meta {
  font-size: 11.5px;
  color: var(--text-light);
}

.rl-foot-actions {
  display: flex;
  gap: 8px;
}

.rl-fade-enter-active,
.rl-fade-leave-active {
  transition: opacity 0.18s ease;
}

.rl-fade-enter-from,
.rl-fade-leave-to {
  opacity: 0;
}

@media (max-width: 560px) {
  .rl-row {
    grid-template-columns: 1fr 1fr 30px;
  }
}
</style>
