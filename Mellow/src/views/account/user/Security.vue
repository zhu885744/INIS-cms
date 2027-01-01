<template>
  <div class="security-wrap">
    <!-- 安全概览：把「哪些凭证已设置」摊开，不用逐个卡片翻 -->
    <div class="card card-pad overview-card">
      <div class="overview-head">
        <div>
          <h2 class="block-title is-flat">账号安全</h2>
          <p class="overview-desc">邮箱与手机号用于登录、找回密码和身份验证，请保持可用</p>
        </div>
        <span class="overview-tone" :class="overviewTone">{{ overviewToneText }}</span>
      </div>

      <ul class="overview-list">
        <li v-for="item in overviewItems" :key="item.key" class="overview-item">
          <span class="overview-ico" :class="{ 'is-off': !item.done }">
            <i :class="item.icon" />
          </span>
          <div class="overview-main">
            <span class="overview-name">{{ item.name }}</span>
            <span class="overview-value" :class="{ 'is-off': !item.done }">{{ item.value }}</span>
          </div>
          <button v-if="!item.done" class="btn btn-sm" type="button" @click="scrollTo(item.anchor)">
            {{ item.action }}
          </button>
          <span v-else class="overview-ok"><i class="bi bi-check2" /></span>
        </li>
      </ul>
    </div>

    <!-- 账号设置（是否可改用后台「系统设置 → 账号与登录 → 账号修改」控制） -->
    <div class="card card-pad">
      <h2 class="block-title">
        账号设置
        <span v-if="accountRule && !accountRule.enabled" class="title-tip">当前禁止修改</span>
      </h2>
      <div class="form-item">
        <label class="form-label">当前账号</label>
        <div class="input-row">
          <FormInput :value="currentAccount" disabled />
          <button
            v-if="canEditAccount"
            class="btn"
            :disabled="accountLoading"
            @click="toggleAccountEdit"
          >
            {{ showAccountEdit ? '取消' : '修改' }}
          </button>
        </div>
        <p v-if="accountRule && !canEditAccount" class="field-tip">{{ accountRuleMessage }}</p>
        <p v-else-if="canEditAccount" class="field-tip">{{ accountEditHint }}</p>
      </div>

      <div v-if="showAccountEdit" class="edit-box">
        <p class="warn-tip"><i class="bi bi-exclamation-triangle" /> 修改账号后将影响登录，请谨慎操作</p>
        <div class="form-item">
          <label class="form-label">新账号</label>
          <FormInput
            v-model.trim="accountForm.newAccount"
            :placeholder="accountPlaceholder"
            :maxlength="Number(accountRule?.max_length || CONST.ACCOUNT_MAX)"
            @input="validateNewAccount" />
          <p v-if="accountErrors.newAccount" class="form-error">{{ accountErrors.newAccount }}</p>
        </div>

        <!-- 身份验证：与后端 verifyIdentity 一致（当前密码 / 已绑定联系方式的验证码） -->
        <div v-if="accountRule?.require_verify" class="form-item">
          <div class="label-row">
            <label class="form-label">身份验证</label>
            <button
              v-if="accountHasContact"
              type="button"
              class="switch-link"
              @click="toggleAccountIdentityMode"
            >
              {{ accountIdentityMode === 'password' ? `改用${accountIdentityLabel}验证码` : '改用当前密码' }}
            </button>
          </div>
          <FormInput
            v-if="accountIdentityMode === 'password'"
            v-model="accountForm.password"
            type="password"
            placeholder="请输入当前密码"
            autocomplete="current-password" />
          <div v-else class="input-row">
            <FormInput v-model="accountForm.identityCode" placeholder="6位数字验证码" maxlength="6" />
            <button
              type="button"
              class="btn"
              :disabled="accountIdentitySending || accountIdentityCountdown > 0"
              @click="sendAccountIdentityCode"
            >
              {{ accountIdentitySending ? '发送中...' : accountIdentityCountdown > 0 ? `${accountIdentityCountdown}秒后重试` : '发送验证码' }}
            </button>
          </div>
          <p v-if="accountErrors.identity" class="form-error">{{ accountErrors.identity }}</p>
          <p v-else class="field-tip">
            {{ accountHasContact ? `验证码会发送到你已绑定的${accountIdentityLabel}` : '未设置密码、也未绑定邮箱/手机号的账号可留空' }}
          </p>
        </div>

        <div class="btn-row">
          <button class="btn btn-primary" :disabled="accountLoading" @click="handleAccountSubmit">
            {{ accountLoading ? '修改中...' : '确认修改账号' }}
          </button>
          <button class="btn" :disabled="accountLoading" @click="cancelAccountEdit">取消</button>
        </div>
      </div>
    </div>

    <!-- 联系方式：邮箱 / 手机号改绑（原「联系方式」页的功能，已合并到账号安全） -->
    <div id="contact" class="card card-pad">
      <h2 class="block-title">手机号与邮箱<span class="title-tip">用于登录、找回密码与安全验证</span></h2>
      <div class="contact-grid">
        <!-- 邮箱设置 -->
        <div class="contact-block">
          <h3 class="sub-title">邮箱设置</h3>
          <form @submit.prevent="updateEmailFn">
            <div class="form-item">
              <label class="form-label">新邮箱</label>
              <FormInput v-model="emailForm.email" placeholder="请输入新邮箱" maxlength="50" />
            </div>
            <div class="form-item">
              <label class="form-label">新邮箱验证码</label>
              <div class="input-row">
                <FormInput v-model="emailForm.code" placeholder="6位数字验证码" maxlength="6" />
                <button type="button" class="btn" :disabled="emailSending || emailCountdown > 0" @click="sendEmailCode">
                  {{ emailSending ? '发送中...' : emailCountdown > 0 ? `${emailCountdown}秒后重试` : '发送验证码' }}
                </button>
              </div>
            </div>

            <!-- 身份验证：改绑邮箱会改变登录凭证，后端要求再验证一次操作者身份 -->
            <div class="form-item">
              <div class="label-row">
                <label class="form-label">身份验证</label>
                <button v-if="emailHasContact" type="button" class="switch-link" @click="toggleEmailIdentityMode">
                  {{ emailIdentityMode === 'password' ? `改用${emailIdentityLabel}验证码` : '改用当前密码' }}
                </button>
              </div>
              <FormInput
                v-if="emailIdentityMode === 'password'"
                v-model="emailForm.password"
                type="password"
                placeholder="请输入当前密码"
                autocomplete="current-password" />
              <div v-else class="input-row">
                <FormInput v-model="emailForm.identityCode" placeholder="6位数字验证码" maxlength="6" />
                <button
                  type="button"
                  class="btn"
                  :disabled="emailIdentitySending || emailIdentityCountdown > 0"
                  @click="sendEmailIdentityCode"
                >
                  {{ emailIdentitySending ? '发送中...' : emailIdentityCountdown > 0 ? `${emailIdentityCountdown}秒后重试` : '发送验证码' }}
                </button>
              </div>
              <p class="field-tip">
                {{ emailHasContact ? `验证码会发送到你已绑定的${emailIdentityLabel}` : '未设置密码、也未绑定邮箱/手机号的账号可留空' }}
              </p>
            </div>

            <button class="btn btn-primary" :disabled="emailLoading" type="submit">
              {{ emailLoading ? '保存中...' : '修改邮箱' }}
            </button>
          </form>
        </div>

        <!-- 手机号设置 -->
        <div class="contact-block">
          <h3 class="sub-title">手机号设置</h3>
          <form @submit.prevent="updatePhoneFn">
            <div class="form-item">
              <label class="form-label">新手机号</label>
              <FormInput v-model="phoneForm.phone" placeholder="请输入新手机号" maxlength="11" />
            </div>
            <div class="form-item">
              <label class="form-label">新手机号验证码</label>
              <div class="input-row">
                <FormInput v-model="phoneForm.code" placeholder="6位数字验证码" maxlength="6" />
                <button type="button" class="btn" :disabled="phoneSending || phoneCountdown > 0" @click="sendPhoneCode">
                  {{ phoneSending ? '发送中...' : phoneCountdown > 0 ? `${phoneCountdown}秒后重试` : '发送验证码' }}
                </button>
              </div>
            </div>

            <!-- 身份验证：改绑手机号会改变登录凭证，后端要求再验证一次操作者身份 -->
            <div class="form-item">
              <div class="label-row">
                <label class="form-label">身份验证</label>
                <button v-if="phoneHasContact" type="button" class="switch-link" @click="togglePhoneIdentityMode">
                  {{ phoneIdentityMode === 'password' ? `改用${phoneIdentityLabel}验证码` : '改用当前密码' }}
                </button>
              </div>
              <FormInput
                v-if="phoneIdentityMode === 'password'"
                v-model="phoneForm.password"
                type="password"
                placeholder="请输入当前密码"
                autocomplete="current-password" />
              <div v-else class="input-row">
                <FormInput v-model="phoneForm.identityCode" placeholder="6位数字验证码" maxlength="6" />
                <button
                  type="button"
                  class="btn"
                  :disabled="phoneIdentitySending || phoneIdentityCountdown > 0"
                  @click="sendPhoneIdentityCode"
                >
                  {{ phoneIdentitySending ? '发送中...' : phoneIdentityCountdown > 0 ? `${phoneIdentityCountdown}秒后重试` : '发送验证码' }}
                </button>
              </div>
              <p class="field-tip">
                {{ phoneHasContact ? `验证码会发送到你已绑定的${phoneIdentityLabel}` : '未设置密码、也未绑定邮箱/手机号的账号可留空' }}
              </p>
            </div>

            <button class="btn btn-primary" :disabled="phoneLoading" type="submit">
              {{ phoneLoading ? '保存中...' : '修改手机号' }}
            </button>
          </form>
        </div>
      </div>
    </div>

    <!-- 修改密码（需要当前密码；从未设过密码的第三方登录账号需联系管理员） -->
    <div class="card card-pad">
      <h2 class="block-title">修改密码</h2>
      <form @submit.prevent="handleChangePasswordSubmit">
        <div class="form-item">
          <label class="form-label">当前密码</label>
          <FormInput
            type="password"
            v-model="pwdForm.oldPassword"
            placeholder="请输入当前密码"
            autocomplete="current-password"
            @input="validateOldPassword" />
          <p v-if="pwdErrors.oldPassword" class="form-error">{{ pwdErrors.oldPassword }}</p>
          <p v-else class="field-tip">从未设置过密码（第三方登录注册）？请联系管理员协助处理</p>
        </div>

        <div class="form-item">
          <label class="form-label">新密码</label>
          <FormInput
            type="password"
            v-model="pwdForm.password"
            placeholder="请输入新密码"
            minlength="6"
            maxlength="20"
            autocomplete="new-password"
            @input="validateNewPassword" />
          <p v-if="pwdErrors.password" class="form-error">{{ pwdErrors.password }}</p>
        </div>

        <div class="form-item">
          <label class="form-label">确认新密码</label>
          <FormInput
            type="password"
            v-model="pwdForm.verifyPwd"
            placeholder="请再次输入新密码"
            autocomplete="new-password"
            @input="validateNewVerifyPwd" />
          <p v-if="pwdErrors.verifyPwd" class="form-error">{{ pwdErrors.verifyPwd }}</p>
        </div>

        <div v-if="pwdForm.password" class="form-item">
          <div class="password-strength">
            <div class="strength-head">
              <span class="text-muted">密码强度</span>
              <span :class="['strength-text', pwdStrengthClass]">{{ pwdStrengthText }}</span>
            </div>
            <div class="strength-bar">
              <div class="strength-fill" :class="pwdStrengthClass" :style="{ width: pwdStrengthWidth }"></div>
            </div>
          </div>
        </div>

        <button class="btn btn-primary" :disabled="pwdLoading" type="submit">
          {{ pwdLoading ? '修改中...' : '修改密码' }}
        </button>
      </form>
    </div>

    <!-- 双因素认证（2FA）：自愿绑定 / 强制绑定，含备用验证方式与受信任设备管理 -->
    <div v-if="twoFactor.mode !== 'off' || twoFactor.enabled" id="two-factor" class="card card-pad">
      <div class="session-head">
        <div>
          <h2 class="block-title session-title">
            双因素认证
            <span class="title-tip">{{ twoFactorModeTip }}</span>
          </h2>
          <p class="session-desc">
            登录时除密码 / 验证码外再验证一次动态码；可将常用设备设为受信任设备，免验证 {{ twoFactor.trusted_days }} 天。
          </p>
        </div>
        <span class="overview-tone" :class="twoFactor.enabled ? 'is-good' : 'is-warn'">
          {{ twoFactor.enabled ? '已开启' : twoFactor.setup_required ? '需立即绑定' : '未开启' }}
        </span>
      </div>

      <TwoFactorSetupWizard
        v-if="showTwoFactorSetup"
        :trusted-days="twoFactor.trusted_days"
        @success="onTwoFactorSetupSuccess"
        @cancel="showTwoFactorSetup = false" />

      <template v-else-if="!twoFactor.enabled">
        <p class="field-tip">
          开启前会引导你保存 10 枚一次性恢复码，并可登记第二个认证器，避免主设备丢失后无法登录。
        </p>
        <button type="button" class="btn btn-primary" @click="showTwoFactorSetup = true">
          开启双因素认证
        </button>
      </template>

      <template v-else>
        <div class="tf-stats">
          <span><i class="bi bi-shield-check" /> 主认证器已启用</span>
          <span>
            <i class="bi bi-key" />
            {{ twoFactor.backup_enabled ? '已登记备用认证器' : '未登记备用认证器（仅有恢复码）' }}
          </span>
          <span><i class="bi bi-ticket-perforated" /> 剩余恢复码 {{ twoFactor.recovery_left }} 枚</span>
          <span><i class="bi bi-laptop" /> 受信任设备 {{ twoFactor.devices.length }} 台</span>
        </div>

        <div class="tf-actions">
          <div class="tf-action">
            <label class="form-label">重新生成恢复码（旧码立即作废）</label>
            <div class="input-row">
              <FormInput v-model="tfRecoveryCode" placeholder="输入 6 位动态码" maxlength="6" />
              <button type="button" class="btn" :disabled="tfBusy" @click="regenerateRecoveryCodes">生成新恢复码</button>
            </div>
            <div v-if="tfNewCodes.length" class="tf-codes">
              <code v-for="code in tfNewCodes" :key="code">{{ code }}</code>
            </div>
          </div>

          <div v-if="twoFactor.mode !== 'forced'" class="tf-action">
            <label class="form-label">关闭双因素认证</label>
            <div class="input-row">
              <FormInput v-model="tfDisableCode" placeholder="输入动态码或恢复码" />
              <button type="button" class="btn btn-outline-danger" :disabled="tfBusy" @click="disableTwoFactor">关闭</button>
            </div>
          </div>
        </div>

        <div class="tf-devices">
          <div class="label-row">
            <label class="form-label">受信任设备（{{ twoFactor.trusted_days }} 天免验证）</label>
            <button
              v-if="twoFactor.devices.length"
              type="button"
              class="switch-link"
              :disabled="tfBusy"
              @click="revokeAllTrustedDevices"
            >撤销全部</button>
          </div>
          <p v-if="!twoFactor.devices.length" class="field-tip">暂无受信任设备，每次登录均需二次验证</p>
          <ul v-else class="tf-device-list">
            <li v-for="device in twoFactor.devices" :key="device.id" class="tf-device-item">
              <div>
                <div class="tf-device-name">{{ device.device || '未知设备' }}</div>
                <div class="field-tip">
                  {{ device.ip || '未知IP' }} · 到期 {{ formatTime(device.expire_at) }} · 最近使用 {{ formatTime(device.last_used_at) }}
                </div>
              </div>
              <button type="button" class="btn btn-sm btn-outline-danger" :disabled="tfBusy" @click="handleRevokeTrustedDevice(device.id)">
                撤销
              </button>
            </li>
          </ul>
        </div>
      </template>
    </div>

    <!-- 登录会话：查看当前登录设备并在个人中心踢出其他设备 -->
    <div id="sessions" class="card card-pad">
      <div class="session-head">
        <div>
          <h2 class="block-title session-title">
            登录会话
            <span class="title-tip">{{ sessionRuleText }}</span>
          </h2>
          <p class="session-desc">
            当前共有 {{ sessions.length }} 个在线会话{{ otherSessionCount ? `，其中 ${otherSessionCount} 个其他设备` : '' }}；
            如发现不认识的设备，请及时下线并修改密码。
          </p>
        </div>
        <button
          v-if="otherSessionCount > 0"
          type="button"
          class="btn btn-sm btn-outline-danger"
          :disabled="sessionKicking"
          @click="askKickOthers"
        >
          <i class="bi bi-box-arrow-right" aria-hidden="true" /> 踢出其他设备
        </button>
      </div>

      <div v-if="sessionsLoading" class="session-loading"><span class="spinner" /> 加载中…</div>
      <p v-else-if="!sessions.length" class="session-empty">暂无登录会话</p>
      <ul v-else class="session-list">
        <li
          v-for="item in sessions"
          :key="item.id"
          class="session-item"
          :class="{ 'is-current': item.current }"
        >
          <span class="session-icon">
            <i :class="deviceIcon(item.device)" aria-hidden="true" />
          </span>
          <div class="session-main">
            <div class="session-device">
              <span class="session-device-name">{{ deviceLabel(item.device) }}</span>
              <span v-if="item.current" class="session-current">当前设备</span>
            </div>
            <dl class="session-meta">
              <div class="session-meta-row session-meta-agent">
                <dt>登录设备：</dt>
                <dd :title="item.device || '未知设备'">{{ item.device || '未知设备' }}</dd>
              </div>
              <div class="session-meta-row">
                <dt>登录时间：</dt>
                <dd>{{ formatTime(item.login_time) || '—' }}</dd>
              </div>
              <div class="session-meta-row">
                <dt>最后活跃时间：</dt>
                <dd>{{ formatTime(item.last_active) || '—' }}</dd>
              </div>
              <div class="session-meta-row">
                <dt>登录IP：</dt>
                <dd>{{ item.ip || '未知' }}</dd>
              </div>
              <div class="session-meta-row">
                <dt>登录方式：</dt>
                <dd>{{ item.method || '密码登录' }}</dd>
              </div>
            </dl>
          </div>
          <button
            v-if="!item.current"
            type="button"
            class="btn btn-sm btn-outline-danger session-kick"
            :disabled="sessionKicking"
            @click="askKickSession(item)"
          >
            下线
          </button>
        </li>
      </ul>
    </div>

    <!-- 安全提示 -->
    <div class="card card-pad">
      <h2 class="block-title">安全提示</h2>
      <ul class="tip-list">
        <li><i class="bi bi-shield-check" /> 建议使用字母、数字和特殊字符组合的密码</li>
        <li><i class="bi bi-clock" /> 定期更换密码，建议每 3 个月更换一次</li>
        <li><i class="bi bi-exclamation-triangle" /> 不要在多个网站使用相同的密码</li>
        <li><i class="bi bi-lock" /> 不要将密码告诉他人，包括网站客服</li>
        <li><i class="bi bi-envelope-check" /> 邮箱和手机号用于登录、找回密码与安全验证，请保持可用</li>
        <li><i class="bi bi-stopwatch" /> 验证码有效期为 5 分钟，请勿透露给他人</li>
      </ul>
    </div>

    <!-- 第三方账号绑定（QQ / GitHub / Gitee）：未开启任何平台时整块不显示 -->
    <div v-if="oauthLoading || oauthList.length || oauthAvailable.length" id="oauth" class="card card-pad">
      <h2 class="block-title">第三方账号</h2>
      <p class="oauth-tip">
        绑定后可用第三方账号一键登录。解绑前请确认已设置密码（或绑定了其它方式），否则会无法登录本站。
      </p>

      <div v-if="oauthLoading" class="oauth-loading"><span class="spinner" /> 加载中…</div>
      <ul v-else class="oauth-list">
        <!-- 已绑定 -->
        <li v-for="item in oauthList" :key="item.platform" class="oauth-item">
          <i class="oauth-brand-icon" :class="platformIcon(item.platform)" />
          <span class="oauth-info">
            <span class="oauth-name">
              {{ item.name }}<span class="oauth-state is-bound">已绑定</span>
            </span>
            <span class="oauth-sub" :title="item.nickname">{{ item.nickname || '—' }}</span>
          </span>
          <button
            class="btn btn-sm btn-outline-danger"
            :disabled="!!oauthActing"
            @click="askUnbind(item)"
          >
            {{ oauthActing === item.platform ? '解绑中…' : '解绑' }}
          </button>
        </li>
        <!-- 未绑定 -->
        <li v-for="item in oauthAvailable" :key="item.platform" class="oauth-item">
          <i class="oauth-brand-icon" :class="platformIcon(item.platform)" />
          <span class="oauth-info">
            <span class="oauth-name">
              {{ item.name }}<span class="oauth-state">未绑定</span>
            </span>
            <span class="oauth-sub">绑定后可用它一键登录</span>
          </span>
          <button class="btn btn-sm btn-primary" :disabled="!!oauthActing" @click="bindOauth(item)">
            绑定
          </button>
        </li>
      </ul>
    </div>

    <!-- 账号注销：收进页尾折叠区，危险操作不常驻视线 -->
    <div class="card danger-zone" :class="{ 'is-open': destroyZoneOpen }">
      <button
        class="danger-head"
        type="button"
        aria-controls="danger-zone-body"
        :aria-expanded="destroyZoneOpen"
        @click="destroyZoneOpen = !destroyZoneOpen"
      >
        <span class="danger-head-text">
          <i class="bi bi-shield-exclamation" /> 账号注销
        </span>
        <i class="bi bi-chevron-down danger-caret" />
      </button>

      <div v-if="destroyZoneOpen" id="danger-zone-body" class="danger-body">
        <p class="danger-tip">注销账号后，您的所有数据将被永久删除且无法恢复。</p>
        <button class="btn btn-danger" @click="openDestroy">注销我的账号</button>
      </div>
    </div>
  </div>

  <!-- 注销账户确认弹层 -->
  <div v-if="destroyVisible" class="modal-mask" @click.self="closeDestroy">
    <div class="modal-box">
      <div class="modal-title">
        <i class="bi bi-exclamation-triangle" /> 注销账户确认
      </div>
      <p class="modal-warn">
        此操作将<strong>永久删除</strong>你的账号及所有数据，且不可恢复。请先通过验证码与密码完成身份验证。
      </p>

      <div class="field">
        <label>验证码</label>
        <div class="code-row">
          <FormInput
            v-model.trim="destroyForm.code"
            type="text"
            placeholder="请输入验证码"
            :disabled="destroyLoading" />
          <button
            class="btn btn-sm btn-ghost"
            :disabled="destroyLoading || codeCountdown > 0"
            @click="sendDestroyCode"
          >
            {{ codeCountdown > 0 ? codeCountdown + 's' : '获取验证码' }}
          </button>
        </div>
        <span class="field-hint">验证码将发送至你绑定的手机或邮箱</span>
      </div>

      <div class="field">
        <label>当前密码</label>
        <FormInput
          v-model.trim="destroyForm.password"
          type="password"
          placeholder="请输入当前登录密码"
          :disabled="destroyLoading" />
        <span class="field-hint">为防止他人盗用验证码操作，需二次验证密码</span>
      </div>

      <div class="field">
        <label>注销原因（选填）</label>
        <FormTextarea
          v-model.trim="destroyForm.source"
          rows="2"
          placeholder="可填写注销原因"
          :disabled="destroyLoading" />
      </div>

      <p v-if="destroyError" class="form-error">
        <i class="bi bi-x-circle" /> {{ destroyError }}
      </p>

      <div class="modal-actions">
        <button class="btn btn-sm btn-ghost" :disabled="destroyLoading" @click="closeDestroy">
          取消
        </button>
        <button class="btn btn-sm btn-danger" :disabled="destroyLoading" @click="submitDestroy">
          <span v-if="destroyLoading" class="spinner" />
          {{ destroyLoading ? '注销中...' : '确认注销' }}
        </button>
      </div>
    </div>
  </div>

  <!-- 解绑第三方账号确认 -->
  <ConfirmDialog
    v-model:visible="oauthConfirmVisible"
    title="解绑第三方账号"
    :message="oauthConfirmMessage"
    confirm-text="确定解绑"
    cancel-text="再想想"
    loading-text="解绑中..."
    :loading="!!oauthActing"
    @confirm="doUnbind"
  />

  <!-- 踢出登录会话确认 -->
  <ConfirmDialog
    v-model:visible="sessionConfirmVisible"
    :title="sessionConfirmTitle"
    :message="sessionConfirmMessage"
    :confirm-text="sessionConfirmMode === 'all' ? '全部下线' : '确认下线'"
    cancel-text="取消"
    loading-text="处理中..."
    :loading="sessionKicking"
    @confirm="confirmKickSession"
  />
