package middleware

import (
	"net"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

/**
 * 后台请求的同源校验（CSRF 第二道防线）
 *
 * 第一道是后台 cookie 的 SameSite=Strict：跨站请求根本不会带上会话。
 * 这道用来兜住「老浏览器不支持 SameSite」与「同站子域跨源」的情况。
 *
 * 判定顺序：
 *   1. Sec-Fetch-Site 明确是 cross-site → 拒绝（现代浏览器都会带这个头）
 *   2. 有 Origin → 必须与当前 Host 同源
 *   3. 既没有 Origin 也没有明确的 Sec-Fetch-Site → 放行（服务端调用 / 老客户端），
 *      靠 SameSite 兜底，避免误伤正常的后台请求
 */
func sameOriginRequest(ctx *gin.Context) bool {

	if site := strings.ToLower(strings.TrimSpace(ctx.GetHeader("Sec-Fetch-Site"))); site == "cross-site" {
		return false
	}

	origin := strings.TrimSpace(ctx.GetHeader("Origin"))
	if origin == "" {
		return true
	}

	// sandbox iframe / 重定向后的 Origin 会写成 "null"，这种来源不可信
	if strings.EqualFold(origin, "null") {
		return false
	}

	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}

	requestHost := ctx.Request.Host
	if host, _, splitErr := net.SplitHostPort(requestHost); splitErr == nil {
		requestHost = host
	}

	return sameSiteHost(parsed.Hostname(), requestHost)
}

// sameSiteHost - 是否同源请求
//
// 只比主机名：反代常用 $host（不带端口），Origin 在非默认端口时会带端口。
//
// 这里必须 Host 全等，不能放宽到父子域：SameSite=Strict 对同站子域仍会携带 cookie，
// 若 evil.example.com 能拿到 example.com 的后台会话，子域放宽就等同于 CSRF 防线失效。
// 当前系统页（/admin、/auth、/install）与 API 默认同源部署，不需要子域豁免。
func sameSiteHost(originHost, requestHost string) bool {

	originHost = strings.ToLower(strings.TrimSpace(originHost))
	requestHost = strings.ToLower(strings.TrimSpace(requestHost))

	if originHost == "" || requestHost == "" {
		return false
	}
	return originHost == requestHost
}
