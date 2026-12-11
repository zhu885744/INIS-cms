import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import path from 'path'

/**
 * 后台独立构建（admin）
 *
 * - 入口：admin.html → /src/admin/main.js
 * - 产物：admin-dist/（由构建脚本拷到仓库根 admin/dist，供后端内嵌 / 托管到 /admin）
 * - base：'/admin/'，静态资源落在 /admin/static/*，与主题的 /static/* 完全隔离
 *
 * 站点构建见 vite.config.js；两边共享 src/api、src/stores、src/utils、组件，
 * 但路由与入口各自独立，站点构建不会引用 views/admin。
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
      alias: {
        '@': path.resolve(import.meta.dirname, './src')
      }
    },
    // 后台不需要站点的 favicon / og-cover / runtime-config 拷贝，
    // 避免把主题公共资源重复打进后台产物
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
        '/theme-custom.css': {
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
      outDir: 'admin-dist',
      assetsDir: 'static',
      sourcemap: false,
      chunkSizeWarningLimit: 600,
      emptyOutDir: true,
      rollupOptions: {
        input: path.resolve(import.meta.dirname, 'admin.html'),
        output: {
          manualChunks(id) {
            if (id.includes('highlight.js')) return 'highlight'
            if (id.includes('markdown-it')) return 'markdown'
            return undefined
          }
        }
      }
    }
  }
})
