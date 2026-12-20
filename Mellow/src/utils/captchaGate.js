/**
 * 安全验证网关（全局单例）
 *
 * 为什么要有这一层：命中安全验证场景时后端返回
 * code=428 + { need_captcha: true, captcha: { type, token, ... } }。这个信号可能出现在
 * 登录 / 注册 / 找回密码 / 改绑邮箱手机号 / 注销 / 进后台等任意入口，
 * 如果每个调用方都自己弹一次验证，就会散落一堆重复逻辑。
 *
 * 于是：request.js 的响应拦截器统一识别 need_captcha → 调用这里的 requestCaptcha
 * → 由 App.vue 挂载的 <SliderCaptcha> / <ImageCaptcha> 弹窗完成交互
 * → 拦截器拿到票据后自动重放原请求。业务代码完全不需要感知验证的存在。
 *
 * 题型由后端 428 响应的 captcha.type 决定（slider / image），这里按 type 分发到对应弹窗；
 * 老后端没带 type 时按 slider 处理，保证向后兼容。
 *
 * 注意：这里不 import 任何业务模块，避免与 request.js 形成循环依赖。
 */

const handlers = Object.create(null)

/** 注册某类验证弹窗的实现（由对应组件在挂载时调用） */
export function registerCaptchaHandler(type, handler) {
  handlers[type] = handler
}

/** 注销（组件卸载时调用，避免持有已销毁组件的引用） */
export function unregisterCaptchaHandler(type) {
  delete handlers[type]
}

/**
 * 请求用户完成一次安全验证
 * @param {object} challenge 后端下发的题目 { type, token, ... }
 * @returns {Promise<{token: string, value: number|string}|null>} 用户取消或组件未挂载时返回 null
 */
export function requestCaptcha(challenge) {
  const type = challenge?.type || 'slider'
  const handler = handlers[type]
  if (typeof handler !== 'function') {
    return Promise.resolve(null)
  }
  return Promise.resolve(handler(challenge)).catch(() => null)
}

/** 兼容旧调用：滑块题专用 */
export function requestSliderCaptcha(challenge) {
  return requestCaptcha({ ...(challenge || {}), type: 'slider' })
}

/** 兼容旧注册 API（SliderCaptcha 若仍调用旧名也能工作） */
export function registerSliderHandler(handler) {
  registerCaptchaHandler('slider', handler)
}

export function unregisterSliderHandler() {
  unregisterCaptchaHandler('slider')
}
