package model

import (
	"strings"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"inis/app/facade"
)

// ============================== 安全验证配置（后台可配） ==============================
//
// 配置存在 config 表的一条记录里（key = SYSTEM_CAPTCHA，json 存各场景开关 +
// captcha_type 题型 + image_mode 图片字符模式），
// 由后台「系统配置 → 安全 → 安全验证」维护，路径：/api/config/save。
//
// 口径：
//   - 默认只开「发送验证码」防刷（同一手机号/邮箱 5 分钟内重复发送要过验证）；
//   - 登录 / 注册 / 改密 / 改绑 / 注销这些敏感操作默认**关闭**，
//     把「是否牺牲一点顺畅度换安全」交给站长按站点情况决定；
//   - 题型默认 slider，老配置没这个键时行为与之前完全一致；
//   - 修改后立即生效：config/save 会清掉 config[SYSTEM_CAPTCHA] 缓存。

// CaptchaConfigKey - 安全验证配置在 config 表的键
const CaptchaConfigKey = "SYSTEM_CAPTCHA"

// 题型（captcha_type）：slider=滑块，image=图片字符
//
// 全局切换，8 个场景开关保持不变：换成图片后只是「需要验证时下发什么题」，
// 哪些接口需要验证仍由下面的场景开关决定。
const (
	CaptchaTypeSlider = "slider"
	CaptchaTypeImage  = "image"
)

// 图片验证码字符模式（image_mode）
const (
	ImageModeNumber = "number" // 纯数字 0-9
	ImageModeLetter = "letter" // 纯大写字母（去掉 O/I/L 等易混字符）
	ImageModeMixed  = "mixed"  // 数字 + 去易混大写字母
)

// 配置 json 里的键名（与后台保存的字段名一致）
const (
	captchaTypeKey = "captcha_type"
	imageModeKey   = "image_mode"
)

// 滑块验证场景
const (
	// CaptchaSceneSendCode 发送验证码：同一目标 5 分钟内的第二次发送要求滑块
	CaptchaSceneSendCode = "send_code"
	// CaptchaSceneLogin 密码登录
	CaptchaSceneLogin = "login"
	// CaptchaSceneCodeLogin 验证码登录（提交验证码时）
	CaptchaSceneCodeLogin = "code_login"
	// CaptchaSceneRegister 注册（提交验证码时）
	CaptchaSceneRegister = "register"
	// CaptchaSceneResetPassword 重置 / 找回密码（提交新密码时）
	CaptchaSceneResetPassword = "reset_password"
	// CaptchaSceneChangeContact 修改邮箱 / 手机号（提交验证码时）
	CaptchaSceneChangeContact = "change_contact"
	// CaptchaSceneChangeAccount 修改账号（用户名）：没有「发送验证码」阶段，命中即校验
	CaptchaSceneChangeAccount = "change_account"
	// CaptchaSceneDestroy 注销账户（提交验证码时）
	CaptchaSceneDestroy = "destroy"
	// CaptchaSceneAdminLogin 进入后台管理（重新输入密码）：
	// 与前台登录分开配置，后台入口比前台更需要防撞库
	CaptchaSceneAdminLogin = "admin_login"
)

// captchaSceneList - 全部场景（顺序与后台展示一致）
var captchaSceneList = []string{
	CaptchaSceneSendCode,
	CaptchaSceneLogin,
	CaptchaSceneCodeLogin,
	CaptchaSceneRegister,
	CaptchaSceneResetPassword,
	CaptchaSceneChangeContact,
	CaptchaSceneChangeAccount,
	CaptchaSceneDestroy,
	CaptchaSceneAdminLogin,
}

// defaultCaptchaSettings - 默认配置：仅「发送验证码」防刷开启，题型为滑块
func defaultCaptchaSettings() facade.H {
	settings := facade.H{}
	for _, scene := range captchaSceneList {
		settings[scene] = 0
	}
	settings[CaptchaSceneSendCode] = 1
	settings[captchaTypeKey] = CaptchaTypeSlider
	settings[imageModeKey] = ImageModeMixed
	return settings
}

// CaptchaSettings - 读取滑块验证配置（缓存优先，缺失项用默认值兜底）
//
// 缓存名与 config/save 清理的名字保持一致（config[KEY]），否则后台改完要等重启才生效。
func CaptchaSettings() facade.H {
	settings := defaultCaptchaSettings()

	cacheName := "config[" + CaptchaConfigKey + "]"

	if facade.Cache.Has(cacheName) {
		if data, ok := facade.Cache.Get(cacheName).(map[string]any); ok {
			return mergeCaptchaSettings(settings, data)
		}
		if data, ok := facade.Cache.Get(cacheName).(facade.H); ok {
			return mergeCaptchaSettings(settings, data)
		}
	}

	item, _ := facade.DB.Model(&Config{}).Where("key", CaptchaConfigKey).Find()
	if !utils.Is.Empty(item) {
		if data, ok := item["json"].(map[string]any); ok {
			settings = mergeCaptchaSettings(settings, data)
			facade.Cache.Set(cacheName, settings)
		}
	}

	return settings
}

// CaptchaSceneEnabled - 指定场景是否需要安全验证（题型由 CaptchaType 决定）
func CaptchaSceneEnabled(scene string) bool {
	if utils.Is.Empty(scene) {
		return false
	}
	return cast.ToInt(CaptchaSettings()[scene]) == 1
}

// CaptchaType - 当前全局题型（slider / image）
//
// 缺省、脏数据、旧配置（没有这个键）一律回退 slider，保证升级后现有行为不变。
func CaptchaType() string {
	return NormalizeCaptchaType(cast.ToString(CaptchaSettings()[captchaTypeKey]))
}

// NormalizeCaptchaType - 题型归一化：只认 image，其余一律 slider
func NormalizeCaptchaType(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), CaptchaTypeImage) {
		return CaptchaTypeImage
	}
	return CaptchaTypeSlider
}

// ImageMode - 当前图片验证码字符模式
//
// 独立读取，供 428 下发题目时使用；换图接口也用下面的 NormalizeImageMode。
func ImageMode() string {
	return NormalizeImageMode(cast.ToString(CaptchaSettings()[imageModeKey]))
}

// NormalizeImageMode - 字符模式归一化：非法值（含空串）回退 mixed
func NormalizeImageMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case ImageModeNumber:
		return ImageModeNumber
	case ImageModeLetter:
		return ImageModeLetter
	default:
		return ImageModeMixed
	}
}

// mergeCaptchaSettings - 用配置值覆盖默认值（只认已知键，避免脏数据影响判断）
func mergeCaptchaSettings(base facade.H, override map[string]any) facade.H {
	for _, scene := range captchaSceneList {
		value, ok := override[scene]
		if !ok {
			continue
		}
		base[scene] = captchaSwitchValue(value)
	}
	// 题型与字符模式是字符串，不能走 0/1 开关归一化
	if value, ok := override[captchaTypeKey]; ok {
		base[captchaTypeKey] = NormalizeCaptchaType(cast.ToString(value))
	}
	if value, ok := override[imageModeKey]; ok {
		base[imageModeKey] = NormalizeImageMode(cast.ToString(value))
	}
	return base
}

// captchaSwitchValue - 开关值归一化为 0/1
//
// 兼容三种来源：前端下拉的 "0"/"1" 字符串、数字、以及手写 JSON 时的布尔值。
func captchaSwitchValue(value any) int {
	if flag, ok := value.(bool); ok {
		if flag {
			return 1
		}
		return 0
	}
	if cast.ToInt(value) == 1 {
		return 1
	}
	return 0
}
