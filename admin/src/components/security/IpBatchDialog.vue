<template>
  <AdminFormDialog
    v-model:visible="visibleModel"
    :title="`批量导入 IP${kind === 'black' ? '黑名单' : '白名单'}`"
    icon="bi bi-box-arrow-in-down"
    width="560px"
    :loading="submitting"
    confirm-text="开始导入"
    @confirm="submit"
  >
    <div class="form-item">
      <label class="form-label">IP / CIDR 列表（每行一条）</label>
      <FormTextarea v-model="text" :rows="10" placeholder="1.2.3.4&#10;5.6.7.0/24&#10;2001:db8::1" />
      <p class="form-hint">支持单个 IP 与 CIDR 网段；空行忽略，重复项自动跳过。单条失败不影响其它。</p>
    </div>

    <div v-if="kind === 'black'" class="form-grid">
      <div class="form-item">
        <label class="form-label">封禁等级（可选）</label>
        <FormSelect v-model="level" :options="levelOptions" />
      </div>
      <div class="form-item">
        <label class="form-label">原因（可选）</label>
        <FormInput v-model="cause" placeholder="如：批量导入" />
      </div>
    </div>

    <div v-if="result" class="result-box">
      <strong>导入完成：成功 {{ result.created }} 条，跳过 {{ result.skipped }} 条</strong>
      <ul v-if="result.errors?.length">
        <li v-for="(err, i) in result.errors" :key="i">{{ err }}</li>
      </ul>
    </div>
  </AdminFormDialog>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import AdminFormDialog from '@/components/AdminFormDialog.vue'
import FormTextarea from '@/components/form/FormTextarea.vue'
import FormSelect from '@/components/form/FormSelect.vue'
import FormInput from '@/components/form/FormInput.vue'
import { batchIpBlack } from '@/api/ip-black'
import { batchIpWhite } from '@/api/ip-white'
import { toast } from '@/utils/toast'

const props = defineProps({ kind: { type: String, default: 'black' } })
const emit = defineEmits(['done'])
const visible = defineModel('visible', { type: Boolean, default: false })
const visibleModel = computed({
  get: () => visible.value,
  set: (v) => { visible.value = v }
})

const levelOptions = [
  { value: '', label: '默认（1 级）' },
  { value: 1, label: '1 级（1 小时）' },
  { value: 2, label: '2 级（24 小时）' },
  { value: 3, label: '3 级（7 天）' },
  { value: 4, label: '4 级（永久）' }
]

const text = ref('')
const level = ref('')
const cause = ref('')
const submitting = ref(false)
const result = ref(null)

watch(visible, (v) => {
  if (v) { text.value = ''; level.value = ''; cause.value = ''; result.value = null }
})

async function submit() {
  const items = text.value.split('\n').map((line) => line.trim()).filter(Boolean)
  if (!items.length) {
    toast.warning('请至少填写一条 IP 或 CIDR')
    return
  }
  submitting.value = true
  try {
    const extra = {}
    if (props.kind === 'black') {
      if (level.value !== '') extra.level = Number(level.value)
      if (cause.value.trim()) extra.cause = cause.value.trim()
    }
    const api = props.kind === 'black' ? batchIpBlack : batchIpWhite
    const res = await api(items, extra)
    result.value = res?.data || { created: 0, skipped: 0, errors: [] }
    toast.success(`导入完成：成功 ${result.value.created} 条`)
    if (result.value.created > 0) emit('done')
  } catch (err) {
    toast.error(err?.msg || '导入失败')
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.form-item { margin-bottom: 14px; }
.form-label { display: block; margin-bottom: 6px; font-size: 12px; font-weight: 600; }
.form-hint { margin: 6px 0 0; font-size: 11px; color: var(--text-muted); }
.form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.result-box { padding: 12px; border-radius: var(--radius-sm); background: var(--bg-muted); font-size: 12px; }
.result-box ul { margin: 8px 0 0; padding-left: 18px; color: var(--danger); }
</style>
