package controller

import (
	"math"
	"strings"
	"time"

	"inis/app/facade"
	"inis/app/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

/**
 * Webhook - 出站 Webhook 订阅管理（后台，需要权限点）
 *
 * GET  webhook/all        订阅列表
 * GET  webhook/count      订阅数量
 * GET  webhook/deliveries 投递日志（按 webhook_id / status 筛选）
 * POST webhook/create     新建订阅
 * POST webhook/test       立即投递一条示例 payload（url/secret/event）
 * PUT  webhook/update     更新订阅
 * DEL  webhook/remove     软删（回收站）
 * DEL  webhook/delete     彻底删除
 * PUT  webhook/restore    从回收站恢复
 * DEL  webhook/clear      清空回收站
 */
type Webhook struct {
	base
}

const (
	webhookDefaultLimit = 20
	webhookMaxPage      = 100
	webhookMaxEventsLen = 1024
)

var webhookAllowFieldsSlice = []any{"name", "url", "secret", "events", "status", "remark", "json", "text"}

func (this *Webhook) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"all":        this.all,
		"count":      this.count,
		"deliveries": this.deliveries,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *Webhook) IPOST(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"create": this.create,
		"test":   this.test,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *Webhook) IPUT(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"update":  this.update,
		"restore": this.restore,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *Webhook) IDEL(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"remove": this.remove,
		"delete": this.delete,
		"clear":  this.clear,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *Webhook) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

func (this *Webhook) webhookPage(raw any) int {
	page := cast.ToInt(raw)
	if page <= 0 {
		return 1
	}
	if page > webhookMaxPage {
		return webhookMaxPage
	}
	return page
}

func (this *Webhook) webhookLimit(raw any) int {
	limit := cast.ToInt(raw)
	if limit <= 0 {
		return webhookDefaultLimit
	}
	if limit > maxLimit {
		return maxLimit
	}
	return limit
}

// permitOr403 - 统一的权限判定，省得每个方法重复四行
func (this *Webhook) permitOr403(ctx *gin.Context) bool {
	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return false
	}
	return true
}

// cleanEvents - 清洗逗号分隔的事件串（去空、去重、限长）
func (this *Webhook) cleanEvents(raw string) string {
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool, len(parts))
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		event := strings.ToLower(strings.TrimSpace(part))
		if event == "" || seen[event] {
			continue
		}
		seen[event] = true
		clean = append(clean, event)
	}
	result := strings.Join(clean, ",")
	if len(result) > webhookMaxEventsLen {
		result = result[:webhookMaxEventsLen]
	}
	return result
}

// validUrl - 只接受 http / https，避免 SSRF 打到 file:// / gopher://
func (this *Webhook) validUrl(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	return strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://")
}

func (this *Webhook) generateSecret() string {
	return strings.ToLower(strings.ReplaceAll(uuid.New().String(), "-", ""))
}

// all - 订阅列表
func (this *Webhook) all(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx, map[string]any{"page": 1, "limit": webhookDefaultLimit})
	page := this.webhookPage(params["page"])
	limit := this.webhookLimit(params["limit"])

	query := facade.DB.Model(&[]model.Webhook{})
	if cast.ToBool(params["onlyTrashed"]) {
		query = query.OnlyTrashed()
	}
	if cast.ToBool(params["withTrashed"]) {
		query = query.WithTrashed()
	}
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", cast.ToInt(params["status"]))
	}

	count, _ := query.Count()
	data, _ := query.Limit(limit).Page(page).Order("id desc").Select()

	list := make([]map[string]any, 0, len(data))
	for _, item := range data {
		row := make(map[string]any, len(item)+1)
		for key, val := range item {
			row[key] = val
		}
		row["status_text"] = model.WebhookStatusText(cast.ToInt(row["status"]))
		list = append(list, row)
	}

	this.json(ctx, gin.H{
		"data":  list,
		"count": count,
		"page":  math.Ceil(float64(count) / float64(limit)),
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// count - 订阅数量
func (this *Webhook) count(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx)
	query := facade.DB.Model(&model.Webhook{})
	if cast.ToBool(params["onlyTrashed"]) {
		query = query.OnlyTrashed()
	}
	if cast.ToBool(params["withTrashed"]) {
		query = query.WithTrashed()
	}
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", cast.ToInt(params["status"]))
	}

	count, _ := query.Count()
	this.json(ctx, count, facade.Lang(ctx, "查询成功！"), 200)
}

