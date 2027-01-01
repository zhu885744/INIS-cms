package controller

import (
	"strings"
	"time"

	"inis/app/facade"
	"inis/app/model"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

// ============================== 数据统计（资源告警阈值） ==============================
//
// 页面上的实时数据不在这里：那部分由 WebSocket 主动推送（见 app/transport/socket/controller/status.go 与 docs/socket.md）。
// 本控制器只负责 CPU / 内存 / 磁盘告警阈值的读取与保存（存 config 表 SYSTEM_ALERT_THRESHOLD 的 json 字段），
// 阈值判定发生在服务端的定时采样里（app/service/timer/stats.go → model.SampleStats）。
type Stats struct {
	base
}

// IGET - 只读查询
func (this *Stats) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"alert":    this.alert,
		"overview": this.overview,
	}

	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

// IPOST - 保存告警阈值
func (this *Stats) IPOST(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"alert": this.saveAlert,
	}

	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

// IPUT / IDEL - 无对应场景（历史数据由定时任务维护）
func (this *Stats) IPUT(ctx *gin.Context) { this.deny(ctx) }
func (this *Stats) IDEL(ctx *gin.Context) { this.deny(ctx) }

func (this *Stats) deny(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "统计数据不支持该操作！"), 405)
}

func (this *Stats) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

// alert - 读取告警阈值
func (this *Stats) alert(ctx *gin.Context) {
	this.json(ctx, model.StatsAlertConfig(), facade.Lang(ctx, "查询成功！"), 200)
}

// saveAlert - 保存告警阈值（仅超级管理员）
//
// 值存在 config 表 SYSTEM_ALERT_THRESHOLD 的 json 字段，与「邮件通知」等配置共用一套存储，
// 因此写入后必须清掉 config[KEY] 缓存，否则要等缓存过期才生效（读侧见 model.StatsAlertConfig）。
func (this *Stats) saveAlert(ctx *gin.Context) {
	if !this.meta.root(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限！"), 403)
		return
	}

	params := this.params(ctx, map[string]any{})

	config := model.StatsAlertDefaultConfig()
	for key := range config {
		if value, ok := params[key]; ok && !utils.Is.Empty(value) {
			config[key] = cast.ToInt(value)
		}
	}

	// 收敛取值范围：开关 0/1；阈值 1~100；冷却至少 60 秒
	// （冷却填 0 会变成「每分钟都发一条告警」，对管理员是灾难）
	config["enabled"] = statsClamp(cast.ToInt(config["enabled"]), 0, 1)
	for _, key := range []string{"cpu", "mem", "disk"} {
		config[key] = statsClamp(cast.ToInt(config[key]), 1, 100)
	}
	config["cooldown"] = statsClamp(cast.ToInt(config["cooldown"]), 60, 86400)

	jsonValue := utils.Json.Encode(config)
	now := time.Now().Unix()

	exist, _ := facade.DB.Model(&model.Config{}).WithTrashed().Where("key", model.StatsAlertConfigKey).Exist()

	var err error
	if exist {
		if _, err = facade.DB.Model(&model.Config{}).WithTrashed().
			Where("key", model.StatsAlertConfigKey).
			Update(map[string]any{"json": jsonValue, "update_time": now}); err != nil {
			this.json(ctx, nil, err.Error(), 400)
			return
		}
	} else {
		table := model.Config{
			Key:        model.StatsAlertConfigKey,
			Json:       jsonValue,
			Remark:     "资源告警阈值（数据统计页）",
			CreateTime: now,
			UpdateTime: now,
		}
		_, err = facade.DB.Model(&table).Create(&table)
	}

	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	facade.Cache.Del("config[" + model.StatsAlertConfigKey + "]")
	facade.Cache.DelTags([]any{"[GET]", "config"})

	this.json(ctx, config, facade.Lang(ctx, "保存成功！"), 200)
}

