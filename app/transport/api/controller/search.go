package controller

import (
	"context"
	"inis/app/facade"
	"inis/app/model"
	// 触发 mysql_like 后端在 init() 里注册到 facade；控制器只依赖 facade 抽象
	_ "inis/app/service/search"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

// 搜索参数边界
const (
	// searchKeywordMaxLen - 关键词最大长度（按 rune）
	// 更长的 LIKE 模式只会退化成全表扫描，对用户也没有实际意义
	searchKeywordMaxLen = 64
	// searchLimitDefault - 未传 limit 时的每页条数
	searchLimitDefault = 10
	// searchLimitMax - 单类结果每页上限（limit 传 10000 会把整表拉出来）
	searchLimitMax = 50
	// searchAllDefaultLimit - 全局搜索未传 limit 时的默认值
	// 旧实现沿用单类默认 10，perTypeLimit = limit/6 后每类只剩 1 条；全局搜索给 30（每类 5 条）
	searchAllDefaultLimit = 30
)

// Search - 搜索控制器
// @Summary 搜索管理API
// @Description 提供高效的全局搜索功能，支持多表搜索
// @Tags Search
type Search struct {
	// 继承
	base
}

// normalizeSearchKeyword - 规范化搜索关键词，并生成 LIKE 用的通配串
//
// 返回：
//   - keyword：清洗后的原始关键词（用于结果高亮与展示）
//   - term：转义过 LIKE 通配符、并加上首尾 % 的模式串（用于 SQL 参数）
//
// 必须转义的原因：用户输入 % 或 _ 会被 MySQL 当成通配符，
// 搜一个 "%" 就能匹配整张表（慢查询，还能借此探测未公开内容是否存在）。
func normalizeSearchKeyword(raw string) (keyword string, term string) {
	// 折叠首尾与内部连续空白：否则 " a  b " 会变成 %a  b%，实际内容里几乎命中不到
	keyword = strings.Join(strings.Fields(raw), " ")
	if keyword == "" {
		return "", ""
	}

	if runes := []rune(keyword); len(runes) > searchKeywordMaxLen {
		keyword = string(runes[:searchKeywordMaxLen])
	}

	// MySQL 默认以 \ 作为 LIKE 转义符：先把 \ 自身转义，再转义 % 与 _
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(keyword)

	return keyword, "%" + escaped + "%"
}

// clampSearchPage - 夹紧分页参数
//
// page 传负数会让 offset 变成负数；limit 传极大值等于把整表拉进内存。
func clampSearchPage(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = searchLimitDefault
	}
	if limit > searchLimitMax {
		limit = searchLimitMax
	}
	return page, limit
}

// parseSearchArgs - 统一解析搜索入口的关键词与分页参数
//
// defaultLimit 可选：全局搜索（all）未传 limit 时使用单独默认值（每类更均衡）。
// ok=false 表示已经写过 400 响应，调用方直接 return 即可。
func (this *Search) parseSearchArgs(ctx *gin.Context, defaultLimit ...int) (keyword string, page, limit int, fields string, ok bool) {
	limitDefault := searchLimitDefault
	if len(defaultLimit) > 0 && defaultLimit[0] > 0 {
		limitDefault = defaultLimit[0]
	}

	params := this.params(ctx, map[string]any{
		"keyword": "",
		"page":    1,
		"limit":   limitDefault,
	})

	keyword, _ = normalizeSearchKeyword(cast.ToString(params["keyword"]))
	if keyword == "" {
		this.json(ctx, nil, facade.Lang(ctx, "搜索关键词不能为空！"), 400)
		return "", 0, 0, "", false
	}

	page, limit = clampSearchPage(cast.ToInt(params["page"]), cast.ToInt(params["limit"]))
	return keyword, page, limit, cast.ToString(params["fields"]), true
}

// escapeSearchHTML - 搜索文本的 HTML 转义
//
// 结果字段会被 `<mark>` 高亮后原样返回给前端（很多主题直接 v-html 渲染），
// 用户内容里的标签必须先转义，否则一条 `<img onerror=...>` 的动态被别人搜到就会执行。
// 转义表与 Mellow 的 escapeHtml 保持一致，前端再做转义时不会出现双重转义。
func escapeSearchHTML(text string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return replacer.Replace(text)
}

