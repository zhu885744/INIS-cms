package controller

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"

	"inis/app/facade"
	"inis/app/model"
)

// ============================== 双因素认证（2FA / TOTP） ==============================
//
// 与第一因子（密码 / 验证码 / 第三方）解耦：第一因子通过后统一过 twoFactorGate，
// 需要二次验证时只发「挑战票据」，绝不下发最终会话；挑战通过后才调用 completeLogin 发号。
// 这样密码登录、验证码登录、第三方登录、强制绑定引导共用同一条安全链路，不存在绕过口。
//
// 绑定流程把「备用验证方式」作为硬性前置条件：
//   - setup-start 同时生成主认证器密钥、可选备用认证器密钥与 10 枚一次性恢复码；
//   - setup-confirm 必须校验主认证器 6 位码，并回传与服务端一致的全部恢复码且显式确认已保存；
//   - 只有恢复码成功落库后才把 Enabled 置 1，避免主设备丢失后账号被永久锁死。
//
// 受信任设备：Cookie 只存随机票据（HttpOnly / SameSite=Lax / HTTPS 下 Secure），
// 数据库只存票据的 SHA-256 哈希，默认 30 天免验证，可在账号安全页随时撤销。

const (
	twoFactorTrustCookie     = "INIS_2FA_TRUST"
	twoFactorChallengePrefix = "two-factor:challenge:"
	twoFactorSetupPrefix     = "two-factor:setup:"
	twoFactorChallengeTTL    = 5 * time.Minute
	twoFactorSetupTTL        = 10 * time.Minute
	twoFactorMaxAttempts     = 5
)

type TwoFactor struct {
	base
}

// twoFactorChallenge - 第一因子通过后的待验证挑战（存缓存，一次性消费）
type twoFactorChallenge struct {
	Uid      int    `json:"uid"`
	Hash     string `json:"hash"`
	Account  string `json:"account"`
	Nickname string `json:"nickname"`
	Ip       string `json:"ip"`
	Agent    string `json:"agent"`
	Method   string `json:"method"`
	Setup    bool   `json:"setup"` // true = 强制绑定引导，需先完成绑定才发号
	Fails    int    `json:"fails"`
}

// twoFactorPending - 绑定向导的待确认状态（存缓存）
type twoFactorPending struct {
	Uid          int      `json:"uid"`
	Secret       string   `json:"secret"`
	BackupSecret string   `json:"backup_secret"`
	Codes        []string `json:"codes"`
}

// IGET - GET请求本体
func (this *TwoFactor) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))
	allow := map[string]any{
		"status":  this.status,
		"devices": this.devices,
	}
	err := this.call(allow, method, ctx)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

// IPOST - POST请求本体
func (this *TwoFactor) IPOST(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))
	allow := map[string]any{
		"setup-start":   this.setupStart,
		"setup-confirm": this.setupConfirm,
		"verify":        this.verify,
		"disable":       this.disable,
		"recovery":      this.recovery,
		"device-revoke": this.deviceRevoke,
		"admin-reset":   this.adminReset,
	}
	err := this.call(allow, method, ctx)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

// IPUT / IDEL / INDEX - 2FA 全部走 POST / GET
func (this *TwoFactor) IPUT(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", "not allowed"), 405)
}

func (this *TwoFactor) IDEL(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", "not allowed"), 405)
}

func (this *TwoFactor) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

// ============================== 缓存与 Cookie 工具 ==============================

func twoFactorCacheSet(key string, value any, ttl time.Duration) bool {
	if facade.Cache == nil {
		return false
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return false
	}
	return facade.Cache.Set(key, string(raw), ttl)
}

func twoFactorCacheGet(key string, dest any) bool {
	if facade.Cache == nil || key == "" {
		return false
	}
	cached := facade.Cache.Get(key)
	if utils.Is.Empty(cached) {
		return false
	}
	var raw []byte
	switch value := cached.(type) {
	case string:
		raw = []byte(value)
	case []byte:
		raw = value
	default:
		b, err := json.Marshal(value)
		if err != nil {
			return false
		}
		raw = b
	}
	return json.Unmarshal(raw, dest) == nil
}

