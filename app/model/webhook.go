package model

import (
	"strings"

	"inis/app/facade"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

/**
 * Webhook - 出站 Webhook 订阅配置
 *
 * 每行就是一个「订阅方」：填好接收地址、签名密钥、关心的事件，启用后
 * 对应事件发生时由 facade 的异步队列投递（HMAC-SHA256 签名）。
 *
 * Events 存逗号分隔的事件名（article.published / user.registered / comment.created ...），
 * 事件名由各业务模块在派发时约定，这里只做「包含」匹配，不校验枚举 —— 便于
 * 订阅方提前配置还没上线的事件。
 */

// Webhook 启用状态
const (
	WebhookStatusOff = 0 // 停用
	WebhookStatusOn  = 1 // 启用
)

// WebhookStatusText - 状态文案
func WebhookStatusText(status int) string {
	switch status {
	case WebhookStatusOn:
		return "启用"
	case WebhookStatusOff:
		return "停用"
	}
	return "未知"
}

type Webhook struct {
	Id     int    `gorm:"type:int(32); comment:主键;" json:"id"`
	Name   string `gorm:"type:varchar(128); comment:名称;" json:"name"`
	Url    string `gorm:"type:varchar(512); comment:接收地址;" json:"url"`
	Secret string `gorm:"type:varchar(256); comment:签名密钥;" json:"secret"`
	// Events - 逗号分隔的事件名
	Events string `gorm:"type:varchar(1024); comment:订阅事件(逗号分隔); default:Null;" json:"events"`
	// Status - 0 停用 / 1 启用
	Status int    `gorm:"tinyint; index; default:1; comment:状态(0停用 1启用);" json:"status"`
	Remark string `gorm:"type:varchar(512); comment:备注; default:Null;" json:"remark"`
	// 以下为公共字段
	Json       any                   `gorm:"type:longtext; comment:用于存储JSON数据;" json:"json"`
	Text       any                   `gorm:"type:longtext; comment:用于存储文本数据;" json:"text"`
	Result     any                   `gorm:"type:varchar(256); comment:不存储数据，用于封装返回结果;" json:"result"`
	CreateTime int64                 `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
	UpdateTime int64                 `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

// InitWebhook - 初始化Webhook表
func InitWebhook() {
	if err := facade.DB.Drive().AutoMigrate(&Webhook{}); err != nil {
		facade.Log.Error(map[string]any{"error": err}, "Webhook表迁移失败")
	}
}

// Usable - 该订阅当前是否可用（启用中 + 地址与密钥齐全）
func (this Webhook) Usable() bool {
	if this.Status != WebhookStatusOn {
		return false
	}
	if strings.TrimSpace(this.Url) == "" || strings.TrimSpace(this.Secret) == "" {
		return false
	}
	return true
}

// HasEvent - 是否订阅了某个事件（逗号串精确匹配，忽略大小写与空格）
func (this Webhook) HasEvent(event string) bool {
	event = strings.ToLower(strings.TrimSpace(event))
	if event == "" {
		return false
	}
	for _, item := range strings.Split(this.Events, ",") {
		if strings.ToLower(strings.TrimSpace(item)) == event {
			return true
		}
	}
	return false
}

// WebhookFindByEvent - 找出订阅了某个事件且启用的 Webhook
//
// 只查启用中的记录，再在内存里按 Events 逗号串匹配：
// 避免 FIND_IN_SET / LIKE 的边界问题（LIKE 会误命中前缀，如 article.published 命中 article.publish）。
func WebhookFindByEvent(event string) []Webhook {

	event = strings.TrimSpace(event)
	if event == "" {
		return nil
	}

	var rows []Webhook
	if err := facade.DB.Drive().Where("status = ?", WebhookStatusOn).Find(&rows).Error; err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "event": event}, "查询Webhook订阅失败")
		return nil
	}

	result := make([]Webhook, 0, len(rows))
	for _, row := range rows {
		if row.HasEvent(event) {
			result = append(result, row)
		}
	}
	return result
}

// WebhookDispatch - 事件派发入口（业务模块调用这个，不要直接调 facade.WebhookEnqueue）
//
// 用法（在 article / users / comment 等控制器写库成功后）：
//
//	model.WebhookDispatch("article.published", map[string]any{
//	    "id": article.Id, "uid": article.Uid, "title": article.Title,
//	})
//
// 非阻塞：只把事件丢进内存队列，投递 / 重试由 facade worker 完成；
// 未配置任何订阅方时是空操作，不会影响业务主流程。
func WebhookDispatch(event string, payload any) {
	facade.WebhookEnqueue(event, payload)
}

// AfterFind - 查询Hook
func (this *Webhook) AfterFind(tx *gorm.DB) (err error) {
	this.Text = cast.ToString(this.Text)
	this.Json = utils.Json.Decode(this.Json)
	return
}

// init - 把「落库 / 更新投递记录」的回调注入 facade 队列
//
// facade 不能 import model（会循环依赖），所以由 model 层在这里反向注入，
// 与 model/audit.go 的 PushChatRevoke 钩子同一套模式。
func init() {
	facade.WebhookFindByEvent = func(event string) []facade.WebhookTarget {
		rows := WebhookFindByEvent(event)
		targets := make([]facade.WebhookTarget, 0, len(rows))
		for _, row := range rows {
			targets = append(targets, facade.WebhookTarget{
				ID:     row.Id,
				URL:    row.Url,
				Secret: row.Secret,
				Event:  event,
			})
		}
		return targets
	}
	facade.WebhookDeliveryCreate = WebhookDeliveryCreate
	facade.WebhookDeliveryUpdate = WebhookDeliveryUpdate
	facade.WebhookPendingList = WebhookPendingDeliveries
}
