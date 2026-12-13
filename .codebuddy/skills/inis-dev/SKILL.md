---
name: inis-dev
description: This skill should be used when developing, debugging, or extending the INIS repository, including the Go backend, Mellow site theme, admin console, external theme packages; inis-app is a separate repository and is referenced only for API contracts. It supplies repository boundaries, system-page contracts, build commands, project conventions, and common pitfalls for safe second development.
---

# INIS 项目开发入口

## 使用时机

在收到与 INIS 仓库相关的开发、排错、重构、二次开发任务时使用本 skill，尤其是涉及以下目录或能力时：

- Go 后端：`app/`、`config/`、`facade`、`model`、`controller`
- 站点主题：`Mellow/`
- 管理后台：`admin/`、`adminui/`
- 外部主题包：`themes/<key>/`
- 移动端：`inis-app` 是独立仓库，不在本仓库内
- 统一认证、安装向导、主题设置、菜单设置、构建发布

## 标准工作流

1. **先定位任务落点。** 根据用户需求判断属于后端、Mellow、admin、外部主题还是 inis-app；不要把后台页面写进 Mellow，也不要把移动端任务落到 Mellow。inis-app 任务需先切换到它的独立仓库。落点不确定时先查 `references/architecture.md`。
2. **改动 Mellow 或 admin 前，先加载 vuejs-ai skills。** 至少读取 `vue-best-practices`；涉及 Pinia、路由、composable 时分别加载 `vue-pinia-best-practices`、`vue-router-best-practices`、`create-adaptable-composable`。
3. **读项目文档入口。** 优先读 `README.md` 与 `docs/` 下对应专题文档；不要凭历史记忆判断当前结构。
4. **遵守系统页边界。** `/auth/login`、`/auth/register`、`/auth/forgot`、`/auth/oauth`、`/install` 由 admin 产物提供，前台主题不得覆盖；Mellow 的认证体验只用 `<AuthDialog />` 弹窗。
5. **按目录约定改代码。** 表单控件统一使用 `Form*` 组件；文档正文只存原文，由前端渲染；公共能力优先复用现有体系。
6. **完成验证。** 后端执行 `go build ./...`；前端执行对应 `npm run build -w Mellow` / `npm run build -w admin`；产物同步使用 `node scripts/prepare-frontend.mjs --skip-build`。
7. **记录变更。** 在 `CHANGELOG.md` 的“新增 / 优化 / 修复”段落按“一条一行”补简短说明。
8. **不要擅自提交 Git。** 未经用户明确说“提交 / commit / push”，不要执行 `git add`、`git commit`、`git push`；可以修改文件、运行验证、查看 `git status` 并报告未提交改动。

## 快速约定

- 根 npm workspace 只有 `Mellow` 与 `admin`；没有根 `shared/`，也没有 `@shared` 别名。两个工程各自维护 `src` 下的 api / stores / utils / components。
- admin 生产 `base: '/admin/'`，本地开发 `base: '/'`；系统页 API 默认同源，运行时可用 `window.__INIS_CONFIG__` 覆盖。
- Mellow 认证只走弹窗；前台所有登录 / 注册入口调用 `openAuth(...)`。
- 主题包由 `theme.json` + `dist/index.html` + 可选 `screenshot.png` 组成；`settings` 描述主题设置表单；`auth_pages` 已废弃。
- 菜单设置存 `Mellow_functions.menu_groups`，主菜单同步拍平到 `custom_menus` 供主题读取。
- 安装向导管理员邮箱必填、昵称可选；安装接口在已安装后必须拒绝写入。

## 参考资料

- `references/architecture.md`：仓库结构、边界、系统页与数据流
- `references/workflows.md`：开发 / 构建 / 部署 / 验证命令
- `references/conventions.md`：编码约定、产品规则与常见坑