func twoFactorTrustedCookie(ctx *gin.Context) string {
	value, err := ctx.Cookie(twoFactorTrustCookie)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func twoFactorSetTrustCookie(ctx *gin.Context, token string, days int) {
	if days <= 0 {
		days = 30
	}
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     twoFactorTrustCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   days * 86400,
		HttpOnly: true,
		Secure:   requestIsSecure(ctx),
		SameSite: http.SameSiteLaxMode,
	})
}

func twoFactorCookieClear(ctx *gin.Context) {
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     twoFactorTrustCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   requestIsSecure(ctx),
		SameSite: http.SameSiteLaxMode,
	})
}

func twoFactorIssuer() string {
	name := strings.TrimSpace(cast.ToString(facade.AppToml.Get("app.name", "inis")))
	if name == "" {
		name = "inis"
	}
	return name
}

// ============================== 登录门禁与统一发号 ==============================

// twoFactorGate - 第一因子通过后的 2FA 门禁
//
// 返回 true 表示响应已写出（挑战 / 强制绑定引导），调用方必须直接 return；
// 返回 false 表示无需 2FA 或已由受信任设备放行，调用方继续签发会话。
func twoFactorGate(ctx *gin.Context, uid int, hash, account, nickname, method string) bool {
	setting := model.TwoFactorSettings()
	if setting.Mode == model.TwoFactorOff || uid <= 0 {
		return false
	}

	// 受信任设备免验证：Cookie 只带随机票据，库里核验哈希与过期时间
	if token := twoFactorTrustedCookie(ctx); token != "" {
		if device := model.TrustedDeviceByHash(uid, model.TrustedDeviceHash(token)); device != nil {
			model.TouchTrustedDevice(cast.ToInt(device["id"]))
			return false
		}
		twoFactorCookieClear(ctx)
	}

	challenge := twoFactorChallenge{
		Uid:      uid,
		Hash:     hash,
		Account:  account,
		Nickname: nickname,
		Ip:       ctx.ClientIP(),
		Agent:    ctx.Request.UserAgent(),
		Method:   method,
	}

	if model.TwoFactorEnabled(uid) {
		ticket := issueTwoFactorChallenge(challenge, false)
		if ticket == "" {
			(&Comm{}).json(ctx, nil, facade.Lang(ctx, "登录验证服务暂不可用，请稍后重试！"), 500)
			return true
		}
		(&Comm{}).json(ctx, facade.H{
			"need_2fa":     true,
			"ticket":       ticket,
			"trusted_days": setting.TrustedDays,
		}, facade.Lang(ctx, "请输入双因素认证验证码！"), 200)
		return true
	}

	// 管理员开启强制绑定：未绑定用户不能直接拿最终会话，先完成绑定向导（含恢复码）
	if setting.Mode == model.TwoFactorForced {
		challenge.Setup = true
		ticket := issueTwoFactorChallenge(challenge, true)
		if ticket == "" {
			(&Comm{}).json(ctx, nil, facade.Lang(ctx, "登录验证服务暂不可用，请稍后重试！"), 500)
			return true
		}
		(&Comm{}).json(ctx, facade.H{
			"need_2fa_setup": true,
			"ticket":         ticket,
			"trusted_days":   setting.TrustedDays,
		}, facade.Lang(ctx, "管理员已开启强制双因素认证，请先完成绑定！"), 200)
		return true
	}

	return false
}

