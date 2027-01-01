# app.toml 配置

## 一、文件位置与生成/生效方式

| 项目 | 说明 |
| :--- | :--- |
| 运行文件 | `config/app.toml` |
| 模板来源 | `theme/config/app.toml`（同时内置于 `app/facade/template.go` 的 `TempApp`） |
| 生成方式 | 启动时由 `app/facade/bootstrap.go` 的 `ensureBootstrap()` 补齐；**已存在的文件不会被覆盖**（`ensureConfigFile()`：不存在才写）。单独拷二进制到服务器、config 目录整份缺失时也会按模板生成。 |
| 生效方式 | 文件顶部注明「修改此文件建议重启服务」。`port`、`installed`、`token_name`、`[socket]` 等启动期读取的项需重启才完整生效；`[notification].retention_days` 由配置文件监听热更新，`[system.cors]` 由中间件每次请求实时读取，这两段经后台接口保存后**无需重启、即时生效**。手工改文件后一律建议重启，避免监听时序与启动期读取不一致。 |

> 安装状态口径：`[app].installed = true` **且** `config/database.toml` 存在才算已安装，缺一都会被判为未安装并引导到 `/install`。老站点没有 `installed` 键时回退兼容 `install.lock` 是否存在。

## 二、完整字段表

字段全部来自 `theme/config/app.toml` 模板（含其注释）与 `app/transport/api/controller/toml.go` 的读写逻辑。默认值即模板中的取值。

### [app] 基础配置

| 段.字段 | 类型 | 默认值 | 用途 | 备注 |
| :--- | :--- | :--- | :--- | :--- |
| `app.installed` | bool | `false` | 安装状态 | `false` 时站点与接口被引导到安装向导 `/install`；安装向导最后一步置 `true`。需重装时改回 `false` 且要求 `config/database.toml` 存在，改完重启。 |
| `app.port` | int | `8642` | 项目运行端口 | 仅启动期读取，修改必须重启。 |
| `app.debug` | bool | `false` | 调试模式 | 模板标注「别乱改」类基础项，建议随重启生效。 |
| `app.token_name` | string | `"INIS_LOGIN_TOKEN"` | 前台登录 token 名称 | 模板提示「别乱改，别作死」。 |
| `app.admin_token_name` | string | `"INIS_ADMIN_TOKEN"` | 后台管理会话 cookie 名 | 与前台 token 分开存，前台登录态泄露也换不到后台入口。 |
| `app.theme_ignore_prefix` | string | `"/api,/dev,/socket,/assets,/static"` | 主题路由回退（history 模式 SPA）时忽略的路径前缀 | 多个用英文逗号分隔；`/assets` 是后端静态资源，`/static` 是主题构建产物。 |
| `app.domain` | string | `""` | 站点地址（邮件正文链接等，如 `https://blog.example.com`） | **留空**则用最近一次请求的 Host 自动推导（含后台任务发出的邮件）；前端与接口不同域时必须显式配置。 |
| `app.trusted_proxies` | string | `"127.0.0.1,::1"` | 可信代理（Nginx / CDN 回源地址） | 多个用英文逗号分隔，支持 CIDR。只有来自这些地址的请求，`X-Forwarded-For` / `X-Real-IP` 才被当作真实客户端 IP；留空不信任任何代理，填 `*` 信任所有（不推荐）。 |
| `app.url` | string | `"博客链接"` | RSS 配置：博客链接 | 模板占位值，需按实际站点修改。 |
| `app.name` | string | `"博客名称"` | RSS 配置：博客名称 | 模板占位值。 |
| `app.description` | string | `"博客简介"` | RSS 配置：博客简介 | 模板占位值。 |

### [socket] 实时连接配置

