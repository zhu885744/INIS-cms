package controller

import (
	"crypto/subtle"
	"fmt"
	"inis/app/common/validator"
	"inis/app/facade"
	"inis/app/model"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

type Comm struct {
	// 继承
	base
}

// gorgonPattern X-Gorgon 头解析：空格分隔的两段 16 位密文
// （包级编译一次，避免每次登录都重新编译正则）
var gorgonPattern = regexp.MustCompile(`^([\w+]{16})\D+([\w+]{16})$`)

// IGET - GET请求本体
func (this *Comm) IGET(ctx *gin.Context) {
	// 转小写
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"captcha":       this.captcha,      // 滑块验证题（发送验证码被判定为频繁时前端弹窗用）
		"captcha-image": this.captchaImage, // 图片验证题（图片题型下换图用）
		"socket":        this.socket,       // 实时连接是否可用（前端建连前探测）
		"my-trend":      this.myTrend,      // 我的发布趋势（创作中心的趋势小柱图）
		"sessions":      this.sessions,     // 我的登录会话列表（安全页踢出其他设备用）
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
}

// socket - 实时连接（WebSocket）当前是否可用
//
// 前端建连前先问一次：直接去 /socket 做普通 HTTP 探测会拿到 400
// （{"error":"非WebSocket连接请求"}），控制台里就是一条吓人的红色请求。
// 关闭时把提示文案一起带回去，前端不用硬编码。
func (this *Comm) socket(ctx *gin.Context) {

	enabled := facade.SocketEnabled()

	message := ""
	if !enabled {
		message = "站点已关闭实时连接"
	}

	this.json(ctx, gin.H{
		"enabled": enabled,
		"message": message,
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// currentUserToken 提取当前请求携带的前台会话 token（Header 优先，其次 cookie）
func currentUserToken(ctx *gin.Context) string {
	tokenName := cast.ToString(facade.AppToml.Get("app.token_name", "INIS_LOGIN_TOKEN"))
	token := strings.TrimSpace(ctx.Request.Header.Get("Authorization"))
	if token == "" {
		token, _ = ctx.Cookie(tokenName)
	}
	return strings.TrimSpace(token)
}

// sessions - 我的登录会话列表（前台 /user/security「登录会话」模块）
func (this *Comm) sessions(ctx *gin.Context) {
	uid := this.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}

	this.json(ctx, gin.H{
		"list":         facade.SessionList(uid, currentUserToken(ctx)),
		"max_sessions": facade.SessionMaxDevices(),
		"single_login": facade.SessionSingleLogin(),
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// sessionKick - 踢出登录会话（单条按 id，或 all=true 踢出除当前会话外的全部）
func (this *Comm) sessionKick(ctx *gin.Context) {
	uid := this.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}

	params := this.params(ctx)
	token := currentUserToken(ctx)

	if cast.ToBool(params["all"]) {
		removed := facade.SessionKickOthers(uid, token)
		this.json(ctx, gin.H{"removed": removed}, facade.Lang(ctx, "已踢出其他登录会话！"), 200)
		return
	}

	id := strings.TrimSpace(cast.ToString(params["id"]))
	if utils.Is.Empty(id) {
		this.json(ctx, nil, facade.Lang(ctx, "缺少会话标识！"), 400)
		return
	}

	removed, err := facade.SessionKick(uid, id, token)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, err.Error()), 400)
		return
	}

	this.json(ctx, gin.H{"removed": removed}, facade.Lang(ctx, "已踢出该登录会话！"), 200)
}

// myTrend - 当前用户近 N 天的发布量（文章 / 动态）//
// 创作中心的「近 7 天发布」小柱图用：只统计自己发布的内容（含草稿与待审核，
// 那是「我写了多少」的口径），软删除的不计入。
func (this *Comm) myTrend(ctx *gin.Context) {

	uid := this.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}

	params := this.params(ctx, map[string]any{"days": 7})
	days := cast.ToInt(params["days"])
	if days <= 0 {
		days = 7
	}
	if days > 30 {
		days = 30
	}

	// 以「今天 00:00」为终点往前推 days-1 天（按服务器本地时区切天）
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -(days - 1))

	type dailyRow struct {
		Day   string
		Total int
	}

	// create_time 存的是 Unix 秒：FROM_UNIXTIME 后按天分组。
	//
	// 两个坑：
	//  1. 必须用 DATE_FORMAT 而不是 DATE：MySQL 的 DATE 类型在驱动开启 parseTime 时
	//     会被扫成 time.Time，扫进 string 字段直接报 unsupported Scan；
	//  2. Scan 的错误不能吞：出错时上面的问题会表现为「全是 0」，完全查不出原因。
	// 另外 delete_time 用「= 0 或 IS NULL」兼容老数据（历史行可能是 NULL 而非 0）。
	countByDay := func(dest any) map[string]int {
		var rows []dailyRow
		err := facade.DB.Drive().Model(dest).
			Select("DATE_FORMAT(FROM_UNIXTIME(create_time), '%Y-%m-%d') AS day, COUNT(*) AS total").
			Where("uid = ? AND create_time >= ? AND (delete_time = 0 OR delete_time IS NULL)", uid, start.Unix()).
			Group("day").
			Scan(&rows).Error

		if err != nil {
			if facade.Log != nil {
				facade.Log.Warn(map[string]any{"error": err.Error()}, "统计发布趋势失败")
			}
			return map[string]int{}
		}

		result := make(map[string]int, len(rows))
		for _, row := range rows {
			result[row.Day] = row.Total
		}
		return result
	}

	articles := countByDay(&model.Article{})
	moments := countByDay(&model.Moments{})

	list := make([]map[string]any, 0, days)
	for index := 0; index < days; index++ {
		key := start.AddDate(0, 0, index).Format("2006-01-02")
		list = append(list, map[string]any{
			"date":    key,
			"article": articles[key],
			"moment":  moments[key],
			"total":   articles[key] + moments[key],
		})
	}

	this.json(ctx, gin.H{
		"days": days,
		"list": list,
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// IPOST - POST请求本体
func (this *Comm) IPOST(ctx *gin.Context) {

	// 转小写
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"login":          this.login,
		"register":       this.register,
		"sign-code":      this.signCode, // 验证码登录（邮箱/手机号 + 验证码）
		"check-token":    this.checkToken,
		"reset-password": this.resetPassword,
		"logout":         this.logout,
		// 后台管理会话（与前台会话完全独立）
		"admin-login":  this.adminLogin,
		"admin-check":  this.adminCheck,
		"admin-logout": this.adminLogout,
		// 登录会话管理：踢出指定会话 / 踢出其他全部会话
		"session-kick": this.sessionKick,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
}

// IPUT - PUT请求本体
func (this *Comm) IPUT(ctx *gin.Context) {
	// 转小写
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
}

// IDEL - DELETE请求本体
func (this *Comm) IDEL(ctx *gin.Context) {
	// 转小写
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"logout":       this.logout,
		"admin-logout": this.adminLogout,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
}

// INDEX - GET请求本体
func (this *Comm) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

// 登录
func (this *Comm) login(ctx *gin.Context) {

	// 表数据结构体
	table := model.Users{}
	// 请求参数
	params := this.params(ctx, map[string]any{
		"source": "default",
	})
	// 请求头信息
	headers := this.headers(ctx)

	if utils.Is.Empty(params["account"]) {
		this.json(ctx, nil, facade.Lang(ctx, "请提交帐号（或邮箱和手机号）！"), 400)
		return
	}

	if utils.Is.Empty(params["password"]) {
		this.json(ctx, nil, facade.Lang(ctx, "请提交密码！"), 400)
		return
	}

	// 正则表达式，匹配通过空格分割的两个16位任意字符 `^(\w{16}) (\w{16})$`
	match := gorgonPattern.FindStringSubmatch(cast.ToString(headers["X-Gorgon"]))

	// 密文解密
	if match != nil {

		cipher := utils.AES(match[1], match[2])

		// 只要有一个为空，就不是我们要的数据
		if utils.Is.Empty(headers["X-Khronos"]) || utils.Is.Empty(headers["X-Argus"]) {
			this.json(ctx, nil, facade.Lang(ctx, "账号或密码错误！"), 400)
			return
		}

		decode := cipher.Decrypt([]byte(cast.ToString(headers["X-Argus"])))
		if decode.Error != nil {
			this.json(ctx, nil, facade.Lang(ctx, "账号或密码错误！"), 400)
			return
		}

		// 解密后的数据
		text := cast.ToStringMap(utils.Json.Decode(decode.Text))

		if utils.Is.Empty(text["account"]) || utils.Is.Empty(text["password"]) || utils.Is.Empty(text["unix"]) {
			this.json(ctx, nil, facade.Lang(ctx, "账号或密码错误！"), 400)
			return
		}

		// 验证时间戳
		if cast.ToString(text["unix"]) != cast.ToString(headers["X-Khronos"]) {
			this.json(ctx, nil, facade.Lang(ctx, "账号或密码错误！"), 400)
			return
		}

		// 1、当前时间戳 - 提交的时间戳 > 60秒 = 过期
		// 2、如果结果为负数，说明提交的时间戳大于当前时间戳，也是过期
		diff := time.Now().Unix() - cast.ToInt64(text["unix"])
		if diff > 60 || diff < -60 {
			this.json(ctx, gin.H{
				"diff": diff,
				"unix": text["unix"],
				"now":  time.Now().Unix(),
			}, facade.Lang(ctx, "账号或密码错误！"), 400)
			return
		}

		// 赋值
		params["account"] = text["account"]
		params["password"] = text["password"]
	}

	account := cast.ToString(params["account"])

	// 失败锁定：IP + 账号双维度（15 分钟 / 10 次）
	// 放在查库之前，锁定期间不再消耗数据库与密码校验的开销。
	if loginLocked(ctx.ClientIP(), account) {
		facade.Log.Warn(map[string]any{
			"account": account,
			"ip":      ctx.ClientIP(),
		}, "前台登录被拒绝：失败次数过多，已临时锁定")
		this.json(ctx, nil, facade.Lang(ctx, "密码错误次数过多，请 15 分钟后再试！"), 429)
		return
	}

	// 查询用户是否存在
	item, _ := facade.DB.Model(&table).Or([]any{
		[]any{"email", "=", params["account"]},
		[]any{"phone", "=", params["account"]},
		[]any{"account", "=", params["account"]},
	}).Where("source", params["source"]).Find()

	// 来源未命中时回退为不限定 source 再查一次：
	// 注册来源可能不是 default（如前台主题注册时写入 source=mellow），
	// 若登录仍按 default 过滤，这类账号将永远无法密码登录。
	// 账号/邮箱/手机号在保存时已有全局唯一校验，回退查询不会出现一对多歧义。
	if utils.Is.Empty(item) {
		item, _ = facade.DB.Model(&table).Or([]any{
			[]any{"email", "=", params["account"]},
			[]any{"phone", "=", params["account"]},
			[]any{"account", "=", params["account"]},
		}).Find()
	}

	if utils.Is.Empty(item) {
		// 文案与「密码错误」保持一致：不能通过响应区分「账号不存在」与「密码不对」，
		// 否则登录接口就是现成的账号枚举器。
		loginFail(ctx.ClientIP(), account)
		this.json(ctx, nil, facade.Lang(ctx, "账号或密码错误！"), 400)
		return
	}

	// 登录前置校验（冻结 / 待审核 / 限制登录）
	// 与验证码登录共用同一套拦截口径，见 assertLoginAllowed，避免出现绕过
	if !this.assertLoginAllowed(ctx, table) {
		return
	}

	if utils.Is.Empty(table.Password) {
		this.json(ctx, nil, facade.Lang(ctx, "该帐号未设置密码，请切换登录方式！"), 400)
		return
	}

	// 密码校验
	if utils.Password.Verify(table.Password, params["password"]) == false {
		loginFail(ctx.ClientIP(), account)
		this.json(ctx, nil, facade.Lang(ctx, "账号或密码错误！"), 400)
		return
	}

	// 登录成功：清空失败计数
	loginReset(ctx.ClientIP(), account)

	// 双因素认证门禁：第一因子通过后统一进入 2FA 挑战 / 强制绑定引导，
	// 受信任设备在 twoFactorGate 内免验证；未通过前绝不签发最终会话。
	if twoFactorGate(ctx, table.Id, utils.Hash.Sum32(table.Password), account, cast.ToString(item["nickname"]), "密码登录") {
		return
	}

	// 前后台统一使用 /auth/login：只要是有后台页面权限的账号，
	// 密码校验通过就在同一次请求里签发后台会话，进 /admin 不必再输一次密码。
	// 普通账号照常登录前台，只是拿不到后台会话。
	canAdmin := backendUser(table.Id)

	// 签发服务端会话（Redis）：token 只是随机会话 id，可随时撤销
	token, valid, err := facade.SessionLogin(table.Id, utils.Hash.Sum32(table.Password), ctx.ClientIP(), ctx.Request.UserAgent(), "密码登录")
	if err != nil {
		facade.Log.Error(map[string]any{"uid": table.Id, "error": err.Error()}, "创建登录会话失败")
		this.json(ctx, nil, facade.Lang(ctx, "登录失败，请稍后重试！"), 500)
		return
	}

	// 分级脱敏：登录返回的是「本人」数据 —— 保留自己的账号/邮箱/手机号，
	// 但移除密码、管理员备注（remark），并清理封禁记录里的管理侧数据
	// （操作人 IP/UA、封禁证据、申诉原文等，见 privacy.go）
	this.meta.privacyUserAs(item, this.meta.privacyLevel(ctx), cast.ToInt(item["id"]))
	// 本人认证摘要：登录返回的 user 会直接进前端 store，侧边栏 / 用户中心的
	// 头像右下角靠它画认证角标（与列表内嵌作者同一口径）
	attachUserCert(item)
	// 更新用户登录时间
	item["login_time"] = time.Now().Unix()
	facade.DB.Model(&table).Where("id", table.Id).Update(map[string]any{
		"login_time": item["login_time"],
	})

	result := map[string]any{
		"user":       item,
		"token":      token,
		"valid_time": valid, // 登录会话有效期（秒）
	}

	// 往客户端写入cookie - 存储登录token
	setToken(ctx, token)
	// 登录增加经验
	go this.loginExp(item["id"])

	// 统一登录入口同一请求内顺带签发后台会话（独立 cookie）。
	// 失败只记日志、不中断前台登录：后台会话过期后仍可走弹窗兜底，
	// 不应因为后台 cookie 写失败就把用户挡在登录页。
	if canAdmin {
		if expire, err := issueAdminSession(ctx, table); err != nil {
			facade.Log.Error(map[string]any{"uid": table.Id, "error": err.Error()}, "签发后台管理会话失败")
		} else {
			result["admin_valid_time"] = expire
		}
	}

	// 登录成功后，异步创建“账号登录通知”，记录账号/昵称/时间/IP/设备
	go func(uid int, account, nickname, ip, ua string) {
		notification := new(model.Notification)
		if _, e := notification.CreateLoginNotification(uid, account, nickname, ip, ua); e != nil {
			facade.Log.Error(map[string]any{"error": e.Error(), "uid": uid}, "发送账号登录通知失败")
		}
	}(cast.ToInt(item["id"]), cast.ToString(params["account"]), cast.ToString(item["nickname"]), ctx.ClientIP(), ctx.Request.UserAgent())

	this.json(ctx, result, facade.Lang(ctx, "登录成功！"), 200)
}

// assertLoginAllowed - 登录前置校验（冻结 / 待审核 / 限制登录）
//
// 密码登录与验证码登录共用：不通过时已经把响应写出去了，调用方直接 return 即可。
// 抽出来是为了让两种登录方式的拦截口径（含文案）保持一处维护，避免出现
// 「密码登录被拦、验证码登录能进」这类绕过。
func (this *Comm) assertLoginAllowed(ctx *gin.Context, table model.Users) bool {

	// 检查账号是否被冻结（使用 status 字段，0为正常，1为冻结）
	if table.Status == model.UserStatusFrozen {
		this.json(ctx, nil, facade.Lang(ctx, "当前账号已被冻结，请联系管理员！"), 403)
		return false
	}

	// 检查账号是否处于「注册待审核」状态（开启人工审核注册的后台才会出现）
	if table.Status == model.UserStatusAudit {
		this.json(ctx, nil, facade.Lang(ctx, "账号正在审核中，请等待管理员审核通过后再登录！"), 403)
		return false
	}

	// 检查账号是否处于封禁状态（限制登录）
	// 申诉中 / 申诉驳回期间封禁继续生效 —— 申诉不等于解封，只有真正解封才放行
	if table.Restrictions&model.BanTypeLogin != 0 && table.CurrentBanId > 0 {
		banRecord, _ := facade.DB.Model(&model.UserBanRecords{}).Find(table.CurrentBanId)
		if !utils.Is.Empty(banRecord) {
			banMap := cast.ToStringMap(banRecord)
			status := cast.ToInt(banMap["status"])
			if model.BanStatusRestricted(status) {
				reason := cast.ToString(banMap["reason"])
				duration := cast.ToInt(banMap["duration"])
				expiresAt := cast.ToInt64(banMap["expires_at"])

				// 申诉相关状态单独说明，避免用户误以为申诉后就能登录了
				if status == model.BanStatusAppealed {
					this.json(ctx, nil, facade.Lang(ctx, "您的账号仍处于封禁状态（申诉审核中）！原因：%s", reason), 403)
					return false
				}
				if status == model.BanStatusAppealRejected {
					this.json(ctx, nil, facade.Lang(ctx, "您的账号仍处于封禁状态（申诉未通过）！原因：%s", reason), 403)
					return false
				}

				msg := fmt.Sprintf("您的账号已被封禁！原因：%s", reason)
				if duration > 0 {
					remainingDays := (expiresAt - time.Now().Unix()) / 86400
					if remainingDays > 0 {
						msg += fmt.Sprintf("，剩余 %d 天", remainingDays)
					} else {
						msg += "，将于今日解封"
					}
				} else {
					msg = fmt.Sprintf("您的账号已被永久封禁！原因：%s", reason)
				}
				this.json(ctx, nil, facade.Lang(ctx, msg), 403)
				return false
			}
		}
	}

	return true
}

// 验证码登录
//
// 与密码登录的区别：不校验密码，改校验「邮箱/手机号 + 验证码」。
// code 为空时走「发送验证码」分支（返回 201），非空时校验并直接登录。
//
// 几个刻意的设计取舍：
//   - 发送阶段不区分账号是否注册：未注册的号码同样返回「验证码发送成功」，
//     只是不真正发短信。否则本接口就成了「该手机号/邮箱是否注册」的枚举器；
//   - 账号状态（冻结 / 待审核 / 限制登录）一律在**验证码校验通过后**
//     才提示，未持有验证码的人无法借此探测账号状态；
//   - 除了账号维度的 60 秒 + 每日 10 次，额外加一层 IP 维度限流，
//     防止攻击者不停更换号码绕过账号频控来刷短信；
//   - 验证码错误累计 5 次即停（需重新发送），避免 6 位验证码被暴力枚举。
func (this *Comm) signCode(ctx *gin.Context) {

	// 请求参数（不限定 source：账号可能由其它来源注册，见 login 的 source 回退说明）
	params := this.params(ctx)

	social := cast.ToString(params["social"])

	if utils.Is.Empty(social) {
		this.json(ctx, nil, facade.Lang(ctx, "请提交手机号或邮箱！"), 400)
		return
	}

	// 检查类型，邮箱或者手机号
	var mode string
	if utils.Is.Email(social) {
		mode = "email"
	} else if utils.Is.Phone(social) {
		mode = "phone"
	} else {
		this.json(ctx, nil, facade.Lang(ctx, "请输入正确的手机号或邮箱！"), 400)
		return
	}

	// 确定驱动（邮箱 / 短信）
	drives := cast.ToStringMap(facade.SMSToml.Get("drive"))
	drive := cast.ToString(drives["sms"])
	if mode == "email" {
		drive = cast.ToString(drives["email"])
	}

	// 驱动不可用
	if utils.Is.Empty(drive) {
		if mode == "email" {
			this.json(ctx, nil, facade.Lang(ctx, "管理员未开启邮箱服务，无法发送验证码！"), 400)
		} else {
			this.json(ctx, nil, facade.Lang(ctx, "管理员未开启短信服务，无法发送验证码！"), 400)
		}
		return
	}

	clientIP := ctx.ClientIP()

	// 缓存名称 - 验证码用 mode 而非具体驱动名，确保发送和验证时 key 一致
	cacheName := fmt.Sprintf("[sign-code][%v=%v]", mode, social)
	codeErrKey := fmt.Sprintf("sign-code-code-err-%v-%v", mode, social)
	freqAccount := fmt.Sprintf("sign-code-freq-account-%v-%v", mode, social)
	freqIP := fmt.Sprintf("sign-code-freq-ip-%v", clientIP)
	dailyAccount := fmt.Sprintf("sign-code-daily-account-%v-%v", mode, social)
	dailyIP := fmt.Sprintf("sign-code-daily-ip-%v", clientIP)

	// ========== 阶段一：发送验证码（不传 code）==========
	if utils.Is.Empty(params["code"]) {

		// 账号维度发送间隔（60秒）
		if lastSend := facade.Cache.Get(freqAccount); !utils.Is.Empty(lastSend) {
			if time.Now().Unix()-cast.ToInt64(lastSend) < 60 {
				this.json(ctx, nil, facade.Lang(ctx, "发送过于频繁，请60秒后再试！"), 400)
				return
			}
		}

		// IP 维度发送间隔（60秒）—— 防止更换号码绕过账号维度限流刷短信
		if lastSend := facade.Cache.Get(freqIP); !utils.Is.Empty(lastSend) {
			if time.Now().Unix()-cast.ToInt64(lastSend) < 60 {
				this.json(ctx, nil, facade.Lang(ctx, "发送过于频繁，请60秒后再试！"), 400)
				return
			}
		}

		// 账号维度每日发送上限（10次）
		if cast.ToInt(facade.Cache.Get(dailyAccount)) >= 10 {
			this.json(ctx, nil, facade.Lang(ctx, "今日发送验证码次数已达上限，请明日再试！"), 400)
			return
		}

		// IP 维度每日发送上限（20次）
		if cast.ToInt(facade.Cache.Get(dailyIP)) >= 20 {
			this.json(ctx, nil, facade.Lang(ctx, "今日发送验证码次数已达上限，请明日再试！"), 400)
			return
		}

		// 先记频控再判断账号是否存在：无论存在与否都计数，
		// 否则「同一号码第二次请求被限流 / 不被限流」会成为探测账号是否注册的信号
		go facade.Cache.Set(freqAccount, time.Now().Unix(), time.Second*60)
		go facade.Cache.Set(freqIP, time.Now().Unix(), time.Second*60)
		go facade.Cache.Set(dailyAccount, cast.ToInt(facade.Cache.Get(dailyAccount))+1, time.Hour*24)
		go facade.Cache.Set(dailyIP, cast.ToInt(facade.Cache.Get(dailyIP))+1, time.Hour*24)

		// 账号不存在时不发短信，但响应与存在时完全一致（防枚举）
		table := model.Users{}
		user, _ := facade.DB.Model(&table).Where(mode, social).Find()

		if utils.Is.Empty(user) {
			facade.Log.Info(map[string]any{
				"social": social,
				"ip":     clientIP,
			}, "验证码登录：账号不存在，已静默跳过验证码发送")
			this.json(ctx, nil, facade.Lang(ctx, "验证码发送成功！"), 201)
			return
		}

		sms := facade.NewSMS(drive).VerifyCode(social)
		if sms.Error != nil {
			// 处理阿里云频控错误
			if drive == "sms" && (strings.Contains(sms.Error.Error(), "check frequency failed") || strings.Contains(sms.Error.Error(), "FREQUENCY_FAIL")) {
				this.json(ctx, nil, facade.Lang(ctx, "发送过于频繁，请稍后再试！"), 400)
				return
			}
			this.json(ctx, nil, sms.Error.Error(), 400)
			return
		}

		// 缓存验证码 - 5分钟
		facade.Cache.Set(cacheName, sms.VerifyCode, 5*time.Minute)
		// 重新发送后重置错误计数
		go facade.Cache.Del(codeErrKey)

		this.json(ctx, nil, facade.Lang(ctx, "验证码发送成功！"), 201)
		return
	}

	// ========== 阶段二：校验验证码并登录 ==========

	// 验证码错误次数上限（5次后需重新发送）
	if cast.ToInt(facade.Cache.Get(codeErrKey)) >= 5 {
		this.json(ctx, nil, facade.Lang(ctx, "验证码错误次数过多，请重新发送验证码！"), 400)
		return
	}

	// 校验验证码
	cacheCode := facade.Cache.Get(cacheName)

	if utils.Is.Empty(cacheCode) {
		this.json(ctx, nil, facade.Lang(ctx, "验证码已过期，请重新获取！"), 400)
		return
	}

	if subtle.ConstantTimeCompare([]byte(cast.ToString(params["code"])), []byte(cast.ToString(cacheCode))) != 1 {
		if count, incremented := facade.Cache.Incr(codeErrKey); incremented && count == 1 {
			facade.Cache.Expire(codeErrKey, 5*time.Minute)
		}
		this.json(ctx, nil, facade.Lang(ctx, "验证码错误！"), 400)
		return
	}

	// 验证码一次性使用，通过后立即作废，防止重放
	go facade.Cache.Del(cacheName)
	go facade.Cache.Del(codeErrKey)

	// 查询用户
	table := model.Users{}
	item, _ := facade.DB.Model(&table).Where(mode, social).Find()

	// 未注册的号码拿不到验证码，正常不会走到这里；保底给同样的提示，不额外泄露状态
	if utils.Is.Empty(item) {
		this.json(ctx, nil, facade.Lang(ctx, "验证码错误！"), 400)
		return
	}

	// 登录前置校验（冻结 / 待审核 / 限制登录）
	if !this.assertLoginAllowed(ctx, table) {
		return
	}

	// 双因素认证门禁：与密码登录共用同一套口径
	if twoFactorGate(ctx, table.Id, utils.Hash.Sum32(table.Password), cast.ToString(item["account"]), cast.ToString(item["nickname"]), "验证码登录") {
		return
	}

	// 签发服务端会话（Redis）：token 只是随机会话 id，可随时撤销
	token, valid, err := facade.SessionLogin(table.Id, utils.Hash.Sum32(table.Password), ctx.ClientIP(), ctx.Request.UserAgent(), "验证码登录")
	if err != nil {
		facade.Log.Error(map[string]any{"uid": table.Id, "error": err.Error()}, "创建登录会话失败")
		this.json(ctx, nil, facade.Lang(ctx, "登录失败，请稍后重试！"), 500)
		return
	}

	// 分级脱敏：登录返回的是「本人」数据 —— 保留自己的账号/邮箱/手机号，
	// 但移除密码、管理员备注（remark），并清理封禁记录里的管理侧数据
	// （操作人 IP/UA、封禁证据、申诉原文等，见 privacy.go）
	this.meta.privacyUserAs(item, this.meta.privacyLevel(ctx), cast.ToInt(item["id"]))
	// 本人认证摘要：登录返回的 user 会直接进前端 store，侧边栏 / 用户中心的
	// 头像右下角靠它画认证角标（与列表内嵌作者同一口径）
	attachUserCert(item)
	// 更新用户登录时间
	item["login_time"] = time.Now().Unix()
	facade.DB.Model(&table).Where("id", table.Id).Update(map[string]any{
		"login_time": item["login_time"],
	})

	result := map[string]any{
		"user":       item,
		"token":      token,
		"valid_time": valid, // 登录会话有效期（秒）
	}

	// 往客户端写入cookie - 存储登录token
	setToken(ctx, token)
	// 登录增加经验
	go this.loginExp(item["id"])

	// 登录成功后，异步创建“账号登录通知”，记录账号/昵称/时间/IP/设备
	go func(uid int, account, nickname, ip, ua string) {
		notification := new(model.Notification)
		if _, e := notification.CreateLoginNotification(uid, account, nickname, ip, ua); e != nil {
			facade.Log.Error(map[string]any{"error": e.Error(), "uid": uid}, "发送账号登录通知失败")
		}
	}(cast.ToInt(item["id"]), cast.ToString(item["account"]), cast.ToString(item["nickname"]), ctx.ClientIP(), ctx.Request.UserAgent())

	this.json(ctx, result, facade.Lang(ctx, "登录成功！"), 200)
}

// 注册
func (this *Comm) register(ctx *gin.Context) {

	if !cast.ToBool(this.signInConfig(ctx)["value"]) {
		this.json(ctx, nil, "管理员关闭了注册功能！", 403)
		return
	}

	// 表数据结构体
	table := model.Users{}
	// 请求参数
	params := this.params(ctx, map[string]any{
		"source": "default",
	})

	// 验证器
	err := validator.NewValid("users", params)

	// 参数校验不通过
	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	if utils.Is.Empty(params["social"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "social"), 400)
		return
	}

	var social string
	social = utils.Ternary(utils.Is.Email(params["social"]), "email", social)
	social = utils.Ternary(utils.Is.Phone(params["social"]), "phone", social)

	if utils.Is.Empty(social) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 格式不正确！", "social"), 400)
		return
	}

	// ===== 注册扩展设置（/admin/system?tab=register）=====
	setting := model.RegisterSettings()

	// 邮箱域名限制：放在发送验证码之前，避免白白消耗一条短信/邮件
	if social == "email" {
		if err := model.CheckEmailDomain(setting, cast.ToString(params["social"])); err != nil {
			this.json(ctx, nil, facade.Lang(ctx, err.Error()), 400)
			return
		}
	}

	// 判断是否已经注册
	ok, _ := facade.DB.Model(&table).WithTrashed().Where([]any{
		[]any{"source", "=", params["source"]},
		[]any{social, "=", params["social"]},
	}).Exist()
	// 已注册
	if ok {
		switch social {
		case "email":
			this.json(ctx, nil, facade.Lang(ctx, "该邮箱已经注册！"), 400)
			return
		case "phone":
			this.json(ctx, nil, facade.Lang(ctx, "该手机号已经注册！"), 400)
			return
		}
	}

	if !utils.Is.Empty(params["account"]) {
		// 判断账号是否已经注册
		ok, _ := facade.DB.Model(&table).WithTrashed().Where([]any{
			[]any{"source", "=", params["source"]},
			[]any{"account", "=", params["account"]},
		}).Exist()
		if ok {
			this.json(ctx, nil, facade.Lang(ctx, "该帐号已经注册！"), 400)
			return
		}
	}

	cacheName := fmt.Sprintf("[register][%v=%v]", social, params["social"])

	// 验证码为空 - 发送验证码
	if utils.Is.Empty(params["code"]) {

		drives := cast.ToStringMap(facade.SMSToml.Get("drive"))
		drive := utils.Ternary(social == "email", "email", "sms")

		if utils.Is.Empty(drives[drive]) {
			this.json(ctx, nil, facade.Lang(ctx, "发送验证码失败！管理员未开启短信服务！"), 400)
			return
		}

		// 本地频控检查
		frequencyCacheName := fmt.Sprintf("frequency-%v-%v", drive, params["social"])
		dailyLimitCacheName := fmt.Sprintf("daily-limit-%v-%v", drive, params["social"])

		// 检查发送间隔（60秒）
		lastSendTime := facade.Cache.Get(frequencyCacheName)
		if !utils.Is.Empty(lastSendTime) {
			if time.Now().Unix()-cast.ToInt64(lastSendTime) < 60 {
				this.json(ctx, nil, facade.Lang(ctx, "发送过于频繁，请60秒后再试！"), 400)
				return
			}
		}

		// 检查每日发送限制（10次）
		dailyCount := cast.ToInt(facade.Cache.Get(dailyLimitCacheName))
		if dailyCount >= 10 {
			this.json(ctx, nil, facade.Lang(ctx, "今日发送验证码次数已达上限，请明日再试！"), 400)
			return
		}

		sms := facade.NewSMS(drives[drive]).VerifyCode(params["social"])
		if sms.Error != nil {
			// 处理阿里云频控错误
			if drive == "sms" && (strings.Contains(sms.Error.Error(), "check frequency failed") || strings.Contains(sms.Error.Error(), "FREQUENCY_FAIL")) {
				this.json(ctx, nil, facade.Lang(ctx, "发送过于频繁，请稍后再试！"), 400)
				return
			}
			this.json(ctx, nil, sms.Error.Error(), 400)
			return
		}
		// 缓存验证码 - 5分钟
		facade.Cache.Set(cacheName, sms.VerifyCode, 5*time.Minute)
		// 缓存发送时间 - 60秒
		go facade.Cache.Set(frequencyCacheName, time.Now().Unix(), time.Second*60)
		// 缓存每日发送次数 - 24小时
		go facade.Cache.Set(dailyLimitCacheName, dailyCount+1, time.Hour*24)
		this.json(ctx, nil, facade.Lang(ctx, "验证码发送成功！"), 201)
		return
	}

	if utils.Is.Empty(params["password"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "密码"), 400)
		return
	}

	// 校验验证码（恒定时间比较 + 失败次数上限）
	if ok, expired := verifyCachedCode(cacheName, cast.ToString(params["code"])); !ok {
		if expired {
			this.json(ctx, nil, facade.Lang(ctx, "验证码已过期，请重新获取！"), 400)
			return
		}
		this.json(ctx, nil, facade.Lang(ctx, "验证码错误！"), 400)
		return
	}

	// 允许存储的字段
	allow := []any{"account", "password", "email", "phone", "nickname", "avatar", "description", "source"}
	// 动态给结构体赋值
	for key, val := range params {
		// 加密密码
		if key == "password" {
			val = utils.Password.Create(params["password"])
		} else if utils.Get.Type(val) == "string" {
			// 检测是否包含XSS攻击
			if key == "account" || key == "nickname" || key == "avatar" || key == "description" {
				if facade.Comm.DetectXSS(cast.ToString(val)) {
					this.json(ctx, nil, facade.Lang(ctx, "内容包含恶意代码，禁止提交！"), 400)
					return
				}
				// 头像等链接类字段使用 SanitizeURL，避免 URL 中的 & 被转义为 &amp;
				if key == "avatar" {
					val = facade.Comm.SanitizeURL(cast.ToString(val))
				} else {
					val = facade.Comm.SanitizeHTML(cast.ToString(val))
				}
			}
		}
		// 防止恶意传入字段
		if utils.In.Array(key, allow) {
			utils.Struct.Set(&table, key, val)
		}
	}
	utils.Struct.Set(&table, social, params["social"])

	// 未传入昵称时随机生成（如：用户_123456）
	if utils.Is.Empty(table.Nickname) {
		utils.Struct.Set(&table, "nickname", fmt.Sprintf("用户_%v", utils.Rand.Number(6)))
	}

	// 未传入头像时随机设置默认头像
	if utils.Is.Empty(table.Avatar) {
		utils.Struct.Set(&table, "avatar", fmt.Sprintf("https://img.zhuxu.asia/tx/%d.png", utils.Rand.Int(1, 5)))
	}

	// 未传入账号时，随机生成「小写字母 + 数字」的组合账号（无位数限制）
	// 借助 account 唯一索引，冲突时自动重新生成
	if utils.Is.Empty(table.Account) {
		const maxRetry = 20
		for i := 0; i < maxRetry; i++ {
			// 小写字母 + 数字随机值
			account := utils.Rand.String(10, "abcdefghijklmnopqrstuvwxyz0123456789")
			utils.Struct.Set(&table, "account", account)
			// 设置登录时间
			utils.Struct.Set(&table, "login_time", time.Now().Unix())
			// 创建用户
			_, err = facade.DB.Model(&table).Create(&table)
			if err == nil {
				break
			}
			// 非唯一索引冲突（Error 1062）则重试，其他错误直接返回
			if !strings.Contains(cast.ToString(err.Error()), "1062") {
				this.json(ctx, nil, err.Error(), 400)
				return
			}
		}
		if err != nil {
			this.json(ctx, nil, facade.Lang(ctx, "注册失败，请稍后重试！"), 400)
			return
		}
	} else {
		// 设置登录时间
		utils.Struct.Set(&table, "login_time", time.Now().Unix())
		// 创建用户
		_, err = facade.DB.Model(&table).Create(&table)
		if err != nil {
			this.json(ctx, nil, err.Error(), 400)
			return
		}
	}

	// 删除验证码
	go facade.Cache.Del(cacheName)

	// 默认权限组：同步执行（必须在返回前落库，否则前端拿到 token 后立刻校验登录态，
	// 可能先把「空的权限缓存」写进 Cache（该缓存无过期时间），导致默认权限长期不生效）
	this.auth(table.Id)

	// 勋章：新用户先过一遍条件判定（注册类条件是「满 N 天」，这里不会立刻发，
	// 但注册即满足的其它条件——例如站点配置成「注册送勋章」——能当场生效）
	go model.BadgeAutoGrant(table.Id)

	// 会话哈希要在清空响应里的密码之前算好：
	// table.Password 此时是落库的密码哈希，清空后 Sum32 会变成空串，
	// 会话下次校验时与数据库对不上 → 注册完立刻被判为登录过期
	sessionHash := utils.Hash.Sum32(table.Password)

	// 删除密码（仅用于响应，避免把哈希返回给前端）
	table.Password = ""

	// ===== 注册验证方式：人工审核 =====
	// 账号置为「待审核」，管理员在后台通过后才能登录；
	// 未开启人工审核（none）时直接落到下面的「注册即登录」逻辑
	if setting.VerifyMode == model.RegisterVerifyManual {

		if _, err := facade.DB.Model(&model.Users{}).Where("id", table.Id).
			UpdateColumn("status", model.UserStatusAudit); err != nil {
			facade.Log.Error(map[string]any{"error": err.Error(), "uid": table.Id}, "写入待审核状态失败")
		} else {
			table.Status = model.UserStatusAudit

			// 有新用户等待人工审核：通知管理员（开关见「系统设置 → 邮件通知」的 user.pending）
			go model.MailNotifyAdmin("user.pending", "有新用户等待审核", append(
				model.MailNotifyUserInfo(table.Id),
				"邮箱："+cast.ToString(table.Email),
				"时间："+model.MailNotifyTime(),
			)...)
			// 站内信必达，避免邮件开关关闭时新注册用户一直卡在待审核无人处理
			model.NotifyAdmins(table.Id, model.NotificationTypeSystem, "有新用户等待审核",
				"账号："+table.Account+"（"+table.Nickname+"） · 时间："+model.MailNotifyTime(),
				"user", table.Id)
		}

		this.json(ctx, gin.H{
			"user":       table,
			"need_audit": true,
		}, facade.Lang(ctx, "注册成功，请等待管理员审核通过后再登录！"), 200)
		return
	}

	// 注册即登录：签发服务端会话（token 只是随机 id）
	token, valid, err := facade.SessionLogin(table.Id, sessionHash, ctx.ClientIP(), ctx.Request.UserAgent(), "注册登录")
	if err != nil {
		facade.Log.Error(map[string]any{"uid": table.Id, "error": err.Error()}, "创建登录会话失败")
		this.json(ctx, nil, facade.Lang(ctx, "注册成功，请稍后登录！"), 200)
		return
	}

	result := map[string]any{
		"user":       table,
		"token":      token,
		"valid_time": valid, // 登录会话有效期（秒）
	}

	// 往客户端写入cookie - 存储登录token
	setToken(ctx, token)
	// 登录增加经验
	go this.loginExp(table.Id)
	// 注册欢迎消息 / 欢迎邮件（按后台开关执行，内部异步）
	model.SendWelcome(table.Id, table.Account, table.Nickname, cast.ToString(table.Email))
	// 注册即登录同样签发会话，补发登录通知，与 login / signCode / OAuth 口径一致
	go func() {
		if _, e := (&model.Notification{}).CreateLoginNotification(
			table.Id, table.Account, table.Nickname, ctx.ClientIP(), ctx.Request.UserAgent(),
		); e != nil {
			facade.Log.Error(map[string]any{"error": e.Error(), "uid": table.Id}, "发送注册登录通知失败")
		}
	}()

	this.json(ctx, result, facade.Lang(ctx, "注册成功！"), 200)
}

