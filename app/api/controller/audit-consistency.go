package controller

import (
	"strings"

	"github.com/gin-gonic/gin"

	"inis/app/facade"
)

// ============================== 多实例一致性审计（只读） ==============================
//
// 展示 session / 验证码 / 限流 / 在线状态等 key 在缓存与进程内存之间的分布，
// 帮助判断当前部署是否真的跨实例一致。数据全部来自 facade.Consistency 的只读快照，
// 本控制器不读写任何缓存键。

type AuditConsistency struct {
	base
}

// IGET - 快照 / 驱动查询
func (this *AuditConsistency) IGET(ctx *gin.Context) {
	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限！"), 403)
		return
	}

	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"snapshot": this.snapshot,
		"driver":   this.driver,
	}

	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

// IPOST / IPUT / IDEL - 审计为只读数据
func (this *AuditConsistency) IPOST(ctx *gin.Context) { this.readonly(ctx) }
func (this *AuditConsistency) IPUT(ctx *gin.Context)  { this.readonly(ctx) }
func (this *AuditConsistency) IDEL(ctx *gin.Context)  { this.readonly(ctx) }

func (this *AuditConsistency) readonly(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "一致性审计为只读数据，不支持该操作！"), 405)
}

func (this *AuditConsistency) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

// snapshot - 各类状态的分布快照（key 前缀 / 是否跨实例 / 滞后窗口说明）
func (this *AuditConsistency) snapshot(ctx *gin.Context) {
	this.json(ctx, facade.Consistency.Snapshot(), facade.Lang(ctx, "查询成功！"), 200)
}

// driver - 当前缓存驱动与是否分布式
func (this *AuditConsistency) driver(ctx *gin.Context) {
	this.json(ctx, gin.H{
		"driver":      facade.Consistency.CacheDriver(),
		"distributed": facade.Consistency.IsDistributed(),
		"cache_open":  facade.Consistency.CacheOpen(),
	}, facade.Lang(ctx, "查询成功！"), 200)
}
