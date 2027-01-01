package model

import (
	"fmt"
	"inis/app/facade"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

// 公共常量
const (
	adminGroupId = 1
)

// task - 定时任务（每秒一次）：安装完成的那一刻接管数据库初始化，装完不用重启服务
func task() {
	// 未完成安装时什么都不做。口径见 facade.Installed：app.toml 的 installed 为 true
	// 且 database.toml 已生成，两个条件缺一都不能去连库（空 DSN 会直接 panic）。
	if !facade.Installed() {
		return
	}

	facade.WatchDB(true)
	if cast.ToBool(facade.NewToml(facade.TomlDb).Get("mysql.migrate")) {
		go InitTable()
	}
}

// initTableMutex - 初始化数据库表的进程内串行锁
//
// 有两路会触发初始化：包 init()（已安装时随启动即跑）与 watchInstall() 的 task()（安装完成那一刻跑）。
// 两者可能在同一秒内先后触发，而各表的数据初始化都是「先查数量、再插入」的形式，
// 并发执行会插出重复的默认数据（典型症状：后台出现两条一模一样的「默认分类」）。
// 这里把整轮初始化串起来，第二个调用者会等前一轮跑完，从而看到刚插进去的数据。
var initTableMutex sync.Mutex

// InitTable - 初始化数据库表
//
// 注意：各 Init* 里的「数据初始化」必须同步完成（不要另起 go），
// 否则下面的等待与超时覆盖不到，别的初始化流程仍可能与它重复插入。
func InitTable() {
	initTableMutex.Lock()
	defer initTableMutex.Unlock()

	allow := []struct {
		name string
		fn   func()
	}{
		{"ApiKeys", InitApiKeys},
		{"Article", InitArticle},
		{"ArticleGroup", InitArticleGroup},
		{"AuthPages", InitAuthPages},
		{"AuthRules", InitAuthRules},
		{"Banner", InitBanner},
		{"Comment", InitComment},
		// 内容可见范围（登录可见 / 付费可见）的解锁记录，依赖文章 / 动态 / 页面 / 评论表
		{"ContentUnlock", InitContentUnlock},
		{"Config", InitConfig},
		// 主题配色：config 表补默认记录 + 加载到进程内缓存（排在 Config 之后）
		{"Theme", InitTheme},
		{"Links", InitLinks},
		{"LinksGroup", InitLinksGroup},
		{"Placard", InitPlacard},
		{"Tags", InitTags},
		{"TagFollows", InitTagFollows},
		{"TopicPins", InitTopicPins},
		{"Users", InitUsers},
		{"UserOauth", InitUserOauth},
		// 双因素认证：主配置 / 一次性恢复码 / 受信任设备
		{"User2FA", InitUser2FA},
		{"AuthGroup", InitAuthGroup},
		{"Pages", InitPages},
		{"Level", InitLevel},
		{"EXP", InitEXP},
		{"Checkin", InitCheckin},
		{"QpsWarn", InitQpsWarn},
		{"IpBlack", InitIpBlack},
		{"IpWhite", InitIpWhite},
		{"Moments", InitMoments},
		{"Attachment", InitAttachment},
		{"UserLikes", InitUserLikes},
		{"UserCollects", InitUserCollects},
		{"UserFollows", InitUserFollows},
		{"UserBlocks", InitUserBlocks},
		{"Report", InitReport},
		// 认证类型配置（类型 / 领域 / 申请字段 / 认证说明，后台可自定义）
		// 必须先于 UserCertification：认证记录的类型文案与字段校验都读这张表
		{"CertType", InitCertType},
		// 用户认证：申请人一条记录，后台审核后主页展示
		{"UserCertification", InitUserCertification},
		{"UserBanRecords", InitUserBanRecords},
		// 用户私聊：会话 / 消息（依赖 Users；未读数由消息表聚合，无冗余计数表）
		{"ChatConversations", InitChatConversations},
		{"ChatMessages", InitChatMessages},
		// 敏感词命中审计（场景 / 动作 / 规则版本；私信与群聊不存原文）
		{"SensitiveHits", InitSensitiveHits},
		// 聊天违规留证（私信 / 群聊的命中片段，后台「聊天审核」的数据源）
		{"ChatModeration", InitChatModeration},
		// 消息的「按人删除」记录（只影响删除者自己的历史 / 未读数）
		{"ChatMessageDeletes", InitChatMessageDeletes},
		// 同步水位（每会话每用户一条：ACK / 已读的最大 seq）
		{"ChatStates", InitChatStates},
		// 会话偏好（每会话每用户一条：置顶 / 免打扰，属于个人视图设置）
		{"ChatConversationPrefs", InitChatConversationPrefs},
		// 群聊：房间（初始化时确保 id=1 的公共大厅存在）/ 成员 / 入群申请 / 消息 / 禁言
		{"ChatRooms", InitChatRooms},
		{"ChatRoomMembers", InitChatRoomMembers},
		{"ChatRoomJoinRequests", InitChatRoomJoinRequests},
		{"ChatRoomInvites", InitChatRoomInvites},
		{"ChatRoomMessages", InitChatRoomMessages},
		// 群聊消息的「按人删除」记录（只影响删除者自己的历史）
		{"ChatRoomMessageDeletes", InitChatRoomMessageDeletes},
		// 禁言（私信禁言复用同一张表：room_id = 0 表示私信作用域）
		{"ChatRoomMutes", InitChatRoomMutes},
		{"Notification", InitNotification},
		{"NotificationRead", InitNotificationRead},
		// 聊天通知（好友 / 群通知）：独立于站内通知，走 chat-notification 控制器
		{"ChatNotification", InitChatNotification},
		{"Integral", InitIntegral},
		// 积分打赏记录（依赖 Users / Integral 两套表）
		{"Tip", InitTip},
		// 文档站：项目 / 目录 / 页面 / 历史 / 反馈 / 301
		// DocsProject 必须排在最前：它要给存量 docs / docs_group 的 version 补建项目
		{"DocsProject", InitDocsProject},
		{"DocsGroup", InitDocsGroup},
		{"Docs", InitDocs},
		{"DocsHistory", InitDocsHistory},
		{"DocsFeedback", InitDocsFeedback},
		{"DocsRedirect", InitDocsRedirect},
		{"Goods", InitGoods},
		// Decoration 必须排在 Goods 之后：首次运行会为默认装扮生成关联的商品记录
		{"Decoration", InitDecoration},
		// 勋章：定义 + 用户持有记录（条件判定会读 Article / Moments / Comment / Checkin，放在它们之后）
		{"Badge", InitBadge},
		// 勋章分类必须排在 Badge 之后：播种时要读 Badge 表给存量勋章归类
		{"BadgeCategory", InitBadgeCategory},
		// 续期不再单独建表：档位分别挂在 badges.renew / decorations.renew 上（见 model/renew-plan.go）
		{"IntegralCard", InitIntegralCard},
		{"RewardCard", InitRewardCard},
		// 运维增强：任务执行日志 / 审核留痕 / Webhook 订阅与投递记录
		{"AuditQueue", InitAuditQueue},
		{"Webhook", InitWebhook},
		{"WebhookDelivery", InitWebhookDelivery},
		// MCP 工具调用日志（后台「查看日志」页的数据源）
		{"McpCallLog", InitMcpCallLog},
	}

	for _, item := range allow {
		done := make(chan struct{})
		go func(name string, fn func()) {
			defer func() {
				if err := recover(); err != nil {
					facade.Log.Error(map[string]any{
						"error": err,
					}, fmt.Sprintf("初始化%s表时发生错误", name))
				}
				close(done)
			}()

			facade.Log.Info(map[string]any{}, fmt.Sprintf("开始初始化%s表", name))
			fn()
			facade.Log.Info(map[string]any{}, fmt.Sprintf("初始化%s表完成", name))
		}(item.name, item.fn)

		select {
		case <-done:
		case <-time.After(30 * time.Second):
			facade.Log.Error(map[string]any{}, fmt.Sprintf("初始化%s表超时", item.name))
		}
	}
}

// watchInstall - 安装完成前每秒轮询一次，完成后接管数据库初始化。
//
// 这里不再占用 gocron 的全局调度器：这一逻辑只需要在安装完成那一刻执行一次，
// 用独立 ticker 更直接，也避免 model 包反向依赖 timer 包形成循环引用。
func watchInstall() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for range ticker.C {
		if !facade.Installed() {
			continue
		}
		task()
		return
	}
}