// 忘记密码
func (this *Comm) resetPassword(ctx *gin.Context) {

	// 请求参数
	params := this.params(ctx, map[string]any{
		"source": "default",
	})

	// social 不能为空
	if utils.Is.Empty(params["social"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "手机号/邮箱"), 400)
		return
	}

	// 验证器
	err := validator.NewValid("users", params)

	// 参数校验不通过
	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	// 检查类型，邮箱或者手机号
	var socialType string
	if utils.Is.Email(params["social"]) {
		socialType = "email"
	} else if utils.Is.Phone(params["social"]) {
		socialType = "phone"
	} else {
		this.json(ctx, nil, facade.Lang(ctx, "请输入正确的手机号或邮箱！"), 400)
		return
	}

	// 找回密码（不传 user，让 password 函数自己查询）
	this.password(ctx, socialType)
}

// 忘记密码
func (this *Comm) password(ctx *gin.Context, socialType string) {

	// 请求参数
	params := this.params(ctx)

	drives := cast.ToStringMap(facade.SMSToml.Get("drive"))

	// 获取用户提交的联系方式
	social := cast.ToString(params["social"])

	// 确定模式和驱动
	var mode string
	var drive string

	if socialType == "email" {
		mode = "email"
		drive = cast.ToString(drives["email"])
	} else if socialType == "phone" {
		mode = "sms"
		drive = cast.ToString(drives["sms"])
	}

	// 驱动不可用
	if utils.Is.Empty(drive) {
		if mode == "email" {
			this.json(ctx, nil, facade.Lang(ctx, "管理员未开启邮箱服务，无法发送验证码！"), 400)
		} else {
			this.json(ctx, nil, facade.Lang(ctx, "管理员未开启短信服务，无法发送验证码！"), 400)
		}
		return
	}

	// 通过 social 查询用户（查不到时不再单独报「未注册」，避免账号枚举）
	var user map[string]any
	table := model.Users{}
	user, _ = facade.DB.Model(&table).Where(socialType, social).Find()

	// 缓存名称 - 使用 mode 而非具体驱动名，确保发送和验证时 key 一致
	cacheName := fmt.Sprintf("[reset-password][%v=%v]", mode, social)

	// 验证码为空 - 发送验证码
	if utils.Is.Empty(params["code"]) {

		// 账号不存在也返回同样的结果（只是不发验证码）：
		// 找回密码接口不能变成「某邮箱 / 手机号是否注册」的查询器。
		if utils.Is.Empty(user) {
			this.json(ctx, nil, facade.Lang(ctx, "如果该账号已注册，验证码会发送至您的邮箱 / 手机号，请注意查收！"), 201)
			return
		}

		// 发送频控（短信 / 邮件统一）：60 秒一次、每天 10 次。
		// 原实现只对短信限频，邮件分支可以被反复调用当作邮件轰炸与 SMTP 配额消耗工具。
		frequencyCacheName := fmt.Sprintf("frequency-%v-%v", drive, social)
		dailyLimitCacheName := fmt.Sprintf("daily-limit-%v-%v", drive, social)

		// 检查发送间隔（60秒）
		lastSendTime := facade.Cache.Get(frequencyCacheName)
		if !utils.Is.Empty(lastSendTime) {
			if time.Now().Unix()-cast.ToInt64(lastSendTime) < 60 {
				this.json(ctx, nil, facade.Lang(ctx, "发送过于频繁，请60秒后再试！"), 400)
				return
			}
		}

		// 检查每日发送限制（10次）
		dailyCount := cast.ToInt(facade.Cache.Get(dailyLimitCacheName))
		if dailyCount >= 10 {
			this.json(ctx, nil, facade.Lang(ctx, "今日发送验证码次数已达上限，请明日再试！"), 400)
			return
		}

		sms := facade.NewSMS(drive).VerifyCode(social)
		if sms.Error != nil {
			// 处理阿里云频控错误
			if mode == "sms" && (strings.Contains(sms.Error.Error(), "check frequency failed") || strings.Contains(sms.Error.Error(), "FREQUENCY_FAIL")) {
				this.json(ctx, nil, facade.Lang(ctx, "发送过于频繁，请稍后再试！"), 400)
				return
			}
			this.json(ctx, nil, sms.Error.Error(), 400)
			return
		}

		// 缓存验证码 - 5分钟
		facade.Cache.Set(cacheName, sms.VerifyCode, 5*time.Minute)
		// 缓存发送时间 - 60秒
		go facade.Cache.Set(frequencyCacheName, time.Now().Unix(), time.Second*60)
		// 缓存每日发送次数 - 24小时
		go facade.Cache.Set(dailyLimitCacheName, dailyCount+1, time.Hour*24)

		msg := fmt.Sprintf("验证码发送至您的%v：%s，请注意查收！", utils.Ternary(mode == "email", "邮箱", "手机"), social)
		this.json(ctx, nil, facade.Lang(ctx, msg), 201)
		return
	}

	// 强度校验：与「修改密码」（users-identity.go）共用同一套口径。
	// 原先只判非空，直接调接口可以设出「1」「123456」这类密码
	if message := passwordWeakMessage(cast.ToString(params["password"])); message != "" {
		this.json(ctx, nil, facade.Lang(ctx, message), 400)
		return
	}

	// 校验验证码（恒定时间比较 + 失败次数上限）
	if ok, expired := verifyCachedCode(cacheName, cast.ToString(params["code"])); !ok {
		if expired {
			this.json(ctx, nil, facade.Lang(ctx, "验证码已过期，请重新获取！"), 400)
			return
		}
		this.json(ctx, nil, facade.Lang(ctx, "验证码错误！"), 400)
		return
	}

	// 加密密码
	password := utils.Password.Create(params["password"])

	// 更新密码
	_, err := facade.DB.Model(&model.Users{}).Where("id", user["id"]).UpdateColumn("password", password)
	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	// 删除验证码
	go facade.Cache.Del(cacheName)

	// 清资料缓存：口径与 users/change-password、users/update 一致
	facade.Cache.Del(fmt.Sprintf("user[%v]", user["id"]))

	// 重置密码后该账号的所有登录会话立即失效（含其他设备），必须重新登录
	go facade.SessionDestroyUser(cast.ToInt(user["id"]))
	model.SendSecurityNotify(cast.ToInt(user["id"]), "账号密码已重置",
		"您的账号密码已于 "+model.MailNotifyTime()+" 通过验证码重置，所有登录会话已失效。"+
			"如非本人操作，请立即联系管理员。")

	this.json(ctx, nil, facade.Lang(ctx, "密码重置成功！"), 200)
}

// ============================== 验证码校验 ==============================

// verifyCodeMaxAttempt 同一验证码允许填错的次数上限（达到后作废，必须重新发送）
const verifyCodeMaxAttempt = 5

// verifyCachedCode - 校验缓存中的验证码
//
// 相比之下直接 `!=` 比较有两个问题：
//   - 不是恒定时间（理论上可被计时侧信道利用，虽然 6 位数字空间实际影响有限）；
//   - 没有失败次数上限，在线枚举 6 位码只要几百万次请求，配合高 QPS 是可行的。
//
// 返回值：
//   - ok=true：验证通过（调用方需自行删除缓存，做到一次性使用）；
//   - ok=false, expired=true：验证码不存在 / 已过期 / 错误次数超限；
//   - ok=false, expired=false：验证码存在但填错了（已累计一次失败）。
func verifyCachedCode(cacheName string, input string) (ok bool, expired bool) {

	failKey := cacheName + ":fail"

	if cast.ToInt(facade.Cache.Get(failKey)) >= verifyCodeMaxAttempt {
		return false, true
	}

	cached := cast.ToString(facade.Cache.Get(cacheName))
	if cached == "" {
		return false, true
	}

	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(input)), []byte(cached)) == 1 {
		// 通过后清零失败计数：否则「错 4 次再成功」的旧计数会残留，
		// 下一次验证码只要再错一次就触发上限
		facade.Cache.Del(failKey)
		return true, false
	}

	if count, incremented := facade.Cache.Incr(failKey); incremented {
		if count == 1 {
			facade.Cache.Expire(failKey, 5*time.Minute)
		}
		if count >= verifyCodeMaxAttempt {
			// 达到上限：作废验证码，必须重新发送
			facade.Cache.Del(cacheName)
			facade.Cache.Del(failKey)
		}
	}

	return false, false
}