// compileHighlightRegexp 编译大小写不敏感的关键词匹配正则（关键词已 HTML 转义后传入）
func compileHighlightRegexp(keyword string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)` + regexp.QuoteMeta(keyword))
}

// highlightKeyword 关键词高亮（大小写不敏感）
//
// 先转义 HTML 再包裹 `<mark>`：返回内容可以安全交给前端 v-html。
// 关键词同样做 HTML 转义后再参与匹配，保证含 `&` / `<` 等字符的关键词能命中转义后的文本。
func (this *Search) highlightKeyword(text string, keyword string) string {
	if text == "" || keyword == "" {
		return escapeSearchHTML(text)
	}

	escapedText := escapeSearchHTML(text)
	escapedKeyword := escapeSearchHTML(keyword)
	if escapedKeyword == "" {
		return escapedText
	}

	re := compileHighlightRegexp(escapedKeyword)
	return re.ReplaceAllString(escapedText, `<mark>$0</mark>`)
}

// findFoldByteIndex 在原串中按大小写不敏感查找关键词，返回原始字节下标（找不到返回 -1）
//
// 用正则的 FindStringIndex 直接在原串定位，避免 strings.ToLower 改变个别 Unicode 字符长度后
// 字节偏移与原文对不上的问题。
func findFoldByteIndex(text, keyword string) int {
	if text == "" || keyword == "" {
		return -1
	}
	re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(keyword))
	loc := re.FindStringIndex(text)
	if len(loc) < 2 {
		return -1
	}
	return loc[0]
}

// 搜索结果「内容预览」用的清理规则（见 cleanSearchText）
var (
	searchHTMLTagRe      = regexp.MustCompile(`<[^>]*>`)
	searchMarkdownImgRe  = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	searchMarkdownLinkRe = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	searchMarkdownLineRe = regexp.MustCompile(`(?m)^\s{0,3}(#{1,6}|>|[-*+]|\d+\.)\s+`)
	// 代码块围栏（含 ```go 这种语言标记）
	searchMarkdownFenceRe = regexp.MustCompile("(?m)^\\s*```.*$")
)

// cleanSearchText - 把正文整理成一段可读纯文本（用于搜索结果的摘要 / 内容预览）
//
// 只做轻量清理：去 HTML 标签、图片与链接语法、代码块围栏、行首 Markdown 标记，最后折叠空白。
// 目的是让「搜索结果里那一段话」看起来像正常文本，而不是一串标记。
func cleanSearchText(text string) string {
	if text == "" {
		return ""
	}

	text = searchHTMLTagRe.ReplaceAllString(text, " ")
	text = searchMarkdownImgRe.ReplaceAllString(text, " ")
	text = searchMarkdownLinkRe.ReplaceAllString(text, "$1")
	text = searchMarkdownFenceRe.ReplaceAllString(text, " ")
	text = searchMarkdownLineRe.ReplaceAllString(text, "")

	return strings.TrimSpace(strings.Join(strings.Fields(text), " "))
}

// searchSnippetWindow - 从原文里截取「关键词附近」的一段窗口
//
// 只是为了让后续的纯文本化（5 次全文正则）与高亮工作在有限的文本上：
// 文章正文动辄几万字，列表 10 条就是 50 次全量正则替换，没有必要。
// size 为关键词前后各保留的字符数（按 rune，不会切坏中文）。
func searchSnippetWindow(content, keyword string, size int) string {
	if content == "" || size <= 0 {
		return content
	}

	runes := []rune(content)
	if len(runes) <= size*2 {
		return content
	}

	index := -1
	if keyword != "" {
		if byteIndex := findFoldByteIndex(content, keyword); byteIndex >= 0 {
			index = len([]rune(content[:byteIndex]))
		}
	}
	if index < 0 {
		// 正文里没出现关键词（命中标题 / 标签）：取开头一段
		return string(runes[:size*2])
	}

	start := index - size
	if start < 0 {
		start = 0
	}
	end := index + size
	if end > len(runes) {
		end = len(runes)
	}

	return string(runes[start:end])
}

// snippetKeyword - 从正文里截取「包含关键词」的一段作为内容预览
//
// 返回的片段已做纯文本化处理，关键词用 <mark> 包裹（前端直接 v-html 展示即可）：
//   - 以关键词为锚点，前后各保留 before / after 个字符（按 rune 切，不会截断中文）；
//   - 截断处补省略号；
//   - 正文里找不到关键词（例如命中标题 / 标签）时，从开头截取。
func (this *Search) snippetKeyword(content string, keyword string, before, after int) string {
	// 先按关键词截窗口，避免对整篇正文做全量清理
	text := cleanSearchText(searchSnippetWindow(content, keyword, 3000))
	if text == "" {
		return ""
	}
	if before <= 0 {
		before = 40
	}
	if after <= 0 {
		after = 100
	}

	runes := []rune(text)
	keyRunes := []rune(keyword)

	// 用字节索引定位，再换算成 rune 索引，避免把多字节字符切坏
	index := -1
	if keyword != "" {
		if byteIndex := findFoldByteIndex(text, keyword); byteIndex >= 0 {
			index = len([]rune(text[:byteIndex]))
		}
	}
	if index < 0 {
		index = 0
	}

	start := index - before
	if start < 0 {
		start = 0
	}
	end := index + len(keyRunes) + after
	if end > len(runes) {
		end = len(runes)
	}

	snippet := this.highlightKeyword(string(runes[start:end]), keyword)
	if start > 0 {
		snippet = "..." + snippet
	}
	if end < len(runes) {
		snippet += "..."
	}

	return snippet
}

// highlightResult 高亮搜索结果中的关键词
func (this *Search) highlightResult(data []map[string]any, keyword string) []map[string]any {
	if keyword == "" {
		return data
	}

	// 需要高亮的字段（这些字段同时会做 HTML 转义，直接输出给前端 v-html 是安全的）
	highlightFields := []string{"title", "content", "abstract", "description", "name", "nickname", "tags", "location"}

	for _, item := range data {
		for _, field := range highlightFields {
			if val, ok := item[field].(string); ok {
				item[field] = this.highlightKeyword(val, keyword)
			}
		}
	}
	return data
}

// searchFieldsWhitelist - 各搜索类型允许被检索的字段白名单
//
// fields 参数来自客户端（如 ?fields=nickname,email），历史上被直接拼进 SQL 的列名位置，
// 既可以用于布尔盲注（如 fields=id），也能探测未授权列（如 fields=password），
// 因此这里只放行白名单内的列，其余一律忽略并回退默认字段。
var searchFieldsWhitelist = map[string][]string{
	"article": {"title", "content", "abstract", "tags"},
	"pages":   {"title", "content", "key"},
	"tags":    {"name", "description"},
	"users":   {"nickname", "email", "description", "title", "user_no"},
	"links":   {"nickname", "description", "url"},
	"moments": {"content", "location"},
}

// pickSearchFields - 从客户端入参中过滤出白名单内的检索字段；结果为空时回退默认字段
func (this *Search) pickSearchFields(kind string, fields []string, def []string) []string {
	if len(fields) == 0 || fields[0] == "" {
		return def
	}

	allow := searchFieldsWhitelist[kind]
	if len(allow) == 0 {
		return def
	}

	var picked []string
	for _, item := range strings.Split(fields[0], ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		for _, ok := range allow {
			if item == ok {
				picked = append(picked, item)
				break
			}
		}
	}

	if len(picked) == 0 {
		return def
	}

	return picked
}

// processSearchResult 处理搜索结果
//
// 响应保留 count / page 字段兼容旧前端：
//   - count 为本页返回条数（后端已去掉全表精确 COUNT）；
//   - page 为当前页码（不再表示总页数）；
//   - has_more 表示后面还有没有下一页。
func (this *Search) processSearchResult(items any, hasMore bool, limit, page int, searchType string, keyword ...string) map[string]interface{} {
	var data []map[string]any

	// 内容预览要从正文里截，这里先把关键词取出来
	word := ""
	if len(keyword) > 0 {
		word = keyword[0]
	}

	switch v := items.(type) {
	case []map[string]any:
		// 检索后端统一返回 map 形态，按 kind 复用同一套字段映射 / 脱敏 / 摘要规则
		data = this.buildSearchDataFromRows(v, searchType, word)
	case []model.Article:
		for _, article := range v {
			// snippet 为「内容预览」：摘要为空时前端会退化成展示这段正文片段。
			// 可见范围：非公开内容不输出正文片段，避免从搜索结果绕过登录 / 积分限制
			snippet := ""
			if model.ScopeNormalize(article.Scope) == model.ScopePublic {
				snippet = this.snippetKeyword(article.Content, word, 40, 100)
			}
			data = append(data, map[string]any{
				"id":             article.Id,
				"title":          article.Title,
				"covers":         article.Covers,
				"abstract":       article.Abstract,
				"snippet":        snippet,
				"create_time":    article.CreateTime,
				"tags":           article.Tags,
				"views":          article.Views,
				"audit":          article.Audit,
				"scope":          model.ScopeNormalize(article.Scope),
				"scope_integral": article.ScopeIntegral,
			})
		}
	case []model.Pages:
		for _, page := range v {
			snippet := ""
			if model.ScopeNormalize(page.Scope) == model.ScopePublic {
				snippet = this.snippetKeyword(page.Content, word, 40, 100)
			}
			data = append(data, map[string]any{
				"id":             page.Id,
				"key":            page.Key,
				"title":          page.Title,
				"snippet":        snippet,
				"create_time":    page.CreateTime,
				"views":          page.Views,
				"audit":          page.Audit,
				"scope":          model.ScopeNormalize(page.Scope),
				"scope_integral": page.ScopeIntegral,
			})
		}
	case []model.Tags:
		for _, tag := range v {
			data = append(data, map[string]any{
				"id":          tag.Id,
				"name":        tag.Name,
				"avatar":      tag.Avatar,
				"description": tag.Description,
			})
		}
	case []model.Users:
		for _, user := range v {
			data = append(data, map[string]any{
				"id": user.Id,
				// 用户号：搜号码时结果里要能显示它，否则用户无法确认找对了人
				"user_no":     user.UserNo,
				"nickname":    user.Nickname,
				"avatar":      user.Avatar,
				"description": user.Description,
				"title":       user.Title,
				"email":       model.HideContact(user.Email),
			})
		}
	case []model.Links:
		for _, link := range v {
			data = append(data, map[string]any{
				"id":          link.Id,
				"nickname":    link.Nickname,
				"avatar":      link.Avatar,
				"description": link.Description,
				"url":         link.Url,
				"audit":       link.Audit,
			})
		}
	case []model.Moments:
		for _, moment := range v {
			// 可见范围：非公开动态不输出正文 / 图片
			content, images := moment.Content, moment.Images
			if model.ScopeNormalize(moment.Scope) != model.ScopePublic {
				content, images = "", ""
			}
			data = append(data, map[string]any{
				"id":             moment.Id,
				"content":        content,
				"images":         images,
				"location":       moment.Location,
				"create_time":    moment.CreateTime,
				"audit":          moment.Audit,
				"status":         moment.Status,
				"scope":          model.ScopeNormalize(moment.Scope),
				"scope_integral": moment.ScopeIntegral,
			})
		}
	}

	// 高亮关键词
	if len(keyword) > 0 && keyword[0] != "" {
		data = this.highlightResult(data, keyword[0])
	}

	// 无结果时也要返回空数组而不是 null：前端直接 .length / v-for 会因 null 报错
	if data == nil {
		data = []map[string]any{}
	}

	if limit < 1 {
		limit = searchLimitDefault
	}
	if page < 1 {
		page = 1
	}

	return map[string]interface{}{
		"data":     data,
		"count":    len(data),
		"page":     page,
		"has_more": hasMore,
		"keyword":  word,
		"type":     searchType,
	}
}

// buildSearchDataFromRows - 把后端返回的 map 行按 kind 映射成搜索结果
//
// 字段与可见范围口径与下方各 []model.XXX 分支完全一致，差异只在数据来源：
// 这里是「后端已查好的行」，那里是「控制器直查出来的结构体」。
func (this *Search) buildSearchDataFromRows(rows []map[string]any, searchType, word string) []map[string]any {
	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		switch searchType {
		case "article":
			snippet := ""
			if model.ScopeNormalize(cast.ToInt(row["scope"])) == model.ScopePublic {
				snippet = this.snippetKeyword(cast.ToString(row["content"]), word, 40, 100)
			}
			data = append(data, map[string]any{
				"id":             cast.ToInt(row["id"]),
				"title":          cast.ToString(row["title"]),
				"covers":         cast.ToString(row["covers"]),
				"abstract":       cast.ToString(row["abstract"]),
				"snippet":        snippet,
				"create_time":    cast.ToInt64(row["create_time"]),
				"tags":           cast.ToString(row["tags"]),
				"views":          cast.ToInt(row["views"]),
				"audit":          cast.ToInt(row["audit"]),
				"scope":          model.ScopeNormalize(cast.ToInt(row["scope"])),
				"scope_integral": cast.ToInt(row["scope_integral"]),
			})
		case "pages":
			snippet := ""
			if model.ScopeNormalize(cast.ToInt(row["scope"])) == model.ScopePublic {
				snippet = this.snippetKeyword(cast.ToString(row["content"]), word, 40, 100)
			}
			data = append(data, map[string]any{
				"id":             cast.ToInt(row["id"]),
				"key":            cast.ToString(row["key"]),
				"title":          cast.ToString(row["title"]),
				"snippet":        snippet,
				"create_time":    cast.ToInt64(row["create_time"]),
				"views":          cast.ToInt(row["views"]),
				"audit":          cast.ToInt(row["audit"]),
				"scope":          model.ScopeNormalize(cast.ToInt(row["scope"])),
				"scope_integral": cast.ToInt(row["scope_integral"]),
			})
		case "tags":
			data = append(data, map[string]any{
				"id":          cast.ToInt(row["id"]),
				"name":        cast.ToString(row["name"]),
				"avatar":      cast.ToString(row["avatar"]),
				"description": cast.ToString(row["description"]),
			})
		case "users":
			data = append(data, map[string]any{
				"id":          cast.ToInt(row["id"]),
				"user_no":     cast.ToInt64(row["user_no"]),
				"nickname":    cast.ToString(row["nickname"]),
				"avatar":      cast.ToString(row["avatar"]),
				"description": cast.ToString(row["description"]),
				"title":       cast.ToString(row["title"]),
				"email":       model.HideContact(cast.ToString(row["email"])),
			})
		case "links":
			data = append(data, map[string]any{
				"id":          cast.ToInt(row["id"]),
				"nickname":    cast.ToString(row["nickname"]),
				"avatar":      cast.ToString(row["avatar"]),
				"description": cast.ToString(row["description"]),
				"url":         cast.ToString(row["url"]),
				"audit":       cast.ToInt(row["audit"]),
			})
		case "moments":
			content, images := cast.ToString(row["content"]), cast.ToString(row["images"])
			if model.ScopeNormalize(cast.ToInt(row["scope"])) != model.ScopePublic {
				content, images = "", ""
			}
			data = append(data, map[string]any{
				"id":             cast.ToInt(row["id"]),
				"content":        content,
				"images":         images,
				"location":       cast.ToString(row["location"]),
				"create_time":    cast.ToInt64(row["create_time"]),
				"audit":          cast.ToInt(row["audit"]),
				"status":         cast.ToInt(row["status"]),
				"scope":          model.ScopeNormalize(cast.ToInt(row["scope"])),
				"scope_integral": cast.ToInt(row["scope_integral"]),
			})
		}
	}
	return data
}

// IGET - GET请求本体
func (this *Search) IGET(ctx *gin.Context) {
	// 转小写
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"article": this.article,
		"pages":   this.pages,
		"tags":    this.tags,
		"users":   this.users,
		"links":   this.links,
		"moments": this.moments,
		"all":     this.all,
	}
	// 搜索专用保护（按 IP 限速 + 全局并发上限），仅对真实搜索方法生效；
	// 未知方法仍走原来的 405，不消耗搜索额度。
	if _, ok := allow[method]; ok {
		release, admitted := this.searchGuard(ctx)
		if !admitted {
			return
		}
		defer release()
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
}

// IPOST - POST请求本体
func (this *Search) IPOST(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "搜索控制器不支持POST请求"), 405)
}

// IPUT - PUT请求本体
func (this *Search) IPUT(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "搜索控制器不支持PUT请求"), 405)
}

// IDEL - DELETE请求本体
func (this *Search) IDEL(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "搜索控制器不支持DELETE请求"), 405)
}

// INDEX - 搜索首页
func (this *Search) INDEX(ctx *gin.Context) {
	this.json(ctx, map[string]interface{}{
		"message": "搜索控制器首页",
		"version": "1.0.0",
		"endpoints": map[string]string{
			"global":  "/api/search/all?keyword=关键词",
			"article": "/api/search/article?keyword=关键词",
			"pages":   "/api/search/pages?keyword=关键词",
			"tags":    "/api/search/tags?keyword=关键词",
			"users":   "/api/search/users?keyword=关键词",
			"links":   "/api/search/links?keyword=关键词",
			"moments": "/api/search/moments?keyword=关键词",
		},
	}, facade.Lang(ctx, "搜索控制器首页"), 200)
}

// article - 文章搜索
func (this *Search) article(ctx *gin.Context) {
	keyword, page, limit, fields, ok := this.parseSearchArgs(ctx)
	if !ok {
		return
	}

	result := this.searchArticle(keyword, page, limit, fields)
	this.json(ctx, result, facade.Lang(ctx, "搜索成功！"), 200)
}

// pages - 页面搜索
func (this *Search) pages(ctx *gin.Context) {
	keyword, page, limit, fields, ok := this.parseSearchArgs(ctx)
	if !ok {
		return
	}

	result := this.searchPages(keyword, page, limit, fields)
	this.json(ctx, result, facade.Lang(ctx, "搜索成功！"), 200)
}

// tags - 标签搜索
func (this *Search) tags(ctx *gin.Context) {
	keyword, page, limit, fields, ok := this.parseSearchArgs(ctx)
	if !ok {
		return
	}

	result := this.searchTags(keyword, page, limit, fields)
	this.json(ctx, result, facade.Lang(ctx, "搜索成功！"), 200)
}

// users - 用户搜索
func (this *Search) users(ctx *gin.Context) {
	keyword, page, limit, fields, ok := this.parseSearchArgs(ctx)
	if !ok {
		return
	}

	result := this.searchUsers(keyword, page, limit, fields)
	this.json(ctx, result, facade.Lang(ctx, "搜索成功！"), 200)
}

// links - 友链搜索
func (this *Search) links(ctx *gin.Context) {
	keyword, page, limit, fields, ok := this.parseSearchArgs(ctx)
	if !ok {
		return
	}

	result := this.searchLinks(keyword, page, limit, fields)
	this.json(ctx, result, facade.Lang(ctx, "搜索成功！"), 200)
}

// moments - 动态搜索
func (this *Search) moments(ctx *gin.Context) {
	keyword, page, limit, fields, ok := this.parseSearchArgs(ctx)
	if !ok {
		return
	}

	result := this.searchMoments(keyword, page, limit, fields)
	this.json(ctx, result, facade.Lang(ctx, "搜索成功！"), 200)
}

// all - 全局搜索（未传 limit 时用更均衡的默认值 30，每类 5 条）
func (this *Search) all(ctx *gin.Context) {
	keyword, page, limit, _, ok := this.parseSearchArgs(ctx, searchAllDefaultLimit)
	if !ok {
		return
	}

	result := this.searchAll(keyword, page, limit)
	this.json(ctx, result, facade.Lang(ctx, "搜索成功！"), 200)
}

