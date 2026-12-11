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
| `auth_pages` | 是否自带**完整**的 `/auth/*` 认证页（登录 / 注册 / 找回密码 / 第三方回调），默认 `false` |

约束与行为：

- 压缩包根目录或唯一一层子目录里要有 `theme.json`，产物目录里要有 `index.html`；
  不允许绝对路径、`..`、符号链接，包体 ≤32MB，解压总量 ≤256MB
- 启用后由后端 `NoRoute` 按「当前启用主题」取文件（`theme.Lookup`），前台刷新即生效；
  主题里没有的文件会回退到内置 Mellow（favicon、占位图这类可省略）
- 认证页不是可选项：`theme.json` 没写 `auth_pages: true` 时，`/auth/login`、`/auth/register`、
  `/auth/forgot`、`/auth/oauth` 的入口 HTML 一律由内置主题提供（URL 不变，登录态与接口一致）。
  主题想自定义登录注册页，必须实现这些路由并在清单里声明 `"auth_pages": true`
- 主题只实现了部分认证页（比如只有登录）：点注册 / 找回密码时会自动整页跳到同一地址，
  由后端回退内置主题，不会落到主题自己的 404。这层兜底由 `setAppRouter(router)` 自动安装，
  主题入口没用它时手动调用 `installAuthRouteFallback(router)`（都在 `@shared/auth` 里）
- 后台 `/admin` 固定由 `adminui` 产物托管，与主题无关；安装完成前一律使用内置主题，
  因为 `/install` 只存在于 Mellow 产物里
- 「主题配色」（`SYSTEM_THEME`）与主题包无关：设计 token 换肤对任何主题都生效

### 认证钩子（@shared/auth）

登录 / 注册 / 找回密码的逻辑与界面都在 `shared/auth/`，主题按需取用，
不必重写接口调用、验证码倒计时、token 持久化与登录后回跳。

主题工程需与 Mellow 同构：`@shared` 指向仓库根目录的 `shared/`（见 `Mellow/vite.config.js`）。

**方式 A：零界面，弹层内置（推荐）**

```vue
<!-- App.vue：整个应用挂一次 -->
<AuthDialog />
```

```js
import { useAuth } from '@shared/auth'

const { openAuth } = useAuth()
openAuth('login', { redirect: route.fullPath }) // 登录
openAuth('register')                            // 注册
openAuth('forgot')                              // 找回密码
```

`/auth/*` 路由不存在时，`shared/api/request.js` 的 401 / 退出登录也会自动打开这个弹层，
主题不需要再注册登录路由。

**方式 B：保留独立页面**

```js
import { authPages } from '@shared/auth'
import AuthLayout from '@shared/layouts/AuthLayout.vue'

{ path: '/auth', component: AuthLayout, children: [...authPages] }
```

路由名为 `login` / `register` / `forgot`，路径可用 `AUTH_PATHS` 取。
用了这种方式，`theme.json` 记得声明 `"auth_pages": true`；只用弹层则保持默认 `false`。

**方式 C：只复用逻辑，自己写界面**

```js
import { useLogin, useRegister, useResetPassword } from '@shared/auth'

const { account, password, loading, loginByPassword } = useLogin()
const { form, sendCode, submit } = useRegister()
const { step, form, sendCode, nextStep, submit } = useResetPassword()
```

`useLogin` 支持 `password` / `code` 两种方式（`loginMode` + `loginByPassword` / `loginByCode`），
`useRegister` 返回 `notice`（后台开启人工审核时的提示），`useResetPassword` 的 `step` 表示「验证身份 / 设置新密码」。

**方式 D：单独使用现成表单**

`LoginPanel` / `RegisterPanel` / `ForgotPanel` 可直接放进自己的弹窗或页面；
传 `inline` 后成功后只发 `success` 事件，不会自动跳转。三者都会在「登录 ↔ 注册 ↔ 找回密码」之间发 `switch` 事件。

界面使用 `shared/assets/styles.css` 里的设计 token（`--bg-card`、`--text`、`--primary`、`--radius-lg` 等），
主题沿用 Mellow 的 token 即可直接得到配套的浅色 / 深色样式。


分类、标签、文章等路径规范
/archives/:id    文章详情
/:key            独立页面
/category/:key   分类详情
/tag/:key        标签详情


表情包渲染规范
/api/attachment/emoji   后端提供的表情包列表api
需要按照下面规范，后端才能渲染表情
[emoji:表情链接]