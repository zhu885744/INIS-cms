package controller

import (
	"crypto/md5"
	"fmt"
	"inis/app/common/validator"
	"inis/app/facade"
	"inis/app/model"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

type Article struct {
	base
}

const (
	articleAllowFields = "title,abstract,content,covers,tags,group,editor,remark,json,text,publish_time,status,scope,scope_integral,declaration"
	articleAllowQuery  = "id"
)

var articleAllowFieldsSlice = []any{"title", "abstract", "content", "covers", "tags", "group", "editor", "remark", "json", "text", "publish_time", "status", "scope", "scope_integral", "declaration"}
var articleAllowQuerySlice = []any{"id"}

func (this *Article) buildQuery(query *facade.ModelStruct, params map[string]any) *facade.ModelStruct {
	return query.
		IWhere(params["where"]).
		IOr(params["or"]).
		ILike(params["like"]).
		INot(params["not"]).
		INull(params["null"]).
		INotNull(params["notNull"])
}

func (this *Article) withTrashOptions(query *facade.ModelStruct, params map[string]any) *facade.ModelStruct {
	if cast.ToBool(params["onlyTrashed"]) {
		query = query.OnlyTrashed()
	}
	if cast.ToBool(params["withTrashed"]) {
		query = query.WithTrashed()
	}
	return query
}

func (this *Article) getFromCache(ctx *gin.Context, cacheName string) (any, bool) {
	if !this.cache.enable(ctx) || !facade.Cache.Has(cacheName) {
		return nil, false
	}
	return facade.Cache.Get(cacheName), true
}

func (this *Article) setCache(ctx *gin.Context, cacheName string, data any) {
	if this.cache.enable(ctx) {
		// 同步写入：异步写会与写操作后的缓存失效竞态，把旧数据回填进缓存
		facade.Cache.Set(cacheName, data)
	}
}

func (this *Article) processFieldValue(val any) any {
	switch utils.Get.Type(val) {
	case "map":
		return utils.Json.Encode(val)
	case "2d slice":
		return utils.Json.Encode(val)
	case "slice":
		return strings.Join(cast.ToStringSlice(val), ",")
	}
	return val
}

// processField - 按字段名处理提交值：declaration 必须落为整数（表单可能传字符串 "1"）
func (this *Article) processField(key string, val any) any {
	if key == "declaration" {
		return cast.ToInt(val)
	}
	return this.processFieldValue(val)
}

// detectDevice - 按 User-Agent 判定发布端（pc / mobile）
//
// 只在**发布时**写一次，编辑不改（展示的是「这条内容是在什么设备上发的」）。
// 判定只看移动端特征标记：手机浏览器、App 内 WebView、小程序都会带。
// 不用 micromessenger：PC 微信内置浏览器也带这个标记，会把桌面端误判成手机。
func detectDevice(ua string) string {
	ua = strings.ToLower(ua)
	for _, token := range []string{"mobile", "android", "iphone", "ipod", "ipad", "harmonyos"} {
		if strings.Contains(ua, token) {
			return "mobile"
		}
	}
	return "pc"
}

// assertRichTextSafe - 文章标题 / 摘要 / 正文的脚本注入拦截
//
// 文章正文是**原样入库、原样渲染**的（富文本编辑器，不走 bluemonday 全量清洗，
// 否则会破坏排版与图片）。因此这里只拦截「可执行脚本」载荷，命中即拒绝保存，
// 返回 false 表示已写出响应，调用方直接 return。
func (this *Article) assertRichTextSafe(ctx *gin.Context, fields ...any) bool {
	for _, item := range fields {
		if facade.Comm.DetectRichTextXSS(cast.ToString(item)) {
			this.json(ctx, nil, facade.Lang(ctx, "内容包含可执行脚本，已被拦截！"), 400)
			return false
		}
	}
	return true
}

func (this *Article) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"one":    this.one,
		"batch":  this.batch,
		"all":    this.all,
		"sum":    this.sum,
		"min":    this.min,
		"max":    this.max,
		"rand":   this.rand,
		"count":  this.count,
		"column": this.column,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
}

func (this *Article) IPOST(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"save":   this.save,
		"create": this.create,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}

	this.delCache()
}

func (this *Article) IPUT(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"update":  this.update,
		"restore": this.restore,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}

	this.delCache()
}

func (this *Article) IDEL(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"remove": this.remove,
		"delete": this.delete,
		"clear":  this.clear,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}

	this.delCache()
}

func (this *Article) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

func (this *Article) delCache() {
	// 版本号失效 + 旧键清理 + 关联的标签 / 分类 / 用户统计 / 搜索缓存联动失效
	model.FlushContentCache("article")
}

