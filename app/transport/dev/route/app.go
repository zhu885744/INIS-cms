package route

import (
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"

	global "inis/app/common/middleware"
	"inis/app/facade"
	"inis/app/transport/dev/controller"
)

// 路由组前缀
const (
	apiPrefix = "/dev/"
)

// 中间件配置
// 注意：/dev/install 为安装引导接口，需允许外网访问以完成安装流程；
// 已安装后由 Install 中间件返回 412 禁止访问；未安装窗口内由 installGuard 校验安装令牌。
var installDevMiddleware = []gin.HandlerFunc{
	global.Params(),
	installGuard(),
}

// installGuard - 安装接口访问控制（未安装窗口内防「抢装」）
//
// 判定规则：
//   - 已安装：交给全局 Install 中间件处理（这里直接放行，避免重复响应）；
//   - 携带正确的安装令牌：放行。令牌在未安装时由服务端生成并打印在启动日志里
//     （见 facade.InstallToken），远程 / 本机一律适用；
//   - 令牌文件不可写（只读根文件系统等）时降级为「只允许本机 loopback」，
//     保证本地安装路径不会被安全加固堵死。
//
// 之所以不再无条件放行本机请求：本机往往是对外服务的 Nginx 反向代理，
// 其回源请求的 RemoteAddr 就是 127.0.0.1，公网攻击者会借此绕过。
func installGuard() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if facade.Installed() {
			ctx.Next()
			return
		}

		if facade.VerifyInstallToken(installTokenFrom(ctx)) {
			ctx.Next()
			return
		}

		// 降级：令牌生成失败时只允许真正的本机直连安装
		if facade.InstallToken() == "" && isLoopbackRequest(ctx) {
			ctx.Next()
			return
		}

		ctx.JSON(http.StatusOK, gin.H{
			"code": 403,
			"msg":  "安装需要安装令牌：请查看服务端启动日志中的 install_token，并在安装页填写",
			"data": nil,
		})
		ctx.Abort()
	}
}

// installTokenFrom - 从请求头或参数中读取安装令牌
func installTokenFrom(ctx *gin.Context) string {
	if token := strings.TrimSpace(ctx.GetHeader("X-Install-Token")); token != "" {
		return token
	}
	if params, ok := ctx.Get("params"); ok {
		return cast.ToString(cast.ToStringMap(params)["install_token"])
	}
	return ""
}

// isLoopbackRequest - 请求是否来自本机（不看 X-Forwarded-For，避免被伪造）
func isLoopbackRequest(ctx *gin.Context) bool {
	host, _, err := net.SplitHostPort(ctx.Request.RemoteAddr)
	if err != nil {
		host = ctx.Request.RemoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	return ip != nil && ip.IsLoopback()
}

// info 路由仅做参数解析，敏感方法（system/device/renew/kill）在控制器内部校验本机访问
var infoDevMiddleware = []gin.HandlerFunc{
	global.Params(),
}

// registerDevRoutes 注册开发路由
func registerDevRoutes(group *gin.RouterGroup, controllers map[string]controller.ApiInterface) {
	for key, item := range controllers {
		group.Any(key, item.INDEX)
		group.GET(key+"/:method", item.IGET)
		group.PUT(key+"/:method", item.IPUT)
		group.POST(key+"/:method", item.IPOST)
		group.DELETE(key+"/:method", item.IDEL)
	}
}

// Route - 路由配置
func Route(Gin *gin.Engine) {
	// install 接口：必须携带安装令牌（见 installGuard）
	installGroup := Gin.Group(apiPrefix, installDevMiddleware...)
	registerDevRoutes(installGroup, map[string]controller.ApiInterface{
		"install": &controller.Install{},
	})

	// info 接口：time/version 公开，敏感方法内部校验本机
	infoGroup := Gin.Group(apiPrefix, infoDevMiddleware...)
	registerDevRoutes(infoGroup, map[string]controller.ApiInterface{
		"info": &controller.Info{},
	})
}
