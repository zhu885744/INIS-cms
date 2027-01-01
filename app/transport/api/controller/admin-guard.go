package controller

import (
	"strings"
	"time"

	"inis/app/facade"

	"github.com/spf13/cast"
)

/**
 * 后台入口的失败锁定（IP + 账号双维度）
 *
 * 后台密码是「已经拿到前台 token 的人」进入后台的唯一凭证，必须防撞库：
 *   - 同一 IP   15 分钟内错 5 次 → 锁这个 IP
 *   - 同一账号  15 分钟内错 5 次 → 锁这个账号（换个 IP 继续撞也进不来）
 *
 * 计数走缓存（与卡密兑换的锁定同一套做法）。缓存不可用时直接放行 ——
 * 宁可少一道防护，也不要在缓存故障时把管理员锁在门外。
 */

const (
	// adminFailLimit - 窗口内允许的失败次数
	adminFailLimit = 5
	// adminFailWindow - 计数窗口
	adminFailWindow = 15 * time.Minute
)

// adminFailKey - 计数 key（value 为空时返回空串，调用方跳过）
func adminFailKey(kind string, value string) string {

	if value == "" || value == "0" {
		return ""
	}

	return "admin_login_fail:" + kind + ":" + value
}

// adminLoginLocked - 是否已因失败次数过多被锁定
func adminLoginLocked(ip string, uid int) bool {

	if facade.Cache == nil {
		return false
	}

	keys := []string{
		adminFailKey("ip", ip),
		adminFailKey("uid", cast.ToString(uid)),
	}

	for _, key := range keys {
		if key == "" {
			continue
		}
		if cast.ToInt(facade.Cache.Get(key)) >= adminFailLimit {
			return true
		}
	}

	return false
}

// adminLoginFail - 记一次失败（第一次写入时设置过期时间）
func adminLoginFail(ip string, uid int) {

	if facade.Cache == nil {
		return
	}

	for _, key := range []string{
		adminFailKey("ip", ip),
		adminFailKey("uid", cast.ToString(uid)),
	} {
		if key == "" {
			continue
		}
		if count, ok := facade.Cache.Incr(key); ok && count == 1 {
			facade.Cache.Expire(key, adminFailWindow)
		}
	}
}

// adminLoginReset - 登录成功后清空计数
func adminLoginReset(ip string, uid int) {

	if facade.Cache == nil {
		return
	}

	for _, key := range []string{
		adminFailKey("ip", ip),
		adminFailKey("uid", cast.ToString(uid)),
	} {
		if key != "" {
			facade.Cache.Del(key)
		}
	}
}

// ============================== 前台密码登录的失败锁定 ==============================
//
// 前台登录此前没有任何失败限制：只有全局 QPS（默认 120/s/IP），足以做密码喷洒与撞库。
// 这里按「IP + 账号」双维度限速，阈值比后台宽松（前台正常输错更常见），
// 但足以把在线爆破压到不可行的量级。
//
// 与后台锁定的 key 前缀分开（login_fail:），互不影响，也不会因为后台锁定把前台用户挡在门外。

const (
	// loginFailLimit 窗口内允许的失败次数
	loginFailLimit = 10
	// loginFailWindow 计数窗口
	loginFailWindow = 15 * time.Minute
)

// loginFailKey 前台失败计数 key
func loginFailKey(kind string, value string) string {
	if value == "" || value == "0" {
		return ""
	}
	return "login_fail:" + kind + ":" + value
}

// loginFailKeys 本次登录涉及的计数 key（IP + 账号）
func loginFailKeys(ip string, account string) []string {
	return []string{
		loginFailKey("ip", ip),
		loginFailKey("account", strings.ToLower(strings.TrimSpace(account))),
	}
}

// loginLocked 是否已因失败次数过多被锁定
func loginLocked(ip string, account string) bool {

	if facade.Cache == nil {
		return false
	}

	for _, key := range loginFailKeys(ip, account) {
		if key == "" {
			continue
		}
		if cast.ToInt(facade.Cache.Get(key)) >= loginFailLimit {
			return true
		}
	}

	return false
}

// loginFail 记一次失败（首次写入时设置过期时间）
func loginFail(ip string, account string) {

	if facade.Cache == nil {
		return
	}

	for _, key := range loginFailKeys(ip, account) {
		if key == "" {
			continue
		}
		if count, ok := facade.Cache.Incr(key); ok && count == 1 {
			facade.Cache.Expire(key, loginFailWindow)
		}
	}
}

// loginReset 登录成功后清空计数
func loginReset(ip string, account string) {

	if facade.Cache == nil {
		return
	}

	for _, key := range loginFailKeys(ip, account) {
		if key != "" {
			facade.Cache.Del(key)
		}
	}
}
