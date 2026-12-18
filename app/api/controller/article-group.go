package controller

import (
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"inis/app/facade"
	"inis/app/model"
	"inis/app/validator"
	"math"
	"regexp"
	"strings"
	"time"
)

type ArticleGroup struct {
	base
}

const (
	articleGroupAllowFields = "pid,name,key,description,avatar,sort,status,seo_title,seo_keywords,icon,color,scope,json,text"
	articleGroupAllowQuery  = "id"
)

var articleGroupAllowFieldsSlice = []any{
	"pid", "name", "key", "description", "avatar",
	"sort", "status", "seo_title", "seo_keywords", "icon", "color",
	"scope", "json", "text",
}
var articleGroupAllowQuerySlice = []any{"id"}

// scopeIds 返回当前用户可见的分类 id 集合；后台管理请求与 root 放行全部。
// 分类只有两档可见范围：1 全部可见 / 2 登录可见（默认）。
func (this *ArticleGroup) scopeIds(ctx *gin.Context) ([]int, bool) {
	adminRequest := this.meta.root(ctx) ||
		(ctx.GetHeader(scopeAdminHeader) == scopeAdminFlag && backendUser(meta{}.user(ctx).Id))
	if adminRequest {
		return nil, true
	}

	uid := meta{}.user(ctx).Id
	var groups []model.ArticleGroup
	facade.DB.Drive().Model(&model.ArticleGroup{}).Unscoped().
		Select("id, scope").Scan(&groups)

	ids := make([]int, 0, len(groups))
	for _, g := range groups {
		scope := model.NormalizeArticleGroupScope(g.Scope)
		if scope == model.ArticleGroupScopePublic || (uid > 0 && scope == model.ArticleGroupScopeLogin) {
			ids = append(ids, g.Id)
		}
	}
	// 排查用：可见范围过滤结果（匿名 uid=0 时登录可见分类应被剔除）
	facade.Log.Debug(map[string]any{"uid": uid, "total": len(groups), "visible": len(ids), "path": ctx.Request.URL.Path}, "article-group scopeIds")
	return ids, false
}

func (this *ArticleGroup) buildQuery(query *facade.ModelStruct, params map[string]any) *facade.ModelStruct {
	return query.
		IWhere(params["where"]).
		IOr(params["or"]).
		ILike(params["like"]).
		INot(params["not"]).
		INull(params["null"]).
		INotNull(params["notNull"])
}

func (this *ArticleGroup) withTrashOptions(query *facade.ModelStruct, params map[string]any) *facade.ModelStruct {
	if cast.ToBool(params["onlyTrashed"]) {
		query = query.OnlyTrashed()
	}
	if cast.ToBool(params["withTrashed"]) {
		query = query.WithTrashed()
	}
	return query
}

func (this *ArticleGroup) getFromCache(ctx *gin.Context, cacheName string) (any, bool) {
	if !this.cache.enable(ctx) || !facade.Cache.Has(cacheName) {
		return nil, false
	}
	return facade.Cache.Get(cacheName), true
}

func (this *ArticleGroup) setCache(ctx *gin.Context, cacheName string, data any) {
	if this.cache.enable(ctx) {
		go facade.Cache.Set(cacheName, data)
	}
}

func (this *ArticleGroup) processFieldValue(val any) any {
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

func (this *ArticleGroup) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"one":    this.one,
		"all":    this.all,
		"sum":    this.sum,
		"min":    this.min,
		"max":    this.max,
		"rand":   this.rand,
		"tree":   this.tree,
		"count":  this.count,
		"column": this.column,
		"stats":  this.stats,
		"gate":   this.gate,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
}

func (this *ArticleGroup) IPOST(ctx *gin.Context) {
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

	go this.delCache()
}

func (this *ArticleGroup) IPUT(ctx *gin.Context) {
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

	go this.delCache()
}

func (this *ArticleGroup) IDEL(ctx *gin.Context) {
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

	go this.delCache()
}

func (this *ArticleGroup) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

func (this *ArticleGroup) delCache() {
	facade.Cache.DelTags([]any{"[GET]", "article-group"})
}

