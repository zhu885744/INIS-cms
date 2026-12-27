package model

import (
	"inis/app/facade"
	"strings"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

/**
 * McpCallLog - MCP 工具调用日志（后台运维）
 *
 * 与 runtime/logs 里的运行日志不同：这里按结构化字段落库，后台「查看日志 →
 * MCP 调用日志」页直接筛选 / 分页 / 查看参数摘要，不需要解析文本文件。
 *
 * 只记录通过鉴权后的工具调用；参数经过白名单过滤并截断，不记录会话凭证。
 */

const (
	mcpCallLogMaxArgsLen    = 2000
	mcpCallLogMaxErrorLen   = 500
	mcpCallLogMaxAccountLen = 128
	mcpCallLogMaxToolLen    = 64
	mcpCallLogMaxIpLen      = 64
	// mcpCallLogRetainDays 自动清理的保留天数（按概率触发，避免每次调用都删库）
	mcpCallLogRetainDays = 90
)

type McpCallLog struct {
	Id         int    `gorm:"type:int(32); comment:主键;" json:"id"`
	Uid        int    `gorm:"type:int(32); index; comment:调用用户ID; default:0;" json:"uid"`
	Account    string `gorm:"type:varchar(128); comment:调用账号;" json:"account"`
	Tool       string `gorm:"type:varchar(64); index; comment:工具名称;" json:"tool"`
	Args       string `gorm:"type:text; comment:调用参数(JSON摘要);" json:"args"`
	Code       int    `gorm:"type:int(11); index; comment:业务状态码;" json:"code"`
	CostMs     int64  `gorm:"type:int(11); comment:耗时(毫秒);" json:"cost_ms"`
	Ip         string `gorm:"type:varchar(64); comment:客户端IP;" json:"ip"`
	Error      string `gorm:"type:varchar(512); comment:错误信息;" json:"error"`
	CreateTime int64  `gorm:"autoCreateTime; index; comment:调用时间;" json:"create_time"`
	UpdateTime int64  `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

// InitMcpCallLog - 初始化McpCallLog表
func InitMcpCallLog() {
	if err := facade.DB.Drive().AutoMigrate(&McpCallLog{}); err != nil {
		facade.Log.Error(map[string]any{"error": err}, "McpCallLog表迁移失败")
	}
}

// RecordMcpCallLog - 记录一次 MCP 工具调用；日志写入失败不能影响工具本身
func RecordMcpCallLog(uid int, account, tool, args string, code int, costMs int64, ip, errMsg string) {
	if facade.DB == nil || !facade.Installed() {
		return
	}
	defer func() {
		if err := recover(); err != nil && facade.Log != nil {
			facade.Log.Warn(map[string]any{"error": err, "tool": tool}, "记录MCP调用日志时发生异常")
		}
	}()

	item := McpCallLog{
		Uid:     uid,
		Account: mcpCallLogTruncate(strings.TrimSpace(account), mcpCallLogMaxAccountLen),
		Tool:    mcpCallLogTruncate(strings.TrimSpace(tool), mcpCallLogMaxToolLen),
		Args:    mcpCallLogTruncate(args, mcpCallLogMaxArgsLen),
		Code:    code,
		CostMs:  costMs,
		Ip:      mcpCallLogTruncate(strings.TrimSpace(ip), mcpCallLogMaxIpLen),
		Error:   mcpCallLogTruncate(strings.TrimSpace(errMsg), mcpCallLogMaxErrorLen),
	}
	if _, err := facade.DB.Model(&McpCallLog{}).Create(&item); err != nil {
		if facade.Log != nil {
			facade.Log.Warn(map[string]any{"error": err.Error(), "tool": tool}, "记录MCP调用日志失败")
		}
		return
	}

	// 约每 200 次调用清理一次 90 天前的旧记录，避免调用日志无限增长
	if mcpCallLogCounter.Add(1)%200 == 0 {
		cutoff := time.Now().AddDate(0, 0, -mcpCallLogRetainDays).Unix()
		facade.DB.Drive().Unscoped().Model(&McpCallLog{}).Where("create_time < ?", cutoff).Delete(&McpCallLog{})
	}
}

var mcpCallLogCounter atomic.Uint64

// McpCallLogStats - 调用日志概览（总数 / 成功 / 失败 / 平均耗时 / 热门工具）
func McpCallLogStats() map[string]any {
	result := map[string]any{
		"total":       int64(0),
		"success":     int64(0),
		"failed":      int64(0),
		"avg_cost_ms": float64(0),
		"tools":       []any{},
	}
	if facade.DB == nil {
		return result
	}
	defer func() { recover() }()

	// 每次统计都从新的 session 开始，避免链式条件在 GORM 上累加
	base := func() *gorm.DB { return facade.DB.Drive().Model(&McpCallLog{}) }
	var total, success, failed int64
	var avgCost float64
	base().Count(&total)
	base().Where("code >= ? AND code < ?", 200, 300).Count(&success)
	base().Where("(code < ? OR code >= ?)", 200, 300).Count(&failed)
	base().Select("COALESCE(AVG(cost_ms), 0)").Scan(&avgCost)

	type toolStat struct {
		Tool  string `json:"tool"`
		Count int64  `json:"count"`
	}
	var toolRows []toolStat
	base().Select("tool, COUNT(*) AS count").Group("tool").Order("count DESC").Limit(10).Scan(&toolRows)

	result["total"] = total
	result["success"] = success
	result["failed"] = failed
	result["avg_cost_ms"] = avgCost
	result["tools"] = toolRows
	return result
}

func mcpCallLogTruncate(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max])
}
