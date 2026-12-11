# 前端主题开发及 API 调用规范

## 一、前端主题开发规范

后台管理端（`/admin`）是独立前端工程（`admin/`），与站点主题 `Mellow/`、共用核心 `shared/` 平级，
主题只负责前台页面与 `/install` 安装向导；开发主题时不要引用 `admin/` 或后台路由，
主题产物里也不包含后台页面。

### 主题包（themes/）

主题要能被后台「系统配置 → 主题管理」安装、切换，需要打成 zip：

```text
themes/aurora/
├── theme.json     # 清单
└── dist/          # 前端产物（默认 dist，可在清单用 entry 改名）
    ├── index.html # 必须有
    └── static/...
```

`theme.json` 字段：

| 字段 | 说明 |
| --- | --- |
| `key` | 主题标识，小写字母 / 数字 / 中划线（2-32 位）；缺省时取压缩包根目录名；不能是内置主题的 `mellow` |
| `name` | 显示名称（必填） |
| `version` | 版本号，列表展示与预览图缓存用 |
| `description` / `author` | 列表展示 |
| `preview` | 预览图相对路径（如 `preview.png`），缺省时自动找 `preview.*` |
| `entry` | 产物目录，默认 `dist` |
| `auth_pages` | 是否自带 `/auth/*` 认证页（登录 / 注册 / 找回密码 / 第三方回调），默认 `false` |

约束与行为：

- 压缩包根目录或唯一一层子目录里要有 `theme.json`，产物目录里要有 `index.html`；
  不允许绝对路径、`..`、符号链接，包体 ≤32MB，解压总量 ≤256MB
- 启用后由后端 `NoRoute` 按「当前启用主题」取文件（`theme.Lookup`），前台刷新即生效；
  主题里没有的文件会回退到内置 Mellow（favicon、占位图这类可省略）
- 认证页不是可选项：`theme.json` 没写 `auth_pages: true` 时，`/auth/login`、`/auth/register`、
  `/auth/forgot`、`/auth/oauth` 的入口 HTML 一律由内置主题提供（URL 不变，登录态与接口一致）。
  主题想自定义登录注册页，必须实现这些路由并在清单里声明 `"auth_pages": true`
- 后台 `/admin` 固定由 `adminui` 产物托管，与主题无关；安装完成前一律使用内置主题，
  因为 `/install` 只存在于 Mellow 产物里
- 「主题配色」（`SYSTEM_THEME`）与主题包无关：设计 token 换肤对任何主题都生效

分类、标签、文章等路径规范
/archives/:id    文章详情
/:key            独立页面
/category/:key   分类详情
/tag/:key        标签详情


表情包渲染规范
/api/attachment/emoji   后端提供的表情包列表api
需要按照下面规范，后端才能渲染表情
[emoji:表情链接]