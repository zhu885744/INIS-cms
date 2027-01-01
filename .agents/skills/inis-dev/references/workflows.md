# 开发与验证流程

## 安装依赖

根目录一次安装 Mellow / admin 两个 workspace 的依赖：

```bash
npm install
```

不要在项目子目录保留独立 `node_modules`，否则 vue / pinia 可能各打两份，运行时报 `_s is undefined`。

## 本地开发

```bash
npm run dev          # Mellow，http://localhost:5173
npm run dev:admin    # admin，http://localhost:5174
go run main.go       # 后端，默认 http://localhost:8642
```

admin 的 Vite `base` 在开发时为 `/`，生产时为 `/admin/`。本地开发 `/auth/*`、`/install` 也要能命中 admin dev server 的 SPA 回退。

## 构建与产物同步

```bash
npm run build -w Mellow
npm run build -w admin
npm run build:all
node scripts/prepare-frontend.mjs --skip-build
```

`prepare-frontend.mjs --skip-build` 只同步产物到 `theme/dist` 与 `adminui/dist`。后端内嵌构建使用：

```bash
go build -tags embed -o inis main.go
```

不带 `-tags embed` 时 `go run main.go` 直接读磁盘上的 `theme/dist`、`adminui/dist`。

## 后端验证

```bash
gofmt -l <改动的 go 文件>
go build ./...
go test ./...
```

安装向导相关改动至少运行：

```bash
go test ./app/transport/dev/... ./theme
```

## 前端验证

- `npm run build -w Mellow`：站点主题与认证弹窗。
- `npm run build -w admin`：后台、系统认证页、安装向导。
- 改动登录跳转、401、退出登录后，手工验证：游客访问 `/admin/dashboard` → `/auth/login` → 登录后回后台；后台会话过期 → 密码弹窗重签。
- 改动菜单 / 主题设置后，验证后台「主题管理 → 设置」以及前台导航读取。
- 改动安装向导后，验证邮箱必填、管理员创建、lock 前超管校验，以及安装后安装接口不可再用。

## 提交规则

未经用户明确允许，不执行 `git add`、`git commit`、`git push`。只做修改、验证、报告 `git status`。

用户明确要求提交时，`CHANGELOG.md` 必须已按“新增 / 优化 / 修复，一条一行”记录。