| 段.字段 | 类型 | 默认值 | 用途 | 备注 |
| :--- | :--- | :--- | :--- | :--- |
| `socket.enabled` | bool | `true` | WebSocket 总开关 | 见下方「关键注意事项」：`false` 时 `/socket` 直接返回 503。读取用底层 viper 的 `SocketEnabled()`，避免 `false` 被当成空值回退成 `true`。 |
| `socket.debug` | bool | `false` | 开启调试日志 | 同为 bool 项，按底层值读取。 |
| `socket.ping_timeout` | int | `120` | 心跳超时（秒） | 这么久收不到 pong 就断开；ping 间隔为其 90%。 |
| `socket.write_timeout` | int | `10` | 单次写超时（秒） | — |
| `socket.enable_origin_check` | bool | `true` | 是否校验跨域来源 | 留空（不校验）时需谨慎；见 `allowed_origins`。 |
| `socket.allowed_origins` | array | `[]` | 允许的跨域来源 | 留空表示只允许同源；跨域部署时把前端来源逐个写上，或写 `"*"` 放行全部。 |
| `socket.max_message_size` | int | `1048576` | 最大消息大小（字节） | 同时作为连接读取上限。 |
| `socket.max_connections` | int | `0` | 全站并发连接上限 | `0` 表示不限（防 fd 被打满）。 |
| `socket.max_connections_per_ip` | int | `10` | 每个 IP 最大连接数 | — |
| `socket.max_messages_per_minute` | int | `100` | 每分钟最大消息数 | — |
| `socket.compress` | bool | `true` | permessage-deflate 压缩 | 文本消息省带宽，浏览器自动协商。 |
| `socket.ack_timeout` | int | `10` | ACK 超时时间（秒） | — |
| `socket.max_retries` | int | `3` | 消息重试次数 | — |
| `socket.offline_msg_ttl` | int | `300` | 离线消息过期时间（秒） | — |
| `socket.max_offline_msgs` | int | `100` | 离线消息最大数量 | — |
| `socket.reconnect_timeout` | int | `30` | 重连超时时间（秒） | — |
| `socket.enable_ip_ban` | bool | `false` | 是否启用 IP 临时封禁 | — |
| `socket.ip_ban_threshold` | int | `3` | IP 连续超限几次后临时封禁 | — |
| `socket.ip_ban_duration` | int | `300` | IP 临时封禁时长（秒） | — |
| `socket.status_interval` | int | `3` | 系统状态推送间隔（秒） | 无管理员在线时跳过采集。 |
| `socket.status_count_cache` | int | `5` | 各表数据量与缓存探测的缓存时间（秒） | — |

### [stats] 数据统计配置

| 段.字段 | 类型 | 默认值 | 用途 | 备注 |
| :--- | :--- | :--- | :--- | :--- |
| `stats.sample_interval` | int | `60` | 资源采样间隔（秒），用于 CPU/内存/磁盘 阈值判定（后台「数据统计」页资源告警） | 不落库，无人查看时也持续采样。 |

### [notification] 通知配置

| 段.字段 | 类型 | 默认值 | 用途 | 备注 |
| :--- | :--- | :--- | :--- | :--- |
| `notification.retention_days` | int | `30` | 通知保留天数 | 已读通知与广播通知超过该天数后自动清理。读取缺省 30；后台保存时要求 `> 0`。 |

### [system.cors] 跨域配置

