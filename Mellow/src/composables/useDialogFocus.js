import { nextTick, onBeforeUnmount, ref, toValue, watch } from 'vue'

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])'
].join(',')

/**
 * 弹窗键盘行为：Tab 焦点环绕、ESC 关闭、打开聚焦、关闭后恢复焦点、锁背景滚动。
 *
 * 用法：把 container ref 绑到弹窗的根元素，visible 为可见状态，onClose 为关闭回调。
 *
 * @param {Object} options
 * @param {import('vue').Ref<boolean>} options.visible 弹窗可见状态
 * @param {import('vue').Ref<HTMLElement|null>} options.container 弹窗根元素 ref
 * @param {() => void} options.onClose 请求关闭时调用（可在内部判断 loading 等状态）
 * @param {string} [options.initialSelector] 优先聚焦的选择器（如登录弹窗聚焦账号输入框）
 * @param {boolean} [options.lockScroll=true] 是否锁定 body 滚动
 */
export function useDialogFocus({ visible, container, onClose, initialSelector = '', lockScroll = true }) {
  const restoreRef = ref(null)
  let previousOverflow = ''

  function focusable() {
    if (!container.value || typeof container.value.querySelectorAll !== 'function') return []
    return Array.from(container.value.querySelectorAll(FOCUSABLE_SELECTOR)).filter(
      (el) => el.offsetParent !== null || el === document.activeElement
    )
  }

  function onKeydown(event) {
    if (!toValue(visible)) return
    if (event.key === 'Escape') {
      event.preventDefault()
      onClose()
      return
    }
    if (event.key !== 'Tab') return

    const items = focusable()
    if (!items.length) {
      event.preventDefault()
      return
    }
    const first = items[0]
    const last = items[items.length - 1]
    const active = document.activeElement
    // 焦点在弹窗之外（或到达边界）时，把它拉回弹窗内形成焦点环
    if (event.shiftKey && (active === first || !container.value.contains(active))) {
      event.preventDefault()
      last.focus()
    } else if (!event.shiftKey && (active === last || !container.value.contains(active))) {
      event.preventDefault()
      first.focus()
    }
  }

  watch(
    visible,
    async (val) => {
      if (val) {
        restoreRef.value = document.activeElement
        if (lockScroll) {
          previousOverflow = document.body.style.overflow
          document.body.style.overflow = 'hidden'
        }
        document.addEventListener('keydown', onKeydown)
        await nextTick()
        const items = focusable()
        const preferred = initialSelector ? items.find((el) => el.matches(initialSelector)) : null
        ;(preferred || items[0])?.focus()
      } else {
        document.removeEventListener('keydown', onKeydown)
        if (lockScroll) document.body.style.overflow = previousOverflow
        const restore = restoreRef.value
        restoreRef.value = null
        if (restore && typeof restore.focus === 'function') {
          // 等离场过渡开始、弹窗从焦点序列移除后再还焦点，避免被抢回去
          nextTick(() => restore.focus?.())
        }
      }
    },
    { immediate: true }
  )

  onBeforeUnmount(() => {
    document.removeEventListener('keydown', onKeydown)
    if (lockScroll && toValue(visible)) document.body.style.overflow = previousOverflow
  })
}
