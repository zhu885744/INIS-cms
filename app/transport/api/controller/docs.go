package controller

import (
	"archive/zip"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/text/encoding/simplifiedchinese"

	"inis/app/common/validator"
	"inis/app/facade"
	"inis/app/model"
)

// ===== 来源：docs.go =====
type Docs struct {
	base
	// Kind 区分三种文档资源：doc（文档）/ group（目录）/ project（项目）
	Kind string
}

var docsAllowFields = []string{
	"gid", "version", "slug", "title", "content", "sort", "status",
	"visible", "role_ids", "seo_title", "seo_keywords", "seo_description", "json", "text",
}

// docsListFields - 列表默认返回的字段（刻意不含 content）
//
// 列表页只用来渲染标题、目录、状态与时间，正文由详情接口按需取，
// 否则 content 这个 longtext 会随每一次列表请求全量传输。
var docsListFields = []string{
	"id", "gid", "version", "slug", "title", "sort", "status",
	"visible", "role_ids", "views", "useful", "useless", "uid",
	"create_time", "update_time", "publish_time",
}

func (this *Docs) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	var allow map[string]any
	switch this.Kind {
	case "group":
		allow = map[string]any{
			"one":      this.groupOne,
			"all":      this.groupAll,
			"tree":     this.groupTree,
			"count":    this.groupCount,
			"versions": this.groupVersions,
		}
	case "project":
		allow = map[string]any{
			"one":   this.projectOne,
			"all":   this.projectAll,
			"list":  this.projectList,
			"count": this.projectCount,
		}
	default:
		allow = map[string]any{
			"one":            this.one,
			"all":            this.all,
			"tree":           this.tree,
			"count":          this.count,
			"search":         this.search,
			"history":        this.history,
			"feedback-stats": this.feedbackStats,
			// 最近更新的文档（跨项目）：给首页 / 侧栏做「最近更新」列表
			"recent": this.recent,
			// 导出 zip：项目 / 目录 → Markdown + 目录结构（后台备份、迁移用）
			"export": this.export,
		}
	}

	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *Docs) IPOST(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	var allow map[string]any
	switch this.Kind {
	case "group":
		allow = map[string]any{
			"save":         this.groupSave,
			"create":       this.groupCreate,
			"update":       this.groupUpdate,
			"remove":       this.groupRemove,
			"restore":      this.groupRestore,
			"delete":       this.groupDelete,
			"sort":         this.groupSort,
			"move":         this.groupMove,
			"copy-version": this.groupCopyVersion,
		}
	case "project":
		allow = map[string]any{
			"save":    this.projectSave,
			"create":  this.projectCreate,
			"update":  this.projectUpdate,
			"remove":  this.projectRemove,
			"restore": this.projectRestore,
			"delete":  this.projectDelete,
			"sort":    this.projectSort,
			"clear":   this.projectClear,
		}
	default:
		allow = map[string]any{
			"save":     this.save,
			"create":   this.create,
			"update":   this.update,
			"remove":   this.remove,
			"restore":  this.restore,
			"delete":   this.delete,
			"sort":     this.sort,
			"move":     this.move,
			"rollback": this.rollback,
			"feedback": this.feedback,
			"import":   this.importDocs,
			// 访问密码解锁：校验通过后写 7 天 cookie
			"unlock": this.unlock,
		}
	}

	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *Docs) IPUT(ctx *gin.Context) {
	this.IPOST(ctx)
}

func (this *Docs) IDEL(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	var allow map[string]any
	switch this.Kind {
	case "group":
		allow = map[string]any{
			"remove":  this.groupRemove,
			"delete":  this.groupDelete,
			"restore": this.groupRestore,
		}
	case "project":
		allow = map[string]any{
			"remove":  this.projectRemove,
			"delete":  this.projectDelete,
			"restore": this.projectRestore,
			// 清空回收站：同上，函数已存在但没进白名单
			"clear": this.projectClear,
		}
	default:
		allow = map[string]any{
			"remove":  this.remove,
			"delete":  this.delete,
			"restore": this.restore,
			// 清空回收站：函数早就写了，但没进白名单，前端调用一直是 405
			"clear": this.clear,
		}
	}

	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *Docs) INDEX(ctx *gin.Context) {
	route, name := "/api/docs/:method", "文档接口"
	switch this.Kind {
	case "group":
		route, name = "/api/docs-group/:method", "文档目录接口"
	case "project":
		route, name = "/api/docs-project/:method", "文档项目接口"
	}
	this.json(ctx, gin.H{"route": route}, facade.Lang(ctx, name), 200)
}

/* ------------------------------ 查询 ------------------------------ */

func (this *Docs) one(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest"})

	var item model.Docs
	query := facade.DB.Model(&model.Docs{})

	// 按 id 查时不要带 version：id 本身全局唯一，而 version 有默认值 'latest'，
	// 带上会让非 latest 项目的文档（后台编辑、前台直链）全部查不出来。
	// 按 slug 查才需要 version，因为 slug 只在项目内唯一。
	if utils.Is.Empty(params["id"]) {
		query = query.Where("version", params["version"])
	}

	if !utils.Is.Empty(params["id"]) {
		query = query.Where("id", params["id"])
	} else if !utils.Is.Empty(params["slug"]) {
		// 路径 /docs/:version/:groupSlug/:pageSlug：先按目录 slug 定位 gid，再按页面 slug 查询
		if !utils.Is.Empty(params["group"]) {
			groupSlug := cast.ToString(params["group"])

			// "-" 是「未分类 / 一级根」的占位目录（见 docs-group/tree 的虚拟根节点）
			if groupSlug == "-" || groupSlug == "root" {
				query = query.Where("gid", 0)
			} else {
				var group model.DocsGroup
				facade.DB.Model(&model.DocsGroup{}).
					Where("version", params["version"]).
					Where("slug", groupSlug).
					Scan(&group)

				if group.Id == 0 {
					this.json(ctx, nil, facade.Lang(ctx, "目录不存在！"), 404)
					return
				}
				query = query.Where("gid", group.Id)
			}
		}
		query = query.Where("slug", params["slug"])
	} else {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id 或 slug"), 400)
		return
	}

	query.Scan(&item)

	if item.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	// 后台预览：带 admin=1 可以看草稿 / 待审核 / 受限文档，但必须真的具备文档管理权限
	//
	// 以前这里只看 admin 这个参数本身，等于把未发布内容的读取权交给了任何会改 URL 的人
	// （匿名请求 /api/docs/one?id=x&admin=1 就能拿到草稿）。
	isAdminPreview := cast.ToBool(params["admin"])
	if isAdminPreview && !this.canPreview(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权预览该文档！"), 403)
		return
	}

	// 前台只返回已发布内容
	if !isAdminPreview && item.Status != 1 {
		this.json(ctx, nil, facade.Lang(ctx, "文档不存在或未发布！"), 404)
		return
	}

	// 可见性校验：受限文档未登录时返回 401，前端据此跳登录并回跳
	if !isAdminPreview && !this.canView(ctx, &item) {
		this.json(ctx, nil, facade.Lang(ctx, "请登录后查看！"), 401)
		return
	}

	// 访问密码：文档级 > 项目级；未验证时只回标记，正文一个字都不下发
	if !isAdminPreview {
		if pass := this.docsPassOf(&item); pass.Key != "" && !docsPassAllowed(ctx, pass.Key, pass.Hash) {
			this.json(ctx, gin.H{
				"need_password": true,
				"scope":         pass.Key,
				"label":         pass.Label,
			}, facade.Lang(ctx, "该内容需要访问密码！"), 403)
			return
		}
	}

	// 浏览量：与文章一致，同一 IP + UA 每天只计一次（后台预览不计）
	if !isAdminPreview {
		go this.updateViews(ctx.ClientIP(), ctx.Request.UserAgent(), item.Id)
	}

	this.json(ctx, this.buildDetail(item), facade.Lang(ctx, "数据请求成功！"), 200)
}

func (this *Docs) all(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest"})
	limit := this.meta.limit(ctx)

	// admin=1 会让列表跳过 status 过滤（含草稿 / 待审核），必须真的具备文档管理权限，
	// 否则匿名带上参数就能把未发布文档整页拉走
	if cast.ToBool(params["admin"]) && !this.canPreview(ctx) {
		params["admin"] = false
	}

	query := facade.DB.Model(&[]model.Docs{}).
		Where("version", params["version"]).
		Order(utils.Ternary[string](utils.Is.Empty(params["order"]), "sort asc, id asc", cast.ToString(params["order"]))).
		Limit(limit).
		Page(this.pageValue(params))

	// 回收站：只看已软删除的文档（删除后前台不可见，可在回收站恢复或彻底删除）
	if cast.ToBool(params["onlyTrashed"]) {
		query = query.OnlyTrashed()
	}

	// gid=0 表示「一级根 / 未分类」，需要精确过滤（不能用 IsEmpty 判断，0 会被当成未传）
	if value, ok := params["gid"]; ok && cast.ToString(value) != "" {
		query = query.Where("gid", cast.ToInt(value))
	}
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", params["status"])
	} else if !cast.ToBool(params["admin"]) {
		query = query.Where("status", 1)
	}

	items, _ := query.Select()

	// 列表默认不返回正文：content 是 longtext，百篇文档全量吐回会让列表和编辑器都变慢。
	// 需要正文的场景（后台编辑器）请显式传 field=id,title,content。
	field := params["field"]
	if utils.Is.Empty(field) {
		field = docsListFields
	}
	data := utils.ArrayMapWithField(items, field)

	if utils.Is.Empty(data) {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, data, facade.Lang(ctx, "数据请求成功！"), 200)
}

func (this *Docs) tree(ctx *gin.Context) {
	this.groupTree(ctx)
}

func (this *Docs) count(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest"})

	query := facade.DB.Model(&model.Docs{}).Where("version", params["version"])
	if value, ok := params["gid"]; ok && cast.ToString(value) != "" {
		query = query.Where("gid", cast.ToInt(value))
	}
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", params["status"])
	}

	count, _ := query.Count()
	this.json(ctx, count, facade.Lang(ctx, "数据请求成功！"), 200)
}

// search - 站内文档搜索（标题 + 正文），支持版本 / 目录范围过滤
//
// 标题和正文分两次查询再按 id 合并：ModelStruct 的 OR 组合行为依赖驱动，
// 分开查最稳，文档量级（百篇）也完全够用。
func (this *Docs) search(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest"})
	keyword := strings.TrimSpace(cast.ToString(params["keyword"]))
	limit := this.meta.limit(ctx)
	page := this.pageValue(params)

	if keyword == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "keyword"), 400)
		return
	}

	like := "%" + keyword + "%"

	baseQuery := func(target any) *facade.ModelStruct {
		query := facade.DB.Model(target).
			Where("version", params["version"]).
			Where("status", 1)
		if !utils.Is.Empty(params["gid"]) {
			query = query.Where("gid", params["gid"])
		}
		return query
	}

	var byTitle []model.Docs
	baseQuery(&byTitle).Where("title", "LIKE", like).Select()

	var byContent []model.Docs
	baseQuery(&byContent).Where("content", "LIKE", like).Select()

	seen := make(map[int]bool, len(byTitle)+len(byContent))
	merged := make([]model.Docs, 0, len(byTitle)+len(byContent))

	for _, list := range [][]model.Docs{byTitle, byContent} {
		for _, item := range list {
			if seen[item.Id] {
				continue
			}
			seen[item.Id] = true
			merged = append(merged, item)
		}
	}

	// 标题命中排前面：搜「安装」时，标题就叫《安装》的文档显然比正文里顺带提到一次的相关
	titleHits := make(map[int]bool, len(byTitle))
	for _, item := range byTitle {
		titleHits[item.Id] = true
	}

	sort.Slice(merged, func(i, j int) bool {
		if titleHits[merged[i].Id] != titleHits[merged[j].Id] {
			return titleHits[merged[i].Id]
		}
		if merged[i].Sort != merged[j].Sort {
			return merged[i].Sort < merged[j].Sort
		}
		return merged[i].Id < merged[j].Id
	})

	if len(merged) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "没有找到相关文档！"), 204)
		return
	}

	// 内存分页，避免再次查询
	start := (page - 1) * limit
	if start > len(merged) {
		start = len(merged)
	}
	end := start + limit
	if end > len(merged) {
		end = len(merged)
	}

	result := make([]gin.H, 0, end-start)
	for _, item := range merged[start:end] {
		result = append(result, gin.H{
			"id":          item.Id,
			"gid":         item.Gid,
			"version":     item.Version,
			"slug":        item.Slug,
			"title":       item.Title,
			"group_slug":  this.groupSlug(item.Gid),
			"update_time": item.UpdateTime,
			// 命中摘要：纯文本，前端自己按关键词切分高亮（不下发 HTML，避免注入）
			"snippet": docsSnippet(item.Content, keyword),
			// 标题命中：前端可以把标题也高亮，与正文命中区分开
			"title_hit": titleHits[item.Id],
			"path":      "/docs/" + item.Version + "/" + this.groupSlug(item.Gid) + "/" + item.Slug,
		})
	}

	this.json(ctx, gin.H{"data": result, "count": len(merged)}, facade.Lang(ctx, "数据请求成功！"), 200)
}

