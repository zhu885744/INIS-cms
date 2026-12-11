import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import path from 'path'

/**
 * 管理后台（独立工程）
 *
 * - 入口：index.html → /src/main.js
 * - 产物：dist/（构建脚本拷到仓库根 adminui/dist，供后端内嵌 / 托管到 /admin）
 * - base：'/admin/'，静态资源落在 /admin/static/*，与主题的 /static/* 完全隔离
 * - 共享代码在 ../shared（api / stores / utils / 通用组件），@ 只指向本工程 src
 *
 * 站点与主题见 ../Mellow，两边互不打包对方的代码。
 */
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const API_URI = env.VITE_API_URI || 'https://zhuxu.asia'
  const SOCKET_URI = env.VITE_SOCKET || 'wss://zhuxu.asia/socket'

  const socketTarget = (() => {
    try {
      const url = new URL(SOCKET_URI, 'https://placeholder.local')
      const secure = url.protocol === 'wss:' || url.protocol === 'https:'
      return `${secure ? 'wss:' : 'ws:'}//${url.host}`
    } catch {
      return 'wss://zhuxu.asia'
    }
  })()

  return {
    plugins: [vue()],
    base: '/admin/',
    resolve: {
      // 同站点：只允许解析到工作区根 node_modules 的同一份 vue / pinia
      dedupe: ['vue', 'pinia', 'vue-router', 'vue-demi', '@vue/devtools-api'],
      alias: {
        '@': path.resolve(import.meta.dirname, './src'),
        '@shared': path.resolve(import.meta.dirname, '../shared')
      }
    },
    // 后台不需要站点的 favicon / og-cover / runtime-config 拷贝
    publicDir: false,
    server: {
      port: 5174,
      host: '0.0.0.0',
      proxy: {
        '/api': {
          target: API_URI,
          changeOrigin: true,
          cookieDomainRewrite: '',
          cookiePathRewrite: '/'
        },
        '/assets': {
          target: API_URI,
          changeOrigin: true,
          cookieDomainRewrite: '',
          cookiePathRewrite: '/'
        },
        '/socket': {
          target: socketTarget,
          ws: true,
          changeOrigin: true
        },
        '/dev': {
          target: API_URI,
          changeOrigin: true,
          cookieDomainRewrite: '',
          cookiePathRewrite: '/'
        }
      }
    },
    build: {
      outDir: 'dist',
      assetsDir: 'static',
      sourcemap: false,
      chunkSizeWarningLimit: 600,
      emptyOutDir: true,
      rollupOptions: {
        input: path.resolve(import.meta.dirname, 'index.html'),
        output: {
          manualChunks(id) {
            // 与站点同一约束：Pinia 只打一份，避免主包 / 异步块各持一个 activePinia
            if (id.includes('node_modules/pinia') || id.includes('node_modules/vue-demi')) return 'pinia'
            if (id.includes('highlight.js')) return 'highlight'
            if (id.includes('markdown-it')) return 'markdown'
            return undefined
          }
        }
      }
    }
  }
})
