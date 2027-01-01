import { devService } from '@/api/request.js'

/**
 * 安装向导接口（后端 app/transport/dev/controller/install.go）
 *
 * 走 devService（不带 /api 前缀）：未安装时 /api 会被 Install 中间件整体拦住（412），
 * 而这些接口正是用来完成安装的，所以必须绕开；装好之后它们自己也会返回 412。
 *
 * 请求体统一用 JSON 对象：devService 实例的默认头就是 application/json，
 * 若改用 URLSearchParams，axios 会带出「头是 JSON、体是表单」的错配
 * （它对 URLSearchParams 用的是 setContentType(..., false)，不会覆盖实例默认头），
 * 后端按 JSON 解析失败 → 全部参数静默丢失，表现为「username 不能为空！」。
 *
 * 安装令牌（token）：未安装时后端会校验 install_token，远程与本机一律需要；
 * 只有令牌无法落盘（只读文件系统）时才降级为仅允许本机直连。令牌在服务端启动日志里打印，
 * 由安装页填写后随每个请求发送（见 installGuard）。
 */

const BASE = '/dev/install'

// installHeaders - 安装令牌请求头（token 为空时不下发，交后端按令牌 / 降级规则判断）
const installHeaders = (token) => (token ? { 'X-Install-Token': String(token) } : {})

/** 安装状态：data 为 true 表示已完成安装（见 facade.Installed） */
export const installCheck = (token) => devService.get(`${BASE}/check`, { headers: installHeaders(token) })

/** 运行环境信息（系统 / 架构 / Go 版本 / 程序版本 / CPU 核数），用于安装向导第一步展示 */
export const installInfo = (token) => devService.get(BASE, { headers: installHeaders(token) })

/** 写入数据库配置（生成 config/database.toml） */
export const installConnectDB = (data, token) =>
  devService.post(`${BASE}/connect-db`, { ...data }, { headers: installHeaders(token) })

/**
 * 初始化数据表，并按安装页填写的账号密码创建超级管理员
 * data: { admin_account, admin_password }
 */
export const installInitDB = (data, token) =>
  devService.post(`${BASE}/init-db`, { ...data }, { headers: installHeaders(token) })

/** 完成安装：写入 installed = true，并作废安装令牌 */
export const installLock = (token) => devService.post(`${BASE}/lock`, {}, { headers: installHeaders(token) })