func (this *ArticleGroup) one(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	table := model.ArticleGroup{}

	for key, val := range params {
		if utils.In.Array(key, articleGroupAllowQuerySlice) {
			utils.Struct.Set(&table, key, val)
		}
	}

	cacheName := this.cache.name(ctx)
	ids, scopedAll := this.scopeIds(ctx)
	// 可见范围内含「按身份过滤」的结果不能进共享缓存，否则匿名会读到登录用户的列表
	cachedOK := scopedAll
	if cachedOK {
		cached, ok := this.getFromCache(ctx, cacheName)
		if ok {
			msg[1] = "（来自缓存）"
			data = cached
		}
	}
	if data == nil {
		query := this.withTrashOptions(facade.DB.Model(&table), params)
		query = this.buildQuery(query, params)
		if !scopedAll {
			if len(ids) == 0 {
				ids = []int{-1}
			}
			query = query.WhereIn("id", ids)
		}
		item, _ := query.Where(table).Find()
		data = facade.Comm.WithField(item, params["field"])
		if scopedAll {
			this.setCache(ctx, cacheName, data)
		}
	}

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	this.json(ctx, data, facade.Lang(ctx, strings.Join(msg, "")), code)
}

func (this *ArticleGroup) all(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx, map[string]any{
		"page":  1,
		"order": "create_time desc",
	})

	table := model.ArticleGroup{}
	page := cast.ToInt(params["page"])
	limit := this.meta.limit(ctx)
	var result []model.ArticleGroup

	query := this.withTrashOptions(facade.DB.Model(&result), params)
	query = this.buildQuery(query, params)
	ids, scopedAll := this.scopeIds(ctx)
	if !scopedAll {
		if len(ids) == 0 {
			ids = []int{-1}
		}
		query = query.WhereIn("id", ids)
	}
	count, _ := query.Where(table).Count()

	cacheName := this.cache.name(ctx)
	cachedOK := scopedAll
	if cachedOK {
		if cached, ok := this.getFromCache(ctx, cacheName); ok {
			msg[1] = "（来自缓存）"
			data = cached
		}
	}
	if data == nil {
		item, _ := query.Where(table).Limit(limit).Page(page).Order(params["order"]).Select()
		data = utils.ArrayMapWithField(item, params["field"])
		if scopedAll {
			this.setCache(ctx, cacheName, data)
		}
	}

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	this.json(ctx, gin.H{
		"data":  data,
		"count": count,
		"page":  math.Ceil(float64(count) / float64(limit)),
	}, facade.Lang(ctx, strings.Join(msg, "")), code)
}

func (this *ArticleGroup) rand(ctx *gin.Context) {
	params := this.params(ctx)
	limit := this.meta.limit(ctx)
	except := utils.Unity.Ids(params["except"])
	onlyTrashed := cast.ToBool(params["onlyTrashed"])
	withTrashed := cast.ToBool(params["withTrashed"])

	query := facade.DB.Model(&model.ArticleGroup{}).OnlyTrashed(onlyTrashed).WithTrashed(withTrashed)
	if !utils.Is.Empty(except) {
		query = query.Where("id", "NOT IN", except)
	}

	ids := utils.Rand.Slice(utils.Unity.Ids(query.Column("id")), limit)

	mold := facade.DB.Model(&[]model.ArticleGroup{}).Where("id", "IN", ids)
	mold.OnlyTrashed(onlyTrashed).WithTrashed(withTrashed)
	mold = this.buildQuery(mold, params)

	items, _ := mold.Select()
	data := utils.Array.MapWithField(utils.Rand.MapSlice(items), params["field"])

	if utils.Is.Empty(data) {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, data, facade.Lang(ctx, "好的！"), 200)
}

func (this *ArticleGroup) save(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.create(ctx)
	} else {
		this.update(ctx)
	}
}

// validPid 校验父级不会形成环：pid 不能是自身，也不能是自身的任意后代；pid 必须存在
// （create 时 id=0；update 时 id 为当前分类）。返回错误文案，空串表示通过。
func (this *ArticleGroup) validPid(id, pid int) string {
	if pid == 0 {
		return ""
	}
	if id > 0 && pid == id {
		return "父级分类不能是自身！"
	}

	// 取全部分类的 id/pid，沿 pid 向上回溯；若遇到 id 说明 pid 在自身子树内（成环）
	var rows []map[string]any
	facade.DB.Drive().Model(&model.ArticleGroup{}).Unscoped().
		Select("id, pid").Scan(&rows)

	parentOf := make(map[int]int, len(rows))
	exists := false
	for _, row := range rows {
		rid, rpid := cast.ToInt(row["id"]), cast.ToInt(row["pid"])
		parentOf[rid] = rpid
		if rid == pid {
			exists = true
		}
	}
	if !exists {
		return "父级分类不存在！"
	}
	if id == 0 {
		return ""
	}
	cur := pid
	for guard := 0; cur > 0 && guard < 1000; guard++ {
		if cur == id {
			return "父级分类不能是自身或其子分类！"
		}
		cur = parentOf[cur]
	}
	return ""
}