// ============================== 登录流程的复用入口 ==============================
//
// 登录前置校验（冻结 / 待审核 / 封禁）、默认权限组分配、登录奖励这三段逻辑
// 原先只服务「密码登录 / 验证码登录 / 注册」，现在第三方登录（oauth.go）也要走同一套口径。
//
// 为什么不复制一遍：这三段都是安全或数据一致性的关键点，
// 一旦两份实现分叉，就会出现「密码登录被拦、第三方登录能进」这类绕过。
// 这里把它们暴露成包级函数，实现仍保留在 Comm 上，仍然只有一处需要维护。
var loginFlow = &Comm{}

// assertLoginAllowed - 包级入口：登录前置校验
func assertLoginAllowed(ctx *gin.Context, table model.Users) bool {
	return loginFlow.assertLoginAllowed(ctx, table)
}

// assignDefaultAuthGroups - 包级入口：为新用户分配「默认权限组」
func assignDefaultAuthGroups(uid any) {
	loginFlow.auth(uid)
}

// loginReward - 包级入口：登录奖励（经验值 + 积分）
func loginReward(uid any) {
	loginFlow.loginExp(uid)
}

// 校验token
func (this *Comm) checkToken(ctx *gin.Context) {

	params := this.params(ctx)

	tokenName := cast.ToString(facade.AppToml.Get("app.token_name", "INIS_LOGIN_TOKEN"))

	var token string
	if !utils.Is.Empty(ctx.Request.Header.Get("Authorization")) {
		token = ctx.Request.Header.Get("Authorization")
	} else {
		token, _ = ctx.Cookie(tokenName)
	}

	if utils.Is.Empty(token) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "Authorization"), 412)
		return
	}

	// 校验凭证：先查服务端会话，未命中再兼容旧 JWT（迁移期）
	identity, err := facade.AuthenticateToken(token)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "%s 无效！", "Authorization"), 400)
		return
	}

	// 表数据结构体
	table := model.Users{}
	// 查询用户
	item, _ := facade.DB.Model(&table).Where("id", identity.Uid).Find()
	if utils.Is.Empty(item) {
		this.json(ctx, nil, facade.Lang(ctx, "用户不存在！"), 204)
		return
	}

	// 密码哈希：改密 / 重置密码后旧凭证立即失效（与中间件同一口径）
	if utils.Hash.Sum32(cast.ToStringMap(item)["password"]) != identity.Hash {
		this.json(ctx, nil, facade.Lang(ctx, "%s 无效！", "Authorization"), 400)
		return
	}

	// token 有效时长
	valid := identity.Valid

	// 续签：作废旧会话、签发新会话；旧 JWT 在这里也会转成 session
	if cast.ToBool(params["renew"]) {
		newToken, newValid, err := facade.SessionLoginReplace(
			table.Id, identity.Hash, ctx.ClientIP(), ctx.Request.UserAgent(), identity.Method, identity.Sid,
		)
		if err != nil {
			this.json(ctx, nil, facade.Lang(ctx, "续签失败，请重新登录！"), 500)
			return
		}
		// 旧会话已由 SessionLoginReplace 一并销毁
		token = newToken
		valid = newValid
		// 往客户端写入cookie - 存储登录token
		setToken(ctx, token)
	}

	// 分级脱敏：本人数据保留账号/邮箱/手机号，但移除密码与管理员备注，
	// 并清理封禁记录里的管理侧数据（见 privacy.go）
	this.meta.privacyUserAs(item, this.meta.privacyLevel(ctx), cast.ToInt(item["id"]))

	// 头像框的洞大小 / 偏移是「佩戴时」抄进 users.json 的副本，后台改装扮后会过期。
	// 这里按装扮当前配置重算一次，前端拿到的永远是生效中的值
	// （不依赖「改装扮 → 同步佩戴者」那条链路是否跑成功）。
	item = model.ApplyUserFrameRenderState(item)

	// 本人认证摘要：前端把它存进 user store，侧边栏 / 用户中心的头像右下角
	// 靠它画认证角标；别人的认证在列表接口里由 model.SanitizeAuthor 附加，
	// 本人数据不走那条链路，所以这里补一次
	attachUserCert(item)

	this.json(ctx, gin.H{
		"user":       item,
		"token":      token,
		"valid_time": valid,
	}, facade.Lang(ctx, facade.Lang(ctx, "合法的token！")), 200)
}

