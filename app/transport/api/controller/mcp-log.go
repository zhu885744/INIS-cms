package controller

import (
	"strings"

	"inis/app/facade"
	"inis/app/model"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

/**
 * McpLog - MCP 工具调用日志（后台「查看日志」页的数据源）
 *
 * GET    mcp-log/all     调用记录（tool / uid / status / keyword / 时间范围 + 分页）
 * GET    mcp-log/count   调用记录总数
 * GET    mcp-log/stats   概览统计（总数 / 成功 / 失败 / 平均耗时 / 热门工具）
 * DELETE mcp-log/remove  删除指定记录
 * DELETE mcp-log/clear   清空全部记录
 *
 * 日志由 app/service/mcp/tools.go 的 callTool 落库（见 app/model/mcp_call_log.go）；
 * 所有接口均需后台权限点，普通用户不可读取。
 */
type McpLog struct {
	base
}

const (
	mcpLogDefaultLimit = 20
	mcpLogMaxLimit     = 100
	mcpLogMaxPage      = 1000
)

func (this *McpLog) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"all":   this.all,
		"count": this.count,
		"stats": this.stats,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *McpLog) IPOST(ctx *gin.Context) { this.readonly(ctx) }
func (this *McpLog) IPUT(ctx *gin.Context)  { this.readonly(ctx) }

func (this *McpLog) IDEL(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"remove": this.remove,
		"clear":  this.clear,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *McpLog) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

func (this *McpLog) readonly(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "日志为只读数据，不支持该操作！"), 405)
}

func (this *McpLog) permitOr403(ctx *gin.Context) bool {
	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return false
	}
	return true
}

// buildQuery - 按筛选参数构造查询（逐项走参数化条件，不拼接原始 SQL）
func (this *McpLog) buildQuery(params map[string]any) *facade.ModelStruct {
	// 列表查询必须用切片 dest，否则 Count 正常而 Select 返回空列表
	query := facade.DB.Model(&[]model.McpCallLog{})

	if tool := strings.TrimSpace(cast.ToString(params["tool"])); tool != "" {
		query = query.Where("tool", tool)
	}
	if uid := cast.ToInt(params["uid"]); uid > 0 {
		query = query.Where("uid", uid)
	}
	switch strings.TrimSpace(cast.ToString(params["status"])) {
	case "success":
		query = query.Where("code >= ? AND code < ?", 200, 300)
	case "failed":
		query = query.Where("(code < ? OR code >= ?)", 200, 300)
	}
	if start := cast.ToInt64(params["start_time"]); start > 0 {
		query = query.Where("create_time", ">=", start)
	}
	if end := cast.ToInt64(params["end_time"]); end > 0 {
		query = query.Where("create_time", "<=", end)
	}
	// 关键字搜账号 / 工具 / IP / 错误摘要；去掉管道符避免破坏 ILike 的 "字段|值" 语法
	if keyword := strings.ReplaceAll(strings.TrimSpace(cast.ToString(params["keyword"])), "|", ""); keyword != "" {
		query = query.ILike(map[string]any{
			"keyword": []string{"account|" + keyword, "tool|" + keyword, "ip|" + keyword, "error|" + keyword},
		})
	}
	return query
}

func (this *McpLog) mcpPage(raw any) int {
	page := cast.ToInt(raw)
	if page < 1 {
		return 1
	}
	if page > mcpLogMaxPage {
		return mcpLogMaxPage
	}
	return page
}

func (this *McpLog) mcpLimit(raw any) int {
	limit := cast.ToInt(raw)
	if limit <= 0 {
		return mcpLogDefaultLimit
	}
	if limit > mcpLogMaxLimit {
		return mcpLogMaxLimit
	}
	return limit
}

// all - 调用记录列表（默认最新在前）
func (this *McpLog) all(ctx *gin.Context) {
	if !this.permitOr403(ctx) {
		return
	}
	params := this.params(ctx)
	page := this.mcpPage(params["page"])
	limit := this.mcpLimit(params["limit"])

	query := this.buildQuery(params)
	count, _ := query.Count()
	items, _ := query.Order("id DESC").Limit(limit).Page(page).Select()

	this.json(ctx, gin.H{
		"list":  items,
		"total": count,
		"page":  page,
		"limit": limit,
	}, facade.Lang(ctx, "查询成功！"), 200)
}

// count - 调用记录数量
func (this *McpLog) count(ctx *gin.Context) {
	if !this.permitOr403(ctx) {
		return
	}
	count, _ := this.buildQuery(this.params(ctx)).Count()
	this.json(ctx, count, facade.Lang(ctx, "查询成功！"), 200)
}

// stats - 概览统计
func (this *McpLog) stats(ctx *gin.Context) {
	if !this.permitOr403(ctx) {
		return
	}
	this.json(ctx, model.McpCallLogStats(), facade.Lang(ctx, "查询成功！"), 200)
}

// remove - 删除指定日志（彻底删除，不进回收站）
func (this *McpLog) remove(ctx *gin.Context) {
	if !this.permitOr403(ctx) {
		return
	}
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])
	if len(ids) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}
	if _, err := facade.DB.Model(&model.McpCallLog{}).WhereIn("id", ids).Force().Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}
	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

// clear - 清空全部调用日志
func (this *McpLog) clear(ctx *gin.Context) {
	if !this.permitOr403(ctx) {
		return
	}
	if _, err := facade.DB.Model(&model.McpCallLog{}).Force().Delete(); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "清空失败！"), 400)
		return
	}
	this.json(ctx, nil, facade.Lang(ctx, "清空成功！"), 200)
}
