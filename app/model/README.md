# 模型业务域索引

本目录是单一 Go 包（`model`），按业务域索引文件。建表与默认数据初始化统一在 `base.go` 的 `InitTable()` 中按依赖顺序注册，新增模型必须同步登记。

| 业务域 | 文件 |
| --- | --- |
| 底座与初始化 | `base.go`、`index.go`、`config.go`、`terms.go`、`register.go`、`captcha.go`、`captcha-config.go`、`captcha-image.go`、`content_cache.go`、`share-card.go`、`stats.go` |
| 权限与账号 | `users.go`、`account-change.go`、`oauth.go`、`auth-group.go`、`auth-pages.go`、`auth-rules.go`、`api-keys.go`、`cert-type.go`、`user_ban_records.go`、`user-blocks.go`、`user-certification.go`、`user-collects.go`、`user-follows.go`、`user-likes.go`、`ip-black.go`、`ip-white.go`、`mail-notify.go`、`privacy.go` |
| 内容与文档 | `article.go`、`article-group.go`、`attachment.go`、`banner.go`、`placard.go`、`pages.go`、`links.go`、`links-group.go`、`tags.go`、`tag-follows.go`、`topics.go`、`topic-pins.go`、`topic-migrate.go`、`comment.go`、`comment-counts.go`、`content-unlock.go`、`moments.go`、`docs.go`、`docs-group.go`、`docs-project.go`、`docs-history.go`、`docs-feedback.go`、`docs-redirect.go`、`sensitive.go`、`sensitive_hit.go`、`theme.go`、`theme-pack.go` |
| 互动与社区 | `chat.go`、`chat-admin.go`、`chat_group.go`、`chat_invite.go`、`chat_moderation.go`、`chat_notification.go`、`chat_room.go`、`room_limit.go`、`mention.go`、`notification.go`、`notification-enhance.go`、`report.go`、`qps-warn.go` |
| 成长与商业化 | `level.go`、`exp.go`、`checkin.go`、`integral.go`、`integral-card.go`、`tip.go`、`badge.go`、`badge-category.go`、`decoration.go`、`goods.go`、`renew-plan.go`、`reward.go`、`reward-card.go`、`reward-card-stock.go` |
| 审核与运维 | `audit.go`、`audit-type.go`、`audit-queue.go`、`webhook.go`、`webhook-delivery.go`、`mcp_call_log.go` |