func (this *Article) one(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	table := model.Article{}

	for key, val := range params {
		if utils.In.Array(key, articleAllowQuerySlice) {
			utils.Struct.Set(&table, key, val)
		}
	}

	// 非管理员：判断是否为「作者本人查看」（本人可预览自己的待审核 / 未通过文章）
	uid := this.user(ctx).Id
	self := false
	if !this.meta.root(ctx) && uid > 0 {
		row, _ := facade.DB.Model(&model.Article{}).WithTrashed().Where("id", table.Id).Find()
		self = cast.ToInt(row["uid"]) == uid
	}

	// 作者本人 / 管理员看到的结果可能包含未审核内容，与公共缓存不一致，不读也不写缓存
	cacheable := !self && !this.meta.permit(ctx)
	cacheName := this.cache.name(ctx)
	if cacheable {
		if cached, ok := this.getFromCache(ctx, cacheName); ok {
			msg[1] = "（来自缓存）"
			data = cached
		}
	}

	if utils.Is.Empty(data) {
		query := this.withTrashOptions(facade.DB.Model(&table), params)
		query = this.buildQuery(query, params)

		// 非管理员只能看到「已发布且已审核通过」的文章；作者本人可查看自己的全部状态
		// （草稿 status=0 在写库时 audit 被记为 1，必须额外按 status 过滤，否则会外泄）
		if !this.meta.root(ctx) && !self {
			query = query.Where("audit", 1).Where("status", 1)
		}

		item, _ := query.Where(table).Find()
		data = facade.Comm.WithField(item, params["field"])
		if cacheable {
			this.setCache(ctx, cacheName, data)
		}
	}

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	// 可见范围：公开 / 登录可见 / 付费可见。无权查看时清空正文，并回传 scope_state 供前端引导
	data = applyScopeData(ctx, data, "article")

	// 更新用户经验 / 浏览量：参数在请求期内取好再交给 goroutine
	//（gin 的 Context 会被池化复用，不能带进异步路径）
	ip := ctx.ClientIP()
	userAgent := ctx.Request.UserAgent()
	go this.updateExp(uid, cast.ToStringMap(data))
	go this.updateViews(ip, userAgent, cast.ToStringMap(data))

	// 上一篇 / 下一篇：给详情补上相邻文章，供文末的切换按钮使用
	data = this.withPrevNext(data)

	this.json(ctx, data, facade.Lang(ctx, strings.Join(msg, "")), code)
}

// withPrevNext - 给文章详情补上一篇 / 下一篇
//
// 顺序按 id（= 创建先后，唯一且稳定）：上一篇是更早的一篇、下一篇是更晚的一篇，
// 与大多数中文博客的阅读顺序一致。
//
// 只认「已发布 + 已审核通过」，与列表口径保持一致，避免点过去是一片空白。
//
// 注意：必须返回副本。data 可能直接来自缓存（getFromCache），
// 就地写 prev / next 会连带写进缓存，后面改文章时导航就一直是旧的了。
func (this *Article) withPrevNext(data any) any {
	row, ok := data.(map[string]any)
	if !ok || len(row) == 0 {
		return data
	}

	id := cast.ToInt(row["id"])
	if id <= 0 {
		return data
	}

	query := func(direction string) map[string]any {
		var item model.Article

		q := facade.DB.Model(&model.Article{}).
			Where("audit", 1).
			Where("status", 1)

		if direction == "prev" {
			q = q.Where("id", "<", id).Order("id desc")
		} else {
			q = q.Where("id", ">", id).Order("id asc")
		}

		q.Scan(&item)
		if item.Id == 0 {
			return nil
		}

		return map[string]any{
			"id":    item.Id,
			"title": item.Title,
		}
	}

	copied := make(map[string]any, len(row)+2)
	for key, val := range row {
		copied[key] = val
	}
	copied["prev"] = query("prev")
	copied["next"] = query("next")

	return copied
}

