package model

import (
	"inis/app/facade"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

// SiteInfoConfigKey - 站点通用信息（网站基本信息/备案/登录协议）
//
// 这组字段是「站点级、与主题无关」的，独立成 key 供所有主题读取；
// 主题专属字段（如 Mellow 的 float_buttons / menu_groups / sidebar）仍留在各自的 key。
const SiteInfoConfigKey = "SITE_INFO"

// SiteMenusConfigKey - 站点菜单（菜单组与主菜单拍平结果）
//
// 菜单是站点级、与主题无关的导航结构，独立成 key 供所有主题读取；
// 侧栏 / 布局 / 悬浮按钮等主题专属字段仍留在各自的 key。
const SiteMenusConfigKey = "SITE_MENUS"

// SearchConfigKey - 全文检索后端（mysql_like 本地 LIKE / 可扩展外部后端）
//
// value 为后端注册名，非法 / 缺失时 facade 回退到 mysql_like。
const SearchConfigKey = "SYSTEM_SEARCH"

type Config struct {
	Id     int    `gorm:"type:int(32); comment:主键;" json:"id"`
	Key    string `gorm:"size:32; comment:唯一键; default:Null;" json:"key"`
	Value  string `gorm:"type:text; comment:值; default:Null;" json:"value"`
	Remark string `gorm:"comment:备注; default:Null;" json:"remark"`
	// 以下为公共字段
	Json       any                   `gorm:"type:longtext; comment:用于存储JSON数据;" json:"json"`
	Text       any                   `gorm:"type:longtext; comment:用于存储文本数据;" json:"text"`
	Result     any                   `gorm:"type:varchar(256); comment:不存储数据，用于封装返回结果;" json:"result"`
	CreateTime int64                 `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
	UpdateTime int64                 `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

// InitConfig - 初始化Config表
func InitConfig() {
	// 迁移表
	err := facade.DB.Drive().AutoMigrate(&Config{})
	if err != nil {
		facade.Log.Error(map[string]any{"error": err}, "Config表迁移失败")
		return
	}

	configs := []Config{
		{Key: "SYSTEM_API_KEY", Value: "0", Remark: "API KEY验证"},
		// 开启密钥校验后，本站来源（同源浏览器请求 / 本机·内网直连）是否免密钥 —— **默认开**：
		// 内嵌在二进制里的前端（站点 + 后台）不带 i-api-key，若不放行会让站内（含后台）全部 403。
		// 判定见 app/transport/api/middleware/api-key.go 的 isLocalRequest；关掉即「所有请求都必须带密钥」
		{Key: "SYSTEM_API_KEY_LOCAL", Value: "1", Remark: "API KEY放行本站同源/内网请求"},
		// MCP 内容读写服务：开启后 /mcp 仅接受登录会话或有效 API KEY，匿名一律拒绝
		{Key: "SYSTEM_MCP_ENABLE", Value: "1", Remark: "MCP 服务开关"},
		{Key: "SYSTEM_MCP_UID", Value: "1", Remark: "MCP 使用 API KEY 访问时绑定的操作用户ID"},
		{Key: "SYSTEM_QPS", Value: "1", Json: utils.Json.Encode(facade.H{
			"point": 120, "global": 600,
		}), Remark: "接口限流器（QPS）"},
		{Key: "SYSTEM_QPS_BLOCK", Value: "0", Json: utils.Json.Encode(facade.H{
			"count": 200, "second": "60 * 60",
		}), Remark: "满足QPS阈值后自动拦截"},
		// 内置 WAF：默认开启「观察模式」——只记录命中日志、不拦截任何请求，
		// 先看一段时间误报率再决定是否切 block。规则/豁免路径均可在 json 里改。
		// 全局中间件只读 UA / URL / query / header，绝不读 body（见 middleware/waf.go）。
		{Key: "SYSTEM_WAF", Value: "1", Json: utils.Json.Encode(facade.H{
			"mode": "observe",
			"rules": facade.H{
				"xss": 1, "sqli": 1, "traversal": 1, "bad_ua": 1, "sensitive_path": 1,
			},
			"exempt_paths": []string{},
		}), Remark: "内置 WAF（观察/拦截模式 + 规则开关 + 豁免路径）"},
		// 全文检索后端：默认 mysql_like（本地 LIKE，行为与改造前一致）；
		// 外部后端自行在 facade.Register 注册，改这里即可切换。
		{Key: SearchConfigKey, Value: "mysql_like", Json: utils.Json.Encode(facade.H{}), Remark: "全文检索后端（mysql_like / 可扩展外部）"},
		{Key: "SYSTEM_MAIL_NOTIFY", Value: "1", Json: utils.Json.Encode(MailNotifyDefaultConfig()), Remark: "统一邮件通知（各场景开关 + 管理员收件邮箱）"},
		// 账号（用户名）修改规则：开关 / 冷却天数 / 是否要求绑定联系方式与身份验证
		// （见 model/account-change.go，前台接口在 api/controller/users-account.go）
		// 默认关闭：改账号是不可逆的敏感操作，开放与否由站点决定
		{Key: AccountChangeConfigKey, Value: "0", Json: utils.Json.Encode(defaultAccountChangeConfig()), Remark: "账号（用户名）修改规则（开关/冷却/验证要求）"},
		{Key: "ALLOW_REGISTER", Value: "1", Json: utils.Json.Encode(facade.H{
			// 邮箱域名限制：off 关闭 / whitelist 白名单 / blacklist 黑名单
			"email_domain_mode": "off",
			"email_whitelist":   []string{},
			"email_blacklist":   []string{},
			// 注册验证方式：none 直接注册 / manual 人工审核（历史配置里的 email 已废弃）
			"verify_mode": "none",
			// 注册成功后是否发送站内欢迎消息 / 欢迎邮件
			"welcome_message": 0,
			"welcome_email":   0,
			// 注：本记录的 text 字段另存「新用户默认权限组」ID 列表，见 model/register.go
		}), Remark: "是否允许用户自行注册 + 注册扩展设置（域名限制/验证方式/欢迎消息）"},
		{Key: "PAGE", Json: utils.Json.Encode(facade.H{
			"editor": "tinymce", "comment": facade.H{"allow": 1, "show": 1}, "audit": 1,
		}), Remark: "独立页面配置"},
		{Key: "ARTICLE", Json: utils.Json.Encode(facade.H{
			"editor": "tinymce", "comment": facade.H{"allow": 1, "show": 1}, "audit": 1,
		}), Remark: "文章配置"},
		{Key: "MOMENTS", Json: utils.Json.Encode(facade.H{
			"editor": "tinymce", "comment": facade.H{"allow": 1, "show": 1}, "audit": 1,
		}), Remark: "动态配置"},
		{Key: "DOCS", Json: utils.Json.Encode(facade.H{
			// 文档站模块总开关：与article / page / moments 对称。
			// 项目级的「启用评论」见 model/docs-project.go 的 CommentEnabled，
			// 优先级：全局 COMMENT.allow < DOCS.comment < 项目 CommentEnabled。
			"comment": facade.H{"allow": 1, "show": 1},
		}), Remark: "文档配置"},
		{Key: "COMMENT", Json: utils.Json.Encode(facade.H{
			// 评论审核开关：1 开启（前台评论进入待审核，管理员在「评论管理」里通过/驳回）0 关闭（直接通过）
			"audit":            1,
			"allow":            1,
			"rate_limit":       facade.H{"enabled": 1, "max_count": 5, "time_window": 60},
			"max_length":       500,
			"require_chinese":  1,
			"sensitive_filter": 1,
			"sensitive_words":  []string{"色情", "广告", "开户"},
			// 注：评论 / 回复的邮件开关已并入「统一邮件通知」（SYSTEM_MAIL_NOTIFY 的
			// comment.notify / comment.reply 场景），此处不再保留 email_notify
		}), Remark: "评论配置"},
		// 友链配置（见 app/transport/api/controller/links.go）：目前只有审核开关
		{Key: "LINKS", Json: utils.Json.Encode(facade.H{
			// 1 开启：前台「申请友链」进入待审核，管理员在「友链管理」里通过/驳回；0 关闭：申请直接通过
			"audit": 1,
		}), Remark: "友链配置"},
		{Key: "SYSTEM_EXP_RULES", Json: utils.Json.Encode(facade.H{
			"like":    facade.H{"name": "点赞", "value": 1, "daily_limit": 10},
			"collect": facade.H{"name": "收藏", "value": 1, "daily_limit": 10},
			"visit":   facade.H{"name": "访问", "value": 1, "daily_limit": 10},
			"share":   facade.H{"name": "分享", "value": 1, "daily_limit": 10},
			"login":   facade.H{"name": "登录", "value": 5, "daily_limit": 1},
			"comment": facade.H{"name": "评论", "value": 1, "daily_limit": 10},
			// 注：签到规则已独立成 SYSTEM_CHECKIN_RULES（model/checkin.go），不再挂在经验规则里
			"moments":         facade.H{"name": "发布动态", "value": 50, "daily_limit": 1},
			"article-create":  facade.H{"name": "发布文章", "value": 5, "daily_limit": 10},
			"article-like":    facade.H{"name": "内容获赞", "value": 5, "daily_limit": 10},
			"article-collect": facade.H{"name": "内容被收藏", "value": 5, "daily_limit": 10},
			"comment-create":  facade.H{"name": "发表评论", "value": 5, "daily_limit": 10},
			"comment-like":    facade.H{"name": "评论获赞", "value": 5, "daily_limit": 10},
		}), Remark: "经验值规则配置"},
		{Key: "SYSTEM_INTEGRAL_RULES", Json: utils.Json.Encode(facade.H{
			"login":          facade.H{"name": "每日登录", "value": 2, "daily_limit": 1},
			"article-create": facade.H{"name": "发布文章", "value": 10, "daily_limit": 5},
			"comment":        facade.H{"name": "发表评论", "value": 2, "daily_limit": 10},
			"moments":        facade.H{"name": "发布动态", "value": 20, "daily_limit": 1},
		}), Remark: "积分规则配置"},
		// 签到配置（独立于经验 / 积分规则）：奖励项由奖励引擎统一发放，见 model/checkin.go
		{Key: CheckinCacheKey, Json: utils.Json.Encode(defaultCheckinConfig()), Remark: "每日签到配置"},
		// 装扮配置（头像框 / 头衔商城，见 model/decoration.go）
		{Key: DecorationConfigKey, Json: utils.Json.Encode(defaultDecorationConfig()), Remark: "装扮商城配置"},
		// 资源告警阈值（后台「数据统计」页设置；采样与告警判定见 model/stats.go）
		{Key: StatsAlertConfigKey, Value: "0", Json: utils.Json.Encode(StatsAlertDefaultConfig()), Remark: "资源告警阈值（数据统计页）"},
		// 公共群聊自动清空（间隔天数 / 上次清空时间，见 model/chat_room.go 的 RoomAutoClearTick）
		// 默认 3 天（72 小时）；管理员可在群聊管理面板里改
		{Key: RoomAutoClearConfigKey, Json: utils.Json.Encode(RoomAutoClearDefaultConfig()), Remark: "公共群聊自动清空（间隔天数 / 上次清空时间）"},
		// 站点通用信息（跨主题）：标题/描述/关键词/LOGO/favicon/建站日期、备案、登录协议
		{Key: SiteInfoConfigKey, Json: utils.Json.Encode(defaultSiteInfoConfig()), Remark: "站点通用信息（基本信息/备案/协议，跨主题）"},
		// 站点菜单（跨主题）：菜单组 + 主菜单拍平结果（兼容旧 custom_nav_links）
		{Key: SiteMenusConfigKey, Json: utils.Json.Encode(defaultSiteMenusConfig()), Remark: "站点菜单（跨主题）"},
	}

	for _, item := range configs {
		exist, _ := facade.DB.Model(&Config{}).Where("key", item.Key).Exist()
		if exist {
			continue
		}
		_, _ = facade.DB.Model(&item).Create(&item)
	}

	// 兼容旧库：把 Mellow_functions 里的菜单配置迁到 SITE_MENUS 并移除（幂等）
	migrateSiteMenus()

	// 兼容旧库：把 Mellow_functions 里的站点通用信息迁到 SITE_INFO 并移除（幂等）
	migrateSiteInfo()

	// 兼容旧库：清理历史配置里残留的签到规则（签到已独立到 SYSTEM_CHECKIN_RULES）
	cleanupLegacyCheckinRules()

	// 兼容旧库：把仍是旧默认值的限流配置放宽一次，避免升级后被误封 IP
	migrateQpsLimits()

	// 兼容旧库：清理已下线的配置项
	removeDeprecatedConfigs()
}

// removeDeprecatedConfigs - 删除已下线的配置项（幂等）
func removeDeprecatedConfigs() {
	// SYSTEM_QPS_NOTIFY：早期预留的封禁通知（邮件/Webhook），
	// 两个分支都只有 TODO 日志、从未真正发送，已并入统一邮件通知的 security.qps_ban 场景
	removeConfigByKey("SYSTEM_QPS_NOTIFY")
}

// removeConfigByKey - 按 key 删除一条配置，并清掉它的缓存
func removeConfigByKey(key string) {
	item, _ := facade.DB.Model(&Config{}).Where("key", key).Find()
	id := cast.ToInt(cast.ToStringMap(item)["id"])
	if id <= 0 {
		return
	}

	if _, err := facade.DB.Model(&Config{}).Where("key", key).Delete([]int{id}); err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "key": key}, "删除下线配置项失败")
		return
	}

	if facade.Cache != nil {
		facade.Cache.Del("config[" + key + "]")
	}

	facade.Log.Info(map[string]any{"key": key}, "已删除下线配置项")
}