// attachUserCert - 给「本人」用户数据补上认证摘要 cert
//
// 公开列表里的作者信息由 model.SanitizeAuthor → attachAuthorCert 统一附加，
// 但登录 / check-token 返回的是本人数据，不经过那条链路。不补的话，
// 前端 user.cert 为空，SidebarUserCard 等位置的认证角标就不会渲染。
func attachUserCert(item map[string]any) {
	if utils.Is.Empty(item) {
		return
	}

	uid := cast.ToInt(item["id"])
	if uid <= 0 {
		return
	}

	if cert := model.CertBadgeSummary(uid); cert != nil {
		item["cert"] = cert
	}
}

// captcha - 获取滑块验证题（公开）
//
// 使用场景：同一手机号 / 邮箱 5 分钟内重复请求发送验证码时，中间件要求先过滑块
// （见 app/transport/api/middleware/captcha.go）。正常流程中题目随 428 响应一起下发，
// 这个接口用于「题目过期」或「校验失败次数超限作废」后主动换一题。
func (this *Comm) captcha(ctx *gin.Context) {
	result := model.IssueSliderCaptcha(ctx.ClientIP())
	result["type"] = model.CaptchaTypeSlider
	this.json(ctx, result, facade.Lang(ctx, "查询成功！"), 200)
}

