package model

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"inis/app/facade"

	"github.com/spf13/cast"
)

// PushChatRevoke - 机审撤回消息后的实时推送钩子
//
// model 不能直接 import socket（socket 已经 import model，会形成循环依赖），
// 由 app/transport/socket/controller 在 init 里注入 socket.PushPrivate。
// 未注入时（例如离线任务）只改库，对方下次拉历史就能看到「已撤回」。
var PushChatRevoke func(targetUid int, payload map[string]any)

// PushChatMention - 群聊 @提及 的实时推送钩子
//
// 与 PushChatRevoke 同样的注入方式（model ← socket 的单向依赖），
// 由 app/transport/socket/controller 在 init 里赋值为 socket.PushPrivate。
// 未注入时提及只落库、不提醒，消息本身不受影响。
var PushChatMention func(targetUid int, payload map[string]any)

/**
 * 云端内容审核（异步兜底）
 *
 * 分工：
 *   - 本地词库（model/sensitive.go）在请求链路里同步判定，命中 block 直接拒绝，
 *     命中 review 把内容置为待审核；
 *   - 这里接第三方机审（百度文本审核），**只做收紧**：
 *       block  → audit = 2（驳回，前台立即不可见）
 *       review → audit = 0（进人工审核队列）
 *       pass   → 不改动任何状态
 *
 * 为什么 pass 不改状态：内容可能因为本地词库命中 review 而处于待审核，
 * 机审放行并不能替代人工复核；自动改成「通过」会绕过人工审核这道关。
 *
 * 为什么异步：第三方审核单次要 100~800ms，评论 / 私信是高频写，
 * 同步调用会把发布接口拖慢并放大第三方抖动。任务进内存队列，
 * 由固定数量的协程消费，队列满了直接丢弃（本地词库已做过同步快筛）。
 */

const (
	// 内容表 audit 字段取值（与 api/controller/audit.go 的判定保持一致）
	AuditStatusPending   = 0 // 待审核
	AuditStatusPassed    = 1 // 审核通过
	AuditStatusReject    = 2 // 审核未通过
	AuditStatusReviewing = 3 // 复审中（被驳回后重新编辑提交，等待人工复核）
)

// AuditStatusText - 审核状态文案（后台审核工作台 / 留痕历史共用）
func AuditStatusText(status int) string {
	switch status {
	case AuditStatusPending:
		return "待审核"
	case AuditStatusPassed:
		return "审核通过"
	case AuditStatusReject:
		return "审核未通过"
	case AuditStatusReviewing:
		return "复审中"
	}
	return "未知"
}

// cloudAuditTask - 一次待审任务
type cloudAuditTask struct {
	Scene    string
	BindType string
	BindId   int
	Uid      int
	// ToUid 私信接收者（群聊为 0），写违规留证时用
	ToUid int
	Text  string
	// 图像审核用：
	//   BindType = "image"  → 附件上传触发，BindId 是附件 ID；
	//   BindType = 内容表类型 → 发布 / 编辑正文图片触发，BindId 是内容 ID。
	// ImageURL 同时用于按正文引用反查关联内容，SavePath 用于本地文件回退与删文件。
	ImageURL     string
	SavePath     string
	AttachmentId int
	// 上传时已知的作者与业务绑定（编辑器先传图后发文时通常为空）
	TargetType string
	TargetId   int
}

var (
	cloudAuditQueue chan cloudAuditTask
	cloudAuditOnce  sync.Once
)

// SubmitCloudAudit - 提交一次异步机审
//
// scene 用 SceneArticle / SceneMoment / SceneComment；
// bindType 是内容表类型（article / moment / comment / pages），用于回写 audit。
func SubmitCloudAudit(scene string, uid int, bindType string, bindId int, text string) {

	if !facade.AuditEnabled() || bindId <= 0 {
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}

	cloudAuditOnce.Do(startCloudAuditWorkers)

	task := cloudAuditTask{
		Scene:    scene,
		BindType: bindType,
		BindId:   bindId,
		Uid:      uid,
		Text:     text,
	}

	select {
	case cloudAuditQueue <- task:
	default:
		// 队列满说明第三方变慢或流量突增：丢弃本次，本地词库已经拦过一遍
		facade.Log.Error(map[string]any{
			"scene":     scene,
			"bind_type": bindType,
			"bind_id":   bindId,
		}, "云端审核队列已满，本次内容未送审")
	}
}

func startCloudAuditWorkers() {

	setting := facade.AuditBaiduSetting()
	cloudAuditQueue = make(chan cloudAuditTask, setting.QueueSize)

	for i := 0; i < setting.Workers; i++ {
		go cloudAuditWorker()
	}
}

