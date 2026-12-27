package route

import (
	"fmt"
	"inis/app/api/controller"
	middle "inis/app/api/middleware"
	global "inis/app/middleware"

	"github.com/gin-gonic/gin"
)

// 默认路由配置
var defaultMiddleware = []gin.HandlerFunc{
	middle.IpBlack(),
	global.QpsPoint(),
	global.QpsGlobal(),
	global.Params(),
	middle.Auth(),
	middle.Rule(),
	middle.ApiKey(),
	middle.Restriction(),
	// 滑块验证闸门：发送验证码防刷 + 登录/注册/改密等敏感操作（后台可配）
	// （需要读 params 与登录用户，因此放在链尾）
	middle.CaptchaGuard(),
}

// 所有可用的控制器
var controllers = map[string]controller.ApiInterface{
	"exp":                &controller.EXP{},
	"checkin":            &controller.Checkin{},
	"comm":               &controller.Comm{},
	"toml":               &controller.Toml{},
	"topic":              &controller.Topic{},
	"topics":             &controller.Topics{},
	"pages":              &controller.Pages{},
	"users":              &controller.Users{},
	"oauth":              &controller.OAuth{},
	"links":              &controller.Links{},
	"proxy":              &controller.Proxy{},
	"level":              &controller.Level{},
	"banner":             &controller.Banner{},
	"config":             &controller.Config{},
	"theme":              &controller.Theme{},
	"article":            &controller.Article{},
	"comment":            &controller.Comment{},
	"unlock":             &controller.Unlock{},
	"placard":            &controller.Placard{},
	"api-keys":           &controller.ApiKeys{},
	"ip-black":           &controller.IpRule{Kind: "black"},
	"ip-white":           &controller.IpRule{Kind: "white"},
	"qps-warn":           &controller.QpsWarn{},
	"chat-moderation":    &controller.ChatModeration{},
	"auth-group":         &controller.AuthGroup{},
	"auth-pages":         &controller.AuthPages{},
	"auth-rules":         &controller.AuthRules{},
	"links-group":        &controller.LinksGroup{},
	"article-group":      &controller.ArticleGroup{},
	"search":             &controller.Search{},
	"rss":                &controller.Rss{},
	"moments":            &controller.Moments{},
	"feed":               &controller.Feed{},
	"user-blocks":        &controller.UserBlocks{},
	"chat":               &controller.Chat{},
	"chat-admin":         &controller.ChatAdmin{},
	// 私聊 / 群聊消息通知：独立控制器，不走 notification
	"chat-notification":  &controller.ChatNotification{},
	"room":               &controller.Room{},
	"report":             &controller.Report{},
	"cert-type":          &controller.CertType{},
	"user-certification": &controller.UserCertification{},
	"attachment":         &controller.Attachment{},
	"user-likes":         &controller.UserLikes{},
	"user-collects":      &controller.UserCollects{},
	"user-follows":       &controller.UserFollows{},
	"notification":       &controller.Notification{},
	"integral":           &controller.Integral{},
	"tip":                &controller.Tip{},
	"docs":               &controller.Docs{Kind: "doc"},
	"docs-group":         &controller.Docs{Kind: "group"},
	"docs-project":       &controller.Docs{Kind: "project"},
	"goods":              &controller.Goods{},
	"decoration":         &controller.Decoration{},
	"badge":              &controller.Badge{},
	"badge-category":     &controller.BadgeCategory{},
	"renew":              &controller.Renew{},
	"log":                &controller.Log{},
	"stats":              &controller.Stats{},
	"mention":            &controller.Mention{},
	// 运维增强（安全中心子页）
	"audit-consistency": &controller.AuditConsistency{},
	"audit-queue":       &controller.AuditQueue{},
	"webhook":           &controller.Webhook{},
	"backup":            &controller.Backup{},
}

// registerRoutes 注册路由
func registerRoutes(group gin.IRoutes, controllers map[string]controller.ApiInterface) {
	for key, item := range controllers {
		group.Any(key, item.INDEX)
		group.GET(fmt.Sprintf("%s/:method", key), item.IGET)
		group.PUT(fmt.Sprintf("%s/:method", key), item.IPUT)
		group.POST(fmt.Sprintf("%s/:method", key), item.IPOST)
		group.DELETE(fmt.Sprintf("%s/:method", key), item.IDEL)
	}
}

// Route - 路由配置
// @Summary API路由入口
// @Description 配置所有API路由及其中间件
// @Tags Route
func Route(Gin *gin.Engine) {
	group := Gin.Group("/api/", defaultMiddleware...)
	registerRoutes(group, controllers)

	// 对外分发的固定地址（不走 /api 前缀）：爬虫与阅读器习惯直接访问这几个
	Gin.GET("/sitemap.xml", controller.Sitemap)
	// 文章订阅与文档订阅分两个源：读者各订各的，不必把文档更新混进文章流
	Gin.GET("/rss.xml", controller.RssFeed)
	Gin.GET("/docs/rss.xml", controller.DocsFeed)
}