// migrateQpsLimits - 把仍是历史默认值的限流配置升级到当前默认（幂等）
//
// 背景：
//  1. 最早的默认 point=15 / global=50 / count=3 / second=1h 是配合进程内
//     rate.Limiter（100 次/秒补充令牌）使用的；改成按秒严格计数后，一次页面并发
//     就能触发超限，1 小时内 3 次即自动拉黑，表现为「什么都没做就被封 IP」。
//  2. 手机 App 上线后同一出口 IP 会有大量请求（通知轮询、NAT 共享地址），
//     封禁阈值必须放得足够高，只拦截持续攻击流量。
//
// 只迁移「值与某个历史默认完全一致」的记录：管理员自己调过的配置一律不动。
func migrateQpsLimits() {
	migrateQpsConfig("SYSTEM_QPS", func(data map[string]any) bool {
		point, global := cast.ToInt(data["point"]), cast.ToInt(data["global"])
		if (point != 15 || global != 50) && (point != 60 || global != 200) {
			return false
		}
		data["point"] = 120
		data["global"] = 600
		return true
	})

	migrateQpsConfig("SYSTEM_QPS_BLOCK", func(data map[string]any) bool {
		count, second := cast.ToInt(data["count"]), cast.ToString(data["second"])
		oldCount := count == 3 || count == 30
		oldWindow := second == "60 * 60" || second == "60 * 30"
		if !oldCount || !oldWindow {
			return false
		}
		data["count"] = 200
		data["second"] = "60 * 60"
		return true
	})
}