func cloudAuditWorker() {
	for task := range cloudAuditQueue {
		runCloudAudit(task)
	}
}

func runCloudAudit(task cloudAuditTask) {

	defer func() {
		if r := recover(); r != nil {
			facade.Log.Error(map[string]any{
				"panic":     r,
				"bind_type": task.BindType,
				"bind_id":   task.BindId,
			}, "云端审核任务执行异常")
		}
	}()

	// 图像审核走独立分支：不写敏感词命中，改的是附件记录
	if task.BindType == "image" {
		runCloudImageAudit(task)
		return
	}

	result, err := facade.BaiduTextAudit(task.Text)
	if err != nil {
		// 第三方不可用 / 熔断 / 未配置：不影响已发布的内容，只记日志
		facade.Log.Error(map[string]any{
			"error":     err.Error(),
			"bind_type": task.BindType,
			"bind_id":   task.BindId,
		}, "云端审核失败")
		return
	}

	switch result.Conclusion {

	case facade.BaiduAuditBlock:
		decision := SensitiveDecision{
			Action:       ActionBlock,
			Word:         truncateRunes(strings.Join(result.Words, ","), 60),
			Level:        LevelHigh,
			Match:        AuditProviderBaiduMatch,
			Scene:        task.Scene,
			Version:      "baidu",
			AuditType:    result.AuditType,
			AuditSubType: result.AuditSubType,
			AuditMsg:     firstAuditMessage(result.Messages),
		}
		if isChatMessageBind(task.BindType) {
			// 私信 / 群聊：撤回本条 + 写违规留证（后台「聊天审核」复核）
			revokeChatByCloud(task.Scene, task.BindId)
			NoteChatModeration(task.Scene, task.Uid, task.ToUid, task.Text, decision, task.BindId)
		} else {
			// 驳回原因写进 reason：后台审核列表与作者自己的列表都靠它提示
			reason := cloudAuditReason(facade.BaiduAuditBlock, result)
			auditApplyStatus(task.BindType, task.BindId, AuditStatusReject, reason)
			notifyCloudAudit(task.BindType, task.BindId, AuditStatusReject, reason)
		}
		recordSensitiveHit(task.Scene, task.Uid, task.Text, decision)

	case facade.BaiduAuditReview:
		decision := SensitiveDecision{
			Action:       ActionReview,
			Word:         truncateRunes(strings.Join(result.Words, ","), 60),
			Level:        LevelMedium,
			Match:        AuditProviderBaiduMatch,
			Scene:        task.Scene,
			Version:      "baidu",
			AuditType:    result.AuditType,
			AuditSubType: result.AuditSubType,
			AuditMsg:     firstAuditMessage(result.Messages),
		}
		if isChatMessageBind(task.BindType) {
			// 疑似违规不撤回（私信隐私敏感，与本地词库的放行策略一致），只留证
			NoteChatModeration(task.Scene, task.Uid, task.ToUid, task.Text, decision, task.BindId)
		} else {
			// 待审核同样要留原因：人工复核时能看到「为什么被机审挑出来」
			reason := cloudAuditReason(facade.BaiduAuditReview, result)
			auditApplyStatus(task.BindType, task.BindId, AuditStatusPending, reason)
			notifyCloudAudit(task.BindType, task.BindId, AuditStatusPending, reason)
		}
		recordSensitiveHit(task.Scene, task.Uid, task.Text, decision)

	case facade.BaiduAuditFailed:
		// 百度侧「审核失败」（conclusionType = 4）：服务异常，不是内容判定。
		// 这里不改 audit、不发通知 —— 否则第三方一抖动，正常内容就会被批量打进待审
		facade.Log.Error(map[string]any{
			"scene":     task.Scene,
			"bind_type": task.BindType,
			"bind_id":   task.BindId,
		}, "云端审核返回审核失败，本次不做处置")
	}
}

// isChatMessageBind - 该任务对应的是私信 / 群聊消息（而不是内容表）
func isChatMessageBind(bindType string) bool {
	return bindType == "dm-message" || bindType == "chat-message"
}

// AuditProviderBaiduMatch - 审计里标记来源，便于区分「本地词库」与「云端机审」
const AuditProviderBaiduMatch = "cloud"