func issueTwoFactorChallenge(challenge twoFactorChallenge, setup bool) string {
	if facade.Cache == nil {
		return ""
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	ticket := hex.EncodeToString(buf)
	key := twoFactorChallengePrefix + ticket
	// 存储时显式标记 setup，避免调用方传参不一致
	challenge.Setup = setup
	if !twoFactorCacheSet(key, challenge, twoFactorChallengeTTL) {
		return ""
	}
	return ticket
}

// completeLogin - 统一的最终登录发号入口
//
// 密码登录 / 验证码登录 / 第三方登录 / 2FA 挑战成功后都走这里，
// 保证会话签发、脱敏、后台会话、登录奖励与登录通知只有一处实现。
func completeLogin(ctx *gin.Context, uid int, hash, account, nickname, ip, agent, method string, extra facade.H) bool {

	table := model.Users{}
	item, _ := facade.DB.Model(&table).Where("id", uid).Find()
	if utils.Is.Empty(item) {
		(&Comm{}).json(ctx, nil, facade.Lang(ctx, "用户不存在！"), 204)
		return false
	}
	if !assertLoginAllowed(ctx, table) {
		return false
	}

	token, valid, err := facade.SessionLogin(uid, hash, ip, agent, method)
	if err != nil {
		facade.Log.Error(map[string]any{"uid": uid, "error": err.Error()}, "创建登录会话失败")
		(&Comm{}).json(ctx, nil, facade.Lang(ctx, "登录失败，请稍后重试！"), 500)
		return false
	}

	comm := &Comm{}
	comm.meta.privacyUserAs(item, comm.meta.privacyLevel(ctx), cast.ToInt(item["id"]))
	attachUserCert(item)
	item["login_time"] = time.Now().Unix()
	facade.DB.Model(&table).Where("id", uid).Update(map[string]any{
		"login_time": item["login_time"],
	})

	result := facade.H{
		"user":       item,
		"token":      token,
		"valid_time": valid,
	}

	setToken(ctx, token)
	go loginReward(uid)

	// 自愿绑定但尚未绑定时，随正常登录返回引导标记（不阻断登录）
	setting := model.TwoFactorSettings()
	if setting.Mode == model.TwoFactorOptional && !model.TwoFactorEnabled(uid) {
		result["need_2fa_setup"] = true
	}

	// 有后台页面权限的账号同 Request 签发独立后台会话（与 Comm.login 一致）
	if backendUser(uid) {
		if expire, err := issueAdminSession(ctx, table); err != nil {
			facade.Log.Error(map[string]any{"uid": uid, "error": err.Error()}, "签发后台管理会话失败")
		} else {
			result["admin_valid_time"] = expire
		}
	}

	if account == "" {
		account = cast.ToString(item["account"])
	}
	if nickname == "" {
		nickname = cast.ToString(item["nickname"])
	}
	go func(uid int, account, nickname, ip, ua string) {
		notification := new(model.Notification)
		if _, e := notification.CreateLoginNotification(uid, account, nickname, ip, ua); e != nil {
			facade.Log.Error(map[string]any{"error": e.Error(), "uid": uid}, "发送账号登录通知失败")
		}
	}(uid, account, nickname, ip, agent)

	for key, value := range extra {
		result[key] = value
	}

	comm.json(ctx, result, facade.Lang(ctx, "登录成功！"), 200)
	return true
}

// ============================== 对外接口 ==============================

// status - 当前用户的 2FA 状态（安全页 / 登录后引导用）
func (this *TwoFactor) status(ctx *gin.Context) {
	uid := this.meta.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}

	setting := model.TwoFactorSettings()
	cfg := model.UserTwoFactorOf(uid)
	enabled := cfg != nil && cast.ToInt(cfg["enabled"]) == 1

	this.json(ctx, facade.H{
		"enabled":        enabled,
		"mode":           setting.Mode,
		"trusted_days":   setting.TrustedDays,
		"setup_required": setting.Mode == model.TwoFactorForced && !enabled,
		"backup_enabled": enabled && !utils.Is.Empty(cfg["backup_secret"]),
		"recovery_left":  model.RecoveryCodesLeft(uid),
		"devices":        model.TrustedDeviceList(uid),
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// setupStart - 生成绑定密钥、备用认证器密钥与一次性恢复码
func (this *TwoFactor) setupStart(ctx *gin.Context) {
	uid := this.meta.user(ctx).Id
	account := cast.ToString(this.meta.user(ctx).Account)
	nickname := cast.ToString(this.meta.user(ctx).Nickname)
	// 强制绑定引导时用户还没有最终会话，凭登录阶段下发的一次性票据识别身份
	if ticket := strings.TrimSpace(cast.ToString(this.params(ctx)["ticket"])); ticket != "" {
		var challenge twoFactorChallenge
		if twoFactorCacheGet(twoFactorChallengePrefix+ticket, &challenge) && challenge.Setup && challenge.Uid > 0 {
			uid = challenge.Uid
			account = challenge.Account
			nickname = challenge.Nickname
		}
	}
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}
	if model.TwoFactorSettings().Mode == model.TwoFactorOff {
		this.json(ctx, nil, facade.Lang(ctx, "管理员未开启双因素认证！"), 403)
		return
	}
	if model.TwoFactorEnabled(uid) {
		this.json(ctx, nil, facade.Lang(ctx, "你已经开启双因素认证，请先关闭后再重新绑定！"), 400)
		return
	}

	secret, err := model.TotpSecret()
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "生成认证密钥失败！"), 500)
		return
	}
	backupSecret, err := model.TotpSecret()
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "生成备用认证密钥失败！"), 500)
		return
	}
	codes := model.GenerateRecoveryCodes(model.TwoFactorRecoveryCount)
	pending := twoFactorPending{
		Uid:          uid,
		Secret:       secret,
		BackupSecret: backupSecret,
		Codes:        codes,
	}
	if !twoFactorCacheSet(twoFactorSetupPrefix+cast.ToString(uid), pending, twoFactorSetupTTL) {
		this.json(ctx, nil, facade.Lang(ctx, "缓存服务不可用，请稍后重试！"), 500)
		return
	}

	issuer := twoFactorIssuer()
	if account == "" {
		account = nickname
	}
	if account == "" {
		account = cast.ToString(uid)
	}

	this.json(ctx, facade.H{
		"secret":         secret,
		"uri":            model.TotpURI(issuer, account, secret),
		"backup_secret":  backupSecret,
		"backup_uri":     model.TotpURI(issuer+" Backup", account, backupSecret),
		"recovery_codes": codes,
		"trusted_days":   model.TwoFactorSettings().TrustedDays,
	}, facade.Lang(ctx, "请先保存恢复码并完成验证！"), 200)
}