func (this *Article) all(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx, map[string]any{
		"page":  1,
		"order": "create_time desc",
	})

	table := model.Article{}
	page := cast.ToInt(params["page"])
	limit := this.meta.limit(ctx)
	var result []model.Article

	query := this.withTrashOptions(facade.DB.Model(&result), params)
	query = this.buildQuery(query, params)

	// 可选游标分页：传了 after_id 才追加 id > after_id，用主键索引替代深 OFFSET。
	// 不传时查询条件与改造前完全一致（order 也保持原样）。
	if afterId := facade.ParseAfterId(params); afterId > 0 {
		query = query.IWhere(map[string]any{"id": map[string]any{"$gt": afterId}})
	}

	// 非管理员默认只返回「已发布且已审核通过」的文章；
	// 但查询条件已限定为本人文章时不过滤审核状态，
	// 这样作者能在「我的文章」里看到自己的草稿与待审核 / 未通过内容
	// （草稿 status=0 的 audit 为 1，只筛 audit 会把草稿一并带出，故同时加 status=1）
	if !this.meta.root(ctx) && !this.isSelfQuery(ctx, params) {
		query = query.Where("audit", 1).Where("status", 1)
	}

	count, _ := query.Where(table).Count()

	nextAfterId := int64(0)
	// 作者查自己的列表（含草稿 / 未通过）与管理员筛选不读写公共缓存，避免非公开结果写进公共 key
	cacheable := !this.isSelfQuery(ctx, params) && !this.meta.permit(ctx)
	cacheName := this.cache.name(ctx)
	if cacheable {
		if cached, ok := this.getFromCache(ctx, cacheName); ok {
			msg[1] = "（来自缓存）"
			data = cached
			nextAfterId = facade.LastItemID(data)
		}
	}
	if !cacheable || data == nil {
		item, _ := query.Where(table).Limit(limit).Page(page).Order(params["order"]).Select()
		data = utils.ArrayMapWithField(item, params["field"])
		nextAfterId = facade.LastItemID(item)
		if cacheable {
			this.setCache(ctx, cacheName, data)
		}
	}

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	// 可见范围：列表同样按条脱敏（付费内容只留标题 / 摘要，正文不回传）
	data = applyScopeData(ctx, data, "article")

	this.json(ctx, gin.H{
		"data":          data,
		"count":         count,
		"page":          math.Ceil(float64(count) / float64(limit)),
		"next_after_id": nextAfterId,
	}, facade.Lang(ctx, strings.Join(msg, "")), code)
}