// validHierarchyKey - 层级 URL 要求父分类必须有 key：
//  1. 新建/移动子分类时，父分类必须已填 key（否则拼不出 /category/父key/子key）；
//  2. 某个分类若已有子分类，它自己的 key 不能为空。
//
// id 为本次操作的分类（新建传 0），pid/key 为本次提交的目标值。
func (this *ArticleGroup) validHierarchyKey(id, pid int, key string) string {
	// 1. 父分类必须有 key
	if pid > 0 {
		parent, _ := facade.DB.Model(&model.ArticleGroup{}).WithTrashed().Where("id", pid).Find()
		if utils.Is.Empty(parent) {
			return "父级分类不存在！"
		}
		if utils.Is.Empty(parent["key"]) {
			return "父级分类未设置标识 key，请先为父级填写 key！"
		}
	}
	// 2. 已有子分类的分类，key 不能为空
	if id > 0 && utils.Is.Empty(key) {
		child, _ := facade.DB.Model(&model.ArticleGroup{}).WithTrashed().Where("pid", id).Find()
		if !utils.Is.Empty(child) {
			return "该分类下有子分类，必须填写标识 key！"
		}
	}
	return ""
}

func (this *ArticleGroup) create(ctx *gin.Context) {
	params := this.params(ctx)
	err := validator.NewValid("article-group", params)

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	pid := cast.ToInt(params["pid"])
	if msg := this.validPid(0, pid); msg != "" {
		this.json(ctx, nil, facade.Lang(ctx, msg), 400)
		return
	}
	if msg := this.validHierarchyKey(0, pid, cast.ToString(params["key"])); msg != "" {
		this.json(ctx, nil, facade.Lang(ctx, msg), 400)
		return
	}

	table := model.ArticleGroup{CreateTime: time.Now().Unix(), UpdateTime: time.Now().Unix()}

	for key, val := range params {
		if utils.In.Array(key, articleGroupAllowFieldsSlice) {
			utils.Struct.Set(&table, key, this.processFieldValue(val))
		}
	}

	_, err = facade.DB.Model(&table).Create(&table)

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": table.Id}, facade.Lang(ctx, "创建成功！"), 200)
}

func (this *ArticleGroup) update(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	err := validator.NewValid("article-group", params)

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	id := cast.ToInt(params["id"])
	// 仅当本次真的要改 pid 时才做环校验
	if _, changing := params["pid"]; changing {
		if msg := this.validPid(id, cast.ToInt(params["pid"])); msg != "" {
			this.json(ctx, nil, facade.Lang(ctx, msg), 400)
			return
		}
	}

	// 层级 key 校验：用提交后的最终 pid/key（未提交的字段取库里的现值）
	current, _ := facade.DB.Model(&model.ArticleGroup{}).WithTrashed().Where("id", id).Find()
	finalPid := cast.ToInt(params["pid"])
	if _, changing := params["pid"]; !changing {
		finalPid = cast.ToInt(current["pid"])
	}
	finalKey := cast.ToString(params["key"])
	if _, changing := params["key"]; !changing {
		finalKey = cast.ToString(current["key"])
	}
	if msg := this.validHierarchyKey(id, finalPid, finalKey); msg != "" {
		this.json(ctx, nil, facade.Lang(ctx, msg), 400)
		return
	}

	table := model.ArticleGroup{}
	async := utils.Async[map[string]any]()

	for key, val := range params {
		if utils.In.Array(key, articleGroupAllowFieldsSlice) {
			async.Set(key, this.processFieldValue(val))
		}
	}

	_, err = facade.DB.Model(&table).WithTrashed().Where("id", params["id"]).Scan(&table).Update(async.Result())

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": table.Id}, facade.Lang(ctx, "更新成功！"), 200)
}