| 段.字段 | 类型 | 默认值 | 用途 | 备注 |
| :--- | :--- | :--- | :--- | :--- |
| `system.cors.enabled` | bool | `true` | 是否启用 CORS | 读接口直接读底层 viper，避免 `false` 被回退成 `true`；中间件每次请求读取，保存后即时生效。 |
| `system.cors.allowed_origins` | string | `"http://localhost:3000,http://127.0.0.1:3000"` | 允许的源列表 | 多个源用英文逗号分隔；后台保存时会整理去重，**不允许包含 `*`**（携带凭证时浏览器会拒绝通配符）。 |
| `system.cors.allowed_methods` | string | `"GET, POST, PATCH, PUT, DELETE, OPTIONS"` | 允许的 HTTP 方法 | — |
| `system.cors.allowed_headers` | string | `"X-Khronos, X-Gorgon, X-Argus, X-Ss-Stub, Token, Authorization, i-api-key, Content-Type, If-Match, If-Modified-Since, If-None-Match, If-Unmodified-Since, X-CSRF-TOKEN, X-Requested-With"` | 允许的 HTTP 头 | — |
| `system.cors.exposed_headers` | string | `"Content-Type, Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers"` | 暴露的 HTTP 头 | — |
| `system.cors.allow_credentials` | bool | `true` | 是否允许携带凭证 | 同为 bool 项，读写走底层值，保存后即时生效。 |
| `system.cors.max_age` | int | `1800` | 预检请求的缓存时间（秒） | 后台保存时要求 `> 0`。 |
| `system.cors.default_origin` | string | `"http://localhost:8642"` | 默认的源 | 当请求源不在白名单中时使用；读接口缺省为 `""`，模板值为上述地址。 |

## 三、后台对应设置入口或接口

完整接口定义见 [TOML配置接口.md](../api/站点配置 接口文档.md)（controller：`app/transport/api/controller/toml.go`，路由前缀 `/api/toml/`）。

| 配置项 | 接口 | 说明 |
| :--- | :--- | :--- |
| `[notification]` | `GET /api/toml/notification`（接口 6）、`PUT /api/toml/notification`（接口 29） | 读写 `retention_days`；PUT 要求 `> 0`，保存后热更新无需重启。 |
| `[system.cors]` | `GET /api/toml/cors`、`PUT /api/toml/cors` | controller 已实现（`getCors` / `putCors`）；PUT 只改 `[system.cors]` 段，已有键替换整行并保留行尾注释、缺失键按固定顺序补到段末，段外内容原样保留；中间件每次请求读取，保存后即时生效。 |
| `[app]` / `[socket]` / `[stats]` | 无对应后台接口 | 只能通过修改 `config/app.toml` 配置，修改后建议重启服务。 |

## 四、关键注意事项

1. **`trusted_proxies` 与 CDN**：默认只信任本机（`127.0.0.1,::1`，同机 Nginx）。只有列在此处的代理地址，其 `X-Forwarded-For` / `X-Real-IP` 才会被采信。用 CDN 时必须把 CDN 回源地址段加进来，否则所有访客会被识别成同一个节点 IP，**一起触发限流**。留空表示不信任任何代理；填 `*` 表示信任所有，不推荐。
2. **`domain` 留空行为**：留空时用最近一次请求的 Host 自动推导链接（包括后台任务发出的邮件）。前端与接口不同域（前后端分离部署）时必须显式配置完整站点地址，否则邮件里的链接会指向错误域名。
3. **socket 关闭的影响**：`[socket].enabled = false` 时不再接受 WebSocket 连接，`/socket` 直接返回 503；前端私信 / 群聊 / 实时统计会自动停用并显示「实时连接已关闭」提示。适合低配机器、或反向代理配不好 WebSocket 时一键降级——消息仍可用 HTTP 拉取。
4. **bool 项的 `false` 陷阱**：`enabled`、`debug`、`allow_credentials` 等开关，读取时都直接走底层 viper 用 nil 判断键是否存在，避免工具库把 `false` 当空值回退成默认值 `true`（CORS 的 `getCors`、`SocketEnabled()` 均是为此设计）。
5. **`installed` 与数据库配置联动**：把 `installed` 改回 `false` 只能重启重装的一半——`config/database.toml` 缺失时同样判为未安装；两者缺一都会被引导到安装向导。
6. **CORS 保存校验**：后台保存时 `max_age` 必须大于 0，`allowed_origins` 不能含 `*`（携带凭证时浏览器会拒绝通配符），否则返回 400 且不写盘。