// batch 批量获取文章（按 ids 顺序返回，避免列表逐条请求的 N+1）
//
// 与 users/batch 同口径：ids 上限 50、field 可裁剪、按入参顺序返回。
// 可见性沿用 all 的规则 —— 非管理员只拿已发布且已审核的内容，并逐条做可见范围脱敏。
func (this *Article) batch(ctx *gin.Context) {
	params := this.params(ctx)

	ids := utils.Unity.Ids(params["ids"])
	// 兼容 ?ids=1,2,3（Ids 只认数组形态 ids[]=1&ids[]=2）
	if len(ids) == 0 {
		for _, raw := range strings.Split(cast.ToString(params["ids"]), ",") {
			if id := cast.ToInt(strings.TrimSpace(raw)); id > 0 {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	// 上限保护：批量接口不能被当成「按 id 全表导出」
	const maxBatch = 50
	if len(ids) > maxBatch {
		ids = ids[:maxBatch]
	}

	var result []model.Article
	query := this.withTrashOptions(facade.DB.Model(&result), params)
	query = this.buildQuery(query, params)
	if !this.meta.root(ctx) && !this.isSelfQuery(ctx, params) {
		query = query.Where("audit", 1).Where("status", 1)
	}
	item, _ := query.WhereIn("id", ids).Select()

	// 按请求里的 ids 顺序返回，前端可以直接和入参对齐
	order := make(map[int]int, len(ids))
	for index, id := range ids {
		order[cast.ToInt(id)] = index
	}
	sort.SliceStable(item, func(i, j int) bool {
		return order[cast.ToInt(item[i]["id"])] < order[cast.ToInt(item[j]["id"])]
	})

	var data any = utils.ArrayMapWithField(item, params["field"])
	data = applyScopeData(ctx, data, "article")

	code := 204
	msg := "无数据！"
	if !utils.Is.Empty(data) {
		code = 200
		msg = "数据请求成功！"
	}
	this.json(ctx, data, facade.Lang(ctx, msg), code)
}

func (this *Article) rand(ctx *gin.Context) {
	params := this.params(ctx)
	limit := this.meta.limit(ctx)
	except := utils.Unity.Ids(params["except"])
	onlyTrashed := cast.ToBool(params["onlyTrashed"])
	withTrashed := cast.ToBool(params["withTrashed"])

	query := facade.DB.Model(&model.Article{}).OnlyTrashed(onlyTrashed).WithTrashed(withTrashed)
	if !utils.Is.Empty(except) {
		query = query.Where("id", "NOT IN", except)
	}

	if !this.meta.root(ctx) {
		// 随机推荐同样只取已发布且已审核通过的文章，避免把草稿随机推给访客
		query = query.Where("audit", 1).Where("status", 1)
	}

	ids := utils.Rand.Slice(utils.Unity.Ids(query.Column("id")), limit)

	mold := facade.DB.Model(&[]model.Article{}).Where("id", "IN", ids)
	mold.OnlyTrashed(onlyTrashed).WithTrashed(withTrashed)
	mold = this.buildQuery(mold, params)

	items, _ := mold.Select()
	var data any = utils.Array.MapWithField(utils.Rand.MapSlice(items), params["field"])

	if utils.Is.Empty(data) {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	// 可见范围：随机推荐同样脱敏，避免绕过详情页的限制
	data = applyScopeData(ctx, data, "article")

	this.json(ctx, data, facade.Lang(ctx, "好的！"), 200)
}

func (this *Article) save(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.create(ctx)
	} else {
		this.update(ctx)
	}
}

func (this *Article) create(ctx *gin.Context) {
	params := this.params(ctx)
	err := validator.NewValid("article", params)

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	uid := this.meta.user(ctx).Id
	if uid == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return
	}

	table := model.Article{Uid: uid, CreateTime: time.Now().Unix(), UpdateTime: time.Now().Unix(), Device: detectDevice(ctx.Request.UserAgent())}
	allowFields := append([]any{}, articleAllowFieldsSlice...)
	root := this.meta.root(ctx)
	if root {
		// reason（驳回原因）与 audit 一样只允许管理员写，普通作者不能自己填 / 清
		allowFields = append(allowFields, "top", "audit", "reason")
	}

	// 获取状态：0-草稿，1-发布
	status := cast.ToInt(params["status"])

	// 是否开启了审核：**直接读库**（判定口径见 audit.go）。
	// 不能用 this.config(ctx)（带进程缓存的配置），否则后台改了开关要等缓存过期 / 重启才生效
	auditSwitch := contentAuditSwitch("ARTICLE")

	// 如果是草稿，跳过审核检查，不设置发布时间
	// ⚠ 必须**直接给字段赋值**：utils.Struct.Set 只按 struct tag（小写 json:"audit"）精确匹配，
	// 传大写字段名会静默失效 → Audit 恒为 0（永远待审核）、PublishTime 恒为 0
	if status == 0 {
		table.Audit = auditForCreate(auditSwitch, true)
		table.Status = 0
		table.PublishTime = 0
	} else {
		// 关闭审核 → 直接通过；开启审核 → 待审核
		table.Audit = auditForCreate(auditSwitch, false)
		table.Status = 1

		// 处理 publish_time，若未传则默认使用当前时间
		if publishTime, ok := params["publish_time"]; ok && cast.ToInt64(publishTime) > 0 {
			table.PublishTime = cast.ToInt64(publishTime)
		} else {
			table.PublishTime = time.Now().Unix()
		}
	}

	for key, val := range params {
		if utils.In.Array(key, allowFields) {
			utils.Struct.Set(&table, key, this.processField(key, val))
		}
	}

	// @ 提及：只匹配作者**已关注**的人（未关注的人保持普通文本，不转链接也不通知）
	mentionTargets := []model.MentionTarget{}
	table.Content, mentionTargets = (&model.Mention{}).Normalize(table.Content, this.user(ctx).Id)

	// 话题（#话题#）：规范化为 #[话题名](/topic/12)，与作者手选的标签**取并集**写入 tags
	topicIds := []int{}
	table.Content, topicIds = (&model.Topic{}).Parse(table.Content)
	table.Tags = (&model.Topic{}).MergeTagsField(table.Tags, topicIds)

	// 脚本注入拦截（正文原样入库、原样渲染，见 assertRichTextSafe）
	if !this.assertRichTextSafe(ctx, table.Title, table.Abstract, table.Content) {
		return
	}

	// 敏感词：文章走 review 策略 —— 命中高风险词不直接拒绝，而是进待审核，
	// 避免「正文里出现一个词就整篇发不出去」；block / limit 规则仍然直接拒绝。
	// warn 的提示随成功消息返回。
	sensitive := (&model.Sensitive{}).Decide(model.SceneArticle, uid,
		table.Title+"\n"+table.Abstract+"\n"+table.Content)
	if sensitive.Action != model.ActionAllow {
		if sensitive.Blocked() {
			this.json(ctx, nil, facade.Lang(ctx, sensitive.UserMessage()), 400)
			return
		}
		if sensitive.Action == model.ActionReview && status == 1 && !root {
			table.Audit = 0
		}
	}

	_, err = facade.DB.Model(&table).Create(&table)

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	// 云端文本审核（百度）：异步兜底，命中 block 会把 audit 改成 2（前台立即不可见）。
	// 本地词库已在上面同步拦过一遍，机审失败 / 熔断都不影响本次发布。
	//
	// 只在「本地审核关闭」时兜底：开启审核时内容本来就会进人工队列（audit=0），
	// 再调一次机审纯属浪费配额和费用；草稿也不送审（不对外展示）
	if status == 1 && !auditSwitch {
		model.SubmitCloudAudit(model.SceneArticle, uid, "article", table.Id,
			table.Title+"\n"+table.Abstract+"\n"+table.Content)
	}
	// 正文 / 封面图片单独送云端图像审核：本地词库不覆盖图片，命中后直接驳回文章 + 清缓存
	if status == 1 {
		model.SubmitContentImageAudit(model.SceneArticle, uid, "article", table.Id,
			table.Title, table.Abstract, table.Content, table.Covers)
	}

	// 待审核：通知管理员去审核（邮件受「系统设置 → 邮件通知」的 article.pending 控制，站内信始终发）
	// audit：0 待审核 / 1 通过 / 2 未通过
	if table.Audit == 0 {
		title := "有新的文章待审核"
		go model.MailNotifyAdmin("article.pending", title, append(
			model.MailNotifyUserInfo(uid),
			"标题："+table.Title,
			"时间："+model.MailNotifyTime(),
		)...)
		go model.NotifyAdmins(uid, model.NotificationTypeArticle, title,
			"标题："+table.Title+" · 时间："+model.MailNotifyTime(), "article", table.Id)
	}

	// 发布文章时触发经验值与积分
	if status == 1 {
		go func() {
			(&model.EXP{}).Add(model.EXP{
				Uid:         uid,
				Type:        "article-create",
				BindType:    "article",
				BindId:      table.Id,
				Description: "发布文章奖励",
			})
			_ = (&model.Integral{}).Add(model.Integral{
				Uid:  uid,
				Type: "article-create",
			})
		}()

		// 勋章：发布文章后按条件判定（如「发布第一篇文章」），只发满足条件且还没持有的
		go model.BadgeAutoGrant(uid)

		// Webhook：文章发布事件（异步非阻塞，订阅方按 event 路由）
		model.WebhookDispatch("article.published", map[string]any{
			"id": table.Id, "uid": uid, "title": table.Title,
		})
	}

	// @ 提及通知：只在文章真正可展示（已发布 + 审核通过）时发，草稿与待审核不打扰被 @ 的人
	if status == 1 && cast.ToInt(table.Audit) == 1 {
		go (&model.Mention{}).NotifyNew(mentionTargets, this.user(ctx).Id, "文章", "article", table.Id, table.Content, "")
	}

	// 回传 audit / status：审核开关关闭时 audit=1（已通过），前端据此给正确提示
	msg := facade.Lang(ctx, "创建成功！")
	if status == 0 {
		msg = facade.Lang(ctx, "草稿保存成功！")
	}
	if notice := sensitive.NoticeMessage(); notice != "" {
		msg += "（" + notice + "）"
	}

	this.json(ctx, gin.H{"id": table.Id, "audit": table.Audit, "status": table.Status}, msg, 200)
}

func (this *Article) update(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	err := validator.NewValid("article", params)

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	table := model.Article{}
	async := utils.Async[map[string]any]()
	allowFields := append([]any{}, articleAllowFieldsSlice...)
	root := this.meta.root(ctx)
	if root {
		// reason（驳回原因）与 audit 一样只允许管理员写
		allowFields = append(allowFields, "top", "audit", "reason")
	}

	item := facade.DB.Model(&table).WithTrashed().Where("id", params["id"])

	findResult, _ := item.Find()
	if !root && cast.ToInt(findResult["uid"]) != this.user(ctx).Id {
		this.json(ctx, nil, facade.Lang(ctx, "无权限！"), 403)
		return
	}

	// 原文状态：用于判断是否「首次发布」，避免每次编辑都把审核状态重置为待审核
	prevStatus := cast.ToInt(findResult["status"])
	prevAudit := cast.ToInt(findResult["audit"])

	// 获取状态：0-草稿，1-发布；未传 status 时沿用原文状态，
	// 避免调用方漏传导致已发布的文章被降级成草稿
	status := cast.ToInt(params["status"])
	if _, ok := params["status"]; !ok {
		status = prevStatus
	}

	// 是否开启了审核：同样直接读库（理由见 create）
	auditSwitch := contentAuditSwitch("ARTICLE")
	// 审核状态：关闭审核 → 通过；开启审核 → 只有「首次发布」进入待审核，
	// 已审核过的文章再次编辑保存不会重置审核状态（管理员可在编辑页显式指定）
	audit, auditSet := auditForUpdate(auditSwitch, status == 0, prevStatus == 0, prevAudit)

	if status == 0 {
		// 草稿：跳过审核，不设置发布时间
		async.Set("audit", audit)
		async.Set("status", 0)
	} else {
		async.Set("status", 1)
		// auditSet 为 false 表示沿用原审核状态（已通过 / 未通过）
		if auditSet {
			async.Set("audit", audit)
		}

		if publishTime, ok := params["publish_time"]; ok && cast.ToInt64(publishTime) > 0 {
			async.Set("publish_time", cast.ToInt64(publishTime))
		}
	}

	for key, val := range params {
		if utils.In.Array(key, allowFields) {
			async.Set(key, this.processField(key, val))
		}
	}

	async.Set("last_update", time.Now().Unix())

	// 编辑次数：只有「已发布」的文章再次保存才算一次编辑（草稿期间的反复保存不算），
	// 前台据此显示「已编辑」。并发下可能少计，这里不需要精确值。
	if prevStatus == 1 {
		async.Set("edit_count", cast.ToInt(findResult["edit_count"])+1)
	}

	// 取一次更新内容：Update 与「审核状态变化」判定共用
	payload := async.Result()
	// 审核通过时清空驳回原因：作者不该继续看到已经过期的原因
	if cast.ToInt(payload["audit"]) == 1 {
		payload["reason"] = ""
	}
	// @ 提及：只匹配文章作者已关注的人（管理员代他人编辑时也以作者为准，而不是管理员）
	mentionOwnerUid := cast.ToInt(findResult["uid"])
	if mentionOwnerUid <= 0 {
		mentionOwnerUid = this.user(ctx).Id
	}
	mentionTargets := []model.MentionTarget{}
	if _, ok := payload["content"]; ok {
		payload["content"], mentionTargets = (&model.Mention{}).Normalize(cast.ToString(payload["content"]), mentionOwnerUid)

		// 话题：正文话题与标签取并集。
		// 客户端没传 tags（只改正文）时要以库里的原有标签为基准，否则会把作者手选的标签冲掉
		baseTags := cast.ToString(payload["tags"])
		if _, ok := payload["tags"]; !ok {
			baseTags = cast.ToString(findResult["tags"])
		}
		content, topicIds := (&model.Topic{}).Parse(cast.ToString(payload["content"]))
		payload["content"] = content
		payload["tags"] = (&model.Topic{}).MergeTagsField(baseTags, topicIds)
	}

	// 脚本注入拦截：正文 / 标题 / 摘要任一被修改都要校验
	// （payload 里没传的字段是 nil，cast 后为空串，不会误判）
	if !this.assertRichTextSafe(ctx, payload["title"], payload["abstract"], payload["content"]) {
		return
	}

	// 敏感词：只校验本次提交的字段（未改正文的编辑不会被历史内容挡住）。
	// review 动作只对「已发布」的提交生效：草稿不打扰审核队列；warn 提示随成功消息返回。
	sensitive := (&model.Sensitive{}).Decide(model.SceneArticle, cast.ToInt(findResult["uid"]),
		cast.ToString(payload["title"])+"\n"+
			cast.ToString(payload["abstract"])+"\n"+
			cast.ToString(payload["content"]),
	)
	if sensitive.Action != model.ActionAllow {
		if sensitive.Blocked() {
			this.json(ctx, nil, facade.Lang(ctx, sensitive.UserMessage()), 400)
			return
		}
		if sensitive.Action == model.ActionReview && status == 1 && !root {
			payload["audit"] = 0
			payload["reason"] = ""
		}
	}

	_, err = item.Scan(&table).Update(payload)

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	// 审核状态变化时通知（邮件 + 站内信，驳回时带上原因）
	// audit：0 待审核 / 1 通过 / 2 未通过；只在状态真正变化时发，普通编辑不打扰
	notifyAuditChange(auditNotifyInfo{
		Uid:       cast.ToInt(findResult["uid"]),
		Kind:      "article",
		Title:     cast.ToString(findResult["title"]),
		BindId:    cast.ToInt(findResult["id"]),
		PrevAudit: prevAudit,
		Audit:     payload["audit"],
		Reason:    cast.ToString(payload["reason"]),
	})

	// @ 提及通知：已发布文章再次编辑时，只通知「本次新增」的 @（filter 传旧正文）。
	// 判定用 prevAudit（编辑前的审核状态）而不是 payload["audit"]：
	// 「待审核 → 通过」这一刻的通知由审核回调补发（model.NotifyMentionsOnApprove），
	// 这里若也用新状态判断，审核通过的同一次提交会发两条。
	if len(mentionTargets) > 0 && status == 1 && prevAudit == AuditPassed {
		// findResult 是更新前查出的原文（含 content），用它做「新增提及」的比对基准
		filter := ""
		if prevStatus == 1 {
			filter = cast.ToString(findResult["content"])
		}
		go (&model.Mention{}).NotifyNew(
			mentionTargets, mentionOwnerUid, "文章", "article",
			cast.ToInt(params["id"]), cast.ToString(payload["content"]), filter,
		)
	}

	// 云端审核：编辑后重新送审。
	// 回查库里**完整内容**而不是只送 payload：编辑器通常只提交改动过的字段，
	// 只审片段会把未改动部分里的违规内容漏掉，也会因为缺字段被误判。
	// 只在正文 / 标题 / 摘要真的变了才送：改标签、改审核状态不必消耗配额。
	if _, ok := payload["content"]; ok || payload["title"] != nil || payload["abstract"] != nil || payload["covers"] != nil {
		if row, _ := facade.DB.Model(&model.Article{}).Find(cast.ToInt(params["id"])); !utils.Is.Empty(row) {
			// 本地审核关闭 + 已发布，才需要机审兜底
			if cast.ToInt(row["status"]) == 1 && !auditSwitch {
				model.SubmitCloudAudit(model.SceneArticle, cast.ToInt(row["uid"]), "article", cast.ToInt(row["id"]),
					cast.ToString(row["title"])+"\n"+cast.ToString(row["abstract"])+"\n"+cast.ToString(row["content"]))
			}
			// 图片不受本地审核开关影响，正文 / 封面变更后重新按内容绑定送审
			if cast.ToInt(row["status"]) == 1 {
				model.SubmitContentImageAudit(model.SceneArticle, cast.ToInt(row["uid"]), "article", cast.ToInt(row["id"]),
					cast.ToString(row["title"]), cast.ToString(row["abstract"]),
					cast.ToString(row["content"]), cast.ToString(row["covers"]))
			}
		}
	}

	msg := facade.Lang(ctx, "更新成功！")
	if status == 0 {
		msg = facade.Lang(ctx, "草稿保存成功！")
	}
	if notice := sensitive.NoticeMessage(); notice != "" {
		msg += "（" + notice + "）"
	}

	this.json(ctx, gin.H{"id": table.Id}, msg, 200)
}

// isSelfQuery - 查询条件是否限定为「当前登录用户自己的文章」（与 moments / links 同名同义）
// 作者在「我的文章」中需要看到自己的草稿与待审核 / 未通过内容，因此不再强制追加 audit=1。
// 注意：这里要求 where.uid 有且只有当前用户（比 moments 的「包含即可」更严格），
// 避免 uid 传数组时把他人未审核的文章一并带出来。
func (this *Article) isSelfQuery(ctx *gin.Context, params map[string]any) (ok bool) {

	uid := this.user(ctx).Id
	if uid == 0 {
		return false
	}

	// where 支持 JSON 字符串（前端）与 map 两种形式
	where := cast.ToStringMap(params["where"])
	if len(where) == 0 {
		return false
	}

	value, exist := where["uid"]
	if !exist {
		return false
	}

	switch item := value.(type) {
	case []any:
		ids := cast.ToIntSlice(item)
		return len(ids) == 1 && ids[0] == uid
	case []int:
		return len(item) == 1 && item[0] == uid
	default:
		return cast.ToInt(value) == uid
	}
}

func (this *Article) count(ctx *gin.Context) {
	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(&model.Article{}), params)
	query = this.buildQuery(query, params)
	count, _ := query.Count()
	this.json(ctx, count, facade.Lang(ctx, "查询成功！"), 200)
}

func (this *Article) aggregateQuery(ctx *gin.Context, aggFunc func(query *facade.ModelStruct, field string) any) (any, string) {
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(&model.Article{}), params)
	query = this.buildQuery(query, params).Order(params["order"])

	ids := utils.Unity.Keys(params["ids"])
	if !utils.Is.Empty(ids) {
		query = query.WhereIn("id", ids)
	}

	fields := utils.Unity.Keys(params["field"])

	if utils.Is.Empty(fields) {
		return nil, ""
	}

	cacheName := this.cache.name(ctx)
	if cached, ok := this.getFromCache(ctx, cacheName); ok {
		msg[1] = "（来自缓存）"
		data = cached
	} else {
		result := make(map[string]any)
		for _, val := range fields {
			result[cast.ToString(val)] = aggFunc(query, cast.ToString(val))
		}
		data = result
		this.setCache(ctx, cacheName, data)
	}

	if !utils.Is.Empty(data) {
		msg[0] = "数据请求成功！"
	}

	return data, facade.Lang(ctx, strings.Join(msg, ""))
}