</template>

<script setup>
import FormTextarea from '@/components/form/FormTextarea.vue'
import FormInput from '@/components/form/FormInput.vue'
import TwoFactorSetupWizard from '@/components/TwoFactorSetupWizard.vue'
import { ref, reactive, computed, onMounted, onUnmounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { changeAccount, changePassword, destroy, destroySendCode, getAccountRule, updateEmail, updatePhone } from '@/api/users'
import { getMyOauth, oauthUnbind } from '@/api/oauth'
import { getMySessions, kickSession } from '@/api/comm'
import {
  getTwoFactorStatus,
  twoFactorDisable,
  twoFactorRegenerateRecovery,
  revokeTrustedDevice
} from '@/api/two-factor'
import { formatTime } from '@/utils/time'
import { enabledPlatforms, platformIcon, startOauth } from '@/utils/oauth'
import { useIdentityVerify } from '@/utils/identity-verify'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import { toast } from '@/utils/toast'

const userStore = useUserStore()
const router = useRouter()

const CONST = {
  ACCOUNT_MIN: 4,
  ACCOUNT_MAX: 20,
  PWD_MIN: 6,
  CODE_COOLDOWN: 60
}

// ===== 账号展示（账号修改功能暂时关闭） =====
const currentAccount = ref('')

// ===== 第三方账号绑定（QQ / GitHub / Gitee） =====
// 已绑定列表来自 /api/oauth/mine；可绑定平台来自 /api/oauth/config（过滤掉已绑定的）
const oauthLoading = ref(false)
const oauthList = ref([])
const oauthAvailable = ref([])
const oauthActing = ref('')
const oauthConfirmVisible = ref(false)
const oauthConfirmItem = ref(null)

const oauthConfirmMessage = computed(() => {
  const name = oauthConfirmItem.value?.name || '第三方账号'
  return `确定解绑 ${name} 吗？解绑后将无法再用它登录。`
})

async function loadOauthMine() {
  oauthLoading.value = true
  try {
    const [res, platforms] = await Promise.all([getMyOauth(), enabledPlatforms()])
    const list = Array.isArray(res?.data?.list) ? res.data.list : []
    oauthList.value = list
    const bound = new Set(list.map((item) => item.platform))
    oauthAvailable.value = platforms.filter((item) => !bound.has(item.platform))
  } catch {
    // 接口失败（如平台全未开启）时整块不渲染，不打扰用户
    oauthList.value = []
    oauthAvailable.value = []
  } finally {
    oauthLoading.value = false
  }
}

// ===== 登录会话（设备管理） =====
// 列表来自 /api/comm/sessions；超出设备上限的旧会话会被后端顶替，
// 这里展示当前仍在线的会话并支持踢出其他设备。
const sessions = ref([])
const sessionsLoading = ref(false)
const sessionConfig = reactive({ max_sessions: 5, single_login: false })
const sessionKicking = ref(false)
const sessionConfirmVisible = ref(false)
const sessionConfirmMode = ref('one') // one = 踢单条；all = 踢出其他全部
const sessionConfirmItem = ref(null)

const otherSessionCount = computed(() => sessions.value.filter((item) => !item.current).length)
const sessionRuleText = computed(() => {
  if (sessionConfig.single_login) return '已开启唯一登录'
  const max = Number(sessionConfig.max_sessions)
  if (!max || max <= 0) return '设备数量不限'
  return `最多同时在线 ${max} 台设备`
})
const sessionConfirmTitle = computed(() =>
  sessionConfirmMode.value === 'all' ? '踢出其他登录设备' : '下线该登录会话'
)
const sessionConfirmMessage = computed(() => {
  if (sessionConfirmMode.value === 'all') {
    return `确定将其他 ${otherSessionCount.value} 个登录会话全部踢下线吗？这些设备需要重新登录。`
  }
  const item = sessionConfirmItem.value
  if (!item) return ''
  return `确定将「${deviceLabel(item.device)}」下线吗？该设备需要重新登录。`
})

// 把 UA 解析成可读的设备 / 浏览器名；解析不出来时退化为原始 UA（过长截断）
function deviceMeta(agent) {
  const ua = String(agent || '')
  const mobile = /iPhone|iPad|iPod|Android|Mobile/i.test(ua)
  const os = /iPhone|iPad|iPod/.test(ua)
    ? 'iOS'
    : /Android/.test(ua)
      ? 'Android'
      : /Windows/.test(ua)
        ? 'Windows'
        : /Mac OS X|Macintosh/.test(ua)
          ? 'macOS'
          : /Linux/.test(ua)
            ? 'Linux'
            : ''
  const browser = /Edg\//.test(ua)
    ? 'Edge'
    : /OPR\//.test(ua)
      ? 'Opera'
      : /Firefox\//.test(ua)
        ? 'Firefox'
        : /Chrome\//.test(ua)
          ? 'Chrome'
          : /Safari\//.test(ua)
            ? 'Safari'
            : ''
  const label = [browser, os].filter(Boolean).join(' · ')
  return {
    icon: mobile ? 'bi bi-phone' : 'bi bi-laptop',
    label: label || '未知设备'
  }
}
function deviceLabel(agent) {
  return deviceMeta(agent).label
}
function deviceIcon(agent) {
  return deviceMeta(agent).icon
}

async function loadSessions() {
  sessionsLoading.value = true
  try {
    const res = await getMySessions()
    const data = res?.data && typeof res.data === 'object' ? res.data : {}
    sessions.value = Array.isArray(data.list) ? data.list : []
    const max = Number(data.max_sessions)
    sessionConfig.max_sessions = Number.isFinite(max) && max >= 0 ? max : 5
    sessionConfig.single_login =
      data.single_login === true || data.single_login === 1 || data.single_login === '1'
  } catch {
    // 接口失败时不弹错（静默接口），保留空态即可
    sessions.value = []
  } finally {
    sessionsLoading.value = false
  }
}

function askKickSession(item) {
  if (!item || item.current || sessionKicking.value) return
  sessionConfirmMode.value = 'one'
  sessionConfirmItem.value = item
  sessionConfirmVisible.value = true
}

function askKickOthers() {
  if (otherSessionCount.value <= 0 || sessionKicking.value) return
  sessionConfirmMode.value = 'all'
  sessionConfirmItem.value = null
  sessionConfirmVisible.value = true
}

async function confirmKickSession() {
  if (sessionKicking.value) return
  sessionKicking.value = true
  try {
    const payload = sessionConfirmMode.value === 'all' ? { all: true } : { id: sessionConfirmItem.value?.id }
    await kickSession(payload)
    toast.success(sessionConfirmMode.value === 'all' ? '已踢出其他登录会话' : '已下线该登录会话')
    sessionConfirmVisible.value = false
    sessionConfirmItem.value = null
    await loadSessions()
  } catch {
    // 错误已由拦截器提示
  } finally {
    sessionKicking.value = false
  }
}

// ===== 安全概览 =====
// 已绑定的邮箱 / 手机号做脱敏展示：这是安全页，完整凭证没必要再铺一遍
function maskEmail(value) {
  const raw = String(value || '').trim()
  const at = raw.indexOf('@')
  if (at <= 0) return raw
  const name = raw.slice(0, at)
  const keep = name.slice(0, Math.min(2, name.length))
  return `${keep}${'*'.repeat(Math.max(1, name.length - keep.length))}${raw.slice(at)}`
}

function maskPhone(value) {
  const raw = String(value || '').trim()
  if (raw.length < 7) return raw
  return `${raw.slice(0, 3)}****${raw.slice(-4)}`
}

// ===== 双因素认证（2FA） =====
const twoFactor = reactive({
  enabled: false,
  mode: 'off',
  trusted_days: 30,
  setup_required: false,
  backup_enabled: false,
  recovery_left: 0,
  devices: []
})
const showTwoFactorSetup = ref(false)
const tfBusy = ref(false)
const tfRecoveryCode = ref('')
const tfDisableCode = ref('')
const tfNewCodes = ref([])

const twoFactorModeTip = computed(() => {
  if (twoFactor.mode === 'forced') return '管理员已开启强制绑定'
  if (twoFactor.mode === 'optional') return '自愿绑定，推荐开启'
  return ''
})

async function loadTwoFactor() {
  try {
    const res = await getTwoFactorStatus()
    const data = res?.data
    if (!data) return
    Object.assign(twoFactor, {
      enabled: !!data.enabled,
      mode: data.mode || 'off',
      trusted_days: Number(data.trusted_days) > 0 ? Number(data.trusted_days) : 30,
      setup_required: !!data.setup_required,
      backup_enabled: !!data.backup_enabled,
      recovery_left: Number(data.recovery_left) || 0,
      devices: Array.isArray(data.devices) ? data.devices : []
    })
  } catch {
    // 接口不可用时保持默认状态，不打扰页面其它模块
  }
}

async function onTwoFactorSetupSuccess() {
  showTwoFactorSetup.value = false
  toast.success('双因素认证已开启，请妥善保存恢复码')
  await loadTwoFactor()
}

async function regenerateRecoveryCodes() {
  if (!tfRecoveryCode.value.trim()) {
    toast.warning('请输入 6 位动态码')
    return
  }
  tfBusy.value = true
  try {
    const res = await twoFactorRegenerateRecovery(tfRecoveryCode.value.trim())
    if (res?.code === 200) {
      tfNewCodes.value = Array.isArray(res.data?.recovery_codes) ? res.data.recovery_codes : []
      tfRecoveryCode.value = ''
      toast.success('已生成新恢复码，旧码已作废')
      await loadTwoFactor()
    }
  } finally {
    tfBusy.value = false
  }
}

async function disableTwoFactor() {
  if (!tfDisableCode.value.trim()) {
    toast.warning('请输入动态码或恢复码')
    return
  }
  tfBusy.value = true
  try {
    const res = await twoFactorDisable(tfDisableCode.value.trim())
    if (res?.code === 200) {
      tfDisableCode.value = ''
      tfNewCodes.value = []
      toast.success('已关闭双因素认证')
      await loadTwoFactor()
    }
  } finally {
    tfBusy.value = false
  }
}

async function handleRevokeTrustedDevice(id) {
  tfBusy.value = true
  try {
    const res = await revokeTrustedDevice({ id })
    if (res?.code === 200) {
      toast.success('已撤销受信任设备')
      await loadTwoFactor()
    }
  } finally {
    tfBusy.value = false
  }
}

async function revokeAllTrustedDevices() {
  tfBusy.value = true
  try {
    const res = await revokeTrustedDevice({ all: true })
    if (res?.code === 200) {
      toast.success('已撤销全部受信任设备')
      await loadTwoFactor()
    }
  } finally {
    tfBusy.value = false
  }
}

// 第三方平台全部未开启时，概览里不出现这一项，避免引导用户去绑一个不存在的入口
const oauthEnabled = computed(() => oauthList.value.length + oauthAvailable.value.length > 0)

const overviewItems = computed(() => {
  const email = String(userStore.user?.email || '')
  const phone = String(userStore.user?.phone || '')

  const items = [
    {
      key: 'email',
      name: '邮箱',
      icon: 'bi bi-envelope',
      done: !!email,
      value: email ? maskEmail(email) : '未绑定，无法用邮箱找回密码',
      action: '去绑定',
      anchor: 'contact'
    },
    {
      key: 'phone',
      name: '手机号',
      icon: 'bi bi-phone',
      done: !!phone,
      value: phone ? maskPhone(phone) : '未绑定，无法用手机号找回密码',
      action: '去绑定',
      anchor: 'contact'
    }
  ]

  if (twoFactor.mode !== 'off' || twoFactor.enabled) {
    items.push({
      key: 'two-factor',
      name: '双因素认证',
      icon: 'bi bi-shield-lock',
      done: twoFactor.enabled,
      value: twoFactor.enabled
        ? `已开启 · 剩余恢复码 ${twoFactor.recovery_left} 枚 · 受信任设备 ${twoFactor.devices.length} 台`
        : twoFactor.setup_required
          ? '管理员要求强制绑定，请立即开启'
          : '未开启，绑定后登录更安全',
      action: '去开启',
      anchor: 'two-factor'
    })
  }

  if (oauthEnabled.value) {
    const bound = oauthList.value
    items.push({
      key: 'oauth',
      name: '第三方账号',
      icon: 'bi bi-shield-lock',
      done: bound.length > 0,
      value: bound.length
        ? `已绑定 ${bound.length} 个（${bound.map((item) => item.name).join(' / ')}）`
        : '未绑定，绑定后可用第三方账号一键登录',
      action: '去绑定',
      anchor: 'oauth'
    })
  }

  return items
})

const missingCount = computed(() => overviewItems.value.filter((item) => !item.done).length)
const overviewTone = computed(() => (missingCount.value ? 'is-warn' : 'is-good'))
const overviewToneText = computed(() =>
  missingCount.value ? `建议完善 ${missingCount.value} 项` : '安全状态良好'
)

// 点击概览里的「去绑定」滚到对应卡片，并短暂高亮一下，避免用户找不到落点
function scrollTo(anchor) {
  if (typeof document === 'undefined') return
  const target = document.getElementById(anchor)
  if (!target) return
  target.scrollIntoView({ behavior: 'smooth', block: 'center' })
  target.classList.add('is-flash')
  setTimeout(() => target.classList.remove('is-flash'), 1200)
}

// 绑定：跳第三方授权页；回调页识别到已登录会直接把该平台绑到当前账号（mode=bind）
function bindOauth(item) {
  startOauth(item, { mode: 'bind', redirect: '/user/security' })
}

function askUnbind(item) {
  oauthConfirmItem.value = item
  oauthConfirmVisible.value = true
}

async function doUnbind() {
  const item = oauthConfirmItem.value
  if (!item) return
  oauthActing.value = item.platform
  try {
    await oauthUnbind(item.platform)
    toast.success(`${item.name} 已解绑`)
    oauthConfirmVisible.value = false
    oauthConfirmItem.value = null
    await loadOauthMine()
  } catch {
    // 错误已由拦截器提示（例如「解绑后你将无法登录本站」）
  } finally {
    oauthActing.value = ''
  }
}

// ===== 账号修改 =====
// 是否开放、冷却天数（默认改完 30 天内不可再改）、是否要求绑定手机号/邮箱与身份验证
// 全部由后台「系统设置 → 账号与登录 → 账号修改」控制（config 表 SYSTEM_ACCOUNT_CHANGE）。
// 这里先读规则（getAccountRule）：不可改时连「修改」按钮都不显示，直接把原因写出来。
const accountRule = ref(null)
const accountLoading = ref(false)
const showAccountEdit = ref(false)
const accountForm = reactive({ newAccount: '', password: '', identityCode: '' })
const accountErrors = reactive({ newAccount: '', identity: '' })

// 身份验证：与联系方式页共用同一份实现（@/utils/identity-verify）
const {
  mode: accountIdentityMode,
  sending: accountIdentitySending,
  countdown: accountIdentityCountdown,
  hasBoundContact: accountHasContact,
  targetLabel: accountIdentityLabel,
  toggle: toggleAccountIdentityMode,
  send: sendAccountIdentityCode,
  payload: accountIdentityPayload,
  stop: stopAccountIdentityVerify
} = useIdentityVerify()

const canEditAccount = computed(() => Boolean(accountRule.value?.can_change))
const accountRuleMessage = computed(() => accountRule.value?.message || '管理员未开放账号修改功能')
const accountEditHint = computed(() => {
  const days = Number(accountRule.value?.cooldown_days || 0)
  return days > 0 ? `修改成功后 ${days} 天内不可再次修改` : '修改账号将影响登录，请谨慎操作'
})
const accountPlaceholder = computed(() => {
  const min = Number(accountRule.value?.min_length || CONST.ACCOUNT_MIN)
  const max = Number(accountRule.value?.max_length || CONST.ACCOUNT_MAX)
  return `请输入新账号（${min}-${max}位字母、数字或下划线）`
})

async function loadAccountRule() {
  try {
    const res = await getAccountRule()
    accountRule.value = res?.data && typeof res.data === 'object' ? res.data : null
  } catch {
    // 接口不可用（未登录等）时按「不可修改」处理，不打扰用户
    accountRule.value = null
  }
}

function validateNewAccount() {
  const val = accountForm.newAccount.trim()
  const min = Number(accountRule.value?.min_length || CONST.ACCOUNT_MIN)
  const max = Number(accountRule.value?.max_length || CONST.ACCOUNT_MAX)

  if (!val) { accountErrors.newAccount = '请输入新账号'; return false }
  if (val.length < min) { accountErrors.newAccount = `账号长度不能少于${min}位`; return false }
  if (val.length > max) { accountErrors.newAccount = `账号长度不能超过${max}位`; return false }
  if (!/^[a-zA-Z0-9_]+$/.test(val)) { accountErrors.newAccount = '账号只能包含字母、数字和下划线'; return false }
  if (val === currentAccount.value) { accountErrors.newAccount = '新账号不能与当前账号相同'; return false }

  accountErrors.newAccount = ''
  return true
}

// 身份验证只做前端能判断的部分：验证码模式必须填满 6 位；
// 密码模式留空也放行（从未设置密码的账号可留空，由后端 verifyIdentity 判定）
function validateAccountIdentity() {
  if (!accountRule.value?.require_verify) { accountErrors.identity = ''; return true }
  if (accountIdentityMode.value === 'code' && !/^\d{6}$/.test(accountForm.identityCode)) {
    accountErrors.identity = '请输入身份验证码'
    return false
  }
  accountErrors.identity = ''
  return true
}

function toggleAccountEdit() {
  showAccountEdit.value = !showAccountEdit.value
  if (!showAccountEdit.value) resetAccountForm()
}
function cancelAccountEdit() {
  showAccountEdit.value = false
  resetAccountForm()
}
function resetAccountForm() {
  accountForm.newAccount = ''
  accountForm.password = ''
  accountForm.identityCode = ''
  accountErrors.newAccount = ''
  accountErrors.identity = ''
}

async function handleAccountSubmit() {
  if (accountLoading.value) return
  if (!validateNewAccount() || !validateAccountIdentity()) return

  accountLoading.value = true
  try {
    await changeAccount({
      account: accountForm.newAccount.trim(),
      ...accountIdentityPayload(accountForm)
    })
    toast.success('账号修改成功')
    showAccountEdit.value = false
    resetAccountForm()
    // 账号变了：刷新登录态里的用户信息，并重新拉规则（冷却期立即生效）
    await userStore.checkLoginState()
    currentAccount.value = userStore.user?.account || ''
    await loadAccountRule()
  } catch {
    // 错误已由拦截器提示（如「该账号已被占用」「还需 X 天」）
  } finally {
    accountLoading.value = false
  }
}

// ===== 联系方式（邮箱 / 手机号改绑）=====
// 原「联系方式」页（/user/contact）的邮箱、手机号设置，已合并到本页。
// 两者都是登录凭证，改绑要双重校验：新联系方式的验证码（证明归你所有）
// + 身份验证（证明操作者是本人），见后端 users.email / users.phone。
const emailForm = reactive({ email: '', code: '', password: '', identityCode: '' })
const phoneForm = reactive({ phone: '', code: '', password: '', identityCode: '' })

const emailLoading = ref(false)
const phoneLoading = ref(false)
const emailSending = ref(false)
const phoneSending = ref(false)
const emailCountdown = ref(0)
const phoneCountdown = ref(0)

let emailTimer = null
let phoneTimer = null

// 身份验证（改绑联系方式是敏感操作，后端要求再验证一次「操作者是本人」）：
// 模式切换 / 发码倒计时 / 参数组装统一在 @/utils/identity-verify
// 两张表单各用一个实例：邮箱优先发邮箱、手机号优先发手机号，
// 避免在「手机号设置」里出现「改用邮箱验证码」（对应通道未绑定时才回退另一种）
const {
  mode: emailIdentityMode,
  sending: emailIdentitySending,
  countdown: emailIdentityCountdown,
  hasBoundContact: emailHasContact,
  targetLabel: emailIdentityLabel,
  toggle: toggleEmailIdentityMode,
  send: sendEmailIdentityCode,
  payload: emailIdentityPayload,
  stop: stopEmailIdentityVerify
} = useIdentityVerify({ prefer: 'email' })

const {
  mode: phoneIdentityMode,
  sending: phoneIdentitySending,
  countdown: phoneIdentityCountdown,
  hasBoundContact: phoneHasContact,
  targetLabel: phoneIdentityLabel,
  toggle: togglePhoneIdentityMode,
  send: sendPhoneIdentityCode,
  payload: phoneIdentityPayload,
  stop: stopPhoneIdentityVerify
} = useIdentityVerify({ prefer: 'sms' })

function startContactCountdown(kind) {
  if (kind === 'email') {
    emailCountdown.value = 60
    if (emailTimer) clearInterval(emailTimer)
    emailTimer = setInterval(() => {
      if (emailCountdown.value > 0) emailCountdown.value--
      else { clearInterval(emailTimer); emailTimer = null }
    }, 1000)
  } else {
    phoneCountdown.value = 60
    if (phoneTimer) clearInterval(phoneTimer)
    phoneTimer = setInterval(() => {
      if (phoneCountdown.value > 0) phoneCountdown.value--
      else { clearInterval(phoneTimer); phoneTimer = null }
    }, 1000)
  }
}

async function sendEmailCode() {
  if (emailSending.value || emailCountdown.value > 0) return
  if (!emailForm.email) { toast.error('请输入邮箱'); return }
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(emailForm.email)) { toast.error('请输入有效的邮箱地址'); return }
  emailSending.value = true
  try {
    await updateEmail({ email: emailForm.email })
    toast.success('验证码已发送，请查收')
    startContactCountdown('email')
  } catch {
    // 拦截器已提示
  } finally {
    emailSending.value = false
  }
}