// history - 某篇文档的历史快照
func (this *Docs) history(ctx *gin.Context) {
	params := this.params(ctx)

	docsId := cast.ToInt(params["docs_id"])
	if docsId <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "docs_id"), 400)
		return
	}

	query := facade.DB.Model(&[]model.DocsHistory{}).
		Where("docs_id", docsId).
		Order("id desc").
		Limit(this.meta.limit(ctx)).
		Page(this.pageValue(params))

	items, _ := query.Select()
	data := utils.ArrayMapWithField(items, params["field"])

	if utils.Is.Empty(data) {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, data, facade.Lang(ctx, "数据请求成功！"), 200)
}

// feedbackStats - 后台查看某篇文档的反馈统计
func (this *Docs) feedbackStats(ctx *gin.Context) {
	params := this.params(ctx)
	docsId := cast.ToInt(params["docs_id"])

	var item model.Docs
	query := facade.DB.Model(&model.Docs{})
	if docsId > 0 {
		query = query.Where("id", docsId)
	}
	query.Scan(&item)

	if item.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "文档不存在！"), 404)
		return
	}

	this.json(ctx, gin.H{
		"docs_id": item.Id,
		"title":   item.Title,
		"useful":  item.Useful,
		"useless": item.Useless,
	}, facade.Lang(ctx, "数据请求成功！"), 200)
}

/* ------------------------------ 写入 ------------------------------ */

func (this *Docs) save(ctx *gin.Context) {
	params := this.params(ctx)

	// 前端可能漏传 id（编辑时按 create 提交），此时按 version + gid + slug
	// 找回同一条记录再走更新，避免「编辑自己的文档却提示标识已存在」。
	if cast.ToInt(params["id"]) <= 0 {
		version := cast.ToString(params["version"])
		gid := cast.ToInt(params["gid"])
		slug := cast.ToString(params["slug"])

		if slug != "" {
			var exist model.Docs
			facade.DB.Model(&model.Docs{}).
				Where("version", version).
				Where("gid", gid).
				Where("slug", slug).
				Scan(&exist)

			if exist.Id > 0 {
				params["id"] = exist.Id
			}
		}
	}

	if cast.ToInt(params["id"]) <= 0 {
		this.create(ctx)
		return
	}
	this.update(ctx)
}

func (this *Docs) create(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest", "status": 1, "visible": 1})

	if err := validator.NewValid("docs", params); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	// 目录必须存在
	gid := cast.ToInt(params["gid"])
	if gid > 0 {
		if exist, _ := facade.DB.Model(&model.DocsGroup{}).Where("id", gid).Exist(); !exist {
			this.json(ctx, nil, facade.Lang(ctx, "所属目录不存在！"), 400)
			return
		}
	}

	// 最后一道兜底：同版本 + 同目录 + 同 slug 已存在时转为更新。
	// 前端编辑时若漏传 id（或 id 被序列化成 0），save 会按 create 进来，
	// 这里再查一次，避免「编辑自己的文档却提示标识已存在」。
	if slug := strings.TrimSpace(cast.ToString(params["slug"])); slug != "" {
		var exist model.Docs
		facade.DB.Model(&model.Docs{}).
			Where("version", cast.ToString(params["version"])).
			Where("gid", cast.ToInt(params["gid"])).
			Where("slug", slug).
			Scan(&exist)

		if exist.Id > 0 {
			params["id"] = exist.Id
			ctx.Set("params", params)
			this.update(ctx)
			return
		}
	}

	table := model.Docs{CreateTime: time.Now().Unix(), UpdateTime: time.Now().Unix()}

	for key, val := range params {
		if utils.InArray(key, docsAllowFields) {
			utils.Struct.Set(&table, key, this.processDocsValue(val))
		}
	}

	if table.Sort == 0 {
		table.Sort = this.nextSort(table.Version, table.Gid)
	}

	if table.Status == 1 {
		table.PublishTime = time.Now().Unix()
	}

	if _, err := facade.DB.Model(&table).Create(&table); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.snapshot(&table, "创建文档")

	this.json(ctx, gin.H{"id": table.Id}, facade.Lang(ctx, "创建成功！"), 200)
}

func (this *Docs) update(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	if err := validator.NewValid("docs", params); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	id := cast.ToInt(params["id"])

	var old model.Docs
	facade.DB.Model(&model.Docs{}).Where("id", id).Scan(&old)
	if old.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "文档不存在！"), 404)
		return
	}

	data := make(map[string]any, len(docsAllowFields))
	for key, val := range params {
		if utils.InArray(key, docsAllowFields) {
			data[key] = this.processDocsValue(val)
		}
	}
	data["update_time"] = time.Now().Unix()

	// 首次发布时补发布时间
	if cast.ToInt(data["status"]) == 1 && old.PublishTime == 0 {
		data["publish_time"] = time.Now().Unix()
	}

	if _, err := facade.DB.Model(&model.Docs{}).Where("id", id).Update(data); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	// slug 变更时记录 301（旧路径 → 新路径）
	if slug, ok := data["slug"]; ok && cast.ToString(slug) != old.Slug {
		this.recordRedirect(&old, cast.ToString(slug), cast.ToInt(data["gid"]))
	}

	var latest model.Docs
	facade.DB.Model(&model.Docs{}).Where("id", id).Scan(&latest)
	this.snapshot(&latest, "更新文档")

	this.json(ctx, gin.H{"id": id}, facade.Lang(ctx, "更新成功！"), 200)
}

func (this *Docs) sort(ctx *gin.Context) {
	params := this.params(ctx)
	items := cast.ToSlice(params["items"])

	if len(items) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "items"), 400)
		return
	}

	updated := 0
	for _, raw := range items {
		item := cast.ToStringMap(raw)
		id := cast.ToInt(item["id"])
		if id <= 0 {
			continue
		}
		if _, err := facade.DB.Model(&model.Docs{}).Where("id", id).Update(map[string]any{
			"sort":        cast.ToInt(item["sort"]),
			"update_time": time.Now().Unix(),
		}); err == nil {
			updated++
		}
	}

	this.json(ctx, gin.H{"updated": updated}, facade.Lang(ctx, "排序更新成功！"), 200)
}

func (this *Docs) move(ctx *gin.Context) {
	params := this.params(ctx)

	id := cast.ToInt(params["id"])
	if id <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	gid := cast.ToInt(params["gid"])
	if gid > 0 {
		if exist, _ := facade.DB.Model(&model.DocsGroup{}).Where("id", gid).Exist(); !exist {
			this.json(ctx, nil, facade.Lang(ctx, "目标目录不存在！"), 400)
			return
		}
	}

	data := map[string]any{"gid": gid, "update_time": time.Now().Unix()}
	if !utils.Is.Empty(params["sort"]) {
		data["sort"] = cast.ToInt(params["sort"])
	} else {
		var old model.Docs
		facade.DB.Model(&model.Docs{}).Where("id", id).Scan(&old)
		data["sort"] = this.nextSort(old.Version, gid)
	}

	if _, err := facade.DB.Model(&model.Docs{}).Where("id", id).Update(data); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": id, "gid": gid}, facade.Lang(ctx, "移动成功！"), 200)
}

func (this *Docs) remove(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	if _, err := facade.DB.Model(&model.Docs{}).Where("id", "IN", ids).Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *Docs) delete(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	// 彻底删除时一并清掉历史与反馈，避免孤儿数据
	facade.DB.Model(&model.DocsHistory{}).Where("docs_id", "IN", ids).Force().Delete()
	facade.DB.Model(&model.DocsFeedback{}).Where("docs_id", "IN", ids).Force().Delete()

	if _, err := facade.DB.Model(&model.Docs{}).Force().Where("id", "IN", ids).Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "彻底删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "彻底删除成功！"), 200)
}

func (this *Docs) restore(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	if _, err := facade.DB.Model(&model.Docs{}).OnlyTrashed().Where("id", "IN", ids).Update(map[string]any{"delete_time": 0}); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "恢复失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "恢复成功！"), 200)
}

// clear - 清空回收站
//
// 传了 version 就只清该项目下的，不传清全部（后台项目页会带上当前项目，
// 避免在 A 项目里点「清空」把 B 项目的回收站也清了）。
func (this *Docs) clear(ctx *gin.Context) {
	params := this.params(ctx)

	query := facade.DB.Model(&model.Docs{}).OnlyTrashed()
	if !utils.Is.Empty(params["version"]) {
		query = query.Where("version", params["version"])
	}

	columnData, _ := query.Column("id")
	ids := utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	// 彻底删除时一并清掉历史与反馈，避免孤儿数据（与 delete 保持一致）
	facade.DB.Model(&model.DocsHistory{}).Where("docs_id", "IN", ids).Force().Delete()
	facade.DB.Model(&model.DocsFeedback{}).Where("docs_id", "IN", ids).Force().Delete()

	if _, err := facade.DB.Model(&model.Docs{}).OnlyTrashed().Where("id", "IN", ids).Force().Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "清空失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "回收站已清空！"), 200)
}

// rollback - 回滚到指定历史快照
func (this *Docs) rollback(ctx *gin.Context) {
	params := this.params(ctx)

	historyId := cast.ToInt(params["history_id"])
	if historyId <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "history_id"), 400)
		return
	}

	var history model.DocsHistory
	facade.DB.Model(&model.DocsHistory{}).Where("id", historyId).Scan(&history)
	if history.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "历史记录不存在！"), 404)
		return
	}

	_, err := facade.DB.Model(&model.Docs{}).Where("id", history.DocsId).Update(map[string]any{
		"title":       history.Title,
		"content":     history.Content,
		"update_time": time.Now().Unix(),
	})
	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	var latest model.Docs
	facade.DB.Model(&model.Docs{}).Where("id", history.DocsId).Scan(&latest)
	this.snapshot(&latest, "回滚到历史 #"+cast.ToString(historyId))

	this.json(ctx, gin.H{"id": history.DocsId}, facade.Lang(ctx, "回滚成功！"), 200)
}

// feedback - “这篇文档有帮助吗”
func (this *Docs) feedback(ctx *gin.Context) {
	params := this.params(ctx)

	docsId := cast.ToInt(params["docs_id"])
	useful := cast.ToInt(params["useful"])

	if docsId <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "docs_id"), 400)
		return
	}
	if useful != 0 && useful != 1 {
		this.json(ctx, nil, facade.Lang(ctx, "参数不合法！"), 400)
		return
	}

	if exist, _ := facade.DB.Model(&model.Docs{}).Where("id", docsId).Exist(); !exist {
		this.json(ctx, nil, facade.Lang(ctx, "文档不存在！"), 404)
		return
	}

	uid := this.uid(ctx)
	ip := ctx.ClientIP()

	// 同一用户（登录按 uid / 未登录按 IP）只保留一条反馈
	query := facade.DB.Model(&model.DocsFeedback{}).Where("docs_id", docsId)
	if uid > 0 {
		query = query.Where("uid", uid)
	} else {
		query = query.Where("uid", 0).Where("ip", ip)
	}

	var old model.DocsFeedback
	query.Scan(&old)

	if old.Id > 0 {
		if old.Useful == useful {
			this.json(ctx, gin.H{"useful": useful}, facade.Lang(ctx, "已记录！"), 200)
			return
		}
		facade.DB.Model(&model.DocsFeedback{}).Where("id", old.Id).Update(map[string]any{"useful": useful})
	} else {
		item := model.DocsFeedback{DocsId: docsId, Uid: uid, Useful: useful, Ip: ip}
		facade.DB.Model(&item).Create(&item)
	}

	this.refreshFeedbackCount(docsId)

	this.json(ctx, gin.H{"useful": useful}, facade.Lang(ctx, "感谢反馈！"), 200)
}

