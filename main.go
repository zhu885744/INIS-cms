package main

import (
	"context"
	"fmt"
	"inis/app/common/middleware"
	"inis/app/service/timer"
	api "inis/app/transport/api/route"
	dev "inis/app/transport/dev/route"
	index "inis/app/transport/index/route"
	socket "inis/app/transport/socket/route"
	app "inis/config"
	"inis/theme"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
)

// main - 主入口函数
func main() {
	// 本地源码运行（go run / go build 不带 embed）时，先确保 theme/dist 里有前端产物：
	// 缺失或源码更新过就自动 npm run build 并同步，避免打开页面只有「资源不存在」。
	theme.EnsureLocalBuild()

	watch()
	run()

	// 启动后回收一次初始化阶段的堆内存：模型注册、配置解析、主题资源、
	// 缓存驱动等一次性对象在启动完成后就是垃圾，FreeOSMemory 能把它们尽快还给系统，
	// 让常驻 RSS 落到真实水位（否则要等若干轮 GC 之后才慢慢下降）。
	go func() {
		time.Sleep(10 * time.Second)
		debug.FreeOSMemory()
	}()

	// 阻塞主 goroutine，等待系统信号优雅退出（替代原 app.Run 内的 select{}，
	// 避免配置热更新回调因 select{} 永久阻塞导致 goroutine 泄漏）
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	// WebSocket 是 hijacked 连接，http.Server.Shutdown 不会处理：
	// 先通知并断开实时连接，前端收到 shutdown 后按退避自动重连。
	socket.Shutdown()
	shutdownServer()
}

// run - 运行服务
func run() {
	// WAF 观察模式：只记录可疑请求、不拦截；静态资源与安装流程内部自行豁免
	app.Gin.Use(middleware.Cors(), middleware.SecurityHeaders(), middleware.Waf(), middleware.Install())
	app.Use(api.Route, dev.Route, index.Route, socket.Route)
	app.Run(func() {
		timer.Run()
	})
}

// watch - 监听配置文件变化
func watch() {
	app.AppToml.Viper.WatchConfig()
	app.AppToml.Viper.OnConfigChange(func(event fsnotify.Event) {
		shutdownServer()
		app.InitApp()
		run()
	})
}

// shutdownServer - 关闭服务
func shutdownServer() {
	if app.Server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := app.Server.Shutdown(ctx); err != nil {
			fmt.Println("关闭服务发生错误: ", err)
		}
	}
}
