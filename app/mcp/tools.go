package mcp

import (
	"encoding/json"
	"fmt"
	"inis/app/facade"
	"inis/app/model"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

/**
 * MCP 内容读写工具清单
 *
 * 每个工具声明严格 inputSchema（additionalProperties: false），调用时只把白名单字段
 * 透传给站内控制器，避免模型通过额外参数篡改 uid / from_uid / 权限相关字段。
 */

type toolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`

	method   string
	resource string
	action   string
	fields   []string
	dynamic  bool // 通用控制器代理工具：<resource>_api
	catalog  bool // 接口目录工具：site_api_catalog
}

func str(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func num(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func arr(desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc}
}

func schema(props map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{
		"type":                 "object",
		"properties":           props,
		"required":             required,
		"additionalProperties": false,
	}
}

func mergeProps(base map[string]any, extra map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(extra))
	for key, val := range base {
		out[key] = val
	}
	for key, val := range extra {
		out[key] = val
	}
	return out
}

var (
	paginationProps = map[string]any{
		"page":  num("页码，从 1 开始，默认 1"),
		"limit": num("每页条数，默认 10，最大 50"),
	}
	idProp  = map[string]any{"id": num("内容 ID")}
	idsProp = map[string]any{"ids": arr("内容 ID 数组，如 [1, 2]")}
)

var curatedTools = []toolSpec{
	// ---------- 只读查询 ----------
	{
		Name:        "content_search",
		Description: "全站内容搜索，可搜文章、页面、动态、标签、用户、友链；返回命中列表与总数。",
		InputSchema: schema(map[string]any{
			"keyword": str("搜索关键词"),
			"type":    str("搜索类型：all / article / pages / moments / tags / users / links"),
			"page":    paginationProps["page"],
			"limit":   paginationProps["limit"],
		}, "keyword"),
		method: "GET", resource: "search", action: "all",
		fields: []string{"keyword", "type", "page", "limit"},
	},
	{
		Name:        "article_list",
		Description: "查询文章列表，支持关键词、作者、审核状态、分类筛选与分页。",
		InputSchema: schema(mergeProps(paginationProps, map[string]any{
			"keyword":     str("标题 / 摘要关键词"),
			"uid":         num("作者用户 ID"),
			"audit":       num("审核状态：0待审 1通过 2驳回 3复审中"),
			"status":      num("发布状态：0草稿 1发布"),
			"category_id": num("文章分类 ID"),
			"order":       str("排序，如 create_time desc"),
		})),
		method: "GET", resource: "article", action: "all",
		fields: []string{"page", "limit", "keyword", "uid", "audit", "status", "category_id", "order"},
	},
	{
		Name:        "article_get",
		Description: "按 ID 获取文章详情（含标题、正文、封面、标签、审核状态与作者信息）。",
		InputSchema: schema(idProp, "id"),
		method:      "GET", resource: "article", action: "one",
		fields: []string{"id"},
	},
	{
		Name:        "moment_list",
		Description: "查询动态列表，支持关键词、作者、审核状态与分页。",
		InputSchema: schema(mergeProps(paginationProps, map[string]any{
			"keyword": str("动态内容关键词"),
			"uid":     num("作者用户 ID"),
			"audit":   num("审核状态：0待审 1通过 2驳回 3复审中"),
			"order":   str("排序，如 create_time desc"),
		})),
		method: "GET", resource: "moments", action: "all",
		fields: []string{"page", "limit", "keyword", "uid", "audit", "order"},
	},
	{
		Name:        "moment_get",
		Description: "按 ID 获取动态详情（含正文、图片列表、审核状态与作者信息）。",
		InputSchema: schema(idProp, "id"),
		method:      "GET", resource: "moments", action: "one",
		fields: []string{"id"},
	},
	{
		Name:        "comment_list",
		Description: "查询评论列表，可按所属内容、评论者或审核状态筛选。",
		InputSchema: schema(mergeProps(paginationProps, map[string]any{
			"bind_type": str("所属内容类型：article / moments / pages"),
			"bind_id":   num("所属内容 ID"),
			"uid":       num("评论者用户 ID"),
			"audit":     num("审核状态"),
			"pid":       num("父评论 ID"),
		})),
		method: "GET", resource: "comment", action: "all",
		fields: []string{"page", "limit", "bind_type", "bind_id", "uid", "audit", "pid"},
	},
	{
		Name:        "comment_get",
		Description: "按 ID 获取评论详情。",
		InputSchema: schema(idProp, "id"),
		method:      "GET", resource: "comment", action: "one",
		fields: []string{"id"},
	},
	{
		Name:        "page_list",
		Description: "查询独立页面列表，支持关键词与审核状态筛选。",
		InputSchema: schema(mergeProps(paginationProps, map[string]any{
			"keyword": str("标题 / key 关键词"),
			"audit":   num("审核状态"),
		})),
		method: "GET", resource: "pages", action: "all",
		fields: []string{"page", "limit", "keyword", "audit"},
	},
	{
		Name:        "page_get",
		Description: "按 ID 获取独立页面详情。",
		InputSchema: schema(idProp, "id"),
		method:      "GET", resource: "pages", action: "one",
		fields: []string{"id"},
	},

	// ---------- 内容写入 ----------
	{
		Name:        "article_save",
		Description: "新建或更新文章。不传 id 为新建，传 id 为更新；仅作者本人或管理员可更新他人文章。审核状态 audit 仅管理员可设置。",
		InputSchema: schema(map[string]any{
			"id":       num("文章 ID；更新时必填"),
			"title":    str("文章标题"),
			"content":  str("文章正文（Markdown / HTML，取决于站点编辑器设置）"),
			"abstract": str("文章摘要，留空则自动截取"),
			"covers":   str("封面图地址，多张用逗号分隔"),
			"tags":     str("标签，逗号分隔"),
			"group":    num("文章分类 ID"),
			"status":   num("发布状态：0草稿 1发布；默认 1"),
			"audit":    num("审核状态，仅管理员可用：0待审 1通过 2驳回 3复审中"),
			"reason":   str("审核驳回原因，仅管理员可用"),
		}, "title", "content"),
		method: "POST", resource: "article", action: "save",
		fields: []string{"id", "title", "content", "abstract", "covers", "tags", "group", "status", "audit", "reason"},
	},
	{
		Name:        "article_remove",
		Description: "软删除文章（移入回收站），随后清理内容与搜索缓存。",
		InputSchema: schema(idsProp, "ids"),
		method:      "DELETE", resource: "article", action: "remove",
		fields: []string{"ids"},
	},
	{
		Name:        "article_audit",
		Description: "审核文章（仅具备审核权限的管理员可用）：设置审核状态与驳回原因，并触发审核通知与 @ 提及补发。",
		InputSchema: schema(map[string]any{
			"id":     num("文章 ID"),
			"audit":  num("审核状态：0待审 1通过 2驳回 3复审中"),
			"reason": str("驳回原因，audit=2 时建议填写"),
		}, "id", "audit"),
		method: "PUT", resource: "article", action: "update",
		fields: []string{"id", "audit", "reason"},
	},
	{
		Name:        "moment_save",
		Description: "新建或更新动态。不传 id 为新建，传 id 为更新。",
		InputSchema: schema(map[string]any{
			"id":      num("动态 ID；更新时必填"),
			"content": str("动态正文"),
			"images":  str("图片地址，逗号分隔"),
			"status":  num("发布状态：0草稿 1发布"),
		}, "content"),
		method: "POST", resource: "moments", action: "save",
		fields: []string{"id", "content", "images", "status"},
	},
	{
		Name:        "moment_remove",
		Description: "软删除动态（移入回收站），随后清理内容与搜索缓存。",
		InputSchema: schema(idsProp, "ids"),
		method:      "DELETE", resource: "moments", action: "remove",
		fields: []string{"ids"},
	},
	{
		Name:        "comment_save",
		Description: "发表或编辑评论，需指定所属内容类型与 ID；支持回复已有评论（pid）。",
		InputSchema: schema(map[string]any{
			"id":        num("评论 ID；编辑时必填"),
			"content":   str("评论内容"),
			"bind_type": str("所属内容类型：article / moments / pages"),
			"bind_id":   num("所属内容 ID"),
			"pid":       num("父评论 ID，回复时填写"),
			"images":    str("评论图片地址"),
		}, "content"),
		method: "POST", resource: "comment", action: "save",
		fields: []string{"id", "content", "bind_type", "bind_id", "pid", "images"},
	},
	{
		Name:        "comment_remove",
		Description: "软删除评论（移入回收站）。",
		InputSchema: schema(idsProp, "ids"),
		method:      "DELETE", resource: "comment", action: "remove",
		fields: []string{"ids"},
	},
	{
		Name:        "page_save",
		Description: "新建或更新独立页面。不传 id 为新建，传 id 为更新。",
		InputSchema: schema(map[string]any{
			"id":      num("页面 ID；更新时必填"),
			"key":     str("页面路由 key（新建时可自动生成）"),
			"title":   str("页面标题"),
			"content": str("页面正文"),
			"tags":    str("标签，逗号分隔"),
			"status":  num("发布状态：0草稿 1发布"),
		}, "title", "content"),
		method: "POST", resource: "pages", action: "save",
		fields: []string{"id", "key", "title", "content", "tags", "status"},
	},
	{
		Name:        "page_remove",
		Description: "软删除独立页面（移入回收站）。",
		InputSchema: schema(idsProp, "ids"),
		method:      "DELETE", resource: "pages", action: "remove",
		fields: []string{"ids"},
	},
}

// tools - 精细内容工具 + 自动生成的全站控制器工具
var tools = append(curatedTools, dynamicTools()...)

func findTool(name string) (toolSpec, bool) {
	for _, item := range tools {
		if item.Name == name {
			return item, true
		}
	}
	return toolSpec{}, false
}

// validateArguments - 只做轻量结构校验；业务字段合法性仍由站内控制器负责
func validateArguments(tool toolSpec, args map[string]any) error {
	required, _ := tool.InputSchema["required"].([]string)
	for _, key := range required {
		if _, ok := args[key]; !ok {
			return fmt.Errorf("缺少必填参数：%s", key)
		}
	}
	for key, val := range args {
		if !containsString(tool.fields, key) {
			return fmt.Errorf("不支持的参数：%s", key)
		}
		if val == nil {
			continue
		}
		prop, ok := tool.InputSchema["properties"].(map[string]any)[key].(map[string]any)
		if !ok {
			continue
		}
		switch prop["type"] {
		case "integer":
			if cast.ToInt(val) == 0 && cast.ToString(val) != "0" {
				return fmt.Errorf("参数 %s 必须是整数", key)
			}
		case "string":
			if _, ok := val.(string); !ok {
				return fmt.Errorf("参数 %s 必须是字符串", key)
			}
			if limit := cast.ToInt(prop["maxLength"]); limit > 0 && len([]rune(cast.ToString(val))) > limit {
				return fmt.Errorf("参数 %s 超过最大长度 %d", key, limit)
			}
		case "array":
			switch val.(type) {
			case []any, []int, []string:
			default:
				return fmt.Errorf("参数 %s 必须是数组", key)
			}
		case "object":
			if _, ok := val.(map[string]any); !ok {
				return fmt.Errorf("参数 %s 必须是对象", key)
			}
		}
	}
	// 列表查询统一收紧上限，避免单次拉全表
	if _, ok := args["limit"]; ok {
		if cast.ToInt(args["limit"]) > 50 {
			args["limit"] = 50
		}
	}
	return nil
}

// 列表工具的扁平筛选字段 → 站内通用 where 字段名
// 站内 article / moments / pages 的 all 接口只识别 where / like 等通用查询参数，
// 直接把扁平字段透传会被静默忽略（表现为筛选完全不生效）。
var listWhereFields = map[string]map[string]string{
	"article_list": {"uid": "uid", "audit": "audit", "status": "status"},
	"moment_list":  {"uid": "uid", "audit": "audit"},
	"page_list":    {"audit": "audit"},
}

// 列表工具的 keyword → 站内通用 like 字段（任意字段模糊匹配，OR 连接）
var listLikeFields = map[string][]string{
	"article_list": {"title", "abstract"},
	"moment_list":  {"content"},
	"page_list":    {"title", "key"},
}

// toolAction - 按参数决定实际调用的站内方法（如搜索类型）
func toolAction(tool toolSpec, args map[string]any) string {
	if tool.Name == "content_search" {
		switch cast.ToString(args["type"]) {
		case "article", "pages", "moments", "tags", "users", "links":
			return cast.ToString(args["type"])
		}
		return "all"
	}
	return tool.action
}

func filterArguments(tool toolSpec, args map[string]any) map[string]any {
	result := make(map[string]any, len(args))
	where := make(map[string]any)
	var like []string

	for _, key := range tool.fields {
		val, ok := args[key]
		if !ok || val == nil {
			continue
		}
		// 扁平筛选字段翻译成 where / like，不直接透传
		if fields, mapped := listWhereFields[tool.Name]; mapped {
			if column, exists := fields[key]; exists {
				where[column] = val
				continue
			}
			if key == "category_id" && tool.Name == "article_list" {
				// 文章分类存为 |1|2| 形式，用 $like 匹配包含该分类的文章
				where["group"] = map[string]any{"$like": fmt.Sprintf("%%|%d|%%", cast.ToInt(val))}
				continue
			}
		}
		if columns, mapped := listLikeFields[tool.Name]; mapped && key == "keyword" {
			word := strings.TrimSpace(cast.ToString(val))
			if word != "" {
				for _, column := range columns {
					like = append(like, column+"|"+word)
				}
			}
			continue
		}
		if tool.Name == "content_search" && key == "type" {
			continue
		}
		result[key] = val
	}
	if len(where) > 0 {
		result["where"] = where
	}
	if len(like) > 0 {
		result["like"] = like
	}
	// 列表工具给一个稳定的默认分页
	if strings.HasSuffix(tool.Name, "_list") || tool.Name == "content_search" {
		if _, ok := result["page"]; !ok {
			result["page"] = 1
		}
		if _, ok := result["limit"]; !ok {
			result["limit"] = 10
		}
	}
	return result
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

// callTool - 执行工具并返回 MCP 工具结果（不抛出 JSON-RPC 错误，业务失败以 isError 呈现）
func callTool(parent *gin.Context, user map[string]any, name string, args map[string]any) map[string]any {
	start := time.Now()
	uid := cast.ToInt(user["id"])
	account := cast.ToString(user["account"])
	ip := parent.ClientIP()
	code := 500
	errMsg := ""
	argsJSON := ""

	// 无论工具是否存在、参数校验是否通过都落一条结构化调用日志，供后台排查
	defer func() {
		model.RecordMcpCallLog(uid, account, name, argsJSON, code, time.Since(start).Milliseconds(), ip, errMsg)
	}()

	tool, ok := findTool(name)
	if !ok {
		errMsg = "未知工具：" + name
		return toolError(errMsg)
	}
	if args == nil {
		args = map[string]any{}
	}
	if err := validateArguments(tool, args); err != nil {
		errMsg = err.Error()
		return toolError(errMsg)
	}

	if raw, e := json.Marshal(args); e == nil {
		argsJSON = string(raw)
	}
	if tool.catalog {
		code = 200
		return toolJSON(catalogResult(args))
	}

	method, resource, action, filtered := resolveToolCall(tool, args)
	if method == "" || action == "" {
		errMsg = "未知接口方法：" + tool.Name
		return toolError(errMsg)
	}
	resp, err := invokeAPI(parent, user, method, resource, action, filtered)
	code = resp.Code
	errMsg = errString(err)
	if errMsg == "" && (resp.Code < 200 || resp.Code >= 300) {
		errMsg = cast.ToString(resp.Msg)
	}
	facade.Log.Info(map[string]any{
		"tool":  name,
		"uid":   uid,
		"ip":    ip,
		"code":  code,
		"error": errMsg,
	}, "MCP 工具调用")

	if err != nil {
		return toolError(err.Error())
	}
	result := map[string]any{
		"content": []map[string]any{{"type": "text", "text": responseText(resp)}},
	}
	if resp.Code < 200 || resp.Code >= 300 {
		result["isError"] = true
	}
	return result
}

func toolError(message string) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": message}},
		"isError": true,
	}
}

func toolJSON(payload any) map[string]any {
	raw, err := json.Marshal(payload)
	if err != nil {
		return toolError(err.Error())
	}
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": truncateResponseText(string(raw))}},
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