/* ------------------------------ 工具 ------------------------------ */

// updateViews - 浏览量 +1（同一 IP + UA 每天只计一次）
//
// 与文章（app/transport/api/controller/article.go 的 updateViews）保持同一套口径：
// 用 IP + UA 的 md5 做访客标识，缓存 24 小时，命中即跳过。
// updateViews - 文档浏览计数（参数为请求期快照，由 goroutine 执行）
func (this *Docs) updateViews(ip, userAgent string, id int) {
	if id <= 0 {
		return
	}

	deviceKey := ip + userAgent
	hash := md5.Sum([]byte(deviceKey))
	cacheKey := fmt.Sprintf("docs_views_cd:%d:%x", id, hash)

	if facade.Cache.Has(cacheKey) {
		return
	}

	if _, err := facade.DB.Model(&model.Docs{}).Where("id", id).Inc("views", 1); err != nil {
		return
	}

	facade.Cache.Set(cacheKey, true, 86400)
}

// pageValue - 取页码（缺省 1）
func (this *Docs) pageValue(params map[string]any) int {
	page := cast.ToInt(params["page"])
	if page <= 0 {
		return 1
	}
	return page
}

func (this *Docs) processDocsValue(val any) any {
	switch utils.Get.Type(val) {
	case "map", "2d slice":
		return utils.Json.Encode(val)
	case "slice":
		return strings.Join(cast.ToStringSlice(val), ",")
	}
	return val
}

// snapshot - 写历史快照
func (this *Docs) snapshot(item *model.Docs, summary string) {
	history := model.DocsHistory{
		DocsId:  item.Id,
		Uid:     item.Uid,
		Version: item.Version,
		Title:   item.Title,
		Content: item.Content,
		Summary: summary,
	}
	if _, err := facade.DB.Model(&history).Create(&history); err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "docs_id": item.Id}, "写入文档历史失败")
	}
}

// recordRedirect - 记录 slug 变更的 301
func (this *Docs) recordRedirect(old *model.Docs, newSlug string, newGid int) {
	if utils.Is.Empty(old.Slug) || utils.Is.Empty(newSlug) {
		return
	}

	oldGroup := this.groupSlug(old.Gid)
	newGroup := this.groupSlug(newGid)

	redirect := model.DocsRedirect{
		Version: old.Version,
		OldPath: "/docs/" + old.Version + "/" + oldGroup + "/" + old.Slug,
		NewPath: "/docs/" + old.Version + "/" + newGroup + "/" + newSlug,
	}
	facade.DB.Model(&redirect).Create(&redirect)
}

func (this *Docs) groupSlug(gid int) string {
	if gid <= 0 {
		return "-"
	}
	var group model.DocsGroup
	facade.DB.Model(&model.DocsGroup{}).Where("id", gid).Scan(&group)
	if utils.Is.Empty(group.Slug) {
		return cast.ToString(gid)
	}
	return group.Slug
}

func (this *Docs) nextSort(version string, gid int) int {
	var item model.Docs
	facade.DB.Model(&model.Docs{}).
		Where("version", version).
		Where("gid", gid).
		Order("sort desc").
		Scan(&item)

	if item.Id == 0 {
		return 1
	}
	return item.Sort + 1
}

// buildDetail - 详情响应：正文 + TOC + 面包屑 + 上一篇 / 下一篇
func (this *Docs) buildDetail(item model.Docs) gin.H {
	breadcrumb := this.breadcrumbOf(item)
	prev, next := this.prevNext(item)

	return gin.H{
		"id":              item.Id,
		"gid":             item.Gid,
		"version":         item.Version,
		"slug":            item.Slug,
		"title":           item.Title,
		"content":         item.Content,
		"sort":            item.Sort,
		"status":          item.Status,
		"visible":         item.Visible,
		"views":           item.Views,
		"useful":          item.Useful,
		"useless":         item.Useless,
		"seo_title":       item.SeoTitle,
		"seo_keywords":    item.SeoKeywords,
		"seo_description": item.SeoDescription,
		"create_time":     item.CreateTime,
		"update_time":     item.UpdateTime,
		"publish_time":    item.PublishTime,
		"breadcrumb":      breadcrumb,
		"toc":             tocOf(item.Content),
		"prev":            prev,
		"next":            next,
		"uid":             item.Uid,
		"comment":         this.docsComment(item),
		"path":            "/docs/" + item.Version + "/" + this.groupSlug(item.Gid) + "/" + item.Slug,
	}
}

// tocOf - 从 Markdown 正文提取目录（h2 ~ h4）
//
// 为什么放在后端：前端原来是从渲染后的 HTML 反推的，遇到标题重复、
// 纯中文标题或 h4 都会漏，而且锚点与正文 id 是两套逻辑，容易对不上。
// 这里一次生成 [{level,text,id}]，前端渲染后按顺序把 id 贴到对应标题上。
//
// 规则：
//   - 跳过 ``` / ~~~ 围栏代码块里的 #（那不是标题）
//   - 标题文本去掉行内标记（加粗 / 行内代码 / 链接 / HTML）
//   - id 由标题生成（保留中英文数字），重复时追加 -2、-3
func tocOf(content string) []gin.H {

	items := make([]gin.H, 0, 8)
	seen := make(map[string]int, 8)
	inFence := false

	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}

		level := 0
		for level < len(trimmed) && trimmed[level] == '#' {
			level++
		}
		if level < 2 || level > 4 {
			continue
		}
		// ATX 标题要求 # 后面有空格，否则可能是 #话题# 这类正文
		if level >= len(trimmed) || trimmed[level] != ' ' {
			continue
		}

		text := tocPlainText(strings.TrimSpace(trimmed[level:]))
		if text == "" {
			continue
		}

		id := tocSlug(text)
		if id == "" {
			id = "section"
		}
		if count, ok := seen[id]; ok {
			seen[id] = count + 1
			id = fmt.Sprintf("%s-%d", id, count+1)
		} else {
			seen[id] = 1
		}

		items = append(items, gin.H{"level": level, "text": text, "id": id})
	}

	return items
}

var (
	tocImagePattern = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	tocLinkPattern  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	tocTagPattern   = regexp.MustCompile(`<[^>]+>`)
	tocMarkPattern  = regexp.MustCompile("[*_~`]+")
)

// tocPlainText - 去掉标题里的行内 Markdown 标记
func tocPlainText(text string) string {

	text = tocImagePattern.ReplaceAllString(text, "")
	text = tocLinkPattern.ReplaceAllString(text, "$1")
	text = tocTagPattern.ReplaceAllString(text, "")
	text = tocMarkPattern.ReplaceAllString(text, "")
	text = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), "#"))

	return text
}

// tocSlug - 标题转锚点：保留中英文数字，空格与下划线转 -，其余丢弃
func tocSlug(text string) string {

	var builder strings.Builder
	lastDash := false

	for _, char := range strings.ToLower(text) {
		switch {
		case (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9'):
			builder.WriteRune(char)
			lastDash = false
		case char > 127 && (unicode.IsLetter(char) || unicode.IsNumber(char)):
			// 中文、日文等直接保留，锚点里带中文在浏览器里是可用的
			builder.WriteRune(char)
			lastDash = false
		case char == ' ' || char == '-' || char == '_':
			if !lastDash && builder.Len() > 0 {
				builder.WriteRune('-')
				lastDash = true
			}
		}
	}

	return strings.Trim(builder.String(), "-")
}

var (
	docsFencePattern = regexp.MustCompile("(?s)```.*?```")
	docsCodePattern  = regexp.MustCompile("`[^`]*`")
	docsImagePattern = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	docsLinkPattern  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	docsTagPattern   = regexp.MustCompile(`<[^>]+>`)
	docsHeadPattern  = regexp.MustCompile(`(?m)^#{1,6}\s*`)
	docsMarkPattern  = regexp.MustCompile("[*_~>|]+")
)

// docsSnippet - 搜索命中摘要（纯文本）
//
// 返回去掉 Markdown 标记后的纯文本，围绕第一个命中位置前后各取一段；
// 正文里没命中（标题命中）时退回开头一段。不下发 HTML，
// 高亮交给前端按关键词切分，避免正文内容里混入标签被执行。
func docsSnippet(content, keyword string) string {

	const (
		before = 40
		after  = 90
	)

	text := docsFencePattern.ReplaceAllString(content, " ")
	text = docsCodePattern.ReplaceAllString(text, " ")
	text = docsImagePattern.ReplaceAllString(text, " ")
	text = docsLinkPattern.ReplaceAllString(text, "$1")
	text = docsTagPattern.ReplaceAllString(text, " ")
	text = docsHeadPattern.ReplaceAllString(text, "")
	text = docsMarkPattern.ReplaceAllString(text, " ")
	text = strings.Join(strings.Fields(text), " ")

	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}

	index := 0
	if keyword != "" {
		// 字节位置 → 字符位置，避免中文被切半
		if at := strings.Index(strings.ToLower(text), strings.ToLower(keyword)); at >= 0 {
			index = len([]rune(text[:at]))
		}
	}

	start := index - before
	if start < 0 {
		start = 0
	}
	end := index + after
	if end > len(runes) {
		end = len(runes)
	}

	snippet := string(runes[start:end])
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(runes) {
		snippet += "…"
	}

	return snippet
}

// recent - 最近更新的文档（跨项目，只取已发布）
//
// 首页 / 侧栏的「最近更新」用它：不需要先知道项目名，
// 一次请求拿回标题 + 前台路径，点进去就能读。
func (this *Docs) recent(ctx *gin.Context) {

	limit := this.meta.limit(ctx)
	if limit <= 0 || limit > 20 {
		limit = 6
	}

	var docs []model.Docs
	facade.DB.Model(&docs).
		Where("status", 1).
		Order("update_time desc, id desc").
		Limit(limit).
		Select()

	result := make([]gin.H, 0, len(docs))
	for _, item := range docs {
		result = append(result, gin.H{
			"id":          item.Id,
			"version":     item.Version,
			"slug":        item.Slug,
			"title":       item.Title,
			"group_slug":  this.groupSlug(item.Gid),
			"update_time": item.UpdateTime,
			"path":        "/docs/" + item.Version + "/" + this.groupSlug(item.Gid) + "/" + item.Slug,
		})
	}

	if len(result) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, result, facade.Lang(ctx, "数据请求成功！"), 200)
}

// breadcrumbOf - 面包屑：从所属目录一路向上
//
// 原来是逐层查一次（最多 16 次查询），目录总数本来就只有几十个，
// 一次取全再在内存里回溯更快，也不会因为某层被删而断链。
func (this *Docs) breadcrumbOf(item model.Docs) []gin.H {

	breadcrumb := make([]gin.H, 0, 4)
	if item.Gid <= 0 {
		return breadcrumb
	}

	var groups []model.DocsGroup
	facade.DB.Model(&groups).Where("version", item.Version).Select()

	index := make(map[int]model.DocsGroup, len(groups))
	for _, group := range groups {
		index[group.Id] = group
	}

	current := item.Gid
	for depth := 0; depth < 16 && current > 0; depth++ {
		group, ok := index[current]
		if !ok {
			break
		}
		breadcrumb = append([]gin.H{{"id": group.Id, "name": group.Name, "slug": group.Slug}}, breadcrumb...)
		current = group.Pid
	}

	return breadcrumb
}