// deliveries - 投递日志
func (this *Webhook) deliveries(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx, map[string]any{"page": 1, "limit": webhookDefaultLimit})
	page := this.webhookPage(params["page"])
	limit := this.webhookLimit(params["limit"])

	query := facade.DB.Model(&[]model.WebhookDelivery{})
	if !utils.Is.Empty(params["webhook_id"]) {
		query = query.Where("webhook_id", cast.ToInt(params["webhook_id"]))
	}
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", cast.ToInt(params["status"]))
	}
	if !utils.Is.Empty(params["event"]) {
		query = query.Where("event", cast.ToString(params["event"]))
	}

	count, _ := query.Count()
	data, _ := query.Limit(limit).Page(page).Order("id desc").Select()

	list := make([]map[string]any, 0, len(data))
	for _, item := range data {
		row := make(map[string]any, len(item)+1)
		for key, val := range item {
			row[key] = val
		}
		row["status_text"] = model.WebhookDeliveryStatusText(cast.ToInt(row["status"]))
		list = append(list, row)
	}

	this.json(ctx, gin.H{
		"data":   list,
		"count":  count,
		"page":   math.Ceil(float64(count) / float64(limit)),
		"stats":  facade.WebhookQueueStats(),
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// create - 新建订阅
func (this *Webhook) create(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx)

	name := strings.TrimSpace(cast.ToString(params["name"]))
	url := strings.TrimSpace(cast.ToString(params["url"]))
	events := this.cleanEvents(cast.ToString(params["events"]))
	if name == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "name"), 400)
		return
	}
	if !this.validUrl(url) {
		this.json(ctx, nil, facade.Lang(ctx, "接收地址必须是 http / https！"), 400)
		return
	}
	if events == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "events"), 400)
		return
	}

	secret := strings.TrimSpace(cast.ToString(params["secret"]))
	if secret == "" {
		secret = this.generateSecret()
	}

	status := model.WebhookStatusOn
	if _, exist := params["status"]; exist {
		status = cast.ToInt(params["status"])
	}

	record := &model.Webhook{
		Name:   name,
		Url:    url,
		Secret: secret,
		Events: events,
		Status: status,
		Remark: strings.TrimSpace(cast.ToString(params["remark"])),
	}
	if _, err := facade.DB.Model(&model.Webhook{}).Create(record); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": record.Id}, facade.Lang(ctx, "创建成功！"), 200)
}

// test - 立即投递一条示例 payload（同步返回结果，便于订阅方联调）
func (this *Webhook) test(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx)

	url := strings.TrimSpace(cast.ToString(params["url"]))
	secret := strings.TrimSpace(cast.ToString(params["secret"]))
	event := strings.TrimSpace(cast.ToString(params["event"]))
	if !this.validUrl(url) {
		this.json(ctx, nil, facade.Lang(ctx, "接收地址必须是 http / https！"), 400)
		return
	}
	if secret == "" || event == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s / %s 不能为空！", "secret", "event"), 400)
		return
	}

	payload := []byte(utils.Json.Encode(map[string]any{
		"event":     event,
		"timestamp": 0,
		"data": map[string]any{
			"test":    true,
			"message": "这是一条来自 INIS 的 Webhook 测试消息",
		},
	}))

	status, response, err := facade.Post(url, payload, secret, 10*time.Second)
	if err != nil {
		this.json(ctx, gin.H{"status": status, "response": response}, err.Error(), 400)
		return
	}
	if status < 200 || status >= 300 {
		this.json(ctx, gin.H{"status": status, "response": response}, facade.Lang(ctx, "订阅方返回 HTTP %d", status), 400)
		return
	}

	this.json(ctx, gin.H{"status": status, "response": response}, facade.Lang(ctx, "投递成功！"), 200)
}

// update - 更新订阅（只改提交的字段）
func (this *Webhook) update(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx)
	id := cast.ToInt(params["id"])
	if id <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	item, _ := facade.DB.Model(&model.Webhook{}).WithTrashed().Find(id)
	if utils.Is.Empty(item) {
		this.json(ctx, nil, facade.Lang(ctx, "订阅不存在！"), 404)
		return
	}

	async := utils.Async[map[string]any]()
	for key, val := range params {
		if !utils.In.Array(key, webhookAllowFieldsSlice) {
			continue
		}
		switch key {
		case "url":
			if !this.validUrl(cast.ToString(val)) {
				this.json(ctx, nil, facade.Lang(ctx, "接收地址必须是 http / https！"), 400)
				return
			}
			async.Set(key, strings.TrimSpace(cast.ToString(val)))
		case "events":
			// 清洗后为空 = 本次不覆盖（避免误清空订阅）
			if cleaned := this.cleanEvents(cast.ToString(val)); cleaned != "" {
				async.Set(key, cleaned)
			}
		case "name", "secret", "remark":
			async.Set(key, strings.TrimSpace(cast.ToString(val)))
		case "status":
			async.Set(key, cast.ToInt(val))
		case "json", "text":
			async.Set(key, val)
		}
	}

	updates := async.Result()
	if len(updates) == 0 {
		this.json(ctx, gin.H{"id": id}, facade.Lang(ctx, "更新成功！"), 200)
		return
	}

	if _, err := facade.DB.Model(&model.Webhook{}).WithTrashed().Where("id", id).Update(updates); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": id}, facade.Lang(ctx, "更新成功！"), 200)
}

// remove - 软删（回收站）
func (this *Webhook) remove(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])
	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	query := facade.DB.Model(&model.Webhook{})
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

// delete - 彻底删除
func (this *Webhook) delete(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])
	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	query := facade.DB.Model(&model.Webhook{}).WithTrashed()
	columnData, _ := query.WhereIn("id", ids).Column("id")
	ids = utils.Unity.Ids(columnData)
	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	if _, err := query.Force().Delete(ids); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}
	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

// restore - 从回收站恢复
func (this *Webhook) restore(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])
	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	query := facade.DB.Model(&model.Webhook{}).OnlyTrashed().WhereIn("id", ids)
	columnData, _ := query.Column("id")
	ids = utils.Unity.Ids(columnData)
	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	if _, err := facade.DB.Model(&model.Webhook{}).OnlyTrashed().Restore(ids); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "恢复失败！"), 400)
		return
	}
	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "恢复成功！"), 200)
}

// clear - 清空回收站
func (this *Webhook) clear(ctx *gin.Context) {

	if !this.permitOr403(ctx) {
		return
	}

	query := facade.DB.Model(&model.Webhook{}).OnlyTrashed()
	ids := utils.Unity.Ids(query.Column("id"))
	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	if _, err := query.Force().Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "清空失败！"), 400)
		return
	}
	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "清空成功！"), 200)
}
