package controller

import (
	"math"
	"sort"
	"strings"

	"inis/app/facade"
	"inis/app/model"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

/**
 * AuditQueue - 人工审核留痕 + 待审工作台（后台，需要权限点）
 *
 * GET  audit-queue/all      审核留痕历史（按 target_type / status / uid / action 筛选）
 * GET  audit-queue/count    留痕条数
 * GET  audit-queue/pending  待审内容列表（四张内容表里 audit=0/3 的条目，合并展示）
 * POST audit-queue/review   处置：pass / reject / reviewing（写留痕 + 回写内容表 audit/reason）
 * DEL  audit-queue/cancel   软删留痕（误操作撤销，内容状态不受影响）
 *
 * 与 report/handle 的区别：report 处理的是「用户举报」（移内容 / 封号），
 * 这里处理的是「内容审核状态机」本身，处置动作直接落到内容表 audit 字段。
 */
type AuditQueue struct {
	base
}

const (
	auditQueueDefaultLimit = 20
	auditQueueMaxPage      = 100
	// 待审工作台每类内容最多取多少条（避免一次请求把四张表拉爆）
	auditQueuePendingCap = 100
)

// auditQueueTargets - 允许审核 / 待审的内容类型（与 model.AuditTargetRow 的映射一致）
var auditQueueTargets = []any{"article", "moment", "comment", "pages"}

func (this *AuditQueue) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"all":     this.all,
		"count":   this.count,
		"pending": this.pending,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *AuditQueue) IPOST(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"review": this.review,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

// IPUT - 审核留痕无 PUT 方法（更新走 IPOST review / IDEL cancel）
func (this *AuditQueue) IPUT(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：不支持 PUT"), 405)
}

func (this *AuditQueue) IDEL(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"cancel": this.cancel,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *AuditQueue) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

// auditQueuePage / auditQueueLimit - 与 report 控制器一致的深分页保护
func (this *AuditQueue) auditQueuePage(raw any) int {
	page := cast.ToInt(raw)
	if page <= 0 {
		return 1
	}
	if page > auditQueueMaxPage {
		return auditQueueMaxPage
	}
	return page
}

func (this *AuditQueue) auditQueueLimit(raw any) int {
	limit := cast.ToInt(raw)
	if limit <= 0 {
		return auditQueueDefaultLimit
	}
	if limit > maxLimit {
		return maxLimit
	}
	return limit
}

// all - 审核留痕历史
func (this *AuditQueue) all(ctx *gin.Context) {

	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return
	}

	params := this.params(ctx, map[string]any{"page": 1, "limit": auditQueueDefaultLimit})
	page := this.auditQueuePage(params["page"])
	limit := this.auditQueueLimit(params["limit"])

	query := facade.DB.Model(&[]model.AuditQueue{})
	if !utils.Is.Empty(params["target_type"]) {
		query = query.Where("target_type", cast.ToString(params["target_type"]))
	}
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("to_status", cast.ToInt(params["status"]))
	}
	if !utils.Is.Empty(params["uid"]) {
		query = query.Where("uid", cast.ToInt(params["uid"]))
	}
	if !utils.Is.Empty(params["action"]) {
		query = query.Where("action", cast.ToString(params["action"]))
	}

	count, _ := query.Count()
	data, _ := query.Limit(limit).Page(page).Order("create_time desc, id desc").Select()

	list := make([]map[string]any, 0, len(data))
	for _, item := range data {
		row := make(map[string]any, len(item)+3)
		for key, val := range item {
			row[key] = val
		}
		row["from_status_text"] = model.AuditStatusText(cast.ToInt(row["from_status"]))
		row["to_status_text"] = model.AuditStatusText(cast.ToInt(row["to_status"]))
		row["action_text"] = model.AuditActionText(cast.ToString(row["action"]))
		list = append(list, row)
	}

	this.json(ctx, gin.H{
		"data":  list,
		"count": count,
		"page":  math.Ceil(float64(count) / float64(limit)),
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// count - 留痕条数
func (this *AuditQueue) count(ctx *gin.Context) {

	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return
	}

	params := this.params(ctx)
	query := facade.DB.Model(&model.AuditQueue{})
	if !utils.Is.Empty(params["target_type"]) {
		query = query.Where("target_type", cast.ToString(params["target_type"]))
	}
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("to_status", cast.ToInt(params["status"]))
	}
	if !utils.Is.Empty(params["uid"]) {
		query = query.Where("uid", cast.ToInt(params["uid"]))
	}

	count, _ := query.Count()
	this.json(ctx, count, facade.Lang(ctx, "查询成功！"), 200)
}

