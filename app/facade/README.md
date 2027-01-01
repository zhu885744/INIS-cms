# 基础设施职责索引

本目录是单一 Go 包（`facade`），全局单例与公共基础设施集中于此，路径保持不变（`.goreleaser.yaml` 通过 `-X inis/app/facade.Version` 注入版本，且被全站大量引用）。

| 职责 | 文件 |
| --- | --- |
| 启动与全局配置 | `bootstrap.go`、`app.go`、`const.go`、`var.go`、`toml.go`、`template.go`、`install.go`、`lang.go`、`pagination.go` |
| 数据与缓存 | `db.go`、`mysql.go`、`cache.go`、`session.go`、`search.go` |
| 存储与通信 | `storage.go`、`storage-rule.go`、`storage-dogecloud.go`、`storage-dogecloud_test.go`、`sms.go`、`mail_queue.go`、`webhook.go`、`webhook-queue.go` |
| 安全与审核 | `crypt.go`、`waf.go`、`sensitive.go`、`audit.go`、`audit_baidu.go`、`audit_image.go`、`consistency.go` |
| 运维与工具 | `log.go`、`backup.go`、`comm.go`、`emoji-text.go` |
