# 仓库结构与边界

## 顶层目录

- `app/`：Go 后端。接口在 `app/transport/api/controller`，业务在 `app/model`，配置与启动在 `config/`、`app/facade/`。
- `Mellow/`：站点前台主题，Vue 3 + Vite，独立 npm workspace；只维护站点页面、用户中心、创作中心与认证弹窗。
- `admin/`：管理后台，Vue 3 + Vite，独立 npm workspace；提供 `/admin/**`、系统认证页 `/auth/**`、安装向导 `/install`。
- `adminui/`、`theme/`：由构建脚本同步的静态产物目录，供后端内嵌或直接读取，不应手写。
- `themes/<key>/`：外部主题包目录。`themes/Cardify` 是独立嵌套 git 仓库，主仓库提交不会包含它的改动。
- `inis-app`：独立 git 仓库，不在本仓库内，正在迁移 uni-app x；需要改动时先切换到该仓库并读其 `docs/uni-app-x-migration.md`。

根 `package.json` 的 workspaces 只有 `Mellow` 和 `admin`。不存在根 `shared/`，不存在 `@shared` 别名；两个前端工程的公共代码各自维护在自身 `src` 下。

## 系统页归属

`/auth/login`、`/auth/register`、`/auth/forgot`、`/auth/oauth`、`/install` 是系统级页面，由 admin 工程产物提供，随后端一起发布。任何前台主题都不得注册或覆盖这些路径。

后台路由见 `admin/src/router.js`：

- `/auth` 父路由使用独立认证布局，不需要后台会话。
- `/install` 使用安装向导页面。
- `/admin/**` 才走后台权限守卫。

后端 `config/app.go` 的 `NoRoute` 优先调用 `adminui.Serve()`，再交给主题静态资源；`adminui.Serve()` 覆盖 `/admin`、`/auth`、`/install` 三类前缀。

## 认证与会话

- 统一登录在 `/auth/login` 完成；有后台页面权限的账号登录时后端同时签发前台 token 与后台 `INIS_ADMIN_TOKEN`。
- 后台会话过期时由 `X-Requested-With: inis-admin` 触发 `401 auth:admin`，前端弹密码框重签，不跳独立登录页。
- Mellow 没有独立认证页，全局挂载 `<AuthDialog />`；所有登录 / 注册入口调用 `openAuth(...)`。
- 主题可以自带登录弹窗或自有路径的认证页，但不能使用 `/auth/*` 与 `/install`。

## API 地址

主题调用后端 API 的统一规范见 `docs/主题API规范.md`：禁止硬编码域名，统一走运行时配置 + request 封装 + `{code,data,msg}` 响应约定。

前端运行时 API 地址由各工程 `src/utils/runtimeConfig.js` 解析：

1. `window.__INIS_CONFIG__.apiUri` 运行时覆盖；
2. 系统页（`/admin`、`/auth`、`/install`）默认同源；
3. 其它页面才回落到打包时的 `VITE_API_URI`。

本地开发两个 Vite 服务端口：Mellow `5173`，admin `5174`，后端默认 `8642`。dev proxy 处理 `/api`、`/dev` 等路径；后台请求的 `Origin` 代理头必须与 `Host` 匹配，否则后端同源校验返回 403。

## 主题包契约

有效主题目录：

```text
themes/<key>/
├── theme.json
├── screenshot.png      # 可选预览图
└── dist/
    ├── index.html      # 必须存在
    └── static/...
```

`theme.json` 支持 `name`、`version`、`description`、`author`、`entry`、`settings`。`settings` 描述主题设置表单，字段类型包括 `text`、`textarea`、`number`、`switch`、`select`、`color`、`link`、`component`。`auth_pages` 已废弃，不影响系统页。

主题包管理与预览图读取见 `theme/packs.go`、`theme/install.go`；后台设置入口见 `admin/src/views/ThemePacks.vue`。

## 菜单与主题设置数据

- 菜单组存 `config` 表 `Mellow_functions` 的 `menu_groups`；主菜单组拍平成 `custom_menus` 供主题渲染。
- 主题设置值存 `Mellow_functions.theme_settings[主题 key]`。
- 个性侧边栏是内置 `component: "sidebar"` 编辑器，嵌在 Mellow 主题设置表单里。
