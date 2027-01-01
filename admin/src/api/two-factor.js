import { call } from './request'

// ===== 双因素认证（2FA / TOTP） =====
// 状态与管理接口需登录；setup-start / setup-confirm / verify 支持凭一次性挑战票据访问

export const getTwoFactorStatus = () =>
  call('two-factor', 'status', { method: 'GET', config: { silent: true, dedupe: false } })

export const twoFactorSetupStart = (ticket = '') =>
  call('two-factor', 'setup-start', { method: 'POST', data: ticket ? { ticket } : {} })

export const twoFactorSetupConfirm = (data) =>
  call('two-factor', 'setup-confirm', { method: 'POST', data })

export const twoFactorVerify = (data) =>
  call('two-factor', 'verify', { method: 'POST', data })

export const twoFactorDisable = (code) =>
  call('two-factor', 'disable', { method: 'POST', data: { code } })

export const twoFactorRegenerateRecovery = (code) =>
  call('two-factor', 'recovery', { method: 'POST', data: { code } })

export const getTrustedDevices = () =>
  call('two-factor', 'devices', { method: 'GET', config: { silent: true, dedupe: false } })

export const revokeTrustedDevice = (data) =>
  call('two-factor', 'device-revoke', { method: 'POST', data })

export const adminResetTwoFactor = (uid) =>
  call('two-factor', 'admin-reset', { method: 'POST', data: { uid } })