// docsComment - 文档页评论开关与数量
//
// 优先级：全局 COMMENT.allow < 模块总开关 DOCS.comment < 项目 comment_enabled。
// 口径与文章一致（见 model/article.go 的 comment）：allow 控制能否发表，
// show 控制整个评论区是否展示，count 只统计审核通过的评论。
func (this *Docs) docsComment(item model.Docs) gin.H {
	project := model.DocsProjectBySlug(item.Version)

	// 项目缺失（脏数据 / 历史 version）时按允许处理，避免老内容莫名没有评论区
	allow := 1
	if project.Id > 0 && project.CommentEnabled != 1 {
		allow = 2
	}
	show := 1

	module := cast.ToStringMap(docsCommentConfig("docs", "comment"))
	if cast.ToInt(module["allow"]) == 2 {
		allow = 2
	}
	if cast.ToInt(module["show"]) == 2 {
		show = 2
	}

	// 全局 COMMENT.allow 是总闸，关掉后全部禁止
	if cast.ToInt(docsCommentConfig("comment")["allow"]) == 2 {
		allow = 2
	}

	count, _ := facade.DB.Model(&model.Comment{}).
		Where("bind_type", "docs").
		Where("bind_id", item.Id).
		Where("audit", AuditPassed).
		Count()

	return gin.H{"allow": allow, "show": show, "count": count}
}

// docsCommentConfig - 读评论相关配置，行为对齐 (*Comment).config
//
// 用法：
//   - docsCommentConfig("comment")      取全局 COMMENT 那一层 json
//   - docsCommentConfig("docs","comment") 取 DOCS 模块 json 里的 comment
func docsCommentConfig(key ...any) map[string]any {
	configKey := "DOCS"
	if len(key) > 0 && cast.ToString(key[0]) == "comment" {
		configKey = "COMMENT"
	}

	cacheName := "config[" + configKey + "]"
	cacheState := cast.ToBool(facade.CacheToml.Get("open"))

	var config any
	if cacheState && facade.Cache.Has(cacheName) {
		config = facade.Cache.Get(cacheName)
	} else {
		config, _ = facade.DB.Model(&model.Config{}).Where("key", configKey).Find()
		if cacheState {
			go facade.Cache.Set(cacheName, config)
		}
	}

	json := cast.ToStringMap(cast.ToStringMap(config)["json"])

	if len(key) > 1 {
		return cast.ToStringMap(json[cast.ToString(key[1])])
	}

	if len(key) > 0 {
		return cast.ToStringMap(json[cast.ToString(key[0])])
	}

	return json
}

// prevNext - 按 sort 顺序取上一篇 / 下一篇（同版本、同目录、已发布）
//
// 限定同目录：跨目录的上一篇/下一篇对读者没有意义（从「快速开始」跳到「更新日志」
// 只会让人以为漏看了什么），同一目录内按 sort 顺序才是真正的「前后」。
func (this *Docs) prevNext(item model.Docs) (gin.H, gin.H) {
	query := func(compare string) map[string]any {
		var row model.Docs
		q := facade.DB.Model(&model.Docs{}).
			Where("version", item.Version).
			Where("gid", item.Gid).
			Where("status", 1)

		if compare == "prev" {
			q = q.Where("sort", "<", item.Sort).Order("sort desc, id desc")
		} else {
			q = q.Where("sort", ">", item.Sort).Order("sort asc, id asc")
		}

		q.Scan(&row)
		if row.Id == 0 {
			return nil
		}

		groupSlug := this.groupSlug(row.Gid)
		return map[string]any{
			"id":    row.Id,
			"title": row.Title,
			"slug":  row.Slug,
			"path":  "/docs/" + row.Version + "/" + groupSlug + "/" + row.Slug,
		}
	}

	prev := query("prev")
	next := query("next")

	return gin.H(prev), gin.H(next)
}

// canPreview - 是否允许后台预览（草稿 / 待审核 / 受限文档）
func (this *Docs) canPreview(ctx *gin.Context) bool {
	return docsCanPreview(ctx)
}

// docsCanPreview - 是否具备文档后台预览权限。
//
// 判定口径：
//  1. permit：与权限中间件一致（root 分组，或当前路由已被授予权限点）
//  2. 兜底：拥有任意 /api/docs/ 管理权限点（部分站点把管理员放在非 root 分组，
//     只勾了文档管理，此时访问 docs/one 这种 common 路由不会命中第 1 条）
//
// 抽成包级函数是为了让 docs-group 的 tree 也复用：那边同样有 admin=1 绕过
// status 过滤的写法，匿名带上参数就能看到未启用的目录与草稿。
func docsCanPreview(ctx *gin.Context) bool {
	helper := meta{}

	if helper.permit(ctx) {
		return true
	}

	for _, item := range helper.rules(ctx) {
		if strings.Contains(cast.ToString(item), "/api/docs/") {
			return true
		}
	}

	return false
}

// canView - 可见性校验：1 公开 / 2 登录 / 3 指定角色组
func (this *Docs) canView(ctx *gin.Context, item *model.Docs) bool {
	return docsCanView(ctx, item)
}

// docsCanView - 文档可见性校验。
//
// 抽成包级函数是为了让评论接口（controller/comment.go 的 create）也能复用，
// 避免匿名用户对「登录可见 / 指定角色组」的文档发评论。
func docsCanView(ctx *gin.Context, item *model.Docs) bool {
	if item.Visible == 0 || item.Visible == 1 {
		return true
	}

	user, ok := ctx.Get("user")
	if !ok || user == nil {
		return false
	}

	if item.Visible == 2 {
		return true
	}

	if item.Visible == 3 {
		roleIds := cast.ToStringSlice(strings.Split(item.RoleIds, ","))
		if len(roleIds) == 0 {
			return true
		}

		userMap := cast.ToStringMap(user)
		auth := cast.ToStringMap(userMap["result"])
		group := cast.ToStringMap(auth["auth"])
		groupIds := cast.ToStringSlice(cast.ToStringMap(group["group"])["ids"])

		for _, roleId := range roleIds {
			if utils.InArray(roleId, groupIds) {
				return true
			}
		}
	}

	return false
}

func (this *Docs) uid(ctx *gin.Context) int {
	if user, ok := ctx.Get("user"); ok && user != nil {
		return cast.ToInt(cast.ToStringMap(user)["id"])
	}
	return 0
}

func (this *Docs) refreshFeedbackCount(docsId int) {
	useful, _ := facade.DB.Model(&model.DocsFeedback{}).Where("docs_id", docsId).Where("useful", 1).Count()
	useless, _ := facade.DB.Model(&model.DocsFeedback{}).Where("docs_id", docsId).Where("useful", 0).Count()

	facade.DB.Model(&model.Docs{}).Where("id", docsId).Update(map[string]any{
		"useful":  useful,
		"useless": useless,
	})
}

// ===== 来源：docs-export.go =====
/**
 * 文档导出：把一个项目（或项目下的某个目录）打包成 Markdown + zip
 *
 * 为什么要有：导入早就支持 zip → 目录树，但导出只能靠数据库备份。
 * 换文档站（VitePress / Docusaurus / Hugo）、迁移服务器、留档都需要
 * 「目录结构 + .md 文件」这种通用格式。
 *
 * 输出结构（与导入能互相还原）：
 *
 *	<项目 slug>/
 *	  README.md           项目名 + 说明 + 文档清单
 *	  <目录 slug>/
 *	    <文档 slug>.md    front-matter（title / slug / sort）+ 正文
 *
 * 只导出已发布文档；目录按 pid 逐层拼成真实文件夹。
 */
func (this *Docs) export(ctx *gin.Context) {

	params := this.params(ctx, map[string]any{"version": "latest"})
	version := strings.TrimSpace(cast.ToString(params["version"]))
	if version == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "version"), 400)
		return
	}

	var project model.DocsProject
	facade.DB.Model(&model.DocsProject{}).Where("slug", version).Scan(&project)
	if project.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "项目不存在！"), 404)
		return
	}

	// 只导某个目录时带上 gid：连同它的子目录一起导出
	gid := cast.ToInt(params["gid"])
	scopeGroups := make(map[int]bool)

	var groups []model.DocsGroup
	facade.DB.Model(&groups).Where("version", version).Select()

	groupIndex := make(map[int]model.DocsGroup, len(groups))
	children := make(map[int][]int, len(groups))
	for _, group := range groups {
		groupIndex[group.Id] = group
		children[group.Pid] = append(children[group.Pid], group.Id)
	}

	if gid > 0 {
		// 领域：从 gid 往下递归收集子目录
		queue := []int{gid}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			if scopeGroups[current] {
				continue
			}
			scopeGroups[current] = true
			queue = append(queue, children[current]...)
		}
	}

	// 目录 id → 相对路径（多级目录拼成 a/b/c）
	groupPath := make(map[int]string, len(groups))
	var resolve func(id int) string
	resolve = func(id int) string {
		if id <= 0 {
			return ""
		}
		if cached, ok := groupPath[id]; ok {
			return cached
		}

		group, ok := groupIndex[id]
		if !ok {
			return ""
		}

		parent := ""
		if group.Pid > 0 && group.Pid != id {
			parent = resolve(group.Pid)
		}

		segment := group.Slug
		if segment == "" {
			segment = fmt.Sprintf("group-%d", group.Id)
		}
		if parent != "" {
			segment = parent + "/" + segment
		}

		groupPath[id] = segment
		return segment
	}

	var docs []model.Docs
	facade.DB.Model(&docs).
		Where("version", version).
		Where("status", 1).
		Order("sort asc, id asc").
		Select()

	// 先写响应头，再往 ctx.Writer 里写 zip；中途出错只能记日志（已经开写了）
	ctx.Header("Content-Type", "application/zip")
	ctx.Header("Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s.zip"`, project.Slug))

	writer := zip.NewWriter(ctx.Writer)
	defer func() {
		_ = writer.Close()
	}()

	base := project.Slug
	if base == "" {
		base = "docs"
	}

	// 项目说明：即使只剩 zip 也能看出这是什么
	if file, err := writer.Create(path.Join(base, "README.md")); err == nil {
		_, _ = file.Write([]byte(docsExportReadme(project, docs)))
	}

	for _, doc := range docs {
		if gid > 0 && !scopeGroups[doc.Gid] {
			continue
		}

		name := doc.Slug
		if name == "" {
			name = fmt.Sprintf("doc-%d", doc.Id)
		}

		target := path.Join(base, name+".md")
		if dir := resolve(doc.Gid); dir != "" {
			target = path.Join(base, dir, name+".md")
		}

		file, err := writer.Create(target)
		if err != nil {
			facade.Log.Error(map[string]any{"path": target, "error": err.Error()}, "导出文档失败")
			continue
		}
		_, _ = file.Write([]byte(docsExportMarkdown(doc)))
	}
}

// docsExportMarkdown - 单篇文档转 Markdown（front-matter 与导入的解析口径一致）
func docsExportMarkdown(doc model.Docs) string {

	var builder strings.Builder

	builder.WriteString("---\n")
	builder.WriteString(fmt.Sprintf("title: %s\n", docsExportQuote(doc.Title)))
	builder.WriteString(fmt.Sprintf("slug: %s\n", docsExportQuote(doc.Slug)))
	builder.WriteString(fmt.Sprintf("sort: %d\n", doc.Sort))
	builder.WriteString("---\n\n")
	builder.WriteString(doc.Content)
	builder.WriteString("\n")

	return builder.String()
}

// docsExportReadme - 项目 README
func docsExportReadme(project model.DocsProject, docs []model.Docs) string {

	var builder strings.Builder

	builder.WriteString(fmt.Sprintf("# %s\n\n", project.Name))
	if strings.TrimSpace(project.Description) != "" {
		builder.WriteString(project.Description)
		builder.WriteString("\n\n")
	}

	builder.WriteString(fmt.Sprintf("共导出 %d 篇文档。\n\n", len(docs)))
	builder.WriteString("## 文档清单\n\n")
	for _, doc := range docs {
		builder.WriteString(fmt.Sprintf("- %s（%s.md）\n", doc.Title, doc.Slug))
	}

	return builder.String()
}

// docsExportQuote - front-matter 的值统一加双引号（含冒号 / 井号时也不会被 YAML 吃掉）
func docsExportQuote(value string) string {

	value = strings.ReplaceAll(strings.TrimSpace(value), `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)

	return `"` + value + `"`
}

// ===== 来源：docs-import.go =====
// 导入限制
const (
	docsImportMaxSize     = 32 << 20 // 上传文件最大 32MB
	docsImportMaxFiles    = 800      // 压缩包内最多处理 800 篇
	docsImportMaxFileSize = 5 << 20  // 单篇 Markdown 最大 5MB
)

// docsImportResult - 导入结果
type docsImportResult struct {
	Groups  int      `json:"groups"`
	Created int      `json:"created"`
	Updated int      `json:"updated"`
	Skipped int      `json:"skipped"`
	Errors  []string `json:"errors"`
}

// importDocs - 导入 Markdown（单个 .md 或 .zip 压缩包）
//
// 参数（multipart/form-data）：
//   - file      必填，.md / .markdown / .zip
//   - version   可选，默认 latest
//   - gid       可选，导入到指定目录（压缩包内的子目录会在这个目录下继续建子目录）
//   - overwrite 可选，1 = 同 slug 覆盖更新，0 = 跳过（默认 1）
//
// 压缩包内的目录结构会映射成文档目录；front-matter 支持 title / slug / sort / status。
func (this *Docs) importDocs(ctx *gin.Context) {
	file, err := ctx.FormFile("file")
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "请选择要导入的文件！"), 400)
		return
	}

	if file.Size <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "文件内容为空！"), 400)
		return
	}

	if file.Size > docsImportMaxSize {
		this.json(ctx, nil, facade.Lang(ctx, "文件不能超过 32MB！"), 400)
		return
	}

	version := strings.TrimSpace(ctx.PostForm("version"))
	if version == "" {
		version = "latest"
	}

	gid := cast.ToInt(ctx.PostForm("gid"))
	overwrite := true
	if raw := strings.TrimSpace(ctx.PostForm("overwrite")); raw != "" {
		overwrite = cast.ToBool(raw)
	}

	reader, err := file.Open()
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "读取文件失败！"), 400)
		return
	}
	defer reader.Close()

	name := strings.ToLower(file.Filename)
	result := &docsImportResult{Errors: make([]string, 0)}

	switch {
	case strings.HasSuffix(name, ".zip"):
		this.importZip(reader, file.Size, version, gid, overwrite, result)
	case strings.HasSuffix(name, ".md"), strings.HasSuffix(name, ".markdown"):
		content, readErr := io.ReadAll(io.LimitReader(reader, docsImportMaxFileSize))
		if readErr != nil {
			this.json(ctx, nil, facade.Lang(ctx, "读取文件失败！"), 400)
			return
		}
		meta, body := parseDocsFrontMatter(string(content))
		this.upsertImportedDoc(version, gid, file.Filename, body, meta, overwrite, result, 0)
	default:
		this.json(ctx, nil, facade.Lang(ctx, "只支持 .md 或 .zip 文件！"), 400)
		return
	}

	this.json(ctx, result, facade.Lang(ctx, "导入完成！"), 200)
}

// decodeZipName - 还原 zip 条目名的中文编码
//
// Windows 自带的「压缩为 zip」等工具写出的文件名是 GBK/CP936，且通常不置 UTF-8 标志位（General Purpose Bit 11），
// Go 的 archive/zip 会原样按 UTF-8 解读，得到乱码（如「api文档」→「api文档」乱码），再写进 MySQL utf8mb4
// 会直接报 Incorrect string value（1366）。这里按 UTF-8 合法性判断，必要时用 GBK 解码。
func decodeZipName(file *zip.File) string {
	name := file.Name
	// 合法 UTF-8 直接用；含非法字节才尝试 GBK。
	// 不只看标志位：少数工具会错误地标了 UTF-8 却仍写 GBK 字节。
	if utf8.ValidString(name) {
		return name
	}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes([]byte(name))
	if err != nil || !utf8.ValidString(string(decoded)) {
		return name
	}
	return string(decoded)
}

// importZip - 解析压缩包：目录 → 文档目录，.md → 文档页面
func (this *Docs) importZip(reader io.ReaderAt, size int64, version string, gid int, overwrite bool, result *docsImportResult) {
	archive, err := zip.NewReader(reader, size)
	if err != nil {
		result.Errors = append(result.Errors, "压缩包解析失败："+err.Error())
		return
	}

	entries := make([]docsZipEntry, 0, 32)

	for _, file := range archive.File {
		if file.FileInfo().IsDir() {
			continue
		}

		name := strings.ReplaceAll(decodeZipName(file), "\\", "/")
		lower := strings.ToLower(name)

		// 跳过 macOS 资源文件与隐藏文件
		if strings.HasPrefix(lower, "__macosx/") || strings.Contains(lower, "/.") || strings.HasPrefix(lower, ".") {
			continue
		}

		if !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".markdown") {
			continue
		}

		if len(entries) >= docsImportMaxFiles {
			result.Errors = append(result.Errors, fmt.Sprintf("文档数量超过 %d 篇，剩余文件已忽略", docsImportMaxFiles))
			break
		}

		if file.UncompressedSize64 > docsImportMaxFileSize {
			result.Errors = append(result.Errors, "文件过大已跳过："+name)
			continue
		}

		rc, openErr := file.Open()
		if openErr != nil {
			result.Errors = append(result.Errors, "读取失败："+name)
			continue
		}

		content, readErr := io.ReadAll(io.LimitReader(rc, docsImportMaxFileSize))
		rc.Close()

		if readErr != nil {
			result.Errors = append(result.Errors, "读取失败："+name)
			continue
		}

		entries = append(entries, docsZipEntry{rel: name, content: content})
	}

	if len(entries) == 0 {
		result.Errors = append(result.Errors, "压缩包里没有找到 Markdown 文件")
		return
	}

	prefix := commonZipRoot(entries)
	groupCache := make(map[string]int)
	sort := 1

	for _, entry := range entries {
		rel := strings.TrimPrefix(entry.rel, prefix)
		rel = strings.TrimPrefix(rel, "/")

		if rel == "" || strings.Contains(rel, "..") {
			continue
		}

		segments := strings.Split(rel, "/")
		parent := gid

		// 除最后一段（文件名）外的每一段都对应一级目录
		for _, segment := range segments[:len(segments)-1] {
			segment = strings.TrimSpace(segment)
			if segment == "" {
				continue
			}

			child := this.ensureImportedGroup(version, parent, segment, groupCache)
			if child <= 0 {
				result.Errors = append(result.Errors, "创建目录失败："+segment)
				parent = 0
				break
			}
			parent = child
		}

		meta, body := parseDocsFrontMatter(string(entry.content))
		this.upsertImportedDoc(version, parent, segments[len(segments)-1], body, meta, overwrite, result, sort)
		sort++
	}

	// 目录数 = 缓存里实际创建的条目数
	for _, id := range groupCache {
		if id > 0 {
			result.Groups++
		}
	}
}

// ensureImportedGroup - 按 版本 + 父级 + 名称 找目录，没有则创建
func (this *Docs) ensureImportedGroup(version string, pid int, name string, cache map[string]int) int {
	slug := docsSlugify(name)
	key := fmt.Sprintf("%d:%s", pid, slug)

	if id, ok := cache[key]; ok {
		return id
	}

	var exist model.DocsGroup
	facade.DB.Model(&model.DocsGroup{}).
		Where("version", version).
		Where("pid", pid).
		Where("slug", slug).
		Scan(&exist)

	if exist.Id > 0 {
		cache[key] = exist.Id
		return exist.Id
	}

	var last model.DocsGroup
	facade.DB.Model(&model.DocsGroup{}).
		Where("version", version).
		Where("pid", pid).
		Order("sort desc").
		Scan(&last)

	sort := 1
	if last.Id > 0 {
		sort = last.Sort + 1
	}

	item := model.DocsGroup{
		Pid:     pid,
		Version: version,
		Slug:    slug,
		Name:    name,
		Sort:    sort,
		Status:  1,
		Visible: 1,
	}

	if _, err := facade.DB.Model(&item).Create(&item); err != nil {
		return 0
	}

	cache[key] = item.Id
	return item.Id
}

// upsertImportedDoc - 创建或更新一篇导入的文档
func (this *Docs) upsertImportedDoc(version string, gid int, filename, body string, meta map[string]string, overwrite bool, result *docsImportResult, sort int) {
	title := strings.TrimSpace(meta["title"])
	if title == "" {
		title = docsTitleFromBody(body)
	}
	if title == "" {
		title = strings.TrimSuffix(path.Base(filename), path.Ext(filename))
	}

	slug := strings.TrimSpace(meta["slug"])
	if slug == "" {
		slug = docsSlugify(path.Base(filename))
	}

	status := 1
	if value := strings.TrimSpace(meta["status"]); value != "" {
		status = cast.ToInt(value)
		if status != 0 && status != 1 {
			status = 1
		}
	}

	if sort <= 0 {
		sort = cast.ToInt(meta["sort"])
	}

	var exist model.Docs
	facade.DB.Model(&model.Docs{}).
		Where("version", version).
		Where("gid", gid).
		Where("slug", slug).
		Scan(&exist)

	if exist.Id > 0 {
		if !overwrite {
			result.Skipped++
			return
		}

		data := map[string]any{
			"title":       title,
			"content":     body,
			"status":      status,
			"sort":        docsIfZero(sort, exist.Sort),
			"update_time": time.Now().Unix(),
		}

		if _, err := facade.DB.Model(&model.Docs{}).Where("id", exist.Id).Update(data); err != nil {
			result.Errors = append(result.Errors, "更新失败："+filename+"（"+err.Error()+"）")
			return
		}

		result.Updated++
		return
	}

	item := model.Docs{
		Gid:     gid,
		Version: version,
		Slug:    slug,
		Title:   title,
		Content: body,
		Sort:    sort,
		Status:  status,
		Visible: 1,
	}

	if status == 1 {
		item.PublishTime = time.Now().Unix()
	}

	if _, err := facade.DB.Model(&item).Create(&item); err != nil {
		result.Errors = append(result.Errors, "创建失败："+filename+"（"+err.Error()+"）")
		return
	}

	result.Created++
}

/* ------------------------------ 解析工具 ------------------------------ */

// parseDocsFrontMatter - 解析 --- 包裹的 front-matter，返回元数据与正文
func parseDocsFrontMatter(content string) (map[string]string, string) {
	content = strings.TrimPrefix(content, "\ufeff")
	meta := make(map[string]string)

	if !strings.HasPrefix(strings.TrimLeft(content, " \t\r\n"), "---") {
		return meta, content
	}

	lines := strings.Split(content, "\n")

	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "---" {
			start = i
			break
		}
	}
	if start < 0 {
		return meta, content
	}

	end := -1
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return meta, content
	}

	for _, line := range lines[start+1 : end] {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		index := strings.Index(line, ":")
		if index <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:index]))
		value := strings.Trim(strings.TrimSpace(line[index+1:]), `"'`)
		meta[key] = value
	}

	return meta, strings.Join(lines[end+1:], "\n")
}

// docsTitleFromBody - 取正文里第一个一级标题作为标题
func docsTitleFromBody(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

var docsSlugPattern = regexp.MustCompile(`[^a-z0-9]+`)

// docsSlugify - 文件名 / 目录名转 slug（中文等非 ASCII 字符用 hash 兜底）
func docsSlugify(name string) string {
	base := strings.TrimSuffix(path.Base(name), path.Ext(name))
	value := strings.ToLower(strings.TrimSpace(base))
	value = docsSlugPattern.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-")

	if value != "" {
		return value
	}

	hash := utils.Hash.Sum32(base)
	if len(hash) > 8 {
		hash = hash[:8]
	}
	return "doc-" + hash
}

// docsZipEntry - 压缩包内的一篇 Markdown
type docsZipEntry struct {
	rel     string
	content []byte
}

// commonZipRoot - 判断压缩包的顶层目录是不是「包裹目录」，需要剥掉
//
// 这里不能简单地「所有文件都在同一个顶层目录下就剥掉」：
//   - my-docs/guide/a.md → my-docs 是包裹目录，应剥掉，保留 guide
//   - guide/a.md         → guide 是业务目录，不能剥，否则所有文档都会堆到根上
//
// 判断规则：
//  1. 顶层目录名是 docs / doc / documentation / markdown / md 这类常见包裹名 → 直接剥；
//  2. 否则只有「顶层目录下没有任何直接文件、全是子目录」时才视为包裹目录。
func commonZipRoot(entries []docsZipEntry) string {
	if len(entries) == 0 {
		return ""
	}

	segments := strings.Split(entries[0].rel, "/")
	if len(segments) < 2 {
		return ""
	}

	candidate := segments[0] + "/"

	// 所有条目必须都在同一个顶层目录下
	for _, item := range entries {
		if !strings.HasPrefix(item.rel, candidate) {
			return ""
		}
	}

	// 常见包裹目录名直接剥
	wrapperNames := map[string]bool{
		"docs": true, "doc": true, "documentation": true,
		"markdown": true, "md": true, "content": true,
	}
	if wrapperNames[strings.ToLower(segments[0])] {
		return candidate
	}

	// 顶层目录下如果直接放着 md 文件，说明它是业务目录（或用户没建外层），不能剥
	for _, item := range entries {
		rest := strings.TrimPrefix(item.rel, candidate)
		if rest != "" && !strings.Contains(rest, "/") {
			return ""
		}
	}

	return candidate
}

func docsIfZero(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

// ===== 来源：docs-pass.go =====
/**
 * 文档访问密码
 *
 * 两层：项目级（作用于项目下所有文档）与文档级（覆盖项目设置）。
 * 只有「公开但带密码」的内容走这里；visible 的登录 / 角色组限制仍然优先。
 *
 * cookie 设计：
 *   scope|过期时间|HMAC(scope:过期时间)，密钥是密码的 bcrypt 哈希本身。
 *   攻击者拿不到哈希就无法伪造；管理员改密码后哈希变化，旧 cookie 自动作废。
 */

const (
	docsPassCookie = "inis_docs_pass"
	docsPassTTL    = 7 * 24 * time.Hour
	// docsPassTryLimit - 同一 IP 10 分钟内可尝试次数
	docsPassTryLimit = 10
)

// docsPassScope - 一次密码校验涉及的范围
type docsPassScope struct {
	Key   string // cookie 里的作用域：version 或 version#docsId
	Hash  string // bcrypt 哈希
	Label string // 提示文案里的范围（该文档 / 该项目）
}

// docsPassOf - 判断文档是否需要密码（文档级优先，其次项目级）
//
// 返回 Key 为空表示不需要密码。
func (this *Docs) docsPassOf(item *model.Docs) docsPassScope {

	if hash := strings.TrimSpace(item.PassHash); hash != "" {
		return docsPassScope{
			Key:   fmt.Sprintf("%s#%d", item.Version, item.Id),
			Hash:  hash,
			Label: "该文档",
		}
	}

	project := model.DocsProjectBySlug(item.Version)
	if project.Id > 0 {
		if hash := strings.TrimSpace(project.PassHash); hash != "" {
			return docsPassScope{
				Key:   item.Version,
				Hash:  hash,
				Label: "该项目",
			}
		}
	}

	return docsPassScope{}
}

// docsPassCookieValue - 生成 cookie 值
func docsPassCookieValue(scope, hash string) string {

	exp := time.Now().Add(docsPassTTL).Unix()

	mac := hmac.New(sha256.New, []byte(hash))
	mac.Write([]byte(fmt.Sprintf("%s:%d", scope, exp)))

	return fmt.Sprintf("%s|%d|%s", scope, exp, hex.EncodeToString(mac.Sum(nil)))
}

// docsPassAllowed - cookie 里的签名是否有效且未过期
func docsPassAllowed(ctx *gin.Context, scope, hash string) bool {

	raw, err := ctx.Cookie(docsPassCookie)
	if err != nil || raw == "" {
		return false
	}

	parts := strings.Split(raw, "|")
	if len(parts) != 3 || parts[0] != scope {
		return false
	}

	exp := cast.ToInt64(parts[1])
	if exp <= time.Now().Unix() {
		return false
	}

	mac := hmac.New(sha256.New, []byte(hash))
	mac.Write([]byte(fmt.Sprintf("%s:%d", scope, exp)))
	expect := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expect), []byte(parts[2]))
}

// docsPassRateGuard - 解锁尝试限流（缓存不可用时放行，不要因为缓存故障把人锁在门外）
func docsPassRateGuard(ip string) bool {

	if facade.Cache == nil || ip == "" {
		return true
	}

	key := "docs_pass_try:" + ip
	count, ok := facade.Cache.Incr(key)
	if !ok {
		return true
	}
	facade.Cache.Expire(key, 10*time.Minute)

	return count <= docsPassTryLimit
}

// unlock - 提交访问密码
//
// POST docs/unlock { version, password, id? }
//   - 带 id：校验该文档的密码（文档级），同时兼容项目级；
//   - 不带 id：校验项目密码。
//
// 成功后写入 7 天有效的 HttpOnly cookie。
func (this *Docs) unlock(ctx *gin.Context) {

	params := this.params(ctx)
	version := strings.TrimSpace(cast.ToString(params["version"]))
	password := cast.ToString(params["password"])
	docsId := cast.ToInt(params["id"])

	if version == "" || strings.TrimSpace(password) == "" {
		this.json(ctx, nil, facade.Lang(ctx, "请填写访问密码！"), 400)
		return
	}

	if !docsPassRateGuard(ctx.ClientIP()) {
		this.json(ctx, nil, facade.Lang(ctx, "尝试次数过多，请稍后再试！"), 429)
		return
	}

	scope := ""
	hash := ""

	// 文档级优先
	if docsId > 0 {
		var doc model.Docs
		facade.DB.Model(&model.Docs{}).
			Where("id", docsId).
			Where("version", version).
			Scan(&doc)

		if doc.Id == 0 {
			this.json(ctx, nil, facade.Lang(ctx, "文档不存在！"), 404)
			return
		}

		scope = fmt.Sprintf("%s#%d", version, doc.Id)
		hash = strings.TrimSpace(doc.PassHash)
	}

	// 文档没设密码 → 用项目的
	if hash == "" {
		project := model.DocsProjectBySlug(version)
		scope = version
		hash = strings.TrimSpace(project.PassHash)
	}

	if hash == "" {
		this.json(ctx, nil, facade.Lang(ctx, "该文档不需要访问密码！"), 400)
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		this.json(ctx, nil, facade.Lang(ctx, "访问密码不正确！"), 403)
		return
	}

	ctx.SetCookie(docsPassCookie, docsPassCookieValue(scope, hash),
		int(docsPassTTL.Seconds()), "/", "", false, true)

	this.json(ctx, gin.H{"scope": scope}, facade.Lang(ctx, "验证通过！"), 200)
}

/* ===================== 目录（group）：由 DocsGroup 合并，方法名加 group 前缀 ===================== */

var docsGroupAllowFields = []string{
	"pid", "version", "slug", "name", "description", "icon",
	"sort", "status", "visible", "role_ids", "json", "text",
}

func (this *Docs) groupOne(ctx *gin.Context) {
	params := this.params(ctx)

	var item model.DocsGroup
	query := facade.DB.Model(&model.DocsGroup{})

	if !utils.Is.Empty(params["id"]) {
		query = query.Where("id", params["id"])
	}
	if !utils.Is.Empty(params["slug"]) {
		query = query.Where("slug", params["slug"])
	}
	if !utils.Is.Empty(params["version"]) {
		query = query.Where("version", params["version"])
	}

	query.Scan(&item)

	if item.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, item, facade.Lang(ctx, "数据请求成功！"), 200)
}

func (this *Docs) groupAll(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest"})
	limit := this.meta.limit(ctx)

	query := facade.DB.Model(&[]model.DocsGroup{}).
		Where("version", params["version"]).
		Order(utils.Ternary[string](utils.Is.Empty(params["order"]), "sort asc, id asc", cast.ToString(params["order"]))).
		Limit(limit).
		Page(this.groupPageValue(params))

	if !utils.Is.Empty(params["pid"]) {
		query = query.Where("pid", params["pid"])
	}
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", params["status"])
	}

	items, _ := query.Select()
	data := utils.ArrayMapWithField(items, params["field"])

	if utils.Is.Empty(data) {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, data, facade.Lang(ctx, "数据请求成功！"), 200)
}

type docsGroupNode struct {
	model.DocsGroup
	Children []*docsGroupNode `json:"children"`
	Docs     []model.Docs     `json:"docs"`
}

func (this *Docs) groupTree(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest"})
	version := cast.ToString(params["version"])

	// admin=1 会让目录树跳过 status 过滤（含未启用目录 / 草稿），必须真的具备文档管理权限
	if cast.ToBool(params["admin"]) && !docsCanPreview(ctx) {
		params["admin"] = false
	}

	var groups []model.DocsGroup
	query := facade.DB.Model(&groups).
		Where("version", version).
		Order("sort asc, id asc")

	// 前台只展示启用中的目录；后台传 admin=1 时不过滤
	if !cast.ToBool(params["admin"]) {
		query = query.Where("status", 1)
	}
	query.Select()

	// 一次查询后内存建树，避免逐层递归查库
	nodes := make(map[int]*docsGroupNode, len(groups))
	for i := range groups {
		nodes[groups[i].Id] = &docsGroupNode{
			DocsGroup: groups[i],
			Children:  make([]*docsGroupNode, 0),
			Docs:      make([]model.Docs, 0),
		}
	}

	roots := make([]*docsGroupNode, 0, len(groups))
	for i := range groups {
		node := nodes[groups[i].Id]
		if groups[i].Pid != 0 && groups[i].Pid != groups[i].Id {
			if parent, ok := nodes[groups[i].Pid]; ok {
				parent.Children = append(parent.Children, node)
				continue
			}
		}
		roots = append(roots, node)
	}

	// with_docs=1：把页面挂到所属目录上，左侧树一次请求即可渲染完整结构
	if cast.ToBool(params["with_docs"]) {
		var docs []model.Docs
		query := facade.DB.Model(&docs).Where("version", version).Order("sort asc, id asc")
		if !cast.ToBool(params["admin"]) {
			query = query.Where("status", 1)
		}
		query.Select()

		rootDocs := make([]model.Docs, 0)

		for i := range docs {
			if node, ok := nodes[docs[i].Gid]; ok {
				node.Docs = append(node.Docs, docs[i])
				continue
			}
			// 没有目录（或目录已删）的文档挂到虚拟根节点，保证「一级根」也能显示
			if docs[i].Gid == 0 {
				rootDocs = append(rootDocs, docs[i])
			}
		}

		if len(rootDocs) > 0 {
			roots = append([]*docsGroupNode{{
				DocsGroup: model.DocsGroup{Id: 0, Version: version, Name: "未分类", Status: 1, Visible: 1},
				Children:  make([]*docsGroupNode, 0),
				Docs:      rootDocs,
			}}, roots...)
		}
	}

	this.json(ctx, roots, facade.Lang(ctx, "数据请求成功！"), 200)
}

func (this *Docs) groupCount(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest"})

	query := facade.DB.Model(&model.DocsGroup{}).Where("version", params["version"])
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", params["status"])
	}

	count, _ := query.Count()
	this.json(ctx, count, facade.Lang(ctx, "数据请求成功！"), 200)
}

func (this *Docs) groupVersions(ctx *gin.Context) {
	rows, _ := facade.DB.Model(&model.DocsGroup{}).Column("version")
	list := cast.ToStringSlice(rows)

	// 去重 + 保证 latest 存在
	seen := make(map[string]bool, len(list)+1)
	result := make([]string, 0, len(list)+1)
	for _, item := range append([]string{"latest"}, list...) {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		result = append(result, item)
	}

	this.json(ctx, result, facade.Lang(ctx, "数据请求成功！"), 200)
}

/* ------------------------------ 写入 ------------------------------ */

func (this *Docs) groupSave(ctx *gin.Context) {
	params := this.params(ctx)
	if utils.Is.Empty(params["id"]) {
		this.groupCreate(ctx)
		return
	}
	this.groupUpdate(ctx)
}

func (this *Docs) groupCreate(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{"version": "latest", "status": 1, "visible": 1})

	if err := validator.NewValid("docs-group", params); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	// pid 必须指向已存在的目录
	if pid := cast.ToInt(params["pid"]); pid != 0 {
		if exist, _ := facade.DB.Model(&model.DocsGroup{}).Where("id", pid).Exist(); !exist {
			this.json(ctx, nil, facade.Lang(ctx, "父级目录不存在！"), 400)
			return
		}
	}

	table := model.DocsGroup{CreateTime: time.Now().Unix(), UpdateTime: time.Now().Unix()}

	for key, val := range params {
		if utils.InArray(key, docsGroupAllowFields) {
			utils.Struct.Set(&table, key, this.groupProcessValue(val))
		}
	}

	// 未指定排序时排到同级末尾
	if table.Sort == 0 {
		table.Sort = this.groupNextSort(table.Version, table.Pid)
	}

	// slug 唯一性：同一项目下、同一父级内不能重复
	if !utils.Is.Empty(table.Slug) {
		exist, _ := facade.DB.Model(&model.DocsGroup{}).
			WithTrashed().
			Where("version", table.Version).
			Where("pid", table.Pid).
			Where("slug", table.Slug).
			Exist()

		if exist {
			this.json(ctx, nil, facade.Lang(ctx, "目录标识 %s 已存在！", table.Slug), 400)
			return
		}
	}

	if _, err := facade.DB.Model(&table).Create(&table); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": table.Id}, facade.Lang(ctx, "创建成功！"), 200)
}