func (this *Article) sum(ctx *gin.Context) {
	data, msg := this.aggregateQuery(ctx, func(query *facade.ModelStruct, field string) any {
		result, _ := query.Sum(field)
		return result
	})
	if data == nil && msg == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "field"), 400)
		return
	}
	this.json(ctx, data, msg, 200)
}

func (this *Article) min(ctx *gin.Context) {
	data, msg := this.aggregateQuery(ctx, func(query *facade.ModelStruct, field string) any {
		result, _ := query.Min(field)
		return result
	})
	if data == nil && msg == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "field"), 400)
		return
	}
	this.json(ctx, data, msg, 200)
}

func (this *Article) max(ctx *gin.Context) {
	data, msg := this.aggregateQuery(ctx, func(query *facade.ModelStruct, field string) any {
		result, _ := query.Max(field)
		return result
	})
	if data == nil && msg == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "field"), 400)
		return
	}
	this.json(ctx, data, msg, 200)
}

func (this *Article) column(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(&[]model.Article{}), params)
	query = this.buildQuery(query, params).Order(params["order"])

	if !this.meta.root(ctx) {
		// column 也可能被公开调用，同样需要排除草稿
		query = query.Where("audit", 1).Where("status", 1)
	}

	ids := utils.Unity.Keys(params["ids"])
	if !utils.Is.Empty(ids) {
		query = query.WhereIn("id", ids)
	}

	cacheName := this.cache.name(ctx)
	if cached, ok := this.getFromCache(ctx, cacheName); ok {
		msg[1] = "（来自缓存）"
		data = cached
	} else {
		items, _ := query.Select()
		data = utils.ArrayMapWithField(items, params["field"])
		this.setCache(ctx, cacheName, data)
	}

	// 可见范围：column 也可能取到 content，同样按条脱敏
	data = applyScopeData(ctx, data, "article")

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	this.json(ctx, data, facade.Lang(ctx, strings.Join(msg, "")), code)
}