func init() {
	go watchInstall()

	// 尚未完成安装时跳过数据库初始化，避免空 DSN 直接 panic（连安装向导都打不开）。
	// 判定口径见 facade.Installed：installed 为 true 且数据库配置已生成才算装好。
	if !facade.Installed() {
		return
	}

	facade.WatchDB(true)
	if cast.ToBool(facade.NewToml(facade.TomlDb).Get("mysql.migrate")) {
		go InitTable()
	}
}

// DomainTemp1 - 域名模板替换（查询时）
//
// 存储相关模板有三种：{{cos}}（腾讯云 COS）、{{dogecloud}}（多吉云存储）与 {{localhost}}（当前站点域名）。
func DomainTemp1() (replace map[string]any) {
	toml := facade.NewToml(facade.TomlStorage)
	replace = make(map[string]any)

	// COS：配置了自定义域名（CDN）就用它，否则用默认域名 https://<bucket>-<appid>.cos.<region>.myqcloud.com
	domain := cast.ToString(toml.Get("cos.domain"))
	if !utils.Is.Empty(domain) && !strings.Contains(domain, "{{") {
		replace["{{cos}}"] = domain
	} else {
		replace["{{cos}}"] = facade.COSDomain()
	}

	// 多吉云：访问域名由 facade.DogeCloudDomain() 统一归一化（补协议、去尾斜杠），
	// 未配置时展开为空串（地址变成站内相对路径），补上域名后历史地址自动跟随
	replace["{{dogecloud}}"] = facade.DogeCloudDomain()

	localhost := facade.Var.Get("domain")
	if !utils.Is.Empty(localhost) {
		replace["{{localhost}}"] = cast.ToString(localhost)
	}
	if !utils.Is.Empty(facade.Cache.Get("domain")) {
		replace["{{localhost}}"] = cast.ToString(facade.Cache.Get("domain"))
	}

	return replace
}