// migrateQpsConfig - 读取配置 JSON，交给回调判断是否需要迁移
func migrateQpsConfig(key string, apply func(map[string]any) bool) {
	item, _ := facade.DB.Model(&Config{}).Where("key", key).Find()
	if utils.Is.Empty(item) {
		return
	}

	// json 可能是已解码的对象，也可能是原始字符串，两种都兼容
	data := asStringMap(item["json"])
	if len(data) == 0 {
		if raw := cast.ToString(item["json"]); !utils.Is.Empty(raw) {
			data = asStringMap(utils.Json.Decode(raw))
		}
	}
	if len(data) == 0 || !apply(data) {
		return
	}

	if _, err := facade.DB.Model(&Config{}).Where("key", key).Update(map[string]any{
		"json": utils.Json.Encode(data),
	}); err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "key": key}, "更新限流默认配置失败")
		return
	}

	facade.Log.Info(map[string]any{"key": key}, "限流配置仍是旧默认值，已自动放宽")
}

// cleanupLegacyCheckinRules - 删除经验 / 积分规则里残留的 `check-in` 配置（幂等）
//
// 背景：签到原先挂在 SYSTEM_EXP_RULES 与 SYSTEM_INTEGRAL_RULES 里，独立成
// SYSTEM_CHECKIN_RULES 之后，这两份历史 JSON 里的 check-in 已经不再生效。
// 读取时虽然会忽略它，但后台规则页以「原始 JSON」为基底保存，会把它一直带下去，
// 因此在启动迁移时顺手删掉，让配置表保持干净。
func cleanupLegacyCheckinRules() {

	for _, key := range []string{ExpCacheKey, IntegralCacheKey} {

		item, _ := facade.DB.Model(&Config{}).Where("key", key).Find()
		if utils.Is.Empty(item) {
			continue
		}

		// json 可能是已解码的对象，也可能是原始字符串，两种都兼容
		jsonData := asStringMap(item["json"])
		if len(jsonData) == 0 {
			if raw := cast.ToString(item["json"]); !utils.Is.Empty(raw) {
				jsonData = asStringMap(utils.Json.Decode(raw))
			}
		}
		if len(jsonData) == 0 {
			continue
		}

		if _, exist := jsonData[IntegralTypeCheckIn]; !exist {
			continue
		}

		delete(jsonData, IntegralTypeCheckIn)

		if _, err := facade.DB.Model(&Config{}).Where("key", key).Update(map[string]any{
			"json": utils.Json.Encode(jsonData),
		}); err != nil {
			facade.Log.Error(map[string]any{"error": err.Error(), "key": key}, "清理签到规则失败")
			continue
		}

		// 清缓存，避免旧的（含 check-in 的）配置被继续读到
		facade.Cache.Del(key)
		facade.Log.Info(map[string]any{"key": key}, "已清理规则配置里残留的 check-in（签到已独立到 SYSTEM_CHECKIN_RULES）")
	}
}

