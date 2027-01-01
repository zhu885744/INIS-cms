<template>
  <div class="tfw">
    <!-- 步骤 1：展示主认证器密钥与二维码 -->
    <div v-if="loading" class="tfw-loading">正在生成认证密钥...</div>

    <template v-else-if="setup">
      <div class="tfw-head">
        <h3>绑定双因素认证</h3>
        <p>使用身份验证器 App（Google Authenticator / Microsoft Authenticator / 1Password 等）扫码，或手动输入密钥。</p>
      </div>

      <div class="tfw-step">
        <div class="tfw-step-title">1. 添加主认证器</div>
        <div class="tfw-issuer">
          <img v-if="qrDataUrl" :src="qrDataUrl" alt="双因素认证二维码" class="tfw-qr" />
          <div class="tfw-secret">
            <div class="tfw-label">手动输入密钥</div>
            <code class="tfw-code">{{ setup.secret }}</code>
            <button type="button" class="btn btn-sm" @click="copy(setup.secret, '主认证器密钥')">复制密钥</button>
          </div>
        </div>
      </div>

      <!-- 步骤 2：一次性恢复码（强制确认保存） -->
      <div class="tfw-step">
        <div class="tfw-step-title">2. 保存一次性恢复码（必选）</div>
        <p class="tfw-tip">
          这是唯一的主设备丢失兜底手段：每枚恢复码仅可使用一次，请离线抄写或保存到安全位置。未确认保存将无法开启 2FA。
        </p>
        <div class="tfw-codes">
          <code v-for="code in setup.recovery_codes" :key="code" class="tfw-code-item">{{ code }}</code>
        </div>
        <button type="button" class="btn btn-sm" @click="copy(setup.recovery_codes.join('\n'), '恢复码')">复制全部恢复码</button>
        <div class="tfw-check">
          <FormCheckbox v-model="confirmed" label="我已妥善保存以上全部恢复码，知晓设备丢失时可用其登录" />
        </div>
      </div>

      <!-- 步骤 3：验证主认证器 + 可选备用认证器 -->
      <div class="tfw-step">
        <div class="tfw-step-title">3. 输入 6 位动态码完成绑定</div>
        <div class="tfw-form">
          <div class="form-item">
            <label class="form-label">主认证器动态码</label>
            <FormInput
              v-model="code"
              maxlength="6"
              inputmode="numeric"
              autocomplete="one-time-code"
              placeholder="请输入 6 位动态码" />
          </div>
          <div class="form-item">
            <label class="form-label">备用认证器动态码（可选，强烈建议）</label>
            <FormInput
              v-model="backupCode"
              maxlength="6"
              inputmode="numeric"
              placeholder="在另一台设备 / 密码管理器添加备用密钥后填 6 位码" />
            <p class="tfw-tip">
              备用密钥：<code class="tfw-code-inline">{{ setup.backup_secret }}</code>
              <button type="button" class="link-btn" @click="copy(setup.backup_secret, '备用认证器密钥')">复制</button>
            </p>
          </div>
          <div class="tfw-check">
            <FormCheckbox
              v-model="trustDevice"
              :label="`信任此设备 ${trustedDays} 天，期间登录免二次验证`" />
          </div>
        </div>
      </div>

      <p v-if="error" class="tfw-error">{{ error }}</p>

      <div class="tfw-actions">
        <button type="button" class="btn" :disabled="submitting" @click="emit('cancel')">稍后再说</button>
        <button type="button" class="btn btn-primary" :disabled="submitting || !canSubmit" @click="submit">
          {{ submitting ? '绑定中...' : '确认开启双因素认证' }}
        </button>
      </div>
    </template>
  </div>
</template>

<script setup>
/**
 * 双因素认证绑定向导（登录强制绑定 / 账号安全页自愿绑定共用）
 *
 * 备用验证方式是开启 2FA 的硬性前置条件：
 * 必须确认保存全部一次性恢复码，并可选择额外登记第二个认证器（备用密钥）。
 */
