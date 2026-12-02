package controller

import (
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