// auditApplyStatus - 回写内容表的 audit 状态与驳回原因
//
// 只处理同时有 audit / reason 字段的内容表；私信 / 群聊的消息表没有这两个字段，
// 由聊天的违规留证（ChatModeration）单独处理，不在本函数范围内。
//
// 通过（AuditStatusPassed）时不写 reason：人工通过时后端会清空原因，
// 机审放行若覆盖成空串也没意义，直接不动更安全。
func auditApplyStatus(bindType string, id int, status int, reason string) {

	if id <= 0 {
		return
	}

	var table any
	switch bindType {
	case "article":
		table = &Article{}
	case "moment":
		table = &Moments{}
	case "comment":
		table = &Comment{}
	case "pages":
		table = &Pages{}
	default:
		return
	}

	updates := map[string]any{"audit": status}
	if status != AuditStatusPassed && reason != "" {
		updates["reason"] = truncateRunes(reason, 200)
	}

	if err := facade.DB.Drive().Model(table).Where("id = ?", id).Updates(updates).Error; err != nil {
		facade.Log.Error(map[string]any{
			"error":     err.Error(),
			"bind_type": bindType,
			"bind_id":   id,
			"audit":     status,
		}, "回写云端审核结果失败")
		return
	}

	// 机审异步回写 / 复审工作台也会走到这里：必须和人工编辑接口一样立即失效内容缓存
	FlushContentCache(bindType)
}

// AuditApplyStatus - 回写内容表审核状态的导出入口
//
// 供 controller 的人工审核（audit-queue/review）调用，与云端机审共用同一套
// 「target_type → 内容表」「通过清空 reason / 非通过写 reason」的口径。
// status 允许 0/1/2/3（复审中），由调用方按动作映射后传入。
func AuditApplyStatus(bindType string, id int, status int, reason string) {
	auditApplyStatus(bindType, id, status, reason)
}

// AuditTargetRow - 读取内容当前的审核状态与作者 uid（人工审核留痕用）
//
// 返回 (uid, status, ok)：ok=false 表示目标类型不支持或记录不存在。
// 与 auditApplyStatus 共用同一份 target_type → 内容表映射，避免两处漂移。
func AuditTargetRow(targetType string, id int) (uid int, status int, ok bool) {

	if id <= 0 {
		return 0, 0, false
	}

	var (
		row map[string]any
		err error
	)

	switch targetType {
	case "article":
		row, err = facade.DB.Model(&Article{}).Find(id)
	case "moment":
		row, err = facade.DB.Model(&Moments{}).Find(id)
	case "comment":
		row, err = facade.DB.Model(&Comment{}).Find(id)
	case "pages":
		row, err = facade.DB.Model(&Pages{}).Find(id)
	default:
		return 0, 0, false
	}

	if err != nil || len(row) == 0 {
		return 0, 0, false
	}

	return cast.ToInt(row["uid"]), cast.ToInt(row["audit"]), true
}

// cloudAuditReason - 把机审结论转成给作者 / 审核员看的原因
//
// 文案要能直接显示在列表里，所以控制在 200 字以内：
//   - 驳回：说清是机审判定，附最多 3 个命中词，作者知道从哪改；
//   - 疑似：说明还在等人工复核，避免作者以为已经定案。
func cloudAuditReason(conclusion string, result facade.BaiduAuditResult) string {

	prefix := "AI审核驳回："
	if conclusion == facade.BaiduAuditReview {
		prefix = "AI审核疑似违规："
	}

	// 1. 百度给的判定说明最贴近实际情况
	//    （如「存在女上露点不合规」「存在第一代领导人姓名及职务不合规」），优先用它
	if len(result.Messages) > 0 {
		return truncateRunes(prefix+strings.Join(result.Messages, "；"), 200)
	}

	// 2. 只有命中词时退回到命中词的写法
	hits := make([]string, 0, 3)
	for _, word := range result.Words {
		word = strings.TrimSpace(word)
		if word == "" {
			continue
		}
		hits = append(hits, truncateRunes(word, 20))
		if len(hits) >= 3 {
			break
		}
	}
	if len(hits) > 0 {
		return truncateRunes(prefix+"命中违规内容："+strings.Join(hits, "、"), 200)
	}

	// 3. 两者都没有：模型判了违规但没给具体维度，只说明结论
	if conclusion == facade.BaiduAuditReview {
		return "AI审核疑似违规：已转人工复核"
	}

	return "AI审核驳回：内容含有违规信息，已下架"
}

// firstAuditMessage - 取第一条判定说明（审计表只需要一句）
func firstAuditMessage(messages []string) string {
	for _, message := range messages {
		message = strings.TrimSpace(message)
		if message != "" {
			return truncateRunes(message, 200)
		}
	}
	return ""
}

// imageAuditText - 图像审核结果转成附件的审计文案
//
// 附件表只有 audit_result 一个摘要字段（后台附件库展示），
// 同样优先用百度给的 msg（「存在女上露点不合规」），比类型码直观。
func imageAuditText(result facade.BaiduAuditResult, prefix string) string {

	if len(result.Messages) > 0 {
		return truncateRunes(prefix+"："+strings.Join(result.Messages, "；"), 240)
	}
	if len(result.Words) > 0 {
		return truncateRunes(prefix+"："+strings.Join(result.Words, "、"), 240)
	}

	return prefix
}

