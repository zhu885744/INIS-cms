package controller

/**
 * 审核状态变化的通知（文章 / 独立页面 / 友链共用，邮件 + 站内信双通道）
 *
 * 这几个控制器的审核规则是一致的，审核状态字段 audit 的取值也一致：
 *   0 = 待审核，1 = 审核通过，2 = 审核未通过（后台列表的「通过 / 驳回」按钮）
 *
 * 通知规则：
 *   - 首次（重新）进入待审核 → 通知管理员去审核（article.pending / page.pending / links.pending）
 *   - 变为通过 → 通知作者（*.passed）
 *   - 变为未通过 → 通知作者（*.rejected），并带上管理员填写的驳回原因
 * 只在状态真正变化时发送，普通编辑保存（audit 未变）不会打扰任何人。
 *
 * 两个通道：
 *   - 邮件：model.MailNotifyAdmin / model.MailNotifyUser，开关见「系统设置 → 邮件通知」
 *     （config 表 SYSTEM_MAIL_NOTIFY，走邮箱队列，非阻塞）；
 *   - 站内信：model.NotifyAdmins / model.CreateUserNotify，类型为内容类型
 *     （article / page / links），不受邮件开关控制，保证作者能在「消息」中心看到驳回原因。
 *
 * 动态（moments）的审核文案要带正文摘要（动态没有标题），因此单独实现在
 * controller/moments.go 的 notifyMomentsAudit 里，复用同一套场景开关与站内信 helper。
 */

import (
	"inis/app/facade"
	"inis/app/model"
	"strings"

	"github.com/spf13/cast"
)

// auditNotifyInfo 一次「审核状态变化」通知所需的上下文
type auditNotifyInfo struct {
	Uid       int    // 内容作者（未通过 / 通过时通知他）
	Kind      string // 内容类型：article / page / links（同时作为邮件场景 key 前缀与站内信类型）
	Title     string // 内容标题（友链传名称）
	BindId    int    // 内容 id（站内信点击跳转用）
	PrevAudit int    // 变更前的审核状态
	Audit     any    // 本次提交里的 audit 值（为 nil 表示本次没有改审核状态）
	Reason    string // 本次提交里的驳回原因（audit = 2 时展示给作者）
}

// notifyAuditChange 审核状态变化时发通知（邮件 + 站内信）
func notifyAuditChange(info auditNotifyInfo) {

	if info.Uid <= 0 || info.Audit == nil {
		return
	}

	now := cast.ToInt(info.Audit)
	if now == info.PrevAudit {
		return
	}

	label := "内容"
	switch info.Kind {
	case "article":
		label = "文章"
	case "page":
		label = "独立页面"
	case "links":
		label = "友链"
	}

	nowText := model.MailNotifyTime()
	reason := strings.TrimSpace(info.Reason)

	// 邮件正文：与其它场景保持一致的「字段名：值」风格
	lines := []string{
		label + "：" + info.Title,
		"时间：" + nowText,
	}
	if now == 2 && reason != "" {
		lines = append(lines, "驳回原因："+reason)
	}

	// 站内信正文：必须带上内容标题，否则作者不知道是哪篇文章 / 页面 / 友链；
	// 驳回原因仍放最前面（消息列表内容区只有 2 行高度，原因比时间更需要被看到）
	notifyContent := "时间：" + nowText
	if info.Title != "" {
		notifyContent = label + "：" + info.Title + " · " + notifyContent
	}
	if now == 2 && reason != "" {
		notifyContent = "驳回原因：" + reason + " · " + notifyContent
	}

	notifyType := notifyTypeOf(info.Kind)

	switch now {
	case 0:
		// 发给管理员：带上作者的身份信息（账号 / 昵称），方便核对是谁提交的
		title := "有" + label + "重新提交待审核"
		account, nickname := model.MailNotifyUserIdentity(info.Uid)
		model.MailNotifyAdmin(info.Kind+".pending", title, append(model.MailNotifyUserInfo(info.Uid), lines...)...)
		model.NotifyAdmins(info.Uid, notifyType, title,
			"作者："+nickname+"（"+account+"） · "+notifyContent, info.Kind, info.BindId)
	case 1:
		title := "您的" + label + "已通过审核"
		model.MailNotifyUser(info.Uid, info.Kind+".passed", title, lines...)
		model.CreateUserNotify(info.Uid, 0, notifyType, title, notifyContent, info.Kind, info.BindId)
		// 审核通过 = 内容真正可展示：补发 @ 提及通知（待审核阶段是故意不发的，
		// 不在这里补，开启审核的站点里 @ 通知就永久丢了）
		go model.NotifyMentionsOnApprove(info.Kind, info.BindId, info.Uid)
	case 2:
		title := "您的" + label + "未通过审核"
		model.MailNotifyUser(info.Uid, info.Kind+".rejected", title, lines...)
		model.CreateUserNotify(info.Uid, 0, notifyType, title, notifyContent, info.Kind, info.BindId)
	case 3:
		// 驳回后重新编辑进入「复审中」：管理员必须收到待审提醒，作者也要知道已进入复审
		adminTitle := "有" + label + "进入复审"
		account, nickname := model.MailNotifyUserIdentity(info.Uid)
		model.MailNotifyAdmin(info.Kind+".pending", adminTitle, append(model.MailNotifyUserInfo(info.Uid), lines...)...)
		model.NotifyAdmins(info.Uid, notifyType, adminTitle,
			"作者："+nickname+"（"+account+"） · "+notifyContent, info.Kind, info.BindId)
		authorTitle := "您的" + label + "已进入复审"
		model.MailNotifyUser(info.Uid, info.Kind+".reviewing", authorTitle, lines...)
		model.CreateUserNotify(info.Uid, 0, notifyType, authorTitle, notifyContent, info.Kind, info.BindId)
	}
}