// setupConfirm - 确认绑定（含备用验证方式强制确认）
//
// 支持两种身份来源：
//  1. 已登录会话：安全页主动绑定；
//  2. ticket（forced 模式挑战票据）：用户登录后被强制引导绑定，绑定成功才发最终会话。
func (this *TwoFactor) setupConfirm(ctx *gin.Context) {
	params := this.params(ctx)
	uid := this.meta.user(ctx).Id
	challengeKey := ""
	var challenge twoFactorChallenge
	fromTicket := false

	if uid == 0 {
		ticket := strings.TrimSpace(cast.ToString(params["ticket"]))
		if ticket == "" || !twoFactorCacheGet(twoFactorChallengePrefix+ticket, &challenge) ||
			!challenge.Setup || challenge.Uid <= 0 {
			this.json(ctx, nil, facade.Lang(ctx, "绑定已过期，请重新登录！"), 400)
			return
		}
		uid = challenge.Uid
		challengeKey = twoFactorChallengePrefix + ticket
		fromTicket = true
	}

	setting := model.TwoFactorSettings()
	if setting.Mode == model.TwoFactorOff {
		this.json(ctx, nil, facade.Lang(ctx, "管理员未开启双因素认证！"), 403)
		return
	}
	if model.TwoFactorEnabled(uid) {
		this.json(ctx, nil, facade.Lang(ctx, "你已经开启双因素认证！"), 400)
		return
	}

	pendingKey := twoFactorSetupPrefix + cast.ToString(uid)
	var pending twoFactorPending
	if !twoFactorCacheGet(pendingKey, &pending) || pending.Uid != uid || pending.Secret == "" {
		this.json(ctx, nil, facade.Lang(ctx, "绑定信息已过期，请重新获取认证密钥！"), 400)
		return
	}

	// 1) 主认证器 6 位码必填
	code := strings.TrimSpace(cast.ToString(params["code"]))
	if !model.TotpVerify(pending.Secret, code, time.Now()) {
		this.json(ctx, nil, facade.Lang(ctx, "认证器验证码错误，请检查设备时间后重试！"), 400)
		return
	}

	// 2) 备用验证方式强制确认：必须勾选已保存恢复码，并回传与服务端一致的全部恢复码
	if !cast.ToBool(params["confirmed"]) {
		this.json(ctx, nil, facade.Lang(ctx, "请先保存一次性恢复码并勾选确认，再完成绑定！"), 400)
		return
	}
	submitted := cast.ToStringSlice(params["recovery_codes"])
	if !sameStringSet(submitted, pending.Codes) {
		this.json(ctx, nil, facade.Lang(ctx, "恢复码校验不一致，请重新保存全部恢复码后再确认！"), 400)
		return
	}

	// 3) 可选登记第二个认证器（备机 / 密码管理器）；一旦提交则必须验过
	backupSecret := ""
	if backupCode := strings.TrimSpace(cast.ToString(params["backup_code"])); backupCode != "" {
		if !model.TotpVerify(pending.BackupSecret, backupCode, time.Now()) {
			this.json(ctx, nil, facade.Lang(ctx, "备用认证器验证码错误！"), 400)
			return
		}
		backupSecret = pending.BackupSecret
	}

	// 4) 先落恢复码，再启用主配置：任何一步失败都不会把用户锁在门外
	if err := model.ReplaceRecoveryCodes(uid, pending.Codes); err != nil {
		facade.Log.Error(map[string]any{"uid": uid, "error": err.Error()}, "写入 2FA 恢复码失败")
		this.json(ctx, nil, facade.Lang(ctx, "保存恢复码失败，请稍后重试！"), 500)
		return
	}

	cfg := model.UserTwoFactorOf(uid)
	if cfg == nil {
		row := model.UserTwoFactor{
			Uid:          uid,
			Enabled:      1,
			Secret:       pending.Secret,
			BackupSecret: backupSecret,
			CreatedAt:    time.Now().Unix(),
		}
		if _, err := facade.DB.Model(&model.UserTwoFactor{}).Create(&row); err != nil {
			this.json(ctx, nil, facade.Lang(ctx, "开启双因素认证失败，请稍后重试！"), 500)
			return
		}
	} else {
		if _, err := facade.DB.Model(&model.UserTwoFactor{}).Where("uid", uid).Update(map[string]any{
			"enabled":       1,
			"secret":        pending.Secret,
			"backup_secret": backupSecret,
		}); err != nil {
			this.json(ctx, nil, facade.Lang(ctx, "开启双因素认证失败，请稍后重试！"), 500)
			return
		}
	}

	facade.Cache.Del(pendingKey)

	extra := facade.H{"enabled": true, "backup_enabled": backupSecret != ""}
	if cast.ToBool(params["trust_device"]) {
		if token := this.trustCurrentDevice(ctx, uid, setting.TrustedDays); token != "" {
			extra["trusted_device"] = true
		}
	}

	// 强制绑定引导：完成绑定后直接签发最终登录会话
	if fromTicket {
		facade.Cache.Del(challengeKey)
		completeLogin(ctx, challenge.Uid, challenge.Hash, challenge.Account, challenge.Nickname,
			challenge.Ip, challenge.Agent, challenge.Method, extra)
		return
	}

	this.json(ctx, extra, facade.Lang(ctx, "双因素认证已开启！"), 200)
}