// notifyCloudAudit - 机审驳回 / 转人工时给作者发系统消息
//
// 与人工审核（api/controller/mail-notify.go 的 notifyAuditChange）口径一致：
// 说清是哪条内容、为什么、发生在什么时候。
//
// 只发站内信、不发邮件：机审触发量大（尤其 review），邮件会变成骚扰；
// 需要邮件的话仍由人工审核那一步补齐，用户不会漏掉最终结论。
func notifyCloudAudit(bindType string, id int, status int, reason string) {

	if id <= 0 {
		return
	}

	var (
		uid   int
		title string
		label = "内容"
		typ   = NotificationTypeSystem
		bind  = bindType
	)

	// 查一次内容，拿作者与标题；bind_type 用消息中心的路由口径
	// （article / moments / page / comment，见前端 utils/notification.js）
	switch bindType {
	case "article":
		row, _ := facade.DB.Model(&Article{}).Find(id)
		uid = cast.ToInt(row["uid"])
		title = truncateRunes(cast.ToString(row["title"]), 40)
		label, typ, bind = "文章", NotificationTypeArticle, "article"
	case "moment":
		row, _ := facade.DB.Model(&Moments{}).Find(id)
		uid = cast.ToInt(row["uid"])
		title = truncateRunes(cast.ToString(row["content"]), 40)
		label, typ, bind = "动态", NotificationTypeMoments, "moments"
	case "comment":
		row, _ := facade.DB.Model(&Comment{}).Find(id)
		uid = cast.ToInt(row["uid"])
		title = truncateRunes(cast.ToString(row["content"]), 40)
		label, typ, bind = "评论", NotificationTypeSystem, "comment"
	case "pages":
		row, _ := facade.DB.Model(&Pages{}).Find(id)
		uid = cast.ToInt(row["uid"])
		title = truncateRunes(cast.ToString(row["title"]), 40)
		label, typ, bind = "独立页面", NotificationTypePage, "page"
	default:
		return
	}

	if uid <= 0 {
		return
	}

	nowText := MailNotifyTime()

	// 驳回：原因必须放最前面（消息列表内容区只有两行高度）
	if status == AuditStatusReject {
		titleText := "您的" + label + "未通过审核"
		content := "驳回原因：" + reason + " · 时间：" + nowText
		if title != "" {
			content = "内容：" + title + " · " + content
		}
		CreateUserNotify(uid, 0, typ, titleText, content, bind, id)
		return
	}

	// 转人工复核：说明还在处理中，避免作者以为已经定案
	titleText := "您的" + label + "待人工复核"
	content := reason + " · 时间：" + nowText
	if title != "" {
		content = "内容：" + title + " · " + content
	}
	CreateUserNotify(uid, 0, typ, titleText, content, bind, id)
	// 已通过内容被机审判 review 改回待审时，必须提醒管理员复核，否则内容会一直下架无人处理
	account, nickname := MailNotifyUserIdentity(uid)
	NotifyAdmins(uid, typ, "有"+label+"被机审打回待复核",
		"作者："+nickname+"（"+account+"） · "+content, bind, id)
}

// SubmitCloudChatAudit - 私信 / 群聊的云端审核（异步）
//
// 消息表没有 audit 字段，处置方式与内容表不同：
//   - block：撤回本条消息（内容清空、保留行）+ 写违规留证，后台「聊天审核」可复核；
//   - review：只留证，不撤回 —— 私信隐私敏感，与本地词库对 review 的放行策略一致。
//
// 为什么异步：聊天是实时链路，第三方 200~800ms 的延迟不能加到发送上；
// 代价是「已发出后 1~2 秒才撤回」，本地词库仍然同步拦截明显违规。
func SubmitCloudChatAudit(scene string, uid, toUid, msgId int, content string) {

	if scene != SceneDM && scene != SceneChat {
		return
	}
	if !facade.AuditEnabled() || msgId <= 0 || strings.TrimSpace(content) == "" {
		return
	}

	cloudAuditOnce.Do(startCloudAuditWorkers)

	bindType := "dm-message"
	if scene == SceneChat {
		bindType = "chat-message"
	}

	task := cloudAuditTask{
		Scene:    scene,
		BindType: bindType,
		BindId:   msgId,
		Uid:      uid,
		ToUid:    toUid,
		Text:     content,
	}

	select {
	case cloudAuditQueue <- task:
	default:
		facade.Log.Error(map[string]any{
			"scene":  scene,
			"msg_id": msgId,
		}, "云端审核队列已满，本次消息未送审")
	}
}