// captchaImage - 获取图片验证题（公开）
//
// GET /api/comm/captcha-image?mode=mixed
// 正常流程中题目随 428 响应一起下发，本接口用于「看不清 / 过期 / 作废」后换一题。
// mode 省略时取后台配置的 image_mode，非法值由 model.IssueImageCaptcha 回退 mixed。
func (this *Comm) captchaImage(ctx *gin.Context) {
	params := this.params(ctx)
	mode := cast.ToString(params["mode"])
	if utils.Is.Empty(mode) {
		mode = model.ImageMode()
	}
	this.json(ctx, model.IssueImageCaptcha(ctx.ClientIP(), mode), facade.Lang(ctx, "查询成功！"), 200)
}

// 退出登录
func (this *Comm) logout(ctx *gin.Context) {

	host := ctx.Request.Host
	if strings.Contains(host, ":") {
		host = strings.Split(host, ":")[0]
	}

	tokenName := cast.ToString(facade.AppToml.Get("app.token_name", "INIS_LOGIN_TOKEN"))

	// 服务端撤销会话：JWT 时代退出登录只清 cookie，令牌本身仍然有效；
	// 现在必须同步删除 Redis 里的 session，否则旧 token 被抓到还能继续用
	token := ctx.Request.Header.Get("Authorization")
	if utils.Is.Empty(token) {
		token, _ = ctx.Cookie(tokenName)
	}
	facade.SessionDestroy(token)

	// 后台管理会话一并结束：否则退出前台登录后后台登录态还在，等于没退出
	adminToken, _ := ctx.Cookie(facade.AdminTokenName())
	facade.SessionDestroy(adminToken)
	clearAdminToken(ctx)

	// 清除 cookie：domain 必须与登录时 setToken 的 domain 一致，否则无法清除
	// 同时兼容带域名和空域名两种写法
	ctx.SetCookie(tokenName, "", -1, "/", host, false, false)
	ctx.SetCookie(tokenName, "", -1, "/", "", false, false)

	this.json(ctx, nil, facade.Lang(ctx, "退出成功！"), 200)
}