// notifyAuditResolved - 人工审核定案（audit-queue/review）后的统一通知入口
//
// 审核工作台直接写内容表并调用 model.AuditApplyStatus，原先只留痕不通知作者；
// 这里按内容类型回查标题 / 摘要，复用各审核通知函数，保证与前台编辑审核、机审
// 的口径一致（通过时同样补发 @ 提及）。fromStatus == toStatus 时不重复打扰。
func notifyAuditResolved(targetType string, id, uid, fromStatus, toStatus int, reason string) {
	if uid <= 0 || id <= 0 || fromStatus == toStatus {
		return
	}

	switch targetType {
	case "article":
		row, _ := facade.DB.Model(&model.Article{}).Find(id)
		notifyAuditChange(auditNotifyInfo{
			Uid: uid, Kind: "article", Title: cast.ToString(row["title"]),
			BindId: id, PrevAudit: fromStatus, Audit: toStatus, Reason: reason,
		})
	case "pages":
		row, _ := facade.DB.Model(&model.Pages{}).Find(id)
		notifyAuditChange(auditNotifyInfo{
			Uid: uid, Kind: "page", Title: cast.ToString(row["title"]),
			BindId: id, PrevAudit: fromStatus, Audit: toStatus, Reason: reason,
		})
	case "links":
		row, _ := facade.DB.Model(&model.Links{}).Find(id)
		notifyAuditChange(auditNotifyInfo{
			Uid: uid, Kind: "links", Title: cast.ToString(row["name"]),
			BindId: id, PrevAudit: fromStatus, Audit: toStatus, Reason: reason,
		})
	case "moment":
		row, _ := facade.DB.Model(&model.Moments{}).Find(id)
		notifyMomentsAudit(uid, id, cast.ToString(row["content"]), toStatus, reason)
	case "comment":
		row, _ := facade.DB.Model(&model.Comment{}).Find(id)
		notifyCommentAudit(uid, cast.ToString(row["content"]), toStatus, reason,
			cast.ToString(row["bind_type"]), cast.ToInt(row["bind_id"]))
	}
}

// notifyAdminDeletedContent - 管理员删除他人内容后给作者发站内信
//
// root 删除不限 uid，原先作者完全无感知；这里按作者聚合，一条通知列出被删的
// 文章 / 动态 / 页面 / 友链标题（或摘要），并说明是软删还是彻底删除。
// 软删与彻底删除都要查 Unscoped 记录，因此在删除成功后调用即可。
func notifyAdminDeletedContent(kind string, ids []any, operatorUid int, permanent bool) {
	if operatorUid <= 0 || len(ids) == 0 {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			facade.Log.Error(map[string]any{"error": r, "kind": kind}, "发送管理员删除内容通知时发生panic")
		}
	}()

	var (
		modelRef any
		label    string
		bindType string
	)
	switch kind {
	case "article":
		modelRef, label, bindType = &model.Article{}, "文章", "article"
	case "moment":
		modelRef, label, bindType = &model.Moments{}, "动态", "moments"
	case "page":
		modelRef, label, bindType = &model.Pages{}, "独立页面", "page"
	case "links":
		modelRef, label, bindType = &model.Links{}, "友链", "links"
	default:
		return
	}

	var rows []map[string]any
	if err := facade.DB.Drive().Unscoped().Model(modelRef).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		facade.Log.Warn(map[string]any{"error": err.Error(), "kind": kind}, "查询被删内容作者失败")
		return
	}

	byUid := map[int][]string{}
	for _, row := range rows {
		uid := cast.ToInt(row["uid"])
		if uid <= 0 || uid == operatorUid {
			continue
		}
		title := cast.ToString(row["title"])
		if title == "" {
			title = cast.ToString(row["name"])
		}
		if title == "" {
			title = cast.ToString(row["content"])
		}
		runes := []rune(strings.TrimSpace(title))
		if len(runes) > 40 {
			title = string(runes[:40]) + "…"
		}
		if title == "" {
			title = "#" + cast.ToString(row["id"])
		}
		byUid[uid] = append(byUid[uid], title)
	}

	action := "已被管理员移除，可在回收站查看"
	if permanent {
		action = "已被管理员彻底删除"
	}
	for uid, titles := range byUid {
		content := "您的" + label + "「" + strings.Join(titles, "、") + "」" + action
		model.CreateUserNotify(uid, 0, model.NotificationTypeSystem,
			label+"已被管理员处理", content, bindType, 0)
	}
}

// notifyTypeOf 内容类型 → 站内信通知类型（与前端「消息」中心的类型筛选一一对应）
func notifyTypeOf(kind string) string {
	switch kind {
	case "article":
		return model.NotificationTypeArticle
	case "page":
		return model.NotificationTypePage
	case "links":
		return model.NotificationTypeLinks
	default:
		return model.NotificationTypeSystem
	}
}