async function sendPhoneCode() {
  if (phoneSending.value || phoneCountdown.value > 0) return
  if (!phoneForm.phone) { toast.error('请输入手机号'); return }
  if (!/^1[3-9]\d{9}$/.test(phoneForm.phone)) { toast.error('请输入有效的手机号'); return }
  phoneSending.value = true
  try {
    await updatePhone({ phone: phoneForm.phone })
    toast.success('验证码已发送，请查收')
    startContactCountdown('phone')
  } catch {
    // 拦截器已提示
  } finally {
    phoneSending.value = false
  }
}

async function updateEmailFn() {
  if (emailLoading.value) return
  if (!emailForm.email) { toast.error('请输入邮箱'); return }
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(emailForm.email)) { toast.error('请输入有效的邮箱地址'); return }
  if (!/^\d{6}$/.test(emailForm.code)) { toast.error('请输入新邮箱收到的6位数字验证码'); return }
  if (emailIdentityMode.value === 'code' && !/^\d{6}$/.test(emailForm.identityCode)) { toast.error('请输入身份验证码'); return }
  emailLoading.value = true
  try {
    await updateEmail({ email: emailForm.email, code: emailForm.code, ...emailIdentityPayload(emailForm) })
    toast.success('邮箱修改成功')
    await userStore.checkLoginState()
    emailForm.email = ''
    emailForm.code = ''
    emailForm.password = ''
    emailForm.identityCode = ''
  } catch {
    // 拦截器已提示
  } finally {
    emailLoading.value = false
  }
}