// ============================== 后台管理会话 ==============================
//
// 前台登录态（INIS_LOGIN_TOKEN）长期挂在浏览器上，一旦被 XSS / 共享电脑 /
// 代理日志拿到，就等于拿到了后台入口。后台因此另建一条会话：
//   - 独立 cookie（INIS_ADMIN_TOKEN）+ scope=admin，与前台会话互不通用；
//   - 有效期更短（crypt.toml 的 session.admin_expire，默认 2 小时）；
//   - 只能由「有后台页面权限」的账号签发：统一登录入口 /auth/login 输一次密码即同时签发，
//     会话过期后才需要重新验证（弹窗兜底）；
//   - 退出登录 / 改密 / 封禁时与前台会话一起失效（SessionDestroyUser 走版本号）。

// issueAdminSession - 为已通过密码校验的账号签发后台管理会话
//
// 与 adminLogin 的后半段同源：scope=admin 会话 + 独立 cookie。密码当前已校验过，
// 这里不再比对；权限、状态等前置条件由调用方在签发前确认。
func issueAdminSession(ctx *gin.Context, table model.Users) (int64, error) {

	sid, expire, err := facade.SessionLoginScope(
		facade.SessionScopeAdmin,
		table.Id,
		utils.Hash.Sum32(table.Password),
		ctx.ClientIP(),
		ctx.Request.UserAgent(),
		"后台密码验证",
	)
	if err != nil {
		return 0, err
	}

	setAdminToken(ctx, sid)
	// 之前的后台验证失败计数一并清掉：密码已经验对，不该留着快触发的锁
	adminLoginReset(ctx.ClientIP(), table.Id)

	facade.Log.Info(map[string]any{
		"uid":   table.Id,
		"ip":    ctx.ClientIP(),
		"agent": ctx.Request.UserAgent(),
	}, "登录时已签发后台管理会话")

	return expire, nil
}

// adminLogin - 签发后台管理会话
//
// 身份来自前台会话（Authorization 或 INIS_LOGIN_TOKEN），但必须重新提交密码：
// 拿到前台 token 的人（例如 XSS）并不知道密码，因此无法自己换出后台会话。
func (this *Comm) adminLogin(ctx *gin.Context) {

	tokenName := cast.ToString(facade.AppToml.Get("app.token_name", "INIS_LOGIN_TOKEN"))
	token := ctx.Request.Header.Get("Authorization")
	if utils.Is.Empty(token) {
		token, _ = ctx.Cookie(tokenName)
	}

	// 只认前台会话：后台会话不能用来续签自己
	//
	// 前台会话失效返回 400（不是 401）：前端在后台密码弹窗里再试一次即可，
	// 回 401 会被全局拦截器当成「登录态异常」，把用户整体登出并弹「需要手动清除 cookie」。
	identity, err := facade.AuthenticateToken(token)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "登录已过期，请重新登录！"), 400)
		return
	}

	params := this.params(ctx)
	password := cast.ToString(params["password"])
	if utils.Is.Empty(password) {
		this.json(ctx, nil, facade.Lang(ctx, "请输入登录密码！"), 400)
		return
	}

	// 失败锁定：IP 与账号双维度，15 分钟内各 5 次。
	// 放在校验之前，避免锁定期间还去查库、比对密码。
	if adminLoginLocked(ctx.ClientIP(), identity.Uid) {
		facade.Log.Warn(map[string]any{
			"uid": identity.Uid, "ip": ctx.ClientIP(),
		}, "后台登录被拒绝：失败次数过多，已临时锁定")
		this.json(ctx, nil, facade.Lang(ctx, "密码错误次数过多，请 15 分钟后再试！"), 429)
		return
	}

	table := model.Users{}
	item, _ := facade.DB.Model(&table).Where("id", identity.Uid).Find()
	if utils.Is.Empty(item) || table.Id <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "用户不存在！"), 404)
		return
	}

	if utils.Is.Empty(table.Password) {
		this.json(ctx, nil, facade.Lang(ctx, "该帐号未设置密码，无法进入后台！"), 400)
		return
	}

	// 重新验证密码：这是「后台入口」的唯一凭证，失败不做任何暗示性提示
	if !utils.Password.Verify(table.Password, password) {
		adminLoginFail(ctx.ClientIP(), table.Id)
		facade.Log.Warn(map[string]any{
			"uid": table.Id, "ip": ctx.ClientIP(), "ua": ctx.Request.UserAgent(),
		}, "后台管理会话验证失败：密码错误")
		this.json(ctx, nil, facade.Lang(ctx, "密码错误！"), 400)
		return
	}

	// 只有「有后台页面权限」的账号才允许签发（root 分组 / 权限组配置了后台页面）
	if !backendUser(table.Id) {
		this.json(ctx, nil, facade.Lang(ctx, "当前账号没有后台管理权限！"), 403)
		return
	}

	// 冻结 / 待审核 / 封禁限制登录：与前台登录同一套拦截口径
	if !this.assertLoginAllowed(ctx, table) {
		return
	}

	sid, expire, err := facade.SessionLoginScope(
		facade.SessionScopeAdmin,
		table.Id,
		utils.Hash.Sum32(table.Password),
		ctx.ClientIP(),
		ctx.Request.UserAgent(),
		"后台密码验证",
	)
	if err != nil {
		facade.Log.Error(map[string]any{"uid": table.Id, "error": err.Error()}, "创建后台管理会话失败")
		this.json(ctx, nil, facade.Lang(ctx, "验证失败，请稍后重试！"), 500)
		return
	}

	setAdminToken(ctx, sid)

	// 验证通过：清掉失败计数，避免「错 4 次后成功」还留着一个快触发的锁
	adminLoginReset(ctx.ClientIP(), table.Id)

	facade.Log.Info(map[string]any{
		"uid":   table.Id,
		"ip":    ctx.ClientIP(),
		"agent": ctx.Request.UserAgent(),
	}, "已签发后台管理会话")

	this.json(ctx, gin.H{
		"valid_time": expire,
	}, facade.Lang(ctx, "验证成功！"), 200)
}