// DomainTemp2 - 域名模板替换（保存时）
func DomainTemp2() (replace map[string]any) {
	toml := facade.NewToml(facade.TomlStorage)
	replace = make(map[string]any)

	if !utils.Is.Empty(toml.Get("cos.domain")) {
		replace[cast.ToString(toml.Get("cos.domain"))] = "{{cos}}"
	}

	localhost := facade.Var.Get("domain")
	if !utils.Is.Empty(localhost) {
		replace[cast.ToString(localhost)] = "{{localhost}}"
	}
	if !utils.Is.Empty(facade.Cache.Get("domain")) {
		replace[cast.ToString(facade.Cache.Get("domain"))] = "{{localhost}}"
	}

	// COS 默认域名同样走 facade.COSDomain()（桶名归一化 + 地域回退）
	replace[facade.COSDomain()] = "{{cos}}"

	// 多吉云自定义域名：与 facade.DogeCloudDomain() 同口径（自动补 https://、去尾斜杠）
	if dogeDomain := facade.DogeCloudDomain(); dogeDomain != "" {
		replace[dogeDomain] = "{{dogecloud}}"
	}

	return replace
}

// ReplaceDomainColumns - 替换 Column() 查询结果里的域名模板（查询时口径）
//
// 背景：Column() 内部走 Scan 到 []map[string]any，不会实例化模型结构体，
// 因此模型上的 AfterFind 钩子不会被触发，而头像 / 附件地址里的 {{cos}}、
// {{localhost}} 等存储模板正是在 AfterFind 里还原成真实域名的。
// 凡是用 Column() 取回了这类字段（如 user 的 avatar），都需要调用本函数补一次替换，
// 否则接口会把模板原样返回给前端，导致图片无法显示。
//
// @param rows   Column() 的返回值（[]map[string]any）
// @param fields 需要替换的字段名，如 "avatar"
func ReplaceDomainColumns(rows any, fields ...string) []map[string]any {

	replace := DomainTemp1()
	if utils.Is.Empty(replace) || len(fields) == 0 {
		return castToColumnSlice(rows)
	}

	result := make([]map[string]any, 0)
	for _, item := range cast.ToSlice(rows) {
		row := cast.ToStringMap(item)
		for _, field := range fields {
			value := cast.ToString(row[field])
			if utils.Is.Empty(value) {
				continue
			}
			row[field] = utils.Replace(value, replace)
		}
		result = append(result, row)
	}

	return result
}

// castToColumnSlice - 把 Column() 的返回值统一成 []map[string]any（不做替换时的兜底）
func castToColumnSlice(rows any) []map[string]any {
	result := make([]map[string]any, 0)
	for _, item := range cast.ToSlice(rows) {
		result = append(result, cast.ToStringMap(item))
	}
	return result
}
