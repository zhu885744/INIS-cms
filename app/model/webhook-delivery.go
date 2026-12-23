package model

import (
	"inis/app/facade"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

/**
 * WebhookDelivery - Webhook 投递日志
 *
 * 每次「事件 × 订阅方」组合落一条：worker 先写 status=0 的记录再发请求，
 * 成功改 1，失败累计 attempts 并写 next（下次重试时间），超限改 2。
 * 进程重启后，facade 队列启动时会用 WebhookPendingList 回调把 status=0
 * 的记录重新入队，做到「先落库再投递」的重启可恢复。
 */

// 投递状态
const (
	WebhookDeliveryPending = 0 // 待投递 / 重试中
	WebhookDeliverySuccess = 1 // 投递成功
	WebhookDeliveryFailed  = 2 // 失败（已达最大尝试次数）
)

// WebhookDeliveryStatusText - 投递状态文案
func WebhookDeliveryStatusText(status int) string {
	switch status {
	case WebhookDeliveryPending:
		return "待投递"
	case WebhookDeliverySuccess:
		return "成功"
	case WebhookDeliveryFailed:
		return "失败"
	}
	return "未知"
}

type WebhookDelivery struct {
	Id         int    `gorm:"type:int(32); comment:主键;" json:"id"`
	WebhookId  int    `gorm:"type:int(32); index:idx_webhook_delivery_hook; comment:Webhook ID;" json:"webhook_id"`
	Event      string `gorm:"type:varchar(128); index:idx_webhook_delivery_event; comment:事件名;" json:"event"`
	Payload    string `gorm:"type:longtext; comment:投递内容;" json:"payload"`
	Status     int    `gorm:"type:int(12); index:idx_webhook_delivery_status; default:0; comment:状态(0待投 1成功 2失败);" json:"status"`
	Attempts   int    `gorm:"type:int(12); default:0; comment:尝试次数;" json:"attempts"`
	Next       int64  `gorm:"comment:下次重试时间(unix秒); default:0;" json:"next"`
	Error      string `gorm:"type:varchar(512); comment:最后一次错误; default:Null;" json:"error"`
	Response   string `gorm:"type:text; comment:最后一次响应摘要; default:Null;" json:"response"`
	// 以下为公共字段
	Json       any                   `gorm:"type:longtext; comment:用于存储JSON数据;" json:"json"`
	Text       any                   `gorm:"type:longtext; comment:用于存储文本数据;" json:"text"`
	Result     any                   `gorm:"type:varchar(256); comment:不存储数据，用于封装返回结果;" json:"result"`
	CreateTime int64                 `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
	UpdateTime int64                 `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

// InitWebhookDelivery - 初始化WebhookDelivery表
func InitWebhookDelivery() {
	if err := facade.DB.Drive().AutoMigrate(&WebhookDelivery{}); err != nil {
		facade.Log.Error(map[string]any{"error": err}, "WebhookDelivery表迁移失败")
	}
}

// WebhookDeliveryCreate - 落一条待投递记录，返回记录 id（供 facade 队列回调使用）
func WebhookDeliveryCreate(target facade.WebhookTarget, event, payload string) int64 {

	record := &WebhookDelivery{
		WebhookId: target.ID,
		Event:     event,
		Payload:   truncateRunes(payload, 60000),
		Status:    WebhookDeliveryPending,
	}
	if _, err := facade.DB.Model(&WebhookDelivery{}).Create(record); err != nil {
		facade.Log.Error(map[string]any{
			"error":      err.Error(),
			"webhook_id": target.ID,
			"event":      event,
		}, "Webhook投递记录落库失败")
		return 0
	}
	return int64(record.Id)
}

// WebhookDeliveryUpdate - 更新投递结果（供 facade 队列回调使用）
func WebhookDeliveryUpdate(deliveryId int64, status, attempts int, next int64, errText, response string) {

	if deliveryId <= 0 {
		return
	}

	updates := map[string]any{
		"status":   status,
		"attempts": attempts,
		"next":     next,
		"error":    truncateRunes(errText, 240),
		"response": truncateRunes(response, 2000),
	}

	if err := facade.DB.Drive().Model(&WebhookDelivery{}).Where("id = ?", deliveryId).Updates(updates).Error; err != nil {
		facade.Log.Error(map[string]any{
			"error":       err.Error(),
			"delivery_id": deliveryId,
		}, "更新Webhook投递记录失败")
	}
}

// WebhookPendingDeliveries - 列出重启后需要重新入队的待投递记录（供 facade 队列回调使用）
//
// 上限 200 条：重启恢复是兜底路径，不能把整个投递表拉进内存；
// 更多记录会在后续队列空闲时由运维/定时任务再次触发（本实现只做一轮恢复）。
func WebhookPendingDeliveries() []facade.WebhookPendingTask {

	var rows []WebhookDelivery
	if err := facade.DB.Drive().Where("status = ?", WebhookDeliveryPending).Limit(200).Find(&rows).Error; err != nil {
		facade.Log.Error(map[string]any{"error": err.Error()}, "查询待恢复Webhook投递记录失败")
		return nil
	}

	result := make([]facade.WebhookPendingTask, 0, len(rows))
	for _, row := range rows {
		var hook Webhook
		if err := facade.DB.Drive().Where("id = ?", row.WebhookId).First(&hook).Error; err != nil || !hook.Usable() {
			// 订阅已删除或停用：跳过，记录保持 status=0 供后台核对
			continue
		}
		result = append(result, facade.WebhookPendingTask{
			DeliveryID: int64(row.Id),
			Target: facade.WebhookTarget{
				ID:     hook.Id,
				URL:    hook.Url,
				Secret: hook.Secret,
				Event:  row.Event,
			},
			Payload:  row.Payload,
			Attempts: row.Attempts,
		})
	}
	return result
}

// AfterFind - 查询Hook
func (this *WebhookDelivery) AfterFind(tx *gorm.DB) (err error) {
	this.Text = cast.ToString(this.Text)
	this.Json = utils.Json.Decode(this.Json)
	return
}