// verify - 校验登录挑战（TOTP 主/备认证器 或 一次性恢复码）
func (this *TwoFactor) verify(ctx *gin.Context) {
	params := this.params(ctx)
	ticket := strings.TrimSpace(cast.ToString(params["ticket"]))
	code := strings.TrimSpace(cast.ToString(params["code"]))
	key := twoFactorChallengePrefix + ticket

	var challenge twoFactorChallenge
	if ticket == "" || !twoFactorCacheGet(key, &challenge) || challenge.Uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "验证已过期，请重新登录！"), 400)
		return
	}
	if challenge.Setup {
		this.json(ctx, nil, facade.Lang(ctx, "请先完成双因素认证绑定！"), 400)
		return
	}

	cfg := model.UserTwoFactorOf(challenge.Uid)
	if cfg == nil || cast.ToInt(cfg["enabled"]) != 1 {
		this.json(ctx, nil, facade.Lang(ctx, "双因素认证状态已变更，请重新登录！"), 400)
		return
	}

	now := time.Now()
	passed := model.TotpVerify(cast.ToString(cfg["secret"]), code, now)
	if !passed && !utils.Is.Empty(cfg["backup_secret"]) {
		passed = model.TotpVerify(cast.ToString(cfg["backup_secret"]), code, now)
	}
	// 恢复码为 12 位可读码（XXXX-XXXX-XXXX），长度明显长于 6 位 TOTP，用后即焚
	if !passed && len(code) > 6 {
		passed = model.ConsumeRecoveryCode(challenge.Uid, code)
	}

	if !passed {
		challenge.Fails++
		if challenge.Fails >= twoFactorMaxAttempts {
			facade.Cache.Del(key)
			this.json(ctx, nil, facade.Lang(ctx, "错误次数过多，请重新登录！"), 400)
			return
		}
		twoFactorCacheSet(key, challenge, twoFactorChallengeTTL)
		this.json(ctx, nil, facade.Lang(ctx, "验证码或恢复码错误！"), 400)
		return
	}

	// 挑战票据一次性消费
	facade.Cache.Del(key)

	extra := facade.H{}
	if cast.ToBool(params["trust_device"]) {
		if token := this.trustCurrentDevice(ctx, challenge.Uid, model.TwoFactorSettings().TrustedDays); token != "" {
			extra["trusted_device"] = true
		}
	}

	completeLogin(ctx, challenge.Uid, challenge.Hash, challenge.Account, challenge.Nickname,
		challenge.Ip, challenge.Agent, challenge.Method, extra)
}