async function updatePhoneFn() {
  if (phoneLoading.value) return
  if (!phoneForm.phone) { toast.error('请输入手机号'); return }
  if (!/^1[3-9]\d{9}$/.test(phoneForm.phone)) { toast.error('请输入有效的手机号'); return }
  if (!/^\d{6}$/.test(phoneForm.code)) { toast.error('请输入新手机号收到的6位数字验证码'); return }
  if (phoneIdentityMode.value === 'code' && !/^\d{6}$/.test(phoneForm.identityCode)) { toast.error('请输入身份验证码'); return }
  phoneLoading.value = true
  try {
    await updatePhone({ phone: phoneForm.phone, code: phoneForm.code, ...phoneIdentityPayload(phoneForm) })
    toast.success('手机号修改成功')
    await userStore.checkLoginState()
    phoneForm.phone = ''
    phoneForm.code = ''
    phoneForm.password = ''
    phoneForm.identityCode = ''
  } catch {
    // 拦截器已提示
  } finally {
    phoneLoading.value = false
  }
}

// 密码强度
function calculatePasswordStrength(pwd) {
  if (!pwd) return 0
  let s = 0
  if (pwd.length >= 8) s += 25
  else if (pwd.length >= 6) s += 15
  if (/\d/.test(pwd)) s += 25
  if (/[a-z]/.test(pwd)) s += 25
  if (/[A-Z]/.test(pwd) || /[^a-zA-Z0-9]/.test(pwd)) s += 25
  return Math.min(s, 100)
}
// 强度文案 / 颜色：供修改密码表单使用
function strengthText(value) {
  if (value < 25) return '弱'
  if (value < 50) return '一般'
  if (value < 75) return '良好'
  return '强'
}
function strengthClass(value) {
  if (value < 25) return 'danger'
  if (value < 50) return 'warning'
  if (value < 75) return 'info'
  return 'success'
}
/**
 * 新密码校验，返回空字符串表示通过
 *
 * 规则与后端 passwordWeakMessage（app/transport/api/controller/users-identity.go）保持一致：
 * 前端先拦一道省一次往返，但真正的把关在后端（接口可以被直接调用）。
 */
