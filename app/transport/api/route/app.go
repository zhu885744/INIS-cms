package route

import (
	"fmt"
	global "inis/app/common/middleware"
	"inis/app/service/mcp"
	"inis/app/transport/api/controller"
	middle "inis/app/transport/api/middleware"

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
	registerRoutes(group, controller.Controllers)

	// MCP Streamable HTTP 端点：/mcp（独立鉴权，不套 /api 前缀的缓存与路由规则）
	Gin.Any("/mcp", mcp.Handler)

	// 对外分发的固定地址（不走 /api 前缀）：爬虫与阅读器习惯直接访问这几个
	Gin.GET("/sitemap.xml", controller.Sitemap)
	// 文章订阅与文档订阅分两个源：读者各订各的，不必把文档更新混进文章流
	Gin.GET("/rss.xml", controller.RssFeed)
	Gin.GET("/docs/rss.xml", controller.DocsFeed)
}
