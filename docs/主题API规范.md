# INIS 主题 API 调用规范

本文是 `themes/<key>/` 下所有前台主题调用后端接口时的统一约定。目标是让主题可以在不同域名、反代、单文件部署场景下正常工作，而不把 API 地址、登录态或错误码写死在页面里。

## 1. 地址规范

### 1.1 不得硬编码后端域名

主题代码里禁止出现：

```js
axios.get('https://xxx.com/api/article/all')
```

统一使用运行时解析出的 API 根地址：

1. `window.__INIS_CONFIG__.apiUri`（运行时配置，优先级最高）
2. 打包时 `VITE_API_URI`（仅在主题静态资源单独托管时使用）
3. 空字符串：同源部署，直接用 `/api`

参考实现：`Mellow/src/utils/runtimeConfig.js`。

```js
// 正确：由统一 request 封装处理 baseURL
const res = await request.get('/article/all', { params: { page: 1 } })
```

- `/api/**`：业务接口
- `/dev/**`：安装向导 / 运行环境接口，不带 `/api`
- `/socket`：WebSocket
- `/assets`：后端保留静态路径，主题产物必须放 `static/`

### 1.2 本地开发代理

主题 dev server 只代理路径，不把 API 域名写进页面请求：

```js
proxy: {
  '/api': { target: VITE_API_URI, changeOrigin: true },
  '/dev': { target: VITE_API_URI, changeOrigin: true },
  '/socket': { target: SOCKET_URI, ws: true, changeOrigin: true }
}
```

后台类请求需要同步改写 `Origin`，否则 `authAdmin()` 的同源校验会返回 403「跨站请求被拒绝」。

## 2. 请求封装规范

每个主题必须有且只有一个统一请求封装，例如 `src/utils/request.js` 或 `src/api/request.js`：

- 基于 axios / fetch 创建单例
- `baseURL` 来自运行时配置
- `withCredentials: true`
- 统一注入 `Authorization`
- 统一处理 `{ code, data, msg }`
- 统一处理 401 / 403 / 404 / 412 / 428
- 组件里不直接写 `axios.get('/api/...')`

目录建议：

```text
src/
├── utils/request.js        # 唯一请求实例与拦截器
├── utils/runtimeConfig.js  # API 根地址解析
└── api/
    ├── article.js          # 一个 controller 一个文件
    ├── comment.js
    ├── user.js
    └── config.js
```

API 模块只暴露语义函数：

```js
export const getArticles = (params) => request.get('/article/all', { params })
export const createArticle = (data) => request.post('/article/create', data)
```

不要在各页面里散落 controller/method 字符串。

## 3. 接口命名与方法

后端统一形如：

```text
/api/{controller}/{method}
```

常见读接口用 `GET`：

- `all`：列表
- `one`：详情
- `count`：数量
- `column`：单列
- `sum` / `min` / `max`：聚合

常见写接口按接口文档使用 `POST` / `PUT` / `DELETE`：

- `create` / `update` / `save`
- `remove` / `delete`
- `restore`
- `clear`
- `audit` / `sign` / `like` 等业务动作

**不要猜方法。** 以 `docs/API docs/<controller>.md` 为准；文档没写时先看 Mellow 的 `src/api/` 对应封装。

## 4. 参数规范

- 分页：`page`、`limit`
- 排序：`order`，如 `create_time desc`
- 字段裁剪：`field`，多字段逗号分隔；列表不要请求 `content` 等大字段
- 条件：`where`
- 回收站：`onlyTrashed: true`
- 管理端视角：`scope: 'admin'`，仅 root 生效
- ID 集合：query 用逗号分隔字符串；JSON body 用数组

示例：

```js
await request.get('/article/all', {
  params: {
    page: 1,
    limit: 15,
    field: 'id,title,create_time,views',
    order: 'create_time desc'
  }
})
```

## 5. 响应规范

后端统一返回：

```json
{
  "code": 200,
  "data": {},
  "msg": "请求成功！"
}
```

约定：

- `200` / `201`：成功
- `204`：无数据（不是错误）
- `400` / `403` / `404`：业务或权限错误
- `401` / `412`：未登录 / 登录态失效
- `428` + `need_captcha`：需要先过滑块，再由拦截器重放

主题应该：

- 在 request 层先判断 `code`，页面只处理 `data`
- `msg` 直接用于用户提示，不自行翻译
- 对 `204` 返回空数据，不触发错误提示
- 对 401 打开主题自己的认证弹窗或跳系统 `/auth/login`
- 对 428 走统一滑块流程，不在业务页面里处理

## 6. 登录态规范

- 前台 token cookie：`INIS_LOGIN_TOKEN`
- localStorage 兜底：`mellow_token`
- 请求头：`Authorization: <token>`，**不要加 `Bearer `**
- `withCredentials: true`
- 登录 / 注册 / 验证码 / 找回密码接口不得携带残留 token
- 后台会话 `INIS_ADMIN_TOKEN` 是 HttpOnly，前端拿不到，也不要尝试读取
- 主题只能调用站点 API；后台管理接口由 admin 工程使用

`@/api/comm.js` 中的 `AUTH_ENDPOINTS` 模式可以直接复用。

## 7. 静态资源与图片

后端返回的图片 / 附件地址可能是相对路径，统一用 `getFullUrl()` 补全：

```js
import { getFullUrl } from '@/utils/runtimeConfig'

const avatar = getFullUrl(user.avatar)
```

不要假设所有图片都在同一个 CDN；`img*.zhuxu.asia` 不提供 CORS，不能用于 canvas 像素读取。

## 8. 主题设置与站点配置

主题读取自己的设置值：

```js
const settings = siteStore.config?.theme_settings?.[THEME_KEY] || {}
```

如需直接取配置：

```js
GET /api/config/one?key=Mellow_functions
```

写入主题设置时使用统一 config API，并合并最新配置，避免覆盖其它字段：

```js
saveConfig('Mellow_functions', {
  ...latest,
  theme_settings: {
    ...(latest.theme_settings || {}),
    [THEME_KEY]: nextSettings
  }
})
```

## 9. 错误、加载与缓存

- 列表接口用 `AbortController` 或请求序号丢弃过期响应
- 重复请求使用 dedupe / cache，避免同一次加载触发多份 `config/one`
- 错误提示只在 request 层或页面顶层出现一次
- 上传 / 删除 / 审核等变更后统一刷新列表与统计
- 不要把用户信息、token、后台权限快照写进主题本地缓存长期保存

## 10. WebSocket

WebSocket 地址由 `SOCKET_URI` 决定：

- 同源部署：自动使用 `wss(s)://当前域名/socket`
- 独立后端：在运行时配置里写 `socketUri`
- 不要在主题代码里写死 `wss://xxx.com/socket`

## 11. 发布前自检

- [ ] 主题代码里没有硬编码后端域名
- [ ] 所有 `/api` 请求都经过统一 request 封装
- [ ] 匿名接口不带旧 Authorization
- [ ] 图片地址经过 `getFullUrl`
- [ ] 列表字段使用 `field` 裁剪
- [ ] 错误码由 request 层统一处理
- [ ] 主题设置读取 `theme_settings[主题 key]`
- [ ] dev 代理与生产同源两种场景都验证过