function checkNewPassword(value, oldPassword = '') {
  if (!value) return '请输入新密码'
  if (value.length < CONST.PWD_MIN) return `密码长度不能少于${CONST.PWD_MIN}位`
  if (value.length > 20) return '密码长度不能超过20位'
  if (/\s/.test(value)) return '密码不能包含空格'
  if (/^\d+$/.test(value)) return '密码不能是纯数字，请混合字母或符号'
  if (oldPassword && value === oldPassword) return '新密码不能与当前密码相同'
  return ''
}

// ===== 修改密码 =====
// 记得当前密码时主动更换：必须校验当前密码。
// 忘记密码 / 第三方登录注册（从未设过密码）本页不提供重置入口，需联系管理员。
const pwdLoading = ref(false)
const pwdForm = reactive({ oldPassword: '', password: '', verifyPwd: '' })
const pwdErrors = reactive({ oldPassword: '', password: '', verifyPwd: '' })
const pwdValid = reactive({ oldPassword: false, password: false, verifyPwd: false })

function validateOldPassword() {
  const val = pwdForm.oldPassword
  if (!val) { pwdErrors.oldPassword = '请输入当前密码'; pwdValid.oldPassword = false; return }
  pwdErrors.oldPassword = ''
  pwdValid.oldPassword = true
}

