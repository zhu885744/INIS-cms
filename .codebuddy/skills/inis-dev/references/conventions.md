# 项目约定与常见坑

## 编码约定

- 表单控件统一使用 `FormInput`、`FormSelect`、`FormTextarea`、`FormCheckbox` 等 `Form*` 组件；不要写原生 `input`、`textarea`、`select`。
- 文档正文只存原始内容，由前端 markdown-it 渲染；后端不要生成 `content_html` / `toc`。
- 新能力优先复用现有体系，不另造并行概念。处罚、名单、定价、权限等先查现有表与配置。
- 付费配置挂在单个商品上，不做全站统一套餐。
- `CHANGELOG.md` 每条改动一行，分“新增 / 优化 / 修复”，不写实现细节。
- 未经允许不要提交 Git。

## 前端边界

- Mellow 是网页主题，admin 是管理后台；后台页面只在 admin，不要写进 Mellow。
- inis-cms 已弃用并被 gitignore，不要动。
- inis-app 是独立仓库，不在本仓库内；其移动端与 Mellow 视觉保持一致，复用 Mellow 的 token / px 样式与 `bi` 图标，不自造 Tailwind 风格。
- inis-app 正在迁移 uni-app x，动手前先切换到该仓库并读其 `docs/uni-app-x-migration.md`。
- 实况 / 视频默认不自动播放，灯箱等媒体预览只显示封面，点按钮才播。
- 图床 `img*.zhuxu.asia` 无 CORS，canvas 导出像素会被污染；不要指望直接读取图片像素。

## 认证与系统页

- `/auth/*` 与 `/install` 是系统页，由 admin 提供；主题不得覆盖。
- Mellow 不注册 `login` 命名路由，也不要用 `router.push({ name: 'login' })`；统一 `openAuth('login', { redirect })`。
- 401 / 退出登录统一打开主题认证弹窗；后台会话过期走密码弹窗，不再弹“登录已过期”。
- 登录后是否整页刷新按目标应用决定：`/admin/**` 与站点路径都要确保由正确的 bundle 加载，避免显示默认主题。

## 主题与后台

- 主题预览图统一为根目录 `screenshot.png`，后台通过 `/theme-preview/:key` 读取。
- 主题设置值按主题 key 存在 `theme_settings`；`component` 类型目前只支持 `sidebar`。
- 后台菜单设置同时写 `menu_groups` 与 `custom_menus`；主菜单由主题实现决定如何展示。
- 后台「个性侧边栏」不是系统配置分页，而是 Mellow 主题设置表单里的内嵌编辑器。

## 常见坑

- Vite 配置不要依赖 `__dirname`，使用 `import.meta.dirname`。
- `assetsDir` 必须是 `static`，否则与后端 `/assets` 冲突。
- `vue`、`pinia`、`vue-router` 必须 `dedupe`，否则两份 Pinia 导致 `useStore()` 拿到 `undefined`。
- admin 生产 `base` 是 `/admin/`；本地 dev 必须视为 `/`，否则 `/auth/login` 被 Vite base 拦截。
- 后台 dev 代理必须改写 `Origin` 匹配后端 `Host`，否则 `/api/comm/login` 返回 403「跨站请求被拒绝」。
- `/auth`、`/install` 属于系统页，API 默认同源；不要用打包时的 `VITE_API_URI` 打到旧域名。
- 安装向导完成后必须清理本地残留登录态，否则第一次进首页会弹“登录状态异常”。
- 安装接口已安装后必须拒绝写入；`init-db`、`lock` 都要做前置校验。
