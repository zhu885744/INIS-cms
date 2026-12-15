package model

import (
	"encoding/json"
	"fmt"
	"inis/app/facade"
	"strings"
	"time"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/plugin/soft_delete"
)

// 通知增强功能的数据模型：
// - 定时任务：定时发送 / 撤回
// - 发送回执：逐用户记录成功与失败
// - 消息模板：复用标题与正文
// - 用户偏好：按类型关闭通知
//
// 这些表通过 InitNotificationExtras() 随通知模块一起 AutoMigrate，不改变现有通知表结构。

type NotificationJob struct {
	Id         int                   `gorm:"type:int(32); comment:主键;" json:"id"`
	Uid        int                   `gorm:"type:int(32); index; comment:发送人;" json:"uid"`
	TargetType string                `gorm:"size:16; comment:all/partial/single/filter;" json:"target_type"`
	UserIds    string                `gorm:"type:text; comment:目标用户ID(JSON数组);" json:"user_ids"`
	Filters    string                `gorm:"type:text; comment:筛选条件(JSON对象);" json:"filters"`
	Title      string                `gorm:"comment:标题;" json:"title"`
	Content    string                `gorm:"type:text; comment:正文;" json:"content"`
	SendEmail  int                   `gorm:"type:int(2); default:0; comment:同时发邮件;" json:"send_email"`
	AsSystem   int                   `gorm:"type:int(2); default:0; comment:系统身份发送;" json:"as_system"`
	SendAt     int64                 `gorm:"index; comment:计划发送时间;" json:"send_at"`
	Status     string                `gorm:"size:16; index; default:'pending'; comment:pending/sent/failed/cancelled;" json:"status"`
	Success    int                   `gorm:"type:int(32); default:0; comment:成功数;" json:"success"`
	Failed     int                   `gorm:"type:int(32); default:0; comment:失败数;" json:"failed"`
	Error      string                `gorm:"type:text; comment:失败摘要;" json:"error"`
	CreateTime int64                 `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
	UpdateTime int64                 `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

type NotificationSendLog struct {
	Id         int    `gorm:"type:int(32); comment:主键;" json:"id"`
	JobId      int    `gorm:"type:int(32); index; comment:任务ID，立即发送为0;" json:"job_id"`
	TargetUid  int    `gorm:"type:int(32); index; comment:接收用户;" json:"target_uid"`
	Status     string `gorm:"size:16; comment:success/failed;" json:"status"`
	Error      string `gorm:"type:text; comment:失败原因;" json:"error"`
	CreateTime int64  `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
}

type NotificationTemplate struct {
	Id         int                   `gorm:"type:int(32); comment:主键;" json:"id"`
	Name       string                `gorm:"size:64; comment:模板名称;" json:"name"`
	Title      string                `gorm:"comment:标题模板;" json:"title"`
	Content    string                `gorm:"type:text; comment:正文模板;" json:"content"`
	Remark     string                `gorm:"size:255; comment:备注;" json:"remark"`
	CreateTime int64                 `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
	UpdateTime int64                 `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

type NotificationPreference struct {
	Id      int    `gorm:"type:int(32); comment:主键;" json:"id"`
	Uid     int    `gorm:"type:int(32); index; comment:用户ID;" json:"uid"`
	Type    string `gorm:"size:32; index; comment:通知类型;" json:"type"`
	Enabled int    `gorm:"type:int(2); default:1; comment:是否启用;" json:"enabled"`
}

// InitNotificationExtras - 初始化通知增强表
func InitNotificationExtras() {
	if err := facade.DB.Drive().AutoMigrate(
		&NotificationJob{}, &NotificationSendLog{}, &NotificationTemplate{}, &NotificationPreference{},
	); err != nil {
		facade.Log.Error(map[string]any{"error": err}, "通知增强表迁移失败")
	}
}

// CreateJob - 创建定时发送任务
func (this *NotificationJob) CreateJob() error {
	_, err := facade.DB.Model(this).Create(this)
	return err
}

// PendingJobs - 取出到期的待发送任务
func (this *NotificationJob) PendingJobs(limit int) []NotificationJob {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	rows, _ := facade.DB.Model(&[]NotificationJob{}).
		Where("status", "pending").
		Where("send_at <= ?", time.Now().Unix()).
		Order("send_at asc").
		Limit(limit).
		Select()
	result := make([]NotificationJob, 0, len(rows))
	for _, row := range rows {
		item := NotificationJob{}
		raw, _ := json.Marshal(row)
		_ = json.Unmarshal(raw, &item)
		result = append(result, item)
	}
	return result
}

// UpdateResult - 更新任务执行结果
func (this *NotificationJob) UpdateResult(status string, success, failed int, errText string) {
	_, _ = facade.DB.Model(&NotificationJob{}).Where("id", this.Id).Update(map[string]any{
		"status":  status,
		"success": success,
		"failed":  failed,
		"error":   errText,
	})
}

// Cancel - 取消待发送任务
func (this *NotificationJob) Cancel(id int) bool {
	tx, err := facade.DB.Model(&NotificationJob{}).
		Where("id", id).
		Where("status", "pending").
		Update(map[string]any{"status": "cancelled"})
	return err == nil && tx != nil && tx.RowsAffected > 0
}

// AddSendLog - 记录单个用户的发送结果
func AddSendLog(jobID, targetUID int, status, errText string) {
	_, _ = facade.DB.Model(&NotificationSendLog{}).Create(&NotificationSendLog{
		JobId:     jobID,
		TargetUid: targetUID,
		Status:    status,
		Error:     errText,
	})
}

// SendLogs - 查询发送回执
func (this *NotificationSendLog) SendLogs(jobID, limit int) []map[string]any {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	query := facade.DB.Model(&[]NotificationSendLog{}).Order("id desc").Limit(limit)
	if jobID > 0 {
		query = query.Where("job_id", jobID)
	}
	rows, _ := query.Select()
	return rows
}

// SaveTemplate - 新建或更新模板
func (this *NotificationTemplate) SaveTemplate() error {
	if this.Id > 0 {
		_, err := facade.DB.Model(&NotificationTemplate{}).Where("id", this.Id).Update(map[string]any{
			"name": this.Name, "title": this.Title, "content": this.Content, "remark": this.Remark,
		})
		return err
	}
	_, err := facade.DB.Model(this).Create(this)
	return err
}

// Templates - 模板列表
func (this *NotificationTemplate) Templates() []map[string]any {
	rows, _ := facade.DB.Model(&[]NotificationTemplate{}).Order("id desc").Limit(200).Select()
	return rows
}

// Preferences - 用户的通知偏好（未落库的项默认开启）
func Preferences(uid int) map[string]bool {
	result := map[string]bool{}
	rows, _ := facade.DB.Model(&[]NotificationPreference{}).Where("uid", uid).Select()
	for _, row := range rows {
		result[cast.ToString(row["type"])] = cast.ToInt(row["enabled"]) == 1
	}
	return result
}

// SetPreference - 设置用户某类通知的开关
func SetPreference(uid int, typ string, enabled int) error {
	if uid <= 0 || typ == "" {
		return fmt.Errorf("uid 与 type 不能为空")
	}
	row := NotificationPreference{}
	_, err := facade.DB.Model(&row).Where("uid", uid).Where("type", typ).Find()
	if err != nil || row.Id == 0 {
		_, err = facade.DB.Model(&NotificationPreference{}).Create(&NotificationPreference{
			Uid: uid, Type: typ, Enabled: enabled,
		})
		return err
	}
	_, err = facade.DB.Model(&NotificationPreference{}).Where("id", row.Id).Update(map[string]any{"enabled": enabled})
	return err
}

// DisabledTypes - 用户显式关闭的通知类型
func DisabledTypes(uid int) []string {
	result := []string{}
	if uid <= 0 {
		return result
	}
	rows, _ := facade.DB.Model(&[]NotificationPreference{}).Where("uid", uid).Where("enabled", 0).Select()
	for _, row := range rows {
		if typ := cast.ToString(row["type"]); typ != "" {
			result = append(result, typ)
		}
	}
	return result
}

// TypeEnabled - 用户是否接收该类通知
func TypeEnabled(uid int, typ string) bool {
	if uid <= 0 || typ == "" {
		return true
	}
	row := NotificationPreference{}
	_, err := facade.DB.Model(&row).Where("uid", uid).Where("type", typ).Find()
	if err != nil || row.Id == 0 {
		return true
	}
	return row.Enabled == 1
}

// ExpandVariables - 模板变量替换
func ExpandVariables(value string, vars map[string]string) string {
	replacer := make([]string, 0, len(vars)*2)
	for key, val := range vars {
		replacer = append(replacer, "{"+key+"}", val)
	}
	return strings.NewReplacer(replacer...).Replace(value)
}

// ResolveTargets - 按用户组 / 注册时间 / 经验范围筛选目标用户
func ResolveTargets(filters map[string]any, explicit []int) []int {
	seen := make(map[int]bool)
	targets := make([]int, 0)
	add := func(ids []int) {
		for _, id := range ids {
			if id > 0 && !seen[id] {
				seen[id] = true
				targets = append(targets, id)
			}
		}
	}
	add(explicit)

	groupKey := cast.ToString(filters["group_key"])
	hasFilter := groupKey != "" ||
		!utils.Is.Empty(filters["exp_min"]) || !utils.Is.Empty(filters["exp_max"]) ||
		!utils.Is.Empty(filters["created_after"]) || !utils.Is.Empty(filters["created_before"])
	if !hasFilter {
		return targets
	}

	query := facade.DB.Model(&[]Users{}).Where("status", UserStatusNormal)
	if groupKey != "" {
		group := AuthGroup{}
		_, err := facade.DB.Model(&group).Where("key", groupKey).Find()
		if err == nil && group.Id > 0 {
			ids := make([]int, 0)
			for _, part := range strings.Split(group.Uids, "|") {
				if id := cast.ToInt(strings.TrimSpace(part)); id > 0 {
					ids = append(ids, id)
				}
			}
			if len(ids) == 0 {
				return targets
			}
			query = query.WhereIn("id", ids)
		}
	}
	if v := cast.ToInt(filters["exp_min"]); v > 0 {
		query = query.Where("exp >= ?", v)
	}
	if v := cast.ToInt(filters["exp_max"]); v > 0 {
		query = query.Where("exp <= ?", v)
	}
	if v := cast.ToInt64(filters["created_after"]); v > 0 {
		query = query.Where("create_time >= ?", v)
	}
	if v := cast.ToInt64(filters["created_before"]); v > 0 {
		query = query.Where("create_time <= ?", v)
	}

	rows, _ := query.Limit(1000).Select()
	filtered := make([]int, 0, len(rows))
	for _, row := range rows {
		filtered = append(filtered, cast.ToInt(row["id"]))
	}

	// 显式指定与筛选条件同时存在时取交集，避免误发给筛选外用户
	if len(explicit) > 0 {
		allow := make(map[int]bool, len(filtered))
		for _, id := range filtered {
			allow[id] = true
		}
		result := make([]int, 0, len(targets))
		for _, id := range targets {
			if allow[id] {
				result = append(result, id)
			}
		}
		return result
	}
	add(filtered)
	return targets
}

// DisabledTypeClause - 用户关闭的通知类型 SQL 片段（参数化，避免拼接用户输入）
func DisabledTypeClause(uid int) (string, []any) {
	types := DisabledTypes(uid)
	if len(types) == 0 {
		return "", nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(types)), ",")
	args := make([]any, 0, len(types))
	for _, typ := range types {
		args = append(args, typ)
	}
	return " AND n.type NOT IN (" + placeholders + ")", args
}

// ProcessPendingNotificationJobs - 处理到期的定时通知任务
//
// 由 timer 每分钟调用；用缓存锁保证多实例只执行一次。
func ProcessPendingNotificationJobs() {
	jobs := (&NotificationJob{}).PendingJobs(10)
	for i := range jobs {
		job := &jobs[i]
		if facade.Cache != nil {
			lockKey := fmt.Sprintf("notify:job:%d", job.Id)
			if !facade.Cache.SetNX(lockKey, time.Now().Unix(), 10*time.Minute) {
				continue
			}
		}

		ids := []int{}
		_ = json.Unmarshal([]byte(job.UserIds), &ids)
		filters := map[string]any{}
		_ = json.Unmarshal([]byte(job.Filters), &filters)
		targets := ResolveTargets(filters, ids)

		title, content := job.Title, job.Content
		sender := "管理员"
		info, _ := facade.DB.Model(&Users{}).Where("id", job.Uid).Find()
		if nickname := strings.TrimSpace(cast.ToString(cast.ToStringMap(info)["nickname"])); nickname != "" {
			sender = nickname
		}
		if job.AsSystem == 1 {
			title = "【短消息】" + title
		} else {
			content = sender + " 发送了一条短消息：" + content
		}

		success, failed := 0, 0
		if job.TargetType == "all" {
			broadcast, err := (&Notification{}).CreateBroadcastNotification(job.Uid, NotificationTypeSystem, title, content, "", 0)
			if err != nil {
				failed = 1
			} else {
				success = 1
				_ = (&Notification{}).MarkBroadcastRead(broadcast.Id, job.Uid)
				AddSendLog(job.Id, 0, "success", fmt.Sprintf("broadcast:%d", broadcast.Id))
			}
		} else {
			for _, uid := range targets {
				if !TypeEnabled(uid, NotificationTypeSystem) {
					AddSendLog(job.Id, uid, "skipped", "用户已关闭该类通知")
					continue
				}
				_, err := (&Notification{}).CreateNotification(uid, job.Uid, NotificationTypeSystem, title, content, "", 0)
				if err != nil {
					AddSendLog(job.Id, uid, "failed", err.Error())
					failed++
					continue
				}
				AddSendLog(job.Id, uid, "success", "")
				success++
				if job.SendEmail == 1 {
					userInfo, _ := facade.DB.Model(&Users{}).Find(uid)
					user := cast.ToStringMap(userInfo)
					if email := cast.ToString(user["email"]); email != "" {
						_ = facade.SendMessageNotify(email, map[string]any{
							"title": title, "content": content,
							"account": cast.ToString(user["account"]), "nickname": cast.ToString(user["nickname"]),
						})
					}
				}
			}
		}

		status := "sent"
		if failed > 0 && success == 0 {
			status = "failed"
		}
		errText := ""
		if failed > 0 {
			errText = fmt.Sprintf("成功 %d，失败 %d", success, failed)
		}
		job.UpdateResult(status, success, failed, errText)
	}
}

// NotificationStats - 后台通知概览
func NotificationStats() map[string]any {
	total, _ := facade.DB.Model(&[]Notification{}).Count()
	read, _ := facade.DB.Model(&[]Notification{}).Where("is_read", 1).Count()
	broadcast, _ := facade.DB.Model(&[]Notification{}).Where("uid", 0).Count()
	week, _ := facade.DB.Model(&[]Notification{}).Where("create_time >= ?", time.Now().AddDate(0, 0, -7).Unix()).Count()
	pending, _ := facade.DB.Model(&[]NotificationJob{}).Where("status", "pending").Count()
	return map[string]any{
		"total": total, "read": read, "broadcast": broadcast,
		"last_7_days": week, "pending_jobs": pending,
	}
}