// 菜单配置里要从 Mellow_functions 拆出来的字段
var siteMenuFields = []string{"menu_groups", "custom_menus", "custom_nav_links"}

func defaultSiteMenusConfig() map[string]any {
	return map[string]any{
		"menu_groups":      []any{},
		"custom_menus":     []any{},
		"custom_nav_links": "",
	}
}

// migrateSiteMenus - 把 Mellow_functions.json 里的菜单字段迁到 SITE_MENUS，并从旧 json 移除（幂等）
// 规则同 migrateSiteInfo：只补空字段，不动管理员已改过的值；旧 json 里的字段删除后写回。
func migrateSiteMenus() {
	oldItem, _ := facade.DB.Model(&Config{}).Where("key", "Mellow_functions").Find()
	if utils.Is.Empty(oldItem) {
		return
	}
	oldData := asStringMap(oldItem["json"])
	if len(oldData) == 0 {
		if raw := cast.ToString(oldItem["json"]); !utils.Is.Empty(raw) {
			oldData = asStringMap(utils.Json.Decode(raw))
		}
	}
	moved := false
	for _, field := range siteMenuFields {
		if _, ok := oldData[field]; ok {
			moved = true
			break
		}
	}
	if !moved {
		return
	}

	newItem, _ := facade.DB.Model(&Config{}).Where("key", SiteMenusConfigKey).Find()
	newData := asStringMap(newItem["json"])
	if len(newData) == 0 {
		if raw := cast.ToString(newItem["json"]); !utils.Is.Empty(raw) {
			newData = asStringMap(utils.Json.Decode(raw))
		}
	}
	if newData == nil {
		newData = make(map[string]any)
	}

	for _, field := range siteMenuFields {
		if val, ok := oldData[field]; ok && utils.Is.Empty(newData[field]) {
			newData[field] = val
		}
		delete(oldData, field)
	}

	if _, err := facade.DB.Model(&Config{}).Where("key", SiteMenusConfigKey).Update(map[string]any{
		"json": utils.Json.Encode(newData),
	}); err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "key": SiteMenusConfigKey}, "迁移站点菜单失败")
		return
	}
	if _, err := facade.DB.Model(&Config{}).Where("key", "Mellow_functions").Update(map[string]any{
		"json": utils.Json.Encode(oldData),
	}); err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "key": "Mellow_functions"}, "清理旧菜单配置失败")
		return
	}

	if facade.Cache != nil {
		facade.Cache.Del("config[" + SiteMenusConfigKey + "]")
		facade.Cache.Del("[GET]config[" + SiteMenusConfigKey + "]")
		facade.Cache.Del("config[Mellow_functions]")
		facade.Cache.Del("[GET]config[Mellow_functions]")
	}
	facade.Log.Info(map[string]any{"key": SiteMenusConfigKey}, "站点菜单已从 Mellow_functions 迁出")
}