// disable - 关闭双因素认证（需再次验证，防止会话被劫持后直接关掉 2FA）
func (this *TwoFactor) disable(ctx *gin.Context) {
	uid := this.meta.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}
	if model.TwoFactorSettings().Mode == model.TwoFactorForced {
		this.json(ctx, nil, facade.Lang(ctx, "管理员已开启强制双因素认证，无法自行关闭！"), 403)
		return
	}

	cfg := model.UserTwoFactorOf(uid)
	if cfg == nil || cast.ToInt(cfg["enabled"]) != 1 {
		this.json(ctx, nil, facade.Lang(ctx, "尚未开启双因素认证！"), 400)
		return
	}

	code := strings.TrimSpace(cast.ToString(this.params(ctx)["code"]))
	now := time.Now()
	ok := model.TotpVerify(cast.ToString(cfg["secret"]), code, now) ||
		(!utils.Is.Empty(cfg["backup_secret"]) && model.TotpVerify(cast.ToString(cfg["backup_secret"]), code, now))
	if !ok && len(code) > 6 {
		ok = model.ConsumeRecoveryCode(uid, code)
	}
	if !ok {
		this.json(ctx, nil, facade.Lang(ctx, "验证码或恢复码错误！"), 400)
		return
	}

	model.ClearUserTwoFactor(uid)
	twoFactorCookieClear(ctx)
	this.json(ctx, gin.H{"enabled": false}, facade.Lang(ctx, "已关闭双因素认证！"), 200)
}