func (this *ArticleGroup) count(ctx *gin.Context) {
	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(&model.ArticleGroup{}), params)
	query = this.buildQuery(query, params)
	count, _ := query.Count()
	this.json(ctx, count, facade.Lang(ctx, "查询成功！"), 200)
}

// gate - 只返回分类的可见范围元数据（不返回内容），供详情页区分「不存在」与「仅登录可见」。
// 不经过 scopeIds 过滤，否则匿名时受限分类与不存在无法区分。
func (this *ArticleGroup) gate(ctx *gin.Context) {
	params := this.params(ctx)
	key := cast.ToString(params["key"])
	if key == "" {
		key = cast.ToString(params["id"])
	}
	if key == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "key"), 400)
		return
	}

	field := "key"
	if regexp.MustCompile(`^\d+$`).MatchString(key) {
		field = "id"
	}
	item, _ := facade.DB.Model(&model.ArticleGroup{}).WithTrashed().Where(field, key).Find()

	if utils.Is.Empty(item) {
		this.json(ctx, nil, facade.Lang(ctx, "未找到该分类！"), 204)
		return
	}

	this.json(ctx, gin.H{
		"id":    item["id"],
		"name":  item["name"],
		"scope": model.NormalizeArticleGroupScope(cast.ToInt(item["scope"])),
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// stats - 一次返回每个分类的文章数，替代管理端「每分类一次 count」的 N+1。
//
// 文章的 group 字段是 |id| 竖线包裹的多值串，无法直接 group by，
// 所以先按 audit/status 过滤出已发布文章，在内存里按 |id| 拆分累加，
// 再按 pid 向上冒泡得到「含子分类」的递归总数。
// 只统计前台可见范围允许的文章（登录可见分类按当前用户判定）。
func (this *ArticleGroup) stats(ctx *gin.Context) {
	// 取分类 id → pid（含可见范围，供过滤用）
	var groups []model.ArticleGroup
	facade.DB.Drive().Model(&model.ArticleGroup{}).Unscoped().
		Select("id, pid, status, scope").Scan(&groups)

	guard := newScopeGuard(ctx)
	admin := this.meta.root(ctx) || (guard.uid > 0 && backendUser(guard.uid) &&
		ctx.GetHeader(scopeAdminHeader) == scopeAdminFlag)

	// 允许访问的分类 id（登录可见分类在匿名时不计入统计）
	allowed := make(map[int]bool, len(groups))
	for _, g := range groups {
		allowed[g.Id] = admin || model.NormalizeArticleGroupScope(g.Scope) == model.ArticleGroupScopePublic ||
			(guard.uid > 0 && model.NormalizeArticleGroupScope(g.Scope) == model.ArticleGroupScopeLogin)
	}

	// 已发布文章（后台请求含草稿/待审，与 all 接口口径一致）
	query := facade.DB.Drive().Model(&model.Article{})
	if !admin {
		query = query.Where("audit = ?", 1).Where("status = ?", 1)
	}
	var articles []struct {
		Group string `gorm:"column:group"`
	}
	query.Select("`group`").Scan(&articles)

	direct := make(map[int]int)
	for _, a := range articles {
		for _, part := range strings.Split(a.Group, "|") {
			id := cast.ToInt(part)
			if id > 0 && allowed[id] {
				direct[id]++
			}
		}
	}

	// 冒泡：递归汇总子分类文章数到父级
	parentOf := make(map[int]int, len(groups))
	for _, g := range groups {
		parentOf[g.Id] = g.Pid
	}
	recursive := make(map[int]int, len(direct))
	for id, n := range direct {
		recursive[id] = n
	}
	for _, g := range groups {
		cur := g.Id
		for guardN := 0; cur > 0 && guardN < 100; guardN++ {
			parentOfCur := parentOf[cur]
			if parentOfCur <= 0 {
				break
			}
			recursive[parentOfCur] += direct[g.Id]
			cur = parentOfCur
		}
	}

	result := make(map[string]any, len(groups))
	for _, g := range groups {
		key := cast.ToString(g.Id)
		result[key] = gin.H{"direct": direct[g.Id], "total": recursive[g.Id]}
	}

	this.json(ctx, result, facade.Lang(ctx, "查询成功！"), 200)
}

func (this *ArticleGroup) aggregateQuery(ctx *gin.Context, aggFunc func(query *facade.ModelStruct, field string) any) (any, string) {
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(&model.ArticleGroup{}), params)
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

func (this *ArticleGroup) sum(ctx *gin.Context) {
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

func (this *ArticleGroup) min(ctx *gin.Context) {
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

func (this *ArticleGroup) max(ctx *gin.Context) {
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

func (this *ArticleGroup) column(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(&[]model.ArticleGroup{}), params)
	query = this.buildQuery(query, params).Order(params["order"])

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

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	this.json(ctx, data, facade.Lang(ctx, strings.Join(msg, "")), code)
}

// reparentChildren 删除分类前把直接子分类上移一级，避免出现「未知父级」孤儿节点。
// 父级 pid 取被删分类的 pid（删父级时子级继承爷爷，成为其兄弟）。
func (this *ArticleGroup) reparentChildren(ids []any) {
	for _, rawId := range ids {
		id := cast.ToInt(rawId)
		if id <= 0 {
			continue
		}
		item, _ := facade.DB.Model(&model.ArticleGroup{}).WithTrashed().Where("id", id).Find()
		if utils.Is.Empty(item) {
			continue
		}
		parentPid := cast.ToInt(item["pid"])
		facade.DB.Drive().Model(&model.ArticleGroup{}).Unscoped().
			Where("pid", id).Update("pid", parentPid)
	}
}

func (this *ArticleGroup) remove(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	// 子分类上移，避免删除父级后产生孤儿
	this.reparentChildren(ids)

	item := facade.DB.Model(&model.ArticleGroup{})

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

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *ArticleGroup) delete(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	item := facade.DB.Model(&model.ArticleGroup{}).WithTrashed()

	ids = utils.Unity.Ids(item.WhereIn("id", ids).Column("id"))

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	// 彻底删除同样要先处理子分类
	this.reparentChildren(ids)

	_, err := item.Force().Delete(ids)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *ArticleGroup) clear(ctx *gin.Context) {
	table := model.ArticleGroup{}
	item := facade.DB.Model(&table).OnlyTrashed()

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

func (this *ArticleGroup) restore(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	item := facade.DB.Model(&model.ArticleGroup{}).OnlyTrashed().WhereIn("id", ids)

	columnData, _ := item.Column("id")
	ids = utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := facade.DB.Model(&model.ArticleGroup{}).OnlyTrashed().Restore(ids)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "恢复失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "恢复成功！"), 200)
}

type treeStruct struct {
	Value    int          `json:"value"`
	Label    string       `json:"label"`
	Data     any          `json:"data"`
	Children []treeStruct `json:"children"`
}

func (this *ArticleGroup) children(pid any, ctx *gin.Context) []treeStruct {
	var result []treeStruct
	params := this.params(ctx)
	var table []model.ArticleGroup
	item := facade.DB.Model(&table).OnlyTrashed(cast.ToBool(params["onlyTrashed"])).WithTrashed(cast.ToBool(params["withTrashed"])).Order(params["order"])
	item = this.buildQuery(item, params)
	item.Where("pid", pid).Select()

	for _, val := range table {
		result = append(result, treeStruct{
			Data:     val,
			Value:    val.Id,
			Label:    val.Name,
			Children: this.children(val.Id, ctx),
		})
	}

	return result
}

// filterTreeByScope 递归剔除可见范围外的分类，同时把子分类上提到最近的可见祖先。
func (this *ArticleGroup) filterTreeByScope(nodes []treeStruct, visible map[int]bool) []treeStruct {
	out := make([]treeStruct, 0, len(nodes))
	for _, node := range nodes {
		id := cast.ToInt(node.Data.(model.ArticleGroup).Id)
		node.Children = this.filterTreeByScope(node.Children, visible)
		if visible[id] {
			out = append(out, node)
		} else {
			// 自身不可见但其可见子分类提升一层，避免整棵子树消失
			out = append(out, node.Children...)
		}
	}
	return out
}

func (this *ArticleGroup) tree(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{
		"pid": 0,
	})

	result := this.children(params["pid"], ctx)
	if ids, all := this.scopeIds(ctx); !all {
		visible := make(map[int]bool, len(ids))
		for _, id := range ids {
			visible[id] = true
		}
		result = this.filterTreeByScope(result, visible)
	}

	this.json(ctx, result, facade.Lang(ctx, "数据请求成功！"), 200)
}