// searchArticle - 搜索文章
//
// 只搜「已发布 + 已通过审核」：草稿（status=0）不该出现在前台搜索结果里。
func (this *Search) searchArticle(keyword string, page, limit int, fields ...string) map[string]interface{} {
	word, term := normalizeSearchKeyword(keyword)
	searchFields := this.pickSearchFields("article", fields, []string{"title", "content", "abstract", "tags"})

	return this.cachedSearch("article", word, searchFields, page, limit, func(ctx context.Context) (map[string]interface{}, bool) {
		rows, hasMore, err := facade.Current().Search(ctx, "article", term, searchFields, map[string]any{"audit": 1, "status": 1}, "create_time desc", page, limit)
		if err != nil {
			this.logSearchError("article", err)
			return this.processSearchResult([]map[string]any{}, false, limit, page, "article", word), false
		}
		return this.processSearchResult(rows, hasMore, limit, page, "article", word), true
	})
}

// searchPages - 搜索独立页面（独立页面没有草稿概念，只看审核状态）
func (this *Search) searchPages(keyword string, page, limit int, fields ...string) map[string]interface{} {
	word, term := normalizeSearchKeyword(keyword)
	searchFields := this.pickSearchFields("pages", fields, []string{"title", "content", "key"})

	return this.cachedSearch("pages", word, searchFields, page, limit, func(ctx context.Context) (map[string]interface{}, bool) {
		rows, hasMore, err := facade.Current().Search(ctx, "pages", term, searchFields, map[string]any{"audit": 1}, "create_time desc", page, limit)
		if err != nil {
			this.logSearchError("pages", err)
			return this.processSearchResult([]map[string]any{}, false, limit, page, "pages", word), false
		}
		return this.processSearchResult(rows, hasMore, limit, page, "pages", word), true
	})
}

// searchTags - 搜索标签
func (this *Search) searchTags(keyword string, page, limit int, fields ...string) map[string]interface{} {
	word, term := normalizeSearchKeyword(keyword)
	searchFields := this.pickSearchFields("tags", fields, []string{"name", "description"})

	return this.cachedSearch("tags", word, searchFields, page, limit, func(ctx context.Context) (map[string]interface{}, bool) {
		rows, hasMore, err := facade.Current().Search(ctx, "tags", term, searchFields, nil, "create_time desc", page, limit)
		if err != nil {
			this.logSearchError("tags", err)
			return this.processSearchResult([]map[string]any{}, false, limit, page, "tags", word), false
		}
		return this.processSearchResult(rows, hasMore, limit, page, "tags", word), true
	})
}

// searchUsers - 搜索用户
//
// status = 0 只搜正常账号：被封禁 / 冻结的用户不该在公开搜索里出现。
// email 命中结果在输出侧仍做脱敏（processSearchResult）。
//
// 用户号（user_no）只在「关键词是 6 位以上纯数字」时才参与匹配：
// 它是 10 位号码，若一直挂在 LIKE 里，搜「1」会把半个站的人翻出来。
func (this *Search) searchUsers(keyword string, page, limit int, fields ...string) map[string]interface{} {
	word, term := normalizeSearchKeyword(keyword)

	// 用原始关键词判断是否用户号：term 是带 % 的 LIKE 模式串，永远不可能是纯数字
	numericQuery := isUserNoQuery(word)
	defaults := []string{"nickname", "email", "description", "title"}
	if numericQuery {
		defaults = append(defaults, "user_no")
	}
	searchFields := this.pickSearchFields("users", fields, defaults)

	// 客户端显式传 fields=user_no 也不能绕过「仅纯数字才搜用户号」的限制：
	// 非数字查询一律移除 user_no，移除后为空则回退默认字段。
	if !numericQuery {
		searchFields = withoutSearchField(searchFields, "user_no")
		if len(searchFields) == 0 {
			searchFields = []string{"nickname", "email", "description", "title"}
		}
	}

	return this.cachedSearch("users", word, searchFields, page, limit, func(ctx context.Context) (map[string]interface{}, bool) {
		rows, hasMore, err := facade.Current().Search(ctx, "users", term, searchFields, map[string]any{"status": 0}, "create_time desc", page, limit)
		if err != nil {
			this.logSearchError("users", err)
			return this.processSearchResult([]map[string]any{}, false, limit, page, "users", word), false
		}
		return this.processSearchResult(rows, hasMore, limit, page, "users", word), true
	})
}

// withoutSearchField 从字段列表里移除指定列（保持原顺序）
func withoutSearchField(fields []string, target string) []string {
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		if field != target {
			result = append(result, field)
		}
	}
	return result
}