// recovery - 重新生成一次性恢复码（旧码立即作废，需验当前 TOTP）
func (this *TwoFactor) recovery(ctx *gin.Context) {
	uid := this.meta.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}

	cfg := model.UserTwoFactorOf(uid)
	if cfg == nil || cast.ToInt(cfg["enabled"]) != 1 {
		this.json(ctx, nil, facade.Lang(ctx, "请先开启双因素认证！"), 400)
		return
	}

	code := strings.TrimSpace(cast.ToString(this.params(ctx)["code"]))
	now := time.Now()
	if !model.TotpVerify(cast.ToString(cfg["secret"]), code, now) &&
		(utils.Is.Empty(cfg["backup_secret"]) || !model.TotpVerify(cast.ToString(cfg["backup_secret"]), code, now)) {
		this.json(ctx, nil, facade.Lang(ctx, "验证码错误！"), 400)
		return
	}

	codes := model.GenerateRecoveryCodes(model.TwoFactorRecoveryCount)
	if err := model.ReplaceRecoveryCodes(uid, codes); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "生成恢复码失败，请稍后重试！"), 500)
		return
	}
	this.json(ctx, gin.H{"recovery_codes": codes}, facade.Lang(ctx, "已生成新的恢复码，旧恢复码已作废，请妥善保存！"), 200)
}

// devices - 受信任设备列表
func (this *TwoFactor) devices(ctx *gin.Context) {
	uid := this.meta.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}
	this.json(ctx, gin.H{
		"list":         model.TrustedDeviceList(uid),
		"trusted_days": model.TwoFactorSettings().TrustedDays,
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// deviceRevoke - 撤销指定受信任设备（或全部）
func (this *TwoFactor) deviceRevoke(ctx *gin.Context) {
	uid := this.meta.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}
	params := this.params(ctx)
	all := cast.ToBool(params["all"])
	id := cast.ToInt(params["id"])
	if !all && id <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "缺少设备标识！"), 400)
		return
	}

	hash, ok := model.RevokeTrustedDevice(uid, id, all)
	if !ok {
		this.json(ctx, nil, facade.Lang(ctx, "设备不存在或撤销失败！"), 400)
		return
	}
	// 撤销了当前浏览器的设备时同步清 cookie
	if token := twoFactorTrustedCookie(ctx); token != "" && (all || hash == model.TrustedDeviceHash(token)) {
		twoFactorCookieClear(ctx)
	}
	this.json(ctx, gin.H{"revoked": true}, facade.Lang(ctx, "已撤销受信任设备！"), 200)
}

// adminReset - 管理员重置某用户的 2FA（账号丢失所有验证设备时的兜底恢复）
func (this *TwoFactor) adminReset(ctx *gin.Context) {
	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限重置用户的双因素认证！"), 403)
		return
	}
	uid := cast.ToInt(this.params(ctx)["uid"])
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "缺少用户ID！"), 400)
		return
	}
	model.ClearUserTwoFactor(uid)
	this.json(ctx, gin.H{"uid": uid, "enabled": false}, facade.Lang(ctx, "已重置该用户的双因素认证！"), 200)
}

// trustCurrentDevice - 登记当前浏览器为受信任设备并写 HttpOnly Cookie
func (this *TwoFactor) trustCurrentDevice(ctx *gin.Context, uid int, days int) string {
	token, err := model.NewTrustedDeviceToken()
	if err != nil {
		return ""
	}
	if err := model.SaveTrustedDevice(uid, token, this.header(ctx, "User-Agent"), ctx.ClientIP(), days); err != nil {
		facade.Log.Error(map[string]any{"uid": uid, "error": err.Error()}, "登记受信任设备失败")
		return ""
	}
	twoFactorSetTrustCookie(ctx, token, days)
	return token
}

// sameStringSet - 忽略顺序比较用户确认的恢复码与服务端生成的恢复码
func sameStringSet(a, b []string) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	left := append([]string{}, a...)
	right := append([]string{}, b...)
	for i := range left {
		left[i] = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(left[i]), " ", ""))
	}
	for i := range right {
		right[i] = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(right[i]), " ", ""))
	}
	sort.Strings(left)
	sort.Strings(right)
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