function validateNewPassword() {
  const message = checkNewPassword(pwdForm.password, pwdForm.oldPassword)
  pwdErrors.password = message
  pwdValid.password = !message
  if (!message) validateNewVerifyPwd()
}

function validateNewVerifyPwd() {
  const val = pwdForm.verifyPwd
  if (!val) { pwdErrors.verifyPwd = '请确认新密码'; pwdValid.verifyPwd = false; return }
  if (val !== pwdForm.password) { pwdErrors.verifyPwd = '两次输入的密码不一致'; pwdValid.verifyPwd = false; return }
  pwdErrors.verifyPwd = ''
  pwdValid.verifyPwd = true
}

const pwdStrengthValue = computed(() => calculatePasswordStrength(pwdForm.password))
const pwdStrengthWidth = computed(() => `${pwdStrengthValue.value}%`)
const pwdStrengthText = computed(() => strengthText(pwdStrengthValue.value))
const pwdStrengthClass = computed(() => strengthClass(pwdStrengthValue.value))

function handleChangePasswordSubmit() {
  validateOldPassword()
  validateNewPassword()
  validateNewVerifyPwd()
  if (!pwdValid.oldPassword || !pwdValid.password || !pwdValid.verifyPwd) {
    toast.warning('请检查表单填写是否正确')
    return
  }
  doChangePassword()
}