func (this *Docs) groupUpdate(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	if err := validator.NewValid("docs-group", params); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	id := cast.ToInt(params["id"])

	var old model.DocsGroup
	facade.DB.Model(&model.DocsGroup{}).Where("id", id).Scan(&old)
	if old.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "目录不存在！"), 404)
		return
	}

	// 改父级时不能移到自己或自己的子目录下（否则树会成环）
	if !utils.Is.Empty(params["pid"]) {
		pid := cast.ToInt(params["pid"])
		if pid != 0 && (pid == id || this.groupIsDescendant(id, pid)) {
			this.json(ctx, nil, facade.Lang(ctx, "不能移动到自身或子目录下！"), 400)
			return
		}
	}

	data := make(map[string]any, len(docsGroupAllowFields))
	for key, val := range params {
		if utils.InArray(key, docsGroupAllowFields) {
			data[key] = this.groupProcessValue(val)
		}
	}
	data["update_time"] = time.Now().Unix()

	// slug 唯一性：自己改自己的时候要排除自身。
	//
	// 这里不能用模型的 AfterSave 校验 —— 那条历史上带了 `id != this.Id` 排队，
	// 但 update 是用 map 提交的，而 `id` 不在 docsGroupAllowFields 白名单里，
	// 导致 map 里没有 id、this.Id 为 0，自己反而撞了自己，报「目录标识已存在」。
	if !utils.Is.Empty(data["slug"]) {
		targetVersion := cast.ToString(params["version"])
		if targetVersion == "" {
			targetVersion = old.Version
		}
		targetPid := cast.ToInt(params["pid"])

		exist, _ := facade.DB.Model(&model.DocsGroup{}).
			WithTrashed().
			Where("id", "!=", id).
			Where("version", targetVersion).
			Where("pid", targetPid).
			Where("slug", data["slug"]).
			Exist()

		if exist {
			this.json(ctx, nil, facade.Lang(ctx, "目录标识 %s 已存在！", cast.ToString(data["slug"])), 400)
			return
		}
	}

	if _, err := facade.DB.Model(&model.DocsGroup{}).Where("id", id).Update(data); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": id}, facade.Lang(ctx, "更新成功！"), 200)
}

func (this *Docs) groupSort(ctx *gin.Context) {
	params := this.params(ctx)
	items := cast.ToSlice(params["items"])

	if len(items) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "items"), 400)
		return
	}

	updated := 0
	for _, raw := range items {
		item := cast.ToStringMap(raw)
		id := cast.ToInt(item["id"])
		if id <= 0 {
			continue
		}
		if _, err := facade.DB.Model(&model.DocsGroup{}).Where("id", id).Update(map[string]any{
			"sort":        cast.ToInt(item["sort"]),
			"update_time": time.Now().Unix(),
		}); err == nil {
			updated++
		}
	}

	this.json(ctx, gin.H{"updated": updated}, facade.Lang(ctx, "排序更新成功！"), 200)
}

func (this *Docs) groupMove(ctx *gin.Context) {
	params := this.params(ctx)

	id := cast.ToInt(params["id"])
	if id <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	pid := cast.ToInt(params["pid"])
	if pid != 0 && (pid == id || this.groupIsDescendant(id, pid)) {
		this.json(ctx, nil, facade.Lang(ctx, "不能移动到自身或子目录下！"), 400)
		return
	}

	data := map[string]any{"pid": pid, "update_time": time.Now().Unix()}
	if !utils.Is.Empty(params["sort"]) {
		data["sort"] = cast.ToInt(params["sort"])
	}

	if _, err := facade.DB.Model(&model.DocsGroup{}).Where("id", id).Update(data); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": id, "pid": pid}, facade.Lang(ctx, "移动成功！"), 200)
}

func (this *Docs) groupRemove(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	// 有子目录或页面时拒绝删除，避免出现孤儿数据
	childCount, _ := facade.DB.Model(&model.DocsGroup{}).Where("pid", "IN", ids).Count()
	docsCount, _ := facade.DB.Model(&model.Docs{}).Where("gid", "IN", ids).Count()

	if childCount > 0 || docsCount > 0 {
		this.json(ctx, nil, facade.Lang(ctx, "该目录下还有子目录或文档，请先清空！"), 400)
		return
	}

	if _, err := facade.DB.Model(&model.DocsGroup{}).Where("id", "IN", ids).Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *Docs) groupDelete(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	if _, err := facade.DB.Model(&model.DocsGroup{}).Force().Where("id", "IN", ids).Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "彻底删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "彻底删除成功！"), 200)
}

func (this *Docs) groupRestore(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	if _, err := facade.DB.Model(&model.DocsGroup{}).OnlyTrashed().Where("id", "IN", ids).Update(map[string]any{"delete_time": 0}); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "恢复失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "恢复成功！"), 200)
}

/* ------------------------------ 工具 ------------------------------ */

// pageValue - 取页码（缺省 1）

func (this *Docs) groupPageValue(params map[string]any) int {
	page := cast.ToInt(params["page"])
	if page <= 0 {
		return 1
	}
	return page
}

// processValue - 把 map / slice 统一转成可入库的字符串

func (this *Docs) groupProcessValue(val any) any {
	switch utils.Get.Type(val) {
	case "map", "2d slice":
		return utils.Json.Encode(val)
	case "slice":
		return strings.Join(cast.ToStringSlice(val), ",")
	}
	return val
}

// nextSort - 同级目录的下一个排序值

func (this *Docs) groupNextSort(version string, pid int) int {
	var item model.DocsGroup
	facade.DB.Model(&model.DocsGroup{}).
		Where("version", version).
		Where("pid", pid).
		Order("sort desc").
		Scan(&item)

	if item.Id == 0 {
		return 1
	}
	return item.Sort + 1
}

// isDescendant - 判断 childID 是否在 parentID 的子树中（防止移动成环）

func (this *Docs) groupIsDescendant(parentID, childID int) bool {
	if parentID <= 0 || childID <= 0 {
		return false
	}

	visited := make(map[int]bool)
	current := childID

	for depth := 0; depth < 64 && current > 0; depth++ {
		if visited[current] {
			return true
		}
		visited[current] = true

		var item model.DocsGroup
		facade.DB.Model(&model.DocsGroup{}).Where("id", current).Scan(&item)
		if item.Id == 0 {
			return false
		}
		if item.Pid == parentID {
			return true
		}
		current = item.Pid
	}

	return false
}

// copyVersion - 把某个版本的目录与文档整体复制到新版本

func (this *Docs) groupCopyVersion(ctx *gin.Context) {
	params := this.params(ctx)
	from := cast.ToString(params["from"])
	to := cast.ToString(params["to"])

	if from == "" || to == "" || from == to {
		this.json(ctx, nil, facade.Lang(ctx, "版本参数不合法！"), 400)
		return
	}

	if exist, _ := facade.DB.Model(&model.DocsGroup{}).Where("version", to).Exist(); exist {
		this.json(ctx, nil, facade.Lang(ctx, "目标版本已存在！"), 400)
		return
	}

	var groups []model.DocsGroup
	facade.DB.Model(&groups).Where("version", from).Order("sort asc, id asc").Select()

	// 旧 id → 新 id，便于把文档挂到复制后的目录
	idMap := make(map[int]int, len(groups))
	for i := range groups {
		source := groups[i]
		item := model.DocsGroup{
			Pid:         0,
			Version:     to,
			Slug:        source.Slug,
			Name:        source.Name,
			Description: source.Description,
			Icon:        source.Icon,
			Sort:        source.Sort,
			Status:      source.Status,
			Visible:     source.Visible,
			RoleIds:     source.RoleIds,
		}
		if _, err := facade.DB.Model(&item).Create(&item); err == nil {
			idMap[source.Id] = item.Id
		}
	}

	// 第二遍修正父子关系（复制过程中父 id 已拿到）
	for i := range groups {
		if newId, ok := idMap[groups[i].Id]; ok && groups[i].Pid != 0 {
			if newPid, ok := idMap[groups[i].Pid]; ok {
				facade.DB.Model(&model.DocsGroup{}).Where("id", newId).Update(map[string]any{"pid": newPid})
			}
		}
	}

	var docs []model.Docs
	facade.DB.Model(&docs).Where("version", from).Select()

	copied := 0
	for i := range docs {
		source := docs[i]
		gid := 0
		if v, ok := idMap[source.Gid]; ok {
			gid = v
		}
		item := model.Docs{
			Gid:            gid,
			Uid:            source.Uid,
			Version:        to,
			Slug:           source.Slug,
			Title:          source.Title,
			Content:        source.Content,
			Sort:           source.Sort,
			Status:         source.Status,
			Visible:        source.Visible,
			RoleIds:        source.RoleIds,
			SeoTitle:       source.SeoTitle,
			SeoKeywords:    source.SeoKeywords,
			SeoDescription: source.SeoDescription,
			PublishTime:    source.PublishTime,
		}
		if _, err := facade.DB.Model(&item).Create(&item); err == nil {
			copied++
		}
	}

	this.json(ctx, gin.H{"groups": len(idMap), "docs": copied}, facade.Lang(ctx, "版本复制成功！"), 200)
}

/* ===================== 项目（project）：由 DocsProject 合并，方法名加 project 前缀 ===================== */

// docsProjectPassHash - 明文密码 → bcrypt 哈希
//
// 空串表示「取消密码」；非空至少 4 个字符，避免把项目锁在一个字符的密码后面。
func docsProjectPassHash(plain string) (string, error) {

	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", nil
	}
	if len([]rune(plain)) < 4 {
		return "", errors.New("密码至少 4 个字符")
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashed), nil
}

var docsProjectAllowFields = []string{
	"name", "slug", "description", "icon", "sort",
	"status", "visible", "role_ids", "comment_enabled", "json", "text",
}

func (this *Docs) projectOne(ctx *gin.Context) {
	params := this.params(ctx)

	var item model.DocsProject
	query := facade.DB.Model(&model.DocsProject{})

	if !utils.Is.Empty(params["id"]) {
		query = query.Where("id", params["id"])
	}
	if !utils.Is.Empty(params["slug"]) {
		query = query.Where("slug", params["slug"])
	}

	query.Scan(&item)

	if item.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, item, facade.Lang(ctx, "数据请求成功！"), 200)
}

// all - 后台项目列表（带草稿 / 禁用项）

func (this *Docs) projectAll(ctx *gin.Context) {
	params := this.params(ctx)
	limit := this.meta.limit(ctx)

	query := facade.DB.Model(&[]model.DocsProject{}).
		Order(utils.Ternary[string](utils.Is.Empty(params["order"]), "sort asc, id asc", cast.ToString(params["order"]))).
		Limit(limit).
		Page(this.projectPageValue(params))

	// 回收站：只看已软删除的项目
	if cast.ToBool(params["onlyTrashed"]) {
		query = query.OnlyTrashed()
	}

	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", params["status"])
	}
	if !utils.Is.Empty(params["keyword"]) {
		like := "%" + cast.ToString(params["keyword"]) + "%"
		query = query.Where("name", "LIKE", like)
	}

	items, _ := query.Select()
	data := utils.ArrayMapWithField(items, params["field"])

	if utils.Is.Empty(data) {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, data, facade.Lang(ctx, "数据请求成功！"), 200)
}

// list - 前台项目列表：只返回启用中且当前访客可见的项目，并附带文档数