// adminCheck - 校验后台管理会话是否有效（前端进入后台前调用）
func (this *Comm) adminCheck(ctx *gin.Context) {

	token, _ := ctx.Cookie(facade.AdminTokenName())
	if utils.Is.Empty(token) {
		jsonAdminAuthRequired(ctx, "进入后台需要重新验证密码！")
		return
	}

	identity, err := facade.AuthenticateSession(token, facade.SessionScopeAdmin)
	if err != nil {
		clearAdminToken(ctx)
		jsonAdminAuthRequired(ctx, "进入后台需要重新验证密码！")
		return
	}

	table := model.Users{}
	item, _ := facade.DB.Model(&table).Where("id", identity.Uid).Find()
	if utils.Is.Empty(item) {
		clearAdminToken(ctx)
		jsonAdminAuthRequired(ctx, "用户不存在！")
		return
	}

	// 改密 / 重置密码后旧会话立即失效（与中间件同一口径）
	if utils.Hash.Sum32(item["password"]) != identity.Hash {
		facade.SessionDestroy(identity.Sid)
		clearAdminToken(ctx)
		jsonAdminAuthRequired(ctx, "进入后台需要重新验证密码！")
		return
	}

	// 权限被回收（分组里已没有后台页面）时不再续用
	if !backendUser(identity.Uid) {
		facade.SessionDestroy(identity.Sid)
		clearAdminToken(ctx)
		this.json(ctx, nil, facade.Lang(ctx, "当前账号没有后台管理权限！"), 403)
		return
	}

	this.json(ctx, gin.H{
		"valid_time": identity.Valid,
	}, facade.Lang(ctx, "管理会话有效！"), 200)
}

// jsonAdminAuthRequired 后台管理会话失效的专用响应
//
// auth 必须放在**响应体顶层**（与 middleware/rule.go 的 401 保持一致）：
// 前端 api/request.js 靠 `data.auth === 'admin'` 判断「该弹密码框」，
// 而 base.json() 只会把内容塞进 data 里 —— 那样会被当成普通 401，
// 触发「登录状态异常，需要手动清除 cookie」的登出弹窗（后台进不去、前台登录态也被清掉）。
func jsonAdminAuthRequired(ctx *gin.Context, msg string) {
	ctx.JSON(http.StatusOK, gin.H{
		"code": 401,
		"msg":  facade.Lang(ctx, msg),
		"data": nil,
		"auth": "admin",
	})
}

// adminLogout - 结束后台管理会话（只退后台，不影响前台登录态）
func (this *Comm) adminLogout(ctx *gin.Context) {

	token, _ := ctx.Cookie(facade.AdminTokenName())
	facade.SessionDestroy(token)
	clearAdminToken(ctx)

	this.json(ctx, nil, facade.Lang(ctx, "已退出后台！"), 200)
}

// setAdminToken 写入后台管理会话 cookie
//
// HttpOnly：前端不需要读它（请求会自动带上），脚本读不到 → XSS 也偷不走后台会话。
// path 用 "/"：与前台 cookie 一致，避免按路径分叉后 401 时清不掉。
// Secure：HTTPS（含反代回源）下才加，避免后台会话在明文链路里被顺带传出去。
func setAdminToken(ctx *gin.Context, token string) {
	expire := facade.SessionCookieExpireFor(facade.SessionScopeAdmin)

	// 反代终止 TLS 时 Go 看不到 TLS，靠头判断。
	// 宝塔的 nginx 只设 X-Scheme（不是 X-Forwarded-Proto），两个都要认，
	// 否则 HTTPS 站点上的后台 cookie 会缺 Secure 标志。
	scheme := ctx.GetHeader("X-Forwarded-Proto")
	if scheme == "" {
		scheme = ctx.GetHeader("X-Scheme")
	}
	secure := ctx.Request.TLS != nil || strings.EqualFold(scheme, "https")

	// 用 http.SetCookie 而不是 ctx.SetCookie：gin 的封装不支持 SameSite。
	// 后台会话必须是 Strict —— 跨站请求根本不带这个 cookie，
	// 配合 authAdmin 里的 Origin 校验，构成 CSRF 的两道防线。
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     facade.AdminTokenName(),
		Value:    token,
		Path:     "/",
		MaxAge:   expire,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// clearAdminToken 清除后台管理会话 cookie（删除只按 name+domain+path 匹配，HttpOnly 不影响）
func clearAdminToken(ctx *gin.Context) {
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     facade.AdminTokenName(),
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		SameSite: http.SameSiteStrictMode,
	})
}

// requestIsSecure - 本次请求是否走 HTTPS（直连 TLS 或反代透传）
//
// 反代终止 TLS 时 Go 看不到 TLS，靠头判断；宝塔的 nginx 只设 X-Scheme，
// 所以两个头都要认（与 setAdminToken 口径一致）。
func requestIsSecure(ctx *gin.Context) bool {
	scheme := ctx.GetHeader("X-Forwarded-Proto")
	if scheme == "" {
		scheme = ctx.GetHeader("X-Scheme")
	}
	return ctx.Request.TLS != nil || strings.EqualFold(scheme, "https")
}

// 设置登录token到客户的cookie中
func setToken(ctx *gin.Context, token any) {

	expire := facade.SessionCookieExpire()
	tokenName := cast.ToString(facade.AppToml.Get("app.token_name", "INIS_LOGIN_TOKEN"))

	// domain 传空：写入 host-only cookie（不带 Domain 属性）。
	// 关键：必须与 abortWithError 中的清除方式保持一致——浏览器按 name+domain+path
	// 三元组匹配 cookie，若写入带 Domain=host 而清除时不带，二者是不同条目，
	// 将导致 401 时 cookie 永远无法被清除（旧 token 持续污染后续请求）。
	//
	// 安全属性：
	//   - HttpOnly：脚本读不到会话 cookie（前端已改用 localStorage 里的副本发 Authorization，
	//     不再由 JS 写 cookie，见 shared/stores/user.js）；
	//   - SameSite=Lax：跨站 POST/PUT/DELETE 不携带会话，配合非后台接口的同源校验兜住 CSRF；
	//   - Secure：HTTPS 下才加，避免明文链路里传递会话。
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     tokenName,
		Value:    cast.ToString(token),
		Path:     "/",
		MaxAge:   expire,
		HttpOnly: true,
		Secure:   requestIsSecure(ctx),
		SameSite: http.SameSiteLaxMode,
	})
}

// 获取注册配置
func (this *Comm) signInConfig(ctx *gin.Context) (result map[string]any) {

	// 是否允许注册
	cacheName := "[GET]config[ALLOW_REGISTER]"

	// 如果缓存中存在，则直接使用缓存中的数据
	if this.cache.enable(ctx) && facade.Cache.Has(cacheName) {
		return cast.ToStringMap(facade.Cache.Get(cacheName))
	}

	// 不存在则查询数据库
	result, _ = facade.DB.Model(&model.Config{}).Where("key", "ALLOW_REGISTER").Find()
	// 写入缓存
	go facade.Cache.Set(cacheName, result)

	return result
}

// 登录增加经验值
func (this *Comm) loginExp(uid any) {
	_ = (&model.EXP{}).Add(model.EXP{
		Type:        "login",
		Uid:         cast.ToInt(uid),
		Description: "登录奖励！",
	})
	// 登录同时赚取积分
	_ = (&model.Integral{}).Add(model.Integral{
		Type: "login",
		Uid:  cast.ToInt(uid),
	})
}

// 添加默认权限
// 注册后为新用户分配「默认权限组」：分组 ID 来自 ALLOW_REGISTER 配置的 text 字段
// （形如 "|1|2|" / "1,2"，由 utils.Unity.Ids 按数字提取，空值表示不分配任何权限组）
func (this *Comm) auth(uid any) {

	// 获取注册配置
	config, _ := facade.DB.Model(&model.Config{}).Where("key", "ALLOW_REGISTER").Find()
	// 配置不存在 - 跳过
	if utils.Is.Empty(config) {
		return
	}

	// 默认权限
	ids := utils.Unity.Ids(config["text"])

	// 兜底：后台没有配置默认权限组时，把新用户放进系统内置的「普通用户」分组
	// （见 model.EnsureAuthGroups）。该组 rules/pages 为空，等价于「不授予任何权限」，
	// 只是让用户有个归属组，方便后台整组追加权限、按组统计；配置了默认组则以配置为准。
	if len(ids) == 0 {
		if id := model.OrdinaryAuthGroupId(); id > 0 {
			ids = []any{id}
		}
	}

	// 是否真正写入了权限组（用于判断要不要清权限缓存）
	changed := false

	for _, id := range ids {
		// 查找权限分组数据
		item, _ := facade.DB.Model(&model.AuthGroup{}).WithTrashed().Where("id", id).Find()
		// 分组不存在 - 跳过（注意是 continue：某个 ID 失效不应中断后续分组）
		if utils.Is.Empty(item) {
			continue
		}
		uids := utils.Unity.Ids(item["uids"])
		// 如果分组中没有该用户
		if !utils.In.Array(uid, uids) {
			uids = append(uids, uid)
			if _, err := facade.DB.Model(&model.AuthGroup{}).Where("id", id).Update(map[string]any{
				"uids": fmt.Sprintf("|%v|", strings.Join(cast.ToStringSlice(utils.ArrayUnique(utils.ArrayEmpty(uids))), "|")),
			}); err == nil {
				changed = true
			}
		}
	}

	// 权限变化后清掉该用户的权限缓存（key 形如 user[uid][rule-group]，无过期时间）
	if changed {
		go facade.Cache.DelTags(fmt.Sprintf("user[%v]", uid))
	}
}