// revokeChatByCloud - 云端审核命中 block 时撤回消息
//
// 不复用 ChatMessages.Revoke：那个方法要求「本人操作 + 2 分钟内」，
// 机审是系统行为且可能延迟到达，直接按 msg_id 更新更符合语义。
func revokeChatByCloud(scene string, msgId int) {

	if msgId <= 0 {
		return
	}

	now := time.Now().Unix()

	if scene == SceneDM {

		var message ChatMessages
		if err := facade.DB.Drive().Where("id = ?", msgId).First(&message).Error; err != nil || message.Id <= 0 {
			return
		}

		if err := facade.DB.Drive().Model(&ChatMessages{}).Where("id = ?", msgId).Updates(map[string]any{
			"is_revoked":  1,
			"content":     "",
			"revoke_time": now,
		}).Error; err != nil {
			facade.Log.Error(map[string]any{"error": err.Error(), "msg_id": msgId}, "云端审核撤回私信失败")
			return
		}

		// 撤回的是最后一条时，会话摘要要退回到上一条还在的消息
		(&ChatMessages{}).refreshConversationSummary(message.ConversationId)

		// 双方正在窗口里的就地替换成「已撤回」，不用刷新
		if PushChatRevoke != nil {
			var fresh ChatMessages
			if err := facade.DB.Drive().Where("id = ?", msgId).First(&fresh).Error; err == nil && fresh.Id > 0 {
				payload := chatMessageMap(&fresh)
				for _, targetUid := range []int{fresh.SendUid, fresh.ReceiveUid} {
					if targetUid <= 0 {
						continue
					}
					PushChatRevoke(targetUid, map[string]any{
						"type": "chat_revoke",
						"to":   fmt.Sprintf("user_%d", targetUid),
						"from": "system",
						"data": payload,
					})
				}
			}
		}

		return
	}

	if err := facade.DB.Drive().Model(&ChatRoomMessages{}).Where("id = ?", msgId).Updates(map[string]any{
		"is_revoked":  1,
		"content":     "",
		"revoke_uid":  0,
		"revoke_time": now,
	}).Error; err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "msg_id": msgId}, "云端审核撤回群聊消息失败")
	}
}

// cloudAuditImageExt - 需要送图像审核的扩展名
var cloudAuditImageExt = map[string]bool{
	"jpg":  true,
	"jpeg": true,
	"png":  true,
	"gif":  true,
	"webp": true,
	"bmp":  true,
}

// SubmitCloudImageAudit - 附件图像审核（异步）
//
// 与文本审核不同，图片审核不做同步拦截：百度拉图 / 解码要 200~800ms，
// 同步会让上传明显变慢。上传成功先返回地址，命中 block 后再删文件、软删记录，
// 并回查/回写引用了这张图的内容审核状态（见 applyImageAuditToContents）。
func SubmitCloudImageAudit(attachId uint, imgURL string, savePath string, uid int, targetType string, targetId int) {

	if !facade.AuditEnabled() || attachId == 0 {
		return
	}

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(savePath), "."))
	if !cloudAuditImageExt[ext] {
		return
	}

	cloudAuditOnce.Do(startCloudAuditWorkers)

	task := cloudAuditTask{
		Scene:        SceneImage,
		BindType:     "image",
		BindId:       int(attachId),
		Uid:          uid,
		ImageURL:     imgURL,
		SavePath:     savePath,
		AttachmentId: int(attachId),
		TargetType:   targetType,
		TargetId:     targetId,
	}

	select {
	case cloudAuditQueue <- task:
	default:
		facade.Log.Error(map[string]any{"attachment_id": attachId}, "云端审核队列已满，本次图片未送审")
	}
}

