# app 目录分层说明

后端按「基础设施 → 数据 → 公共能力 → 平台服务 → 接入」四层组织。层级越靠下越稳定，依赖只允许向下。

```
app/
├── facade/              基础设施层：DB / Cache / Session / Storage / 配置 / 日志 / 邮件 / 审核 / 备份
│                        （路径保持不变：.goreleaser.yaml 通过 -X inis/app/facade.Version 注入版本）
├── model/               数据层：表结构、CRUD、业务规则、Init*() 播种与 InitTable() 注册表
├── common/              公共能力层
│   ├── middleware/      全局中间件：CORS / QPS / IP / WAF / TLS / 日志 / 参数 / 安装引导
│   └── validator/       按资源分派的参数校验（NewValid）
├── service/             平台服务层
│   ├── mcp/             MCP 协议与 <resource>_api 动态工具
│   ├── timer/           定时任务（gocron）
│   └── search/          搜索实现
└── transport/           接入层
    ├── api/             HTTP API：controller / middleware / route
    ├── dev/             安装向导与开发信息
    ├── index/           首页探测路由
    └── socket/          WebSocket 实时通道：controller / middleware / route
```

依赖方向：`transport → service → common → model → facade`。`model` 不 import `transport` / `service`，需要 websocket 推送时由 `socket/controller` 在 `init()` 注入回调（见 `model/audit.go`、`model/chat_notification.go`）。

## 为什么大包仍保持平铺

Go 的目录即包：把 `controller`、`model`、`facade` 再拆子目录会让大量包内未导出符号（如 `base`、`InitTable()`、`AuditPassed`）被迫导出，牵一发动全身。因此大包内部改用「业务域索引」定位文件，不拆包。

- 控制器域索引：`transport/api/controller/README.md`（与 `registry.go` 分组一致）
- 模型域索引：`model/README.md`
- 基础设施职责索引：`facade/README.md`

## 新增一个功能的标准步骤

1. `model/` 建表结构体并在 `InitTable()`（`model/base.go`）按依赖顺序注册 `Init*()`；新表默认 AutoMigrate。
2. `transport/api/controller/` 建控制器，在 `allow` 白名单映射方法；参数化复用走 `Kind` 字段（`IpRule` / `Docs`）。
3. `transport/api/controller/registry.go` 按业务域注册键 —— 路由和 MCP 工具会自动同步生成，无需再改 `route/app.go`。
4. `common/validator/` 补参数校验（如需要）。
5. `model/auth-rules.go` 补权限规则、`model/auth-pages.go` 补后台页面权限（如需要）；注意接口规则变更需重启后端生效。
6. 如需定时任务放 `service/timer/run.go`，如需实时推送在 `transport/socket/controller` 注册回调。
7. 前端按域放 `Mellow/src/views/<domain>` 与 `admin/src/views/<domain>`，路由保持 URL 不变。
8. `CHANGELOG.md` 按新增 / 优化 / 修复简写一条。
9. 验证：`go build ./...`、`go vet ./...`、`go test ./...`，以及 `npm --prefix Mellow run build`、`npm --prefix admin run build`。

## 裁剪核心站时的入口

注册表 `transport/api/controller/registry.go` 已按业务域分组，可作为功能开关先整块移除；再同步清理 `model/base.go` 的 `InitTable()`、`model/auth-rules.go` 种子规则、`service/timer/` 任务与前端路由。整层不需要时（例如不要 MCP 或 WebSocket），可直接删 `service/mcp/` 或 `transport/socket/` 及其在 `main.go` 的引用。