func (this *Docs) projectList(ctx *gin.Context) {
	limit := this.meta.limit(ctx)

	var items []model.DocsProject
	facade.DB.Model(&items).
		Where("status", 1).
		Order("sort asc, id asc").
		Limit(limit).
		Select()

	visible := make([]model.DocsProject, 0, len(items))
	for i := range items {
		if this.projectCanView(ctx, &items[i]) {
			visible = append(visible, items[i])
		}
	}

	result := make([]gin.H, 0, len(visible))
	if len(visible) == 0 {
		this.json(ctx, result, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	// 项目数量很少（个位数），逐个统计比 group by 更省事，也避开了 DB 包装层的限制
	counts := make(map[string]int, len(visible))
	for i := range visible {
		count, _ := facade.DB.Model(&model.Docs{}).
			Where("version", visible[i].Slug).
			Where("status", 1).
			Count()
		counts[visible[i].Slug] = cast.ToInt(count)
	}

	for i := range visible {
		result = append(result, gin.H{
			"id":              visible[i].Id,
			"name":            visible[i].Name,
			"slug":            visible[i].Slug,
			"description":     visible[i].Description,
			"icon":            visible[i].Icon,
			"sort":            visible[i].Sort,
			"comment_enabled": visible[i].CommentEnabled,
			"docs_count":      counts[visible[i].Slug],
			"path":            "/docs/" + visible[i].Slug,
			"update_time":     visible[i].UpdateTime,
		})
	}

	this.json(ctx, result, facade.Lang(ctx, "数据请求成功！"), 200)
}

func (this *Docs) projectCount(ctx *gin.Context) {
	params := this.params(ctx)

	query := facade.DB.Model(&model.DocsProject{})
	if !utils.Is.Empty(params["status"]) {
		query = query.Where("status", params["status"])
	}

	count, _ := query.Count()
	this.json(ctx, count, facade.Lang(ctx, "数据请求成功！"), 200)
}

/* ------------------------------ 写入 ------------------------------ */

func (this *Docs) projectSave(ctx *gin.Context) {
	params := this.params(ctx)
	if utils.Is.Empty(params["id"]) {
		this.projectCreate(ctx)
		return
	}
	this.projectUpdate(ctx)
}

func (this *Docs) projectCreate(ctx *gin.Context) {
	params := this.params(ctx, map[string]any{
		"status": 1, "visible": 1, "comment_enabled": 1,
	})

	if err := validator.NewValid("docs-project", params); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	table := model.DocsProject{CreateTime: time.Now().Unix(), UpdateTime: time.Now().Unix()}

	for key, val := range params {
		if utils.InArray(key, docsProjectAllowFields) {
			utils.Struct.Set(&table, key, this.projectProcessValue(val))
		}
	}

	// 访问密码：明文只在提交时出现一次，入库前转 bcrypt 哈希
	if value, ok := params["password"]; ok {
		if hash, err := docsProjectPassHash(cast.ToString(value)); err == nil {
			table.PassHash = hash
		}
	}

	// 未指定排序时排到末尾
	if table.Sort == 0 {
		table.Sort = this.projectNextSort()
	}

	// 别名全局唯一：它既是 URL 里的项目名，也是 docs.version，撞了会互相覆盖。
	// 校验放在这里而不是模型的 AfterSave —— 那条历史的进去重带了 `id != this.Id`，
	// 而 update 是用 map 提交的、id 不在白名单里，会导致 this.Id 为 0、自己撞自己
	if !utils.Is.Empty(table.Slug) {
		exist, _ := facade.DB.Model(&model.DocsProject{}).
			WithTrashed().
			Where("slug", table.Slug).
			Exist()

		if exist {
			this.json(ctx, nil, facade.Lang(ctx, "项目别名 %s 已存在！", table.Slug), 400)
			return
		}
	}

	if _, err := facade.DB.Model(&table).Create(&table); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": table.Id, "slug": table.Slug}, facade.Lang(ctx, "创建成功！"), 200)
}

func (this *Docs) projectUpdate(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	if err := validator.NewValid("docs-project", params); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	id := cast.ToInt(params["id"])

	var old model.DocsProject
	facade.DB.Model(&model.DocsProject{}).Where("id", id).Scan(&old)
	if old.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "项目不存在！"), 404)
		return
	}

	data := make(map[string]any, len(docsProjectAllowFields))
	for key, val := range params {
		if utils.InArray(key, docsProjectAllowFields) {
			data[key] = this.projectProcessValue(val)
		}
	}
	data["update_time"] = time.Now().Unix()

	// 访问密码：传空字符串表示取消密码，不传则保持原样
	if value, ok := params["password"]; ok {
		hash, err := docsProjectPassHash(cast.ToString(value))
		if err != nil {
			this.json(ctx, nil, facade.Lang(ctx, "密码设置失败：%v", err.Error()), 400)
			return
		}
		data["pass_hash"] = hash
	}

	// 改了别名就同步把 docs / docs_group 里的 version 一起改，
	// 否则老链接会指向一个不存在的项目
	renamed := false
	if slug := cast.ToString(params["slug"]); slug != "" && slug != old.Slug {
		renamed = true
	}

	if renamed {
		exist, _ := facade.DB.Model(&model.DocsProject{}).
			WithTrashed().
			Where("id", "!=", id).
			Where("slug", cast.ToString(params["slug"])).
			Exist()

		if exist {
			this.json(ctx, nil, facade.Lang(ctx, "项目别名 %s 已存在！", cast.ToString(params["slug"])), 400)
			return
		}
	}

	if _, err := facade.DB.Model(&model.DocsProject{}).Where("id", id).Update(data); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	if renamed {
		newSlug := cast.ToString(params["slug"])
		stamp := time.Now().Unix()

		facade.DB.Model(&model.Docs{}).Where("version", old.Slug).Update(map[string]any{
			"version": newSlug, "update_time": stamp,
		})
		facade.DB.Model(&model.DocsGroup{}).Where("version", old.Slug).Update(map[string]any{
			"version": newSlug, "update_time": stamp,
		})
		// 历史快照 / 301 记录同步改名，避免回滚与跳转失效
		facade.DB.Model(&model.DocsRedirect{}).Where("old_path", "LIKE", "/docs/"+old.Slug+"/%").Update(map[string]any{
			"old_path": "/docs/" + newSlug + "%",
		})
	}

	this.json(ctx, gin.H{"id": id}, facade.Lang(ctx, "更新成功！"), 200)
}

func (this *Docs) projectSort(ctx *gin.Context) {
	params := this.params(ctx)
	items := cast.ToSlice(params["items"])

	if len(items) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "items"), 400)
		return
	}

	updated := 0
	for _, raw := range items {
		item := cast.ToStringMap(raw)
		id := cast.ToInt(item["id"])
		if id <= 0 {
			continue
		}
		if _, err := facade.DB.Model(&model.DocsProject{}).Where("id", id).Update(map[string]any{
			"sort":        cast.ToInt(item["sort"]),
			"update_time": time.Now().Unix(),
		}); err == nil {
			updated++
		}
	}

	this.json(ctx, gin.H{"updated": updated}, facade.Lang(ctx, "排序更新成功！"), 200)
}

func (this *Docs) projectRemove(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	// 还有文档或目录时拒绝删除，避免孤儿数据
	docsCount, _ := facade.DB.Model(&model.Docs{}).Where("version", "IN", this.projectSlugsByIds(ids)).Count()
	groupCount, _ := facade.DB.Model(&model.DocsGroup{}).Where("version", "IN", this.projectSlugsByIds(ids)).Count()

	// 注意：上面的统计走默认作用域，已在「文档回收站」里的文档不计入 ——
	// 所以项目可能带着一批软删除文档被删掉，彻底删除时要连它们一起清理，
	// 否则那些文档会指向一个不存在的 version，变成谁也看不到的孤儿数据。

	if docsCount > 0 || groupCount > 0 {
		this.json(ctx, nil, facade.Lang(ctx, "该项目下还有文档或目录，请先清空！"), 400)
		return
	}

	if _, err := facade.DB.Model(&model.DocsProject{}).Where("id", "IN", ids).Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *Docs) projectDelete(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	suffix := this.projectPurgeContents(ids)

	if _, err := facade.DB.Model(&model.DocsProject{}).Force().Where("id", "IN", ids).Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "彻底删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids, "purged": suffix}, facade.Lang(ctx, "彻底删除成功！"), 200)
}

// purgeContents - 连同该项目的目录与文档一起彻底删除
//
// 项目别名就是 docs.version。如果项目下还残留在「文档回收站」里的文档
// （上面的 remove 统计走默认作用域，看不见它们），只删项目会让这些文档
// 指向一个不存在的 version，变成谁也访问不到的孤儿数据。
//
// 返回被清理的 version 列表，便于前端提示清理范围。

func (this *Docs) projectPurgeContents(ids []any) []string {
	slugs := this.projectSlugsByIds(ids)
	if len(slugs) == 0 {
		return nil
	}

	// 先取文档 id，历史与反馈要按 docs_id 清理
	columnData, _ := facade.DB.Model(&model.Docs{}).WithTrashed().Where("version", "IN", slugs).Column("id")
	docsIds := utils.Unity.Ids(columnData)

	if len(docsIds) > 0 {
		facade.DB.Model(&model.DocsHistory{}).Where("docs_id", "IN", docsIds).Force().Delete()
		facade.DB.Model(&model.DocsFeedback{}).Where("docs_id", "IN", docsIds).Force().Delete()
	}

	facade.DB.Model(&model.Docs{}).WithTrashed().Where("version", "IN", slugs).Force().Delete()
	facade.DB.Model(&model.DocsGroup{}).WithTrashed().Where("version", "IN", slugs).Force().Delete()

	return slugs
}

func (this *Docs) projectRestore(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	if _, err := facade.DB.Model(&model.DocsProject{}).OnlyTrashed().Where("id", "IN", ids).Update(map[string]any{"delete_time": 0}); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "恢复失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "恢复成功！"), 200)
}

// clear - 清空项目回收站

func (this *Docs) projectClear(ctx *gin.Context) {
	columnData, _ := facade.DB.Model(&model.DocsProject{}).OnlyTrashed().Column("id")
	ids := utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	cleaned := this.projectPurgeContents(ids)

	if _, err := facade.DB.Model(&model.DocsProject{}).OnlyTrashed().Where("id", "IN", ids).Force().Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "清空失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids, "purged": cleaned}, facade.Lang(ctx, "回收站已清空！"), 200)
}

/* ------------------------------ 工具 ------------------------------ */

// pageValue - 取页码（缺省 1）

func (this *Docs) projectPageValue(params map[string]any) int {
	page := cast.ToInt(params["page"])
	if page <= 0 {
		return 1
	}
	return page
}

// processValue - 把 map / slice 统一转成可入库的字符串

func (this *Docs) projectProcessValue(val any) any {
	switch utils.Get.Type(val) {
	case "map", "2d slice":
		return utils.Json.Encode(val)
	case "slice":
		return strings.Join(cast.ToStringSlice(val), ",")
	}
	return val
}

// nextSort - 下一个项目排序值

func (this *Docs) projectNextSort() int {
	var item model.DocsProject
	facade.DB.Model(&model.DocsProject{}).Order("sort desc").Scan(&item)

	if item.Id == 0 {
		return 1
	}
	return item.Sort + 1
}

// slugsByIds - 按主键批量取别名

func (this *Docs) projectSlugsByIds(ids []any) []string {
	rows, _ := facade.DB.Model(&model.DocsProject{}).Where("id", "IN", ids).Column("slug")
	return cast.ToStringSlice(rows)
}

// canView - 项目可见性：1 公开 / 2 登录 / 3 指定角色组

func (this *Docs) projectCanView(ctx *gin.Context, item *model.DocsProject) bool {
	if item.Visible == 0 || item.Visible == 1 {
		return true
	}

	user, ok := ctx.Get("user")
	if !ok || user == nil {
		return false
	}

	if item.Visible == 2 {
		return true
	}

	if item.Visible == 3 {
		roleIds := cast.ToStringSlice(strings.Split(item.RoleIds, ","))
		if len(roleIds) == 0 {
			return true
		}

		userMap := cast.ToStringMap(user)
		auth := cast.ToStringMap(userMap["result"])
		group := cast.ToStringMap(auth["auth"])
		groupIds := cast.ToStringSlice(cast.ToStringMap(group["group"])["ids"])

		for _, roleId := range roleIds {
			if utils.InArray(roleId, groupIds) {
				return true
			}
		}
	}

	return false
}
