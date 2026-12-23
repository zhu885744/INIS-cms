package model

import (
	"inis/app/facade"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

/**
 * AuditQueue - 人工审核留痕（审核闭环）
 *
 * 内容表本身只有 audit / reason 两个字段，能表达「当前是什么状态」，
 * 但表达不了「谁在什么时候把状态从 A 改成 B」。这张表补的就是这段审计轨迹：
 * 每次人工处置（通过 / 驳回 / 转复审）都写一条，后台「审核工作台」既能
 * 看当前待审内容，也能翻历史处置记录。
 *
 * 状态流转：
 *   0 待审核  --pass-->     1 通过
 *            --reject-->   2 驳回
 *            --reviewing-->3 复审中
 *   3 复审中  --pass/reject--> 定案（再写一条留痕）
 */

// 审核动作（写入 Action 字段）
const (
	AuditActionPass      = "pass"      // 通过
	AuditActionReject    = "reject"    // 驳回
	AuditActionReviewing = "reviewing" // 转复审
)

// AuditActionText - 动作文案（后台留痕历史展示）
func AuditActionText(action string) string {
	switch action {
	case AuditActionPass:
		return "通过"
	case AuditActionReject:
		return "驳回"
	case AuditActionReviewing:
		return "转复审"
	}
	return action
}

// AuditActionStatus - 动作对应的目标审核状态
func AuditActionStatus(action string) int {
	switch action {
	case AuditActionPass:
		return AuditStatusPassed
	case AuditActionReject:
		return AuditStatusReject
	case AuditActionReviewing:
		return AuditStatusReviewing
	}
	return -1
}

type AuditQueue struct {
	Id         int    `gorm:"type:int(32); comment:主键;" json:"id"`
	TargetType string `gorm:"type:varchar(32); index:idx_audit_queue_target; comment:内容类型(article/moment/comment/pages);" json:"target_type"`
	TargetId   int    `gorm:"type:int(32); index:idx_audit_queue_target; comment:内容ID;" json:"target_id"`
	Uid        int    `gorm:"type:int(32); index:idx_audit_queue_uid; comment:内容作者UID;" json:"uid"`
	FromStatus int    `gorm:"type:int(12); default:0; comment:处置前审核状态;" json:"from_status"`
	ToStatus   int    `gorm:"type:int(12); index:idx_audit_queue_status; default:0; comment:处置后审核状态;" json:"to_status"`
	OperatorUid int   `gorm:"type:int(32); comment:操作人UID;" json:"operator_uid"`
	Reason     string `gorm:"type:varchar(512); comment:处置原因; default:Null;" json:"reason"`
	Action     string `gorm:"type:varchar(32); index:idx_audit_queue_action; comment:审核动作(pass/reject/reviewing);" json:"action"`
	// 以下为公共字段
	Json       any                   `gorm:"type:longtext; comment:用于存储JSON数据;" json:"json"`
	Text       any                   `gorm:"type:longtext; comment:用于存储文本数据;" json:"text"`
	Result     any                   `gorm:"type:varchar(256); comment:不存储数据，用于封装返回结果;" json:"result"`
	CreateTime int64                 `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
	UpdateTime int64                 `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

// InitAuditQueue - 初始化AuditQueue表
func InitAuditQueue() {
	if err := facade.DB.Drive().AutoMigrate(&AuditQueue{}); err != nil {
		facade.Log.Error(map[string]any{"error": err}, "AuditQueue表迁移失败")
	}
}

// AfterFind - 查询Hook
func (this *AuditQueue) AfterFind(tx *gorm.DB) (err error) {
	this.Text = cast.ToString(this.Text)
	this.Json = utils.Json.Decode(this.Json)
	return
}