async function doChangePassword() {
  pwdLoading.value = true
  try {
    await changePassword({ old_password: pwdForm.oldPassword, password: pwdForm.password })
    toast.success('密码修改成功')
    pwdForm.oldPassword = ''
    pwdForm.password = ''
    pwdForm.verifyPwd = ''
    pwdErrors.oldPassword = ''
    pwdErrors.password = ''
    pwdErrors.verifyPwd = ''
    // 改密会让全部旧会话失效并签发当前设备的新会话，刷新会话列表的「当前设备」标记
    loadSessions()
  } catch {
    // 错误已由拦截器提示（如「密码错误！」「新密码不能与当前密码相同！」）
  } finally {
    pwdLoading.value = false
  }
}

// ===== 账号注销 =====
// ===== 注销账户 =====
// 页尾折叠区：默认收起，避免危险操作常驻在视线里
const destroyZoneOpen = ref(false)
const destroyVisible = ref(false)
const destroyLoading = ref(false)
const destroyError = ref('')
const destroyForm = reactive({ code: '', password: '', source: '' })
const codeCountdown = ref(0)
let codeTimer = null

function openDestroy() {
  destroyForm.code = ''
  destroyForm.password = ''
  destroyForm.source = ''
  destroyError.value = ''
  destroyVisible.value = true
}

function closeDestroy() {
  if (destroyLoading.value) return
  destroyVisible.value = false
  if (codeTimer) {
    clearInterval(codeTimer)
    codeTimer = null
  }
  codeCountdown.value = 0
}

function startCodeCountdown() {
  codeCountdown.value = CONST.CODE_COOLDOWN
  codeTimer = setInterval(() => {
    codeCountdown.value--
    if (codeCountdown.value <= 0) {
      clearInterval(codeTimer)
      codeTimer = null
    }
  }, 1000)
}

async function sendDestroyCode() {
  destroyError.value = ''
  try {
    await destroySendCode()
    toast.success('验证码已发送，请查收手机或邮箱')
    startCodeCountdown()
  } catch {
    // 拦截器已提示
  }
}

async function submitDestroy() {
  destroyError.value = ''
  if (!destroyForm.code) {
    destroyError.value = '请输入验证码'
    return
  }
  if (!destroyForm.password) {
    destroyError.value = '请输入当前登录密码'
    return
  }
  destroyLoading.value = true
  try {
    await destroy(destroyForm.code, destroyForm.password, destroyForm.source || 'default')
    userStore.clear()
    toast.success('账号已注销')
    router.replace('/')
  } catch (e) {
    destroyError.value = e?.response?.data?.msg || '注销失败，请检查验证码与密码'
  } finally {
    destroyLoading.value = false
  }
}

function fetchUserInfo() {
  const u = userStore.user
  if (u) {
    currentAccount.value = u.account || ''
    // 联系方式：预填当前已绑定的邮箱 / 手机号，便于直接改绑
    emailForm.email = u.email || ''
    phoneForm.phone = u.phone || ''
  }
}

onMounted(() => {
  fetchUserInfo()
  loadOauthMine()
  loadAccountRule()
  loadSessions()
  loadTwoFactor()
})
// 刷新页面时 user 可能晚于组件挂载，登录态就绪后补填一次
watch(() => userStore.user?.id, () => {
  fetchUserInfo()
  loadSessions()
  loadTwoFactor()
})
onUnmounted(() => {
  if (codeTimer) clearInterval(codeTimer)
  if (emailTimer) clearInterval(emailTimer)
  if (phoneTimer) clearInterval(phoneTimer)
  stopAccountIdentityVerify()
  stopEmailIdentityVerify()
  stopPhoneIdentityVerify()
})
</script>

<style scoped>
.block-title {
  font-size: 16px;
  font-weight: 600;
  margin-bottom: 16px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--border-soft);
}
/* ===== 账号注销：页尾折叠区 ===== */
.danger-zone {
  padding: 0;
  overflow: hidden;
  border-color: color-mix(in srgb, var(--danger) 32%, transparent);
}
.danger-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
  padding: 15px 18px;
  border: none;
  background: transparent;
  color: var(--danger);
  font-family: inherit;
  font-size: 14px;
  font-weight: 600;
  text-align: left;
  cursor: pointer;
  transition: background-color var(--dur) var(--ease);
}
.danger-head:hover {
  background: color-mix(in srgb, var(--danger) 6%, transparent);
}
.danger-head-text {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.danger-caret {
  font-size: 12px;
  transition: transform var(--dur) var(--ease);
}
.danger-zone.is-open .danger-caret {
  transform: rotate(180deg);
}
.danger-body {
  padding: 14px 18px 18px;
  border-top: 1px dashed color-mix(in srgb, var(--danger) 30%, transparent);
}
.danger-body .danger-tip {
  margin-bottom: 14px;
}
/* 卡片标题后的补充说明（如「手机号|邮箱设置」的用途说明） */
.title-tip {
  margin-left: 8px;
  font-size: 12px;
  font-weight: 400;
  color: var(--text-muted);
}
.security-wrap {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
/* ===== 安全概览 ===== */
.overview-card .block-title.is-flat {
  margin: 0 0 4px;
  padding: 0;
  border: none;
  font-size: 15px;
}
.overview-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}
.overview-desc {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-muted);
}
.overview-tone {
  flex-shrink: 0;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}