// 站点通用信息里要从 Mellow_functions 拆出来的字段（其余如 float_buttons 留在主题 key）
var siteInfoFields = []string{
	"title", "keyword", "description", "avatar", "favicon", "date",
	"copy", "police", "auth_dialog_agreement",
}

// defaultSiteInfoConfig - SITE_INFO 的种子值（真正的文案在后台 SiteSettingsForm / 前端 AuthAgreement 里有兜底，
// 这里只给结构，字段缺失时前端仍按各自的默认值处理，不会显示 undefined）
func defaultSiteInfoConfig() map[string]any {
	return map[string]any{
		"title":       "本站",
		"keyword":     "",
		"description": "",
		"avatar":      "",
		"favicon":     "",
		"date":        "",
		"copy":        map[string]any{"code": "", "link": ""},
		"police":      map[string]any{"code": "", "link": ""},
		"auth_dialog_agreement": map[string]any{
			"enabled":                   false,
			"user_agreement_content":    "",
			"privacy_agreement_content": "",
		},
	}
}

// migrateSiteInfo - 把 Mellow_functions.json 里的站点通用字段迁到 SITE_INFO，并从旧 json 移除（幂等）
//
// 规则：
//   - SITE_INFO 里某字段为空/缺失时，才用旧值补；管理员在 SITE_INFO 里改过的值一律保留；
//   - 旧 json 里被迁走的字段删除后写回，避免两份数据长期并存导致「改了不生效」；
//   - 任一步失败只记日志，不回滚整批，下次启动会重试（幂等）。
func migrateSiteInfo() {
	oldItem, _ := facade.DB.Model(&Config{}).Where("key", "Mellow_functions").Find()
	if utils.Is.Empty(oldItem) {
		return
	}
	oldData := asStringMap(oldItem["json"])
	if len(oldData) == 0 {
		if raw := cast.ToString(oldItem["json"]); !utils.Is.Empty(raw) {
			oldData = asStringMap(utils.Json.Decode(raw))
		}
	}
	// 旧配置里没有任何待迁字段，跳过
	moved := false
	for _, field := range siteInfoFields {
		if _, ok := oldData[field]; ok {
			moved = true
			break
		}
	}
	if !moved {
		return
	}

	newItem, _ := facade.DB.Model(&Config{}).Where("key", SiteInfoConfigKey).Find()
	newData := asStringMap(newItem["json"])
	if len(newData) == 0 {
		if raw := cast.ToString(newItem["json"]); !utils.Is.Empty(raw) {
			newData = asStringMap(utils.Json.Decode(raw))
		}
	}
	if newData == nil {
		newData = make(map[string]any)
	}

	// 只补空字段（SITE_INFO 已存在且非空的值优先）
	for _, field := range siteInfoFields {
		if val, ok := oldData[field]; ok && utils.Is.Empty(newData[field]) {
			newData[field] = val
		}
		delete(oldData, field) // 从旧 json 移除，避免双写不一致
	}

	if _, err := facade.DB.Model(&Config{}).Where("key", SiteInfoConfigKey).Update(map[string]any{
		"json": utils.Json.Encode(newData),
	}); err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "key": SiteInfoConfigKey}, "迁移站点通用信息失败")
		return
	}
	if _, err := facade.DB.Model(&Config{}).Where("key", "Mellow_functions").Update(map[string]any{
		"json": utils.Json.Encode(oldData),
	}); err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "key": "Mellow_functions"}, "清理旧站点通用信息失败")
		return
	}

	if facade.Cache != nil {
		facade.Cache.Del("config[" + SiteInfoConfigKey + "]")
		facade.Cache.Del("[GET]config[" + SiteInfoConfigKey + "]")
		facade.Cache.Del("config[Mellow_functions]")
		facade.Cache.Del("[GET]config[Mellow_functions]")
	}
	facade.Log.Info(map[string]any{"key": SiteInfoConfigKey}, "站点通用信息已从 Mellow_functions 迁出")
}

// AfterFind - 查询Hook
func (this *Config) AfterFind(*gorm.DB) (err error) {

	this.Text = cast.ToString(this.Text)
	this.Json = utils.Json.Decode(this.Json)

	return
}