// logSearchError 记录搜索后端失败（响应仍按旧行为返回空结果，但不再静默吞掉）
func (this *Search) logSearchError(kind string, err error) {
	facade.Log.Error(map[string]any{
		"kind":  kind,
		"error": err.Error(),
	}, "搜索查询失败")
}

// isUserNoQuery - 关键词像不像用户号：6 ~ 12 位纯数字
//
// 上限留到 12 是为了容忍用户多输入/少输入一两位时的粘贴误差，
// 实际号码固定 10 位（1000000000 + id）。
func isUserNoQuery(term string) bool {
	if len(term) < 6 || len(term) > 12 {
		return false
	}
	for _, char := range term {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

// searchLinks - 搜索友链
func (this *Search) searchLinks(keyword string, page, limit int, fields ...string) map[string]interface{} {
	word, term := normalizeSearchKeyword(keyword)
	searchFields := this.pickSearchFields("links", fields, []string{"nickname", "description", "url"})

	return this.cachedSearch("links", word, searchFields, page, limit, func(ctx context.Context) (map[string]interface{}, bool) {
		rows, hasMore, err := facade.Current().Search(ctx, "links", term, searchFields, map[string]any{"audit": 1}, "create_time desc", page, limit)
		if err != nil {
			this.logSearchError("links", err)
			return this.processSearchResult([]map[string]any{}, false, limit, page, "links", word), false
		}
		return this.processSearchResult(rows, hasMore, limit, page, "links", word), true
	})
}

// searchMoments - 搜索动态
//
// audit = 1 且 status = 1：草稿（status=0）和待审核内容都不该出现在公开搜索结果里。
func (this *Search) searchMoments(keyword string, page, limit int, fields ...string) map[string]interface{} {
	word, term := normalizeSearchKeyword(keyword)
	searchFields := this.pickSearchFields("moments", fields, []string{"content", "location"})

	return this.cachedSearch("moments", word, searchFields, page, limit, func(ctx context.Context) (map[string]interface{}, bool) {
		rows, hasMore, err := facade.Current().Search(ctx, "moments", term, searchFields, map[string]any{"audit": 1, "status": 1}, "create_time desc", page, limit)
		if err != nil {
			this.logSearchError("moments", err)
			return this.processSearchResult([]map[string]any{}, false, limit, page, "moments", word), false
		}
		return this.processSearchResult(rows, hasMore, limit, page, "moments", word), true
	})
}

// searchAll - 全局搜索
//
// 各类型结果分别走缓存；相同子查询的并发请求会通过 cachedSearch 合并为一次数据库查询。
// 本方法内部按顺序逐个类型查询（不并发）：避免一次全局搜索同时占用 6 个数据库连接。
// total 为本次各类型返回条数之和（不再做全表 COUNT）。
func (this *Search) searchAll(keyword string, page, limit int) map[string]interface{} {
	perTypeLimit := limit / 6
	if perTypeLimit < 1 {
		perTypeLimit = 1
	}

	articleResult := this.searchArticle(keyword, page, perTypeLimit)
	pagesResult := this.searchPages(keyword, page, perTypeLimit)
	tagsResult := this.searchTags(keyword, page, perTypeLimit)
	usersResult := this.searchUsers(keyword, page, perTypeLimit)
	linksResult := this.searchLinks(keyword, page, perTypeLimit)
	momentsResult := this.searchMoments(keyword, page, perTypeLimit)

	results := []map[string]interface{}{
		articleResult, pagesResult, tagsResult, usersResult, linksResult, momentsResult,
	}
	total := cast.ToInt64(0)
	hasMore := false
	for _, item := range results {
		total += cast.ToInt64(item["count"])
		if cast.ToBool(item["has_more"]) {
			hasMore = true
		}
	}

	return map[string]interface{}{
		"article":  articleResult,
		"pages":    pagesResult,
		"tags":     tagsResult,
		"users":    usersResult,
		"links":    linksResult,
		"moments":  momentsResult,
		"total":    total,
		"has_more": hasMore,
		"keyword":  keyword,
		"type":     "all",
	}
}