.overview-tone.is-good {
  background: var(--accent-soft);
  color: var(--success);
}
.overview-tone.is-warn {
  background: var(--gold-soft);
  color: var(--warning);
}
.overview-list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}
.overview-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 2px;
  border-top: 1px dashed var(--border-soft);
}
.overview-item:first-child {
  border-top: none;
}
.overview-ico {
  width: 34px;
  height: 34px;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-sm);
  background: var(--accent-soft);
  color: var(--primary-deep);
  font-size: 15px;
}
.overview-ico.is-off {
  background: var(--bg-muted);
  color: var(--text-light);
}
.overview-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.overview-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}
.overview-value {
  font-size: 12px;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.overview-value.is-off {
  color: var(--warning);
}
.overview-ok {
  flex-shrink: 0;
  font-size: 16px;
  color: var(--success);
}
/* 从概览跳转过来时闪一下，明确「就是要改这个卡片」 */
.is-flash {
  animation: card-flash 1.2s var(--ease);
}
@keyframes card-flash {
  0% {
    box-shadow: 0 0 0 0 var(--accent-glow);
  }
  30% {
    box-shadow: 0 0 0 3px var(--accent-glow);
  }
  100% {
    box-shadow: 0 0 0 0 transparent;
  }
}
.input-row {
  display: flex;
  gap: 8px;
}
.input-row .input {
  flex: 1;
}
/* 验证码按钮文案会随倒计时变长（60秒后重试），别让它把输入框挤没 */
.input-row .btn {
  flex-shrink: 0;
  white-space: nowrap;
}
/* ===== 联系方式（邮箱 / 手机号改绑）===== */
.contact-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
  align-items: start;
}
.sub-title {
  font-size: 14px;
  font-weight: 600;
  margin: 0 0 12px;
  padding-bottom: 8px;
  border-bottom: 1px solid var(--border-soft);
}
@media (max-width: 768px) {
  .contact-grid {
    grid-template-columns: 1fr;
  }
}
.edit-box {
  margin-top: 12px;
  padding: 16px;
  background: var(--bg-muted);
  border-radius: var(--radius);
}
.warn-tip {
  font-size: 13px;
  color: var(--danger);
  margin: 0 0 12px;
}
.btn-row {
  display: flex;
  gap: 8px;
}
.label-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}
.label-row .form-label {
  margin-bottom: 0;
}
.switch-link {
  padding: 0;
  border: none;
  background: none;
  font-size: 12px;
  color: var(--primary);
  cursor: pointer;
}
.switch-link:hover {
  text-decoration: underline;
}
.field-tip {
  margin-top: 6px;
  font-size: 12px;
  color: var(--text-muted);
}
.password-strength {
  margin-top: 4px;
}
.strength-head {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  margin-bottom: 6px;
}
.strength-text.danger { color: var(--danger); }
.strength-text.warning { color: var(--warning); }
.strength-text.info { color: var(--primary); }
.strength-text.success { color: var(--success); }
.strength-bar {
  height: 6px;
  background: var(--bg-muted);
  border-radius: calc(var(--radius-xs) / 2);
  overflow: hidden;
}
.strength-fill {
  height: 100%;
  border-radius: calc(var(--radius-xs) / 2);
  transition: width 0.3s;
}
.strength-fill.danger { background: var(--danger); }
.strength-fill.warning { background: var(--warning); }
.strength-fill.info { background: var(--primary); }
.strength-fill.success { background: var(--success); }

/* 安全提示条目不多但都很短：大屏分两列，别拉成一条长长的竖列表 */
.tip-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 10px 20px;
}
.tip-list li {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-soft);
}
.tip-list li i {
  flex-shrink: 0;
  margin-top: 2px;
  color: var(--text-light);
}
.danger-tip {
  font-size: 13px;
  color: var(--text-muted);
  margin-bottom: 16px;
  padding: 12px;
  background: color-mix(in srgb, var(--danger) 8%, transparent);
  border-radius: var(--radius);
}

/* 注销确认弹层 */
.modal-mask {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.45);
  backdrop-filter: blur(3px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
  padding: 16px;
}
.modal-box {
  width: 100%;
  max-width: 420px;
  /* 弹窗底色用卡片色：用页面底色会在遮罩上显得「凹进去」 */
  background: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 24px;
  box-shadow: var(--shadow-md);
}
.modal-title {
  font-size: 17px;
  font-weight: 600;
  color: var(--danger);
  margin-bottom: 12px;
}
.modal-warn {
  font-size: 13px;
  color: var(--text-soft);
  line-height: 1.6;
  margin: 0 0 16px;
}
.modal-warn strong { color: var(--danger); }
.field {
  margin-bottom: 14px;
}
.field label {
  display: block;
  font-size: 13px;
  font-weight: 500;
  margin-bottom: 6px;
  color: var(--text);
}
.code-row {
  display: flex;
  gap: 8px;
}
.code-row .input { flex: 1; }
.field-hint {
  display: block;
  font-size: 12px;
  color: var(--text-muted);
  margin-top: 6px;
}
.form-error {
  font-size: 13px;
  color: var(--danger);
  margin: 4px 0 14px;
}
.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 8px;
}
.spinner {
  display: inline-block;
  width: 12px;
  height: 12px;
  border: 2px solid color-mix(in srgb, var(--primary-contrast, #fff) 40%, transparent);
  border-top-color: var(--primary-contrast, #fff);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
  margin-right: 6px;
  vertical-align: -2px;
}
@keyframes spin {
  to { transform: rotate(360deg); }
}

/* ===== 第三方账号绑定 ===== */
.oauth-tip {
  margin: -4px 0 14px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-muted);
}
.oauth-loading {
  display: flex;
  align-items: center;
  font-size: 13px;
  color: var(--text-muted);
}
/* 本页 .spinner 是给危险按钮用的白圈，浅色卡片上要换成主题色 */
.oauth-loading .spinner {
  border-color: var(--border);
  border-top-color: var(--primary);
}
.oauth-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
}
.oauth-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 0;
  border-top: 1px solid var(--border-soft);
}
.oauth-item:first-child {
  border-top: none;
  padding-top: 0;
}
.oauth-brand-icon {
  width: 26px;
  flex-shrink: 0;
  font-size: 20px;
  text-align: center;
  color: var(--text);
}
.oauth-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.oauth-name {
  font-size: 14px;
  color: var(--text);
}
/*
 * 绑定状态：只用颜色 + 小圆点区分，不加底色胶囊，避免和右侧按钮抢视觉。
 * 已绑定走成功色，未绑定保持辅助色（默认继承 --text-light）。
 */
.oauth-state {
  margin-left: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--text-light);
}
.oauth-state::before {
  content: '';
  display: inline-block;
  width: 6px;
  height: 6px;
  margin-right: 4px;
  border-radius: 50%;
  background: currentColor;
  vertical-align: 1px;
}
.oauth-state.is-bound {
  color: var(--success);
}
.oauth-sub {
  font-size: 12px;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* ===== 双因素认证（2FA） ===== */
.tf-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 20px;
  padding: 12px 14px;
  margin-bottom: 16px;
  border-radius: var(--radius-sm);
  background: var(--bg-muted);
  font-size: 12px;
  color: var(--text-soft);
}
.tf-stats i {
  margin-right: 4px;
  color: var(--primary);
}
.tf-actions {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 16px;
  margin-bottom: 16px;
}
.tf-action .input-row {
  margin-top: 6px;
}
.tf-codes {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  margin-top: 8px;
}
.tf-codes code {
  padding: 5px 6px;
  text-align: center;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  background: var(--bg-muted);
  border-radius: var(--radius-sm);
}
.tf-devices {
  padding-top: 14px;
  border-top: 1px solid var(--border-soft);
}
.tf-device-list {
  list-style: none;
  padding: 0;
  margin: 10px 0 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.tf-device-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
}
.tf-device-name {
  font-size: 13px;
  font-weight: 500;
  word-break: break-all;
}

/* ===== 登录会话 ===== */
.session-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}
.session-title {
  margin-bottom: 0;
  padding-bottom: 0;
  border-bottom: none;
}
.session-desc {
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-muted);
}
.session-head .btn {
  flex-shrink: 0;
}
.session-loading {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 18px 0;
  font-size: 13px;
  color: var(--text-muted);
}
.session-empty {
  margin: 0;
  padding: 20px 0;
  font-size: 13px;
  color: var(--text-muted);
  text-align: center;
}
.session-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.session-item {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px;
  background: var(--bg-muted);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius);
}
.session-item.is-current {
  background: var(--bg-card);
  border-color: var(--accent-ring);
}
.session-icon {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 50%;
  background: var(--bg-card);
  color: var(--primary);
  font-size: 16px;
  box-shadow: var(--shadow-sm);
}
.session-item.is-current .session-icon {
  background: var(--primary-soft);
  color: var(--primary-deep);
}
.session-main {
  flex: 1;
  min-width: 0;
}
.session-device {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 8px;
}
.session-device-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
}
.session-current {
  padding: 1px 8px;
  border-radius: 999px;
  background: var(--primary-soft);
  color: var(--primary-deep);
  font-size: 11px;
  font-weight: 600;
  line-height: 1.7;
}
.session-meta {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px 16px;
  margin: 0;
}
.session-meta-row {
  display: flex;
  align-items: baseline;
  gap: 2px;
  min-width: 0;
  font-size: 12px;
  line-height: 1.6;
}
.session-meta-row dt {
  flex-shrink: 0;
  color: var(--text-muted);
}
.session-meta-row dd {
  margin: 0;
  min-width: 0;
  color: var(--text-soft);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
/* 原始 UA 通常较长：占满整行，悬停可看完整值 */
.session-meta-agent {
  grid-column: 1 / -1;
}
.session-kick {
  flex-shrink: 0;
  align-self: center;
}
@media (max-width: 640px) {
  .session-head {
    flex-direction: column;
    align-items: stretch;
  }
  .session-head .btn {
    align-self: flex-start;
  }
  .session-item {
    flex-wrap: wrap;
  }
  .session-main {
    flex-basis: calc(100% - 50px);
  }
  .session-meta {
    grid-template-columns: minmax(0, 1fr);
  }
  .session-meta-agent {
    grid-column: auto;
  }
  .session-kick {
    margin-left: 50px;
  }
}
</style>