// SubmitContentImageAudit - 发布 / 编辑内容时，把正文里引用的图片按内容绑定送审
//
// 为什么上传时已经审过还要再送一次：
//   - 编辑器是「先传图、后发文」，上传时附件还没有 target_type / target_id，
//     图片机审完成时内容可能还没落库，结果无处回写；
//   - 正文也可能引用外部图片 URL 或附件库里已存在的图片，根本不经过本次上传。
//
// 这里按内容 ID 绑定送审，命中 block / review 直接驳回 / 转人工该内容，
// 并同步清缓存，避免「百度判违规、前台还看得见」。
func SubmitContentImageAudit(scene string, uid int, bindType string, bindId int, texts ...string) {

	if !facade.AuditEnabled() || bindId <= 0 || !isContentBindType(bindType) || facade.DB == nil {
		return
	}

	urls := extractAuditImageURLs(texts...)
	if len(urls) == 0 {
		return
	}

	cloudAuditOnce.Do(startCloudAuditWorkers)

	for _, imgURL := range urls {
		// 反查附件：拿到 save_path 以便本地回退 / 删文件，同时跳过已被驳回的附件
		att, _ := facade.DB.Model(&Attachment{}).Where("full_url = ?", imgURL).Find()
		attId := cast.ToInt(att["id"])
		if attId > 0 && cast.ToInt(att["audit"]) == 2 {
			// 上传时的图审已经驳回并删了这张图，但发文可能晚于审核完成：
			// 不再重复调百度，直接按附件留下的驳回原因处置本次内容
			reason := cast.ToString(att["audit_result"])
			if reason == "" {
				reason = "AI审核驳回：图片违规"
			}
			applyImageAuditToContents(cloudAuditTask{
				Scene: scene, BindType: bindType, BindId: bindId, Uid: uid, ImageURL: imgURL,
			}, AuditStatusReject, reason, SensitiveDecision{
				Action:   ActionBlock,
				Level:    LevelHigh,
				Match:    AuditProviderBaiduMatch,
				Scene:    bindType,
				Version:  "baidu",
				AuditMsg: reason,
			})
			continue
		}

		task := cloudAuditTask{
			Scene:        scene,
			BindType:     bindType,
			BindId:       bindId,
			Uid:          uid,
			ImageURL:     imgURL,
			SavePath:     cast.ToString(att["save_path"]),
			AttachmentId: attId,
		}

		select {
		case cloudAuditQueue <- task:
		default:
			facade.Log.Error(map[string]any{
				"bind_type": bindType, "bind_id": bindId,
			}, "云端审核队列已满，本次正文图片未送审")
		}
	}
}

// auditImageURLPattern - 从正文 / 图片列表里抓出 http(s) 图片地址
//
// Markdown 图片、@[image](url)、@[live](video "cover")、HTML <img src>、JSON
// 图片数组都统一走 URL 正则，再用扩展名过滤，避免漏掉任一种编辑器写法。
var auditImageURLPattern = regexp.MustCompile(`https?://[^\s"'()<>\[\]\\]+`)

// auditContentImageLimit - 单条内容最多送审的图片数，防止长文刷爆配额
const auditContentImageLimit = 12

func extractAuditImageURLs(texts ...string) []string {

	seen := make(map[string]bool)
	result := make([]string, 0, 4)

	for _, text := range texts {
		for _, raw := range auditImageURLPattern.FindAllString(text, -1) {
			raw = strings.TrimRight(raw, ".,;:!?，。；：！？")
			if !isAuditImageURL(raw) || seen[raw] {
				continue
			}
			seen[raw] = true
			result = append(result, raw)
			if len(result) >= auditContentImageLimit {
				return result
			}
		}
	}

	return result
}

// isAuditImageURL - 只送审百度支持的图片扩展名（忽略 query / fragment）
func isAuditImageURL(raw string) bool {

	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(parsed.Path), "."))
	return cloudAuditImageExt[ext]
}

func isContentBindType(bindType string) bool {
	switch bindType {
	case "article", "moment", "comment", "pages":
		return true
	}
	return false
}

// runCloudImageAudit - 图像审核结果处理（附件 + 关联内容一起处置）
//
// 以前这里只改附件表，导致「百度判违规、文章/动态/评论照常展示」；
// 现在 block / review 都会把结论落到内容表并清缓存，同时写命中审计与站内信。
func runCloudImageAudit(task cloudAuditTask) {

	result, err := facade.BaiduImageAudit(task.ImageURL, task.SavePath)
	if err != nil {
		// 审核服务不可用：保持默认「通过」，不影响图片正常使用
		facade.Log.Error(map[string]any{
			"error":         err.Error(),
			"attachment_id": task.AttachmentId,
			"image_url":     task.ImageURL,
		}, "图像审核失败")
		return
	}

	switch result.Conclusion {

	case facade.BaiduAuditBlock:
		if task.AttachmentId > 0 {
			auditApplyImage(task.AttachmentId, 2, imageAuditText(result, "云端审核驳回"))
			// 先落审核状态再删文件：软删后记录仍在后台可查（按 audit=2 筛）
			deleteAttachmentFile(task.AttachmentId)
		}
		applyImageAuditToContents(task, AuditStatusReject,
			cloudAuditReason(result.Conclusion, result),
			imageAuditDecision(task, result, ActionBlock, LevelHigh))

	case facade.BaiduAuditReview:
		if task.AttachmentId > 0 {
			auditApplyImage(task.AttachmentId, 0, imageAuditText(result, "云端审核疑似违规"))
		}
		applyImageAuditToContents(task, AuditStatusPending,
			cloudAuditReason(result.Conclusion, result),
			imageAuditDecision(task, result, ActionReview, LevelMedium))

	case facade.BaiduAuditPass:
		if task.AttachmentId > 0 {
			auditApplyImage(task.AttachmentId, 1, "")
		}

	case facade.BaiduAuditFailed:
		// 审核失败：保持附件默认状态，不删文件、不置待审
		facade.Log.Error(map[string]any{
			"attachment_id": task.AttachmentId,
		}, "图像审核返回审核失败，本次不做处置")
	}
}

