#!/usr/bin/env node
/**
 * 构建站点主题（Mellow）与管理后台（admin）两个前端产物，并同步到 embed 目录（GoReleaser 的 before hook）。
 *
 * 为什么需要这一步：
 *   - theme/theme_embed.go 用 //go:embed all:dist 把 theme/dist 打进二进制；
 *   - adminui/admin_embed.go 用 //go:embed all:dist 把 adminui/dist 打进二进制。
 * GoReleaser 只负责 go build，不会自己跑前端构建；没有这一步 -tags embed 会直接编译失败。
 *
 * 前端是根目录 npm workspace（Mellow / admin / shared），一次 install 装齐，
 * 构建时用 `npm run build -w <workspace>`。
 *
 * 用法：
 *   node scripts/prepare-frontend.mjs               # 构建 + 同步（CI / 本地发布用）
 *   node scripts/prepare-frontend.mjs --skip-build  # 只同步已有的 Mellow/dist、admin/dist
 */
import { execFileSync, execSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const siteBuildDir = resolve(root, 'Mellow', 'dist')
const adminBuildDir = resolve(root, 'admin', 'dist')
const themeEmbedDir = resolve(root, 'theme', 'dist')
const adminEmbedDir = resolve(root, 'adminui', 'dist')
const skipBuild = process.argv.includes('--skip-build')

function run(command, args, cwd) {
  console.log(`[goreleaser] $ ${command} ${args.join(' ')}`)
  // Windows 上 npm 是 npm.cmd：必须经 shell 解析；其它平台直接 execFile，
  // 避免 Node 对「shell:true + args 数组」报 DEP0190
  if (process.platform === 'win32') {
    execSync(`${command} ${args.join(' ')}`, { cwd, stdio: 'inherit' })
  } else {
    execFileSync(command, args, { cwd, stdio: 'inherit' })
  }
}

if (!skipBuild) {
  if (!existsSync(resolve(root, 'node_modules'))) {
    run('npm', ['ci', '--no-fund', '--no-audit'], root)
  }
  run('npm', ['run', 'build', '-w', 'Mellow'], root)
  run('npm', ['run', 'build', '-w', 'admin'], root)
}

if (!existsSync(resolve(siteBuildDir, 'index.html'))) {
  console.error('[goreleaser] 没找到 Mellow/dist/index.html，站点前端没有构建成功，终止打包')
  process.exit(1)
}
if (!existsSync(resolve(adminBuildDir, 'index.html'))) {
  console.error('[goreleaser] 没找到 admin/dist/index.html，后台前端没有构建成功，终止打包')
  process.exit(1)
}

// 清空再拷：目录里可能残留上一次的产物，会被 //go:embed all:dist 一起打进去
rmSync(themeEmbedDir, { recursive: true, force: true })
mkdirSync(themeEmbedDir, { recursive: true })
cpSync(siteBuildDir, themeEmbedDir, { recursive: true })

rmSync(adminEmbedDir, { recursive: true, force: true })
mkdirSync(adminEmbedDir, { recursive: true })
cpSync(adminBuildDir, adminEmbedDir, { recursive: true })

console.log(`[goreleaser] 站点产物已同步到 ${themeEmbedDir}`)
console.log(`[goreleaser] 后台产物已同步到 ${adminEmbedDir}`)