import { computed, onMounted, ref } from 'vue'
import QRCode from 'qrcode'
import FormInput from '@/components/form/FormInput.vue'
import FormCheckbox from '@/components/form/FormCheckbox.vue'
import { twoFactorSetupConfirm, twoFactorSetupStart } from '@/api/two-factor'
import { toast } from '@/utils/toast'

const props = defineProps({
  // 强制绑定引导时的登录挑战票据；自愿绑定传空
  ticket: { type: String, default: '' },
  // 受信任设备免验证天数
  trustedDays: { type: Number, default: 30 }
})

const emit = defineEmits(['success', 'cancel'])

const loading = ref(true)
const submitting = ref(false)
const setup = ref(null)
const qrDataUrl = ref('')
const code = ref('')
const backupCode = ref('')
const confirmed = ref(false)
const trustDevice = ref(false)
const error = ref('')

const canSubmit = computed(() => confirmed.value && /^\d{6}$/.test(code.value.trim()))

async function copy(text, label) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(`${label}已复制`)
  } catch {
    toast.warning('复制失败，请手动选中复制')
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await twoFactorSetupStart(props.ticket)
    if (res.code === 200 && res.data) {
      setup.value = res.data
      if (res.data.uri) {
        qrDataUrl.value = await QRCode.toDataURL(res.data.uri, {
          width: 180,
          margin: 1,
          errorCorrectionLevel: 'M'
        })
      }
    } else {
      error.value = res.msg || '生成认证密钥失败'
    }
  } catch (e) {
    error.value = e?.msg || '生成认证密钥失败'
  } finally {
    loading.value = false
  }
}

async function submit() {
  if (!canSubmit.value) return
  submitting.value = true
  error.value = ''
  try {
    const payload = {
      code: code.value.trim(),
      backup_code: backupCode.value.trim(),
      recovery_codes: setup.value.recovery_codes || [],
      confirmed: confirmed.value,
      trust_device: trustDevice.value
    }
    if (props.ticket) payload.ticket = props.ticket
    const res = await twoFactorSetupConfirm(payload)
    if (res.code === 200) {
      emit('success', res.data || {})
    } else {
      error.value = res.msg || '绑定失败，请重试'
    }
  } catch (e) {
    error.value = e?.msg || '绑定失败，请重试'
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.tfw {
  font-size: 13px;
  color: var(--text);
}
.tfw-loading {
  text-align: center;
  padding: 32px 0;
  color: var(--text-muted);
}
.tfw-head h3 {
  margin: 0 0 6px;
  font-size: 17px;
}
.tfw-head p {
  margin: 0 0 18px;
  color: var(--text-muted);
  line-height: 1.6;
}
.tfw-step {
  padding: 14px 0;
  border-top: 1px solid var(--border-soft);
}
.tfw-step-title {
  font-weight: 600;
  margin-bottom: 10px;
}
.tfw-issuer {
  display: flex;
  gap: 16px;
  align-items: center;
  flex-wrap: wrap;
}
.tfw-qr {
  width: 180px;
  height: 180px;
  padding: 8px;
  background: #fff;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
}
.tfw-secret {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
}
.tfw-label {
  color: var(--text-muted);
}
.tfw-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  word-break: break-all;
  padding: 6px 8px;
  background: var(--bg-muted);
  border-radius: var(--radius-sm);
}
.tfw-tip {
  margin: 6px 0 10px;
  color: var(--text-muted);
  line-height: 1.6;
}
.tfw-code-inline {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  color: var(--text);
}
.tfw-codes {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  margin-bottom: 10px;
}
.tfw-code-item {
  padding: 6px 8px;
  text-align: center;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  background: var(--bg-muted);
  border-radius: var(--radius-sm);
}
.tfw-check {
  margin-top: 10px;
}
.tfw-form .form-item {
  margin-bottom: 12px;
}
.tfw-error {
  margin: 10px 0 0;
  color: var(--danger);
}
.tfw-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border-soft);
}
.link-btn {
  padding: 0;
  background: transparent;
  border: none;
  color: var(--primary);
  font: inherit;
  cursor: pointer;
}
</style>