// statsClamp 把数值收敛到 [min, max]
func statsClamp(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// overview - 概览页的趋势与总量
//
// 概览页要画 4 条「每日新增」曲线和一组总量：逐项调 count 会变成 4×N 次查询，
// 这里按天分组一次扫完（4 条 SQL），缺的日期在 Go 侧补 0，前端不必自己对齐日期。
//
// 口径与各列表页保持一致：
//   - 只统计未删除的内容（Model 上的 soft_delete 自动生效）；
//   - 评论含待审核，用户含各状态（概览看的是「产生了多少」，不是「通过了多少」）；
//   - 按服务器本地时区切天（与 comm/myTrend、今日新增统计一致）。
func (this *Stats) overview(ctx *gin.Context) {

	params := this.params(ctx, map[string]any{"days": 14})
	days := cast.ToInt(params["days"])
	if days <= 0 {
		days = 14
	}
	if days > 30 {
		days = 30
	}

	now := time.Now()
	// 以「今天 00:00」为终点往前推 days-1 天
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -(days - 1))

	type dailyRow struct {
		Day   string
		Total int
	}

	// countByDay 按天统计 create_time >= start 的行数
	//
	// 用 DATE_FORMAT 而不是 DATE：DATE 在驱动开启 parseTime 时会扫成 time.Time，
	// 扫进 string 字段直接报 unsupported Scan（与 comm.myTrend 同一个坑）。
	countByDay := func(dest any) map[string]int {
		var rows []dailyRow
		err := facade.DB.Drive().Model(dest).
			Select("DATE_FORMAT(FROM_UNIXTIME(create_time), '%Y-%m-%d') AS day, COUNT(*) AS total").
			Where("create_time >= ?", start.Unix()).
			Group("day").
			Scan(&rows).Error

		if err != nil {
			if facade.Log != nil {
				facade.Log.Warn(map[string]any{"error": err.Error()}, "统计概览趋势失败")
			}
			return map[string]int{}
		}

		result := make(map[string]int, len(rows))
		for _, row := range rows {
			result[row.Day] = row.Total
		}
		return result
	}

	articleDaily := countByDay(&model.Article{})
	momentDaily := countByDay(&model.Moments{})
	commentDaily := countByDay(&model.Comment{})
	userDaily := countByDay(&model.Users{})

	dates := make([]string, 0, days)
	series := map[string][]int{
		"article": make([]int, 0, days),
		"moment":  make([]int, 0, days),
		"comment": make([]int, 0, days),
		"user":    make([]int, 0, days),
	}

	for index := 0; index < days; index++ {
		key := start.AddDate(0, 0, index).Format("2006-01-02")
		dates = append(dates, key)
		series["article"] = append(series["article"], articleDaily[key])
		series["moment"] = append(series["moment"], momentDaily[key])
		series["comment"] = append(series["comment"], commentDaily[key])
		series["user"] = append(series["user"], userDaily[key])
	}

	// 总量：概览卡的「累计」与环形图占比用；单条 COUNT 失败不影响其它项
	total := func(dest any) int64 {
		count, err := facade.DB.Model(dest).Count()
		if err != nil {
			return 0
		}
		return count
	}

	totals := map[string]int64{
		"article": total(&model.Article{}),
		"moment":  total(&model.Moments{}),
		"comment": total(&model.Comment{}),
		"user":    total(&model.Users{}),
		"page":    total(&model.Pages{}),
	}

	// 今天这一格前端要做「今日新增」的角标，单独给一份，省得再按日期找下标
	todayKey := today.Format("2006-01-02")
	todayCounts := map[string]int{
		"article": articleDaily[todayKey],
		"moment":  momentDaily[todayKey],
		"comment": commentDaily[todayKey],
		"user":    userDaily[todayKey],
	}

	this.json(ctx, gin.H{
		"days":   days,
		"dates":  dates,
		"series": series,
		"totals": totals,
		"today":  todayCounts,
	}, facade.Lang(ctx, "查询成功！"), 200)
}
