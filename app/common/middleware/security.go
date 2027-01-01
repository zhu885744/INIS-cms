package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// SecurityHeaders - 全局安全响应头
//
// 只设置「不会影响 SPA 正常运行」的指令：
//   - CSP 不设 default-src / script-src：主题大量使用内联样式、blob 与 data: 资源，
//     强 CSP 会把页面打成白屏；这里只禁用被嵌入、被当作插件执行这两类风险。
//   - X-Frame-Options 用 SAMEORIGIN 而不是 DENY：允许站点自己的 iframe（如预览），
//     同时挡住第三方点击劫持。
//
// HSTS 只在确认是 HTTPS 时下发（直连 TLS 或反代透传的 X-Forwarded-Proto / X-Scheme），
// 避免本地 HTTP 调试时把浏览器锁死在 https。
func SecurityHeaders() gin.HandlerFunc {
	return func(ctx *gin.Context) {

		header := ctx.Writer.Header()

		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "SAMEORIGIN")
		header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		header.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		header.Set("Content-Security-Policy", "frame-ancestors 'self'; base-uri 'self'; object-src 'none'")

		scheme := ctx.GetHeader("X-Forwarded-Proto")
		if scheme == "" {
			scheme = ctx.GetHeader("X-Scheme")
		}
		if ctx.Request.TLS != nil || strings.EqualFold(scheme, "https") {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		ctx.Next()
	}
}