// imageAuditDecision - 图像审核命中转成敏感词命中审计的结构（维度/说明与文本机审口径一致）
func imageAuditDecision(task cloudAuditTask, result facade.BaiduAuditResult, action string, level string) SensitiveDecision {

	scene := SceneImage
	if isContentBindType(task.BindType) {
		scene = task.BindType
	}

	return SensitiveDecision{
		Action:       action,
		Word:         truncateRunes(strings.Join(result.Words, ","), 60),
		Level:        level,
		Match:        AuditProviderBaiduMatch,
		Scene:        scene,
		Version:      "baidu",
		AuditType:    result.AuditType,
		AuditSubType: result.AuditSubType,
		AuditMsg:     firstAuditMessage(result.Messages),
	}
}

type imageAuditContentTarget struct {
	BindType string
	BindId   int
}

// applyImageAuditToContents - 把图像审核结论落到所有引用了该图片的内容
func applyImageAuditToContents(task cloudAuditTask, status int, reason string, decision SensitiveDecision) {

	if facade.DB == nil {
		return
	}

	targets := imageAuditContentTargets(task)
	uid := task.Uid

	for _, target := range targets {
		// 已经驳回的内容不重复改写原因、不重复发站内信
		row, _ := facade.DB.Model(contentAuditTable(target.BindType)).Find(target.BindId)
		if len(row) > 0 && cast.ToInt(row["audit"]) == AuditStatusReject {
			continue
		}
		if uid <= 0 && len(row) > 0 {
			uid = cast.ToInt(row["uid"])
		}
		// auditApplyStatus 内部会调 FlushContentCache，访客端缓存立即失效
		auditApplyStatus(target.BindType, target.BindId, status, reason)
		notifyCloudAudit(target.BindType, target.BindId, status, reason)
	}

	recordSensitiveHit(decision.Scene, uid, "图片："+task.ImageURL, decision)

	// 上传审核先于发文完成时找不到内容：block 仍刷一次缓存，
	// 避免正文里残留已被删除的图片 URL 被旧缓存继续返回。
	if status == AuditStatusReject && len(targets) == 0 {
		FlushContentCache("article", "moment", "comment", "pages")
	}
}

func contentAuditTable(bindType string) any {
	switch bindType {
	case "article":
		return &Article{}
	case "moment":
		return &Moments{}
	case "comment":
		return &Comment{}
	case "pages":
		return &Pages{}
	}
	return nil
}

// imageAuditContentTargets - 定位图片所属内容：
// 1) 发布/编辑送审直接带内容 ID；2) 上传时带 target_type/target_id；
// 3) 编辑器先传图后发文时，按图片 URL / 路径 / 文件名回查正文引用。
func imageAuditContentTargets(task cloudAuditTask) []imageAuditContentTarget {

	result := make([]imageAuditContentTarget, 0, 2)
	seen := make(map[string]bool)
	add := func(bindType string, id int) {
		if !isContentBindType(bindType) || id <= 0 {
			return
		}
		key := bindType + ":" + cast.ToString(id)
		if seen[key] {
			return
		}
		seen[key] = true
		result = append(result, imageAuditContentTarget{BindType: bindType, BindId: id})
	}

	if isContentBindType(task.BindType) && task.BindId > 0 {
		add(task.BindType, task.BindId)
		return result
	}

	add(task.TargetType, task.TargetId)

	for _, ref := range contentImageRefs(task) {
		for _, target := range findContentsByImageRef(ref) {
			add(target.BindType, target.BindId)
		}
	}

	return result
}

func contentImageRefs(task cloudAuditTask) []string {

	refs := make([]string, 0, 3)
	seen := make(map[string]bool)
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		refs = append(refs, value)
	}

	if task.ImageURL != "" {
		add(task.ImageURL)
		// 去掉域名与 query：CDN 域名切换、带缩略图参数时仍能匹配
		if parsed, err := url.Parse(task.ImageURL); err == nil && parsed.Path != "" {
			add(parsed.Path)
		}
	}
	if task.SavePath != "" {
		add("/" + strings.TrimLeft(task.SavePath, "/"))
		// 文件名兜底只对足够长的随机名生效，避免 1.jpg 这类通用名误伤其他内容
		if base := path.Base(task.SavePath); len(base) >= 12 {
			add(base)
		}
	}

	return refs
}

