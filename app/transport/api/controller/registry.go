package controller

/**
 * Controllers - 全站 API 控制器注册表（路由与 MCP 共用同一份清单）
 *
 * 路由层按这张表注册 /api/<resource>/<method>，
 * MCP 层按这张表生成 <resource>_api 工具，保证「控制器增删一次，两端同步」。
 * 键按业务域分组，组字典序排列，便于裁剪核心站时整块取舍。
 */

var Controllers = map[string]ApiInterface{
	// 内容与文档
	"article":       &Article{},
	"article-group": &ArticleGroup{},
	"attachment":    &Attachment{},
	"banner":        &Banner{},
	"comment":       &Comment{},
	"docs":          &Docs{Kind: "doc"},
	"docs-group":    &Docs{Kind: "group"},
	"docs-project":  &Docs{Kind: "project"},
	"links":         &Links{},
	"links-group":   &LinksGroup{},
	"pages":         &Pages{},
	"placard":       &Placard{},
	"rss":           &Rss{},
	"search":        &Search{},
	"topic":         &Topic{},
	"topics":        &Topics{},

	// 互动与社区
	"chat":            &Chat{},
	"chat-admin":      &ChatAdmin{},
	"chat-moderation": &ChatModeration{},
	// 私聊 / 群聊消息通知：独立控制器，不走 notification
	"chat-notification": &ChatNotification{},
	"feed":              &Feed{},
	"mention":           &Mention{},
	"moments":           &Moments{},
	"notification":      &Notification{},
	"report":            &Report{},
	"room":              &Room{},

	// 用户与权限
	"auth-group":         &AuthGroup{},
	"auth-pages":         &AuthPages{},
	"auth-rules":         &AuthRules{},
	"cert-type":          &CertType{},
	"oauth":              &OAuth{},
	"user-blocks":        &UserBlocks{},
	"user-certification": &UserCertification{},
	"user-collects":      &UserCollects{},
	"user-follows":       &UserFollows{},
	"user-likes":         &UserLikes{},
	"users":              &Users{},

	// 成长与商业化
	"badge":          &Badge{},
	"badge-category": &BadgeCategory{},
	"checkin":        &Checkin{},
	"decoration":     &Decoration{},
	"exp":            &EXP{},
	"goods":          &Goods{},
	"integral":       &Integral{},
	"level":          &Level{},
	"renew":          &Renew{},
	"tip":            &Tip{},
	"unlock":         &Unlock{},

	// 系统与运维
	"api-keys":          &ApiKeys{},
	"audit-consistency": &AuditConsistency{},
	"audit-queue":       &AuditQueue{},
	"backup":            &Backup{},
	"comm":              &Comm{},
	"config":            &Config{},
	"ip-black":          &IpRule{Kind: "black"},
	"ip-white":          &IpRule{Kind: "white"},
	"log":               &Log{},
	"mcp-log":           &McpLog{},
	"proxy":             &Proxy{},
	"qps-warn":          &QpsWarn{},
	"stats":             &Stats{},
	"theme":             &Theme{},
	"toml":              &Toml{},
	"two-factor":        &TwoFactor{},
	"webhook":           &Webhook{},
}
