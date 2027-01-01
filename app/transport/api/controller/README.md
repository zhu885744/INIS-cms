# 控制器业务域索引

本目录是单一 Go 包（`controller`），不拆子包以免破坏包内未导出符号。API 键的权威分组见 `registry.go`，下表按同一口径索引文件，方便定位与裁剪。

| 业务域 | 文件 |
| --- | --- |
| 底座与辅助 | `base.go`、`registry.go`、`admin-guard.go`、`scope.go`、`search_guard.go`、`privacy.go` |
| 内容与文档 | `article.go`、`article-group.go`、`attachment.go`、`banner.go`、`comment.go`、`docs.go`、`links.go`、`links-group.go`、`motion_photo.go`、`pages.go`、`placard.go`、`rss.go`、`search.go`、`sitemap.go`、`topic.go`、`topics.go` |
| 互动与社区 | `chat.go`、`chat-admin.go`、`chat-moderation.go`、`chat-notification.go`、`feed.go`、`mention.go`、`moments.go`、`notification.go`、`report.go`、`room.go` |
| 用户与权限 | `OAuth.go`、`auth-group.go`、`auth-pages.go`、`auth-rules.go`、`cert-type.go`、`user-blocks.go`、`user-certification.go`、`user-collects.go`、`user-follows.go`、`user-likes.go`、`users.go`、`users-account.go`、`users-identity.go` |
| 成长与商业化 | `badge.go`、`badge-category.go`、`checkin.go`、`decoration.go`、`exp.go`、`goods.go`、`integral.go`、`level.go`、`renew.go`、`tip.go`、`unlock.go` |
| 系统与运维 | `api-keys.go`、`audit.go`、`audit-consistency.go`、`audit-queue.go`、`backup.go`、`comm.go`、`config.go`、`ip-rule.go`、`log.go`、`mail-notify.go`、`mcp-log.go`、`proxy.go`、`qps-warn.go`、`stats.go`、`theme.go`、`toml.go`、`webhook.go` |

参数化控制器：`IpRule{Kind: "black"/"white"}`、`Docs{Kind: "doc"/"group"/"project"}`，合法取值见 `base.go` 的 `ApiInterface` 文档。
