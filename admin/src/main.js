import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import 'bootstrap-icons/font/bootstrap-icons.css'
import '@/shared/assets/styles.css'
import { useUserStore } from '@/shared/stores/user'
import { useThemeStore } from '@/shared/stores/theme'
import { initTheme } from '@/shared/utils/theme-runtime'
import { setAppRouter } from '@/shared/router/registry'

/**
 * 后台独立入口
 *
 * 与站点入口（src/main.js）分开构建：站点是「默认主题」，后台是核心管理端。
 * 两边共享 api / stores / utils / 表单组件，但路由实例必须各用各的，
 * 所以这里先注册后台 router，再初始化 store（见 router/registry.js）。
 */

const app = createApp(App)
const pinia = createPinia()

// 后台的 /auth/* 跳转已由 router.js 的全局守卫整页交给站点，这里不再重复安装认证兜底
setAppRouter(router, { authFallback: false })

app.use(pinia)
app.use(router)

// 主题配色与站点一致：先应用本地缓存避免闪烁，再拉服务端最新值
initTheme()
useThemeStore().init()

// 恢复登录态；后台权限由守卫里的 checkLoginState 以服务端结果为准
const userStore = useUserStore()
userStore.restore()

app.mount('#app')