func (this *Article) remove(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	item := facade.DB.Model(&model.Article{})
	if !this.meta.root(ctx) {
		item.Where("uid", this.user(ctx).Id)
	}

	columnData, _ := item.WhereIn("id", ids).Column("id")
	ids = utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := item.Delete(ids)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}
	notifyAdminDeletedContent("article", ids, this.user(ctx).Id, false)

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *Article) delete(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	item := facade.DB.Model(&model.Article{}).WithTrashed()
	if !this.meta.root(ctx) {
		item.Where("uid", this.user(ctx).Id)
	}

	ids = utils.Unity.Ids(item.WhereIn("id", ids).Column("id"))

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := item.Force().Delete(ids)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}
	notifyAdminDeletedContent("article", ids, this.user(ctx).Id, true)

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *Article) clear(ctx *gin.Context) {
	table := model.Article{}
	item := facade.DB.Model(&table).OnlyTrashed()

	if !this.meta.root(ctx) {
		item.Where("uid", this.user(ctx).Id)
	}

	columnData, _ := item.Column("id")
	ids := utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := item.Force().Delete()

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "清空失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "清空成功！"), 200)
}

func (this *Article) restore(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	item := facade.DB.Model(&model.Article{}).OnlyTrashed().WhereIn("id", ids)
	if !this.meta.root(ctx) {
		item.Where("uid", this.user(ctx).Id)
	}

	columnData, _ := item.Column("id")
	ids = utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := facade.DB.Model(&model.Article{}).OnlyTrashed().Restore(ids)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "恢复失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "恢复成功！"), 200)
}