// pending - 待审内容列表（audit=0 待审核 / audit=3 复审中）
//
// 四张内容表分开查再按 create_time 合并，前端按 target_type 区分入口。
// 这里只给「工作台入口」：标题/正文只取摘要，避免一次拉回整篇文章。
func (this *AuditQueue) pending(ctx *gin.Context) {

	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return
	}

	params := this.params(ctx, map[string]any{"page": 1, "limit": auditQueueDefaultLimit})
	page := this.auditQueuePage(params["page"])
	limit := this.auditQueueLimit(params["limit"])

	targetType := strings.ToLower(strings.TrimSpace(cast.ToString(params["target_type"])))
	if !utils.Is.Empty(targetType) && !utils.In.Array(targetType, auditQueueTargets) {
		this.json(ctx, nil, facade.Lang(ctx, "内容类型不合法！"), 400)
		return
	}

	statusFilter := -1
	if !utils.Is.Empty(params["status"]) {
		statusFilter = cast.ToInt(params["status"])
		if statusFilter != model.AuditStatusPending && statusFilter != model.AuditStatusReviewing {
			this.json(ctx, nil, facade.Lang(ctx, "待审状态只能是待审核或复审中！"), 400)
			return
		}
	}

	types := []any{targetType}
	if utils.Is.Empty(targetType) {
		types = auditQueueTargets
	}

	merged := make([]map[string]any, 0, len(types)*auditQueuePendingCap)
	for _, typ := range types {
		rows := this.pendingOf(cast.ToString(typ))
		merged = append(merged, rows...)
	}

	// 按创建时间倒序（审核工作台优先处理最新的）
	sort.SliceStable(merged, func(i, j int) bool {
		return cast.ToInt64(merged[i]["create_time"]) > cast.ToInt64(merged[j]["create_time"])
	})

	count := int64(len(merged))
	start := (page - 1) * limit
	end := start + limit
	if start > len(merged) {
		start = len(merged)
	}
	if end > len(merged) {
		end = len(merged)
	}

	this.json(ctx, gin.H{
		"data":  merged[start:end],
		"count": count,
		"page":  math.Ceil(float64(count) / float64(limit)),
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// pendingOf - 取单张内容表的待审条目
func (this *AuditQueue) pendingOf(targetType string) []map[string]any {

	auditIn := []any{model.AuditStatusPending, model.AuditStatusReviewing}

	var query *facade.ModelStruct
	switch targetType {
	case "article":
		query = facade.DB.Model(&[]model.Article{})
	case "moment":
		query = facade.DB.Model(&[]model.Moments{})
	case "comment":
		query = facade.DB.Model(&[]model.Comment{})
	case "pages":
		query = facade.DB.Model(&[]model.Pages{})
	default:
		return nil
	}

	data, _ := query.WhereIn("audit", auditIn).Limit(auditQueuePendingCap).Order("create_time desc").Select()

	list := make([]map[string]any, 0, len(data))
	for _, item := range data {
		row := make(map[string]any, len(item)+3)
		for key, val := range item {
			row[key] = val
		}
		row["target_type"] = targetType
		// 内容表主键是 id，前端处置时读 target_id；补上映射，避免 review 收到空 target_id
		row["target_id"] = row["id"]
		row["audit_text"] = model.AuditStatusText(cast.ToInt(row["audit"]))
		list = append(list, row)
	}
	return list
}

// review - 审核处置（写留痕 + 回写内容表）
func (this *AuditQueue) review(ctx *gin.Context) {

	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return
	}

	params := this.params(ctx)

	targetType := strings.ToLower(strings.TrimSpace(cast.ToString(params["target_type"])))
	if !utils.In.Array(targetType, auditQueueTargets) {
		this.json(ctx, nil, facade.Lang(ctx, "内容类型不合法！"), 400)
		return
	}

	targetId := cast.ToInt(params["target_id"])
	if targetId <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "target_id"), 400)
		return
	}

	action := strings.ToLower(strings.TrimSpace(cast.ToString(params["action"])))
	toStatus := model.AuditActionStatus(action)
	if toStatus < 0 {
		this.json(ctx, nil, facade.Lang(ctx, "审核动作只能是 pass / reject / reviewing！"), 400)
		return
	}

	reason := strings.TrimSpace(cast.ToString(params["reason"]))
	if len([]rune(reason)) > 200 {
		reason = string([]rune(reason)[:200])
	}

	uid, fromStatus, ok := model.AuditTargetRow(targetType, targetId)
	if !ok {
		this.json(ctx, nil, facade.Lang(ctx, "内容不存在！"), 404)
		return
	}

	operator := this.user(ctx)
	record := &model.AuditQueue{
		TargetType:  targetType,
		TargetId:    targetId,
		Uid:         uid,
		FromStatus:  fromStatus,
		ToStatus:    toStatus,
		OperatorUid: operator.Id,
		Reason:      reason,
		Action:      action,
	}
	if _, err := facade.DB.Model(&model.AuditQueue{}).Create(record); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	// 回写内容表：通过时清空原因，驳回 / 转复审时写原因（复用机审的同一套口径）
	model.AuditApplyStatus(targetType, targetId, toStatus, reason)
	// 通知作者审核结果（通过时补发 @ 提及），与前台编辑审核保持一致
	notifyAuditResolved(targetType, targetId, uid, fromStatus, toStatus, reason)

	this.json(ctx, gin.H{
		"id":          record.Id,
		"from_status": fromStatus,
		"to_status":   toStatus,
	}, facade.Lang(ctx, "审核完成！"), 200)
}

// cancel - 软删留痕（误操作撤销，只删记录，不改内容审核状态）
func (this *AuditQueue) cancel(ctx *gin.Context) {

	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return
	}

	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])
	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	query := facade.DB.Model(&model.AuditQueue{})
	columnData, _ := query.WhereIn("id", ids).Column("id")
	ids = utils.Unity.Ids(columnData)
	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	if _, err := query.Delete(ids); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}