// findContentsByImageRef - 按图片地址片段回查最近 30 天引用了它的已发布内容
func findContentsByImageRef(ref string) []imageAuditContentTarget {

	result := make([]imageAuditContentTarget, 0)
	if ref == "" || facade.DB == nil || facade.DB.Drive() == nil {
		return result
	}

	since := time.Now().AddDate(0, 0, -30).Unix()
	like := "%" + ref + "%"

	var articles []struct{ Id int }
	if err := facade.DB.Drive().Model(&Article{}).
		Select("id").
		Where("status = 1 AND audit <> ? AND create_time >= ? AND (content LIKE ? OR covers LIKE ?)",
			AuditStatusReject, since, like, like).
		Limit(50).Scan(&articles).Error; err == nil {
		for _, row := range articles {
			result = append(result, imageAuditContentTarget{BindType: "article", BindId: row.Id})
		}
	}

	var moments []struct{ Id int }
	if err := facade.DB.Drive().Model(&Moments{}).
		Select("id").
		Where("status = 1 AND audit <> ? AND create_time >= ? AND (content LIKE ? OR images LIKE ?)",
			AuditStatusReject, since, like, like).
		Limit(50).Scan(&moments).Error; err == nil {
		for _, row := range moments {
			result = append(result, imageAuditContentTarget{BindType: "moment", BindId: row.Id})
		}
	}

	var comments []struct{ Id int }
	if err := facade.DB.Drive().Model(&Comment{}).
		Select("id").
		Where("audit <> ? AND create_time >= ? AND (content LIKE ? OR images LIKE ?)",
			AuditStatusReject, since, like, like).
		Limit(50).Scan(&comments).Error; err == nil {
		for _, row := range comments {
			result = append(result, imageAuditContentTarget{BindType: "comment", BindId: row.Id})
		}
	}

	var pages []struct{ Id int }
	if err := facade.DB.Drive().Model(&Pages{}).
		Select("id").
		Where("audit <> ? AND create_time >= ? AND content LIKE ?",
			AuditStatusReject, since, like).
		Limit(50).Scan(&pages).Error; err == nil {
		for _, row := range pages {
			result = append(result, imageAuditContentTarget{BindType: "pages", BindId: row.Id})
		}
	}

	return result
}

// auditApplyImage - 回写附件的审核状态
func auditApplyImage(attachId int, status int, result string) {

	if attachId <= 0 {
		return
	}

	if err := facade.DB.Drive().Model(&Attachment{}).Where("id = ?", attachId).Updates(map[string]any{
		"audit":        status,
		"audit_result": truncateRunes(result, 240),
		"audit_time":   time.Now().Unix(),
	}).Error; err != nil {
		facade.Log.Error(map[string]any{
			"error":         err.Error(),
			"attachment_id": attachId,
		}, "回写图像审核结果失败")
		return
	}

	flushAttachmentCache()
}

// flushAttachmentCache - 附件审核状态更新后清掉附件列表缓存
//
// attachment/all 的 GET 缓存有 10 分钟 TTL，机审直接改库若不通知缓存，
// 后台附件管理会继续显示没有审核状态 / 原因的旧行。
func flushAttachmentCache() {
	if facade.Cache != nil {
		facade.Cache.DelTags([]any{"[GET]", "attachment"})
	}
}

// deleteAttachmentFile - 删除被驳回的图片
//
// 两层处理缺一不可：
//   - 删存储里的文件：图片 URL 已经写进内容正文，不删就还能直接访问；
//   - 软删附件记录：附件库 / 列表不再展示，后台仍能按 audit=2 查到这次处置。
func deleteAttachmentFile(attachId int) {

	var row Attachment
	if err := facade.DB.Drive().Where("id = ?", attachId).First(&row).Error; err != nil || row.Id == 0 {
		return
	}

	if row.SavePath != "" {
		driver := strings.TrimSpace(row.StorageDriver)
		if driver == "" {
			driver = facade.DefaultStorageMode()
		}
		if err := facade.StorageFor(driver).Delete(row.SavePath); err != nil {
			facade.Log.Error(map[string]any{
				"error":         err.Error(),
				"attachment_id": attachId,
				"save_path":     row.SavePath,
				"driver":        driver,
			}, "删除违规图片文件失败")
		}
	}

	if err := facade.DB.Drive().Delete(&Attachment{}, attachId).Error; err != nil {
		facade.Log.Error(map[string]any{
			"error":         err.Error(),
			"attachment_id": attachId,
		}, "软删违规附件记录失败")
	}

	flushAttachmentCache()
}