// updateExp - 浏览加经验
//
// 参数是调用方在请求期内取好的 uid，不持有 *gin.Context：
// 本函数由 goroutine 执行，而 gin 的 Context 会被池化复用。
func (this *Article) updateExp(uid int, data map[string]any) {
	if uid == 0 || utils.Is.Empty(data) {
		return
	}
	_ = (&model.EXP{}).Add(model.EXP{
		Uid:      uid,
		Type:     "visit",
		BindId:   cast.ToInt(data["id"]),
		BindType: "article",
	})
}

// updateViews - 浏览计数（同 updateExp，参数为请求期快照）
func (this *Article) updateViews(ip, userAgent string, data map[string]any) {
	if utils.Is.Empty(data["id"]) {
		return
	}

	articleID := cast.ToString(data["id"])

	deviceKey := ip + userAgent
	md5Hash := md5.Sum([]byte(deviceKey))
	cacheKey := "article_views_cd:" + articleID + ":" + fmt.Sprintf("%x", md5Hash)

	if facade.Cache.Has(cacheKey) {
		return
	}

	facade.DB.Model(&model.Article{}).Where("id", data["id"]).Inc("views", 1)
	facade.Cache.Set(cacheKey, true, 86400)
}

// config - 文章模块配置（editor / audit / comment）
//
// 注意：**审核开关不再从这里读**（create / update 用的是 contentAuditSwitch，直读数据库）——
// 本方法的结果带进程级缓存，改完配置要等缓存被清或重启才生效。
func (this *Article) config(ctx *gin.Context) (result map[string]any) {
	cacheName := "[GET]config[ARTICLE]"

	if this.cache.enable(ctx) && facade.Cache.Has(cacheName) {
		return cast.ToStringMap(facade.Cache.Get(cacheName))
	}

	result, _ = facade.DB.Model(&model.Config{}).Where("key", "ARTICLE").Find()
	go facade.Cache.Set(cacheName, result)

	return result
}
