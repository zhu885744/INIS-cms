package timer

import (
	"fmt"
	"inis/app/common/middleware"
	"inis/app/facade"
	"inis/app/model"
	"sync"
	"time"

	gocron "github.com/go-co-op/gocron/v2"
)

var Timer gocron.Scheduler

// runOnce 保证定时任务只注册一次
//
// app.toml 变更时 main 会 shutdown + InitApp + run 重新拉起服务，
// 而 Timer 是包级全局的：不做保护的话每保存一次配置就会把所有任务再注册一遍，
// 同一条解封 / 告警逻辑会被执行 2 次、3 次……，goroutine 与内存也跟着涨。
var runOnce sync.Once

func init() {
	var err error
	Timer, err = gocron.NewScheduler(gocron.WithLocation(time.Local))
	if err != nil {
		Timer = nil
		fmt.Printf("初始化定时任务失败：%v\n", err)
	}
}

// schedule - 注册一个带名称与 panic 兜底的定时任务
func schedule(name string, definition gocron.JobDefinition, fn func()) {
	if Timer == nil {
		return
	}
	_, err := Timer.NewJob(
		definition,
		gocron.NewTask(func() { runSafely(name, fn) }),
		gocron.WithName(name),
	)
	if err != nil {
		facade.Log.Error(map[string]any{"task": name, "error": err.Error()}, "注册定时任务失败")
	}
}

// every - 固定间隔任务
func every(name string, d time.Duration, fn func()) {
	schedule(name, gocron.DurationJob(d), fn)
}

// dailyAt - 每天指定时间执行（6 段 cron：秒 分 时 日 月 周）
func dailyAt(name, spec string, fn func()) {
	schedule(name, gocron.CronJob(spec, true), fn)
}

func Run() {

	// 尚未完成安装（没有数据库配置）时不启动任何定时任务：
	// 这些任务都要读库，而 facade.DB 此时为空，会直接空指针 panic，
	// 表现为「服务刚打印完『服务已启动』就整体崩掉」。
	//
	// 注意这里**不消耗 runOnce**：安装完成后同一进程内再次 Run() 仍能正常注册任务。
	if !facade.Installed() {
		facade.Log.Info(map[string]any{}, "尚未完成安装，已跳过定时任务")
		return
	}

	runOnce.Do(start)
}

// runSafely - 启动维护任务的兜底执行
//
// 这些任务跑在独立 goroutine 里，panic 不会被 gin 的 Recovery 捕获：
// 一旦 DB / Cache 尚未就绪（如安装向导刚写完配置、任务抢在初始化完成前执行），
// 整个进程会直接退出（现象：打印完「服务已启动」立刻 SIGSEGV）。
// 维护任务本身幂等，失败下次启动会重试，不能让服务跟着一起挂掉。
//
// 执行结果统一写定时任务专用日志（facade.Log.Timer → runtime/logs/<日期>/timer.log），
// 带 task / status / cost_ms 字段；成功与失败/panic 都记在同一份 timer.log，不污染 info.log。
func runSafely(name string, fn func()) {
	startedAt := time.Now()

	defer func() {
		endedAt := time.Now()
		cost := endedAt.Sub(startedAt).Milliseconds()
		if recovered := recover(); recovered != nil {
			if facade.Log != nil {
				facade.Log.Timer(map[string]any{
					"task": name, "status": "panic", "cost_ms": cost, "error": fmt.Sprintf("%v", recovered),
				}, "定时任务执行失败")
				facade.Log.Error(map[string]any{
					"task": name, "error": recovered,
				}, "定时任务执行发生panic")
			} else {
				fmt.Printf("定时任务 %s 执行失败：%v\n", name, recovered)
			}
			return
		}
		if facade.Log != nil {
			facade.Log.Timer(map[string]any{
				"task": name, "status": "success", "cost_ms": cost,
			}, "定时任务执行完成")
		}
	}()

	fn()
}

func start() {

	// 启动时执行一次的维护任务：
	// 0. 补齐系统内置权限分组（超级管理员 / 普通用户，见 model.EnsureAuthGroups）
	// 1. 补齐缺失的权限规则（新增接口在旧库里没有规则会被中间件判为「需权限点」）
	// 2. 纠正历史脏数据（规则类型 root → default）
	// 3. 清理已下线接口残留的权限规则（见 model.PruneAuthRules）
	// 第 1~3 步由 EnsureAuthRules 内部串起来执行。
	// 多实例同时重启时会抢锁：补齐本身幂等，但没必要 N 个实例同时写权限表。
	go runSafely("auth-rules", func() {
		if !tryLock("auth-rules", 10*time.Minute) {
			return
		}
		model.EnsureAuthGroups()
		model.EnsureAuthRules()
	})

	// 启动时补扫一次勋章：新装 / 刚上线勋章功能的老站，存量用户（注册满 N 天、
	// 已有 N 篇文章）不会自己触发事件，只能靠这次扫描（以及之后的每小时扫描）补发。
	go runSafely("badge-scan", func() {
		if !tryLock("badge-scan", 55*time.Minute) {
			return
		}
		model.BadgeScan()
	})

	Log.Run()
	LogClean.Run()
	Device.Run()
	Ban.Run()
	Notification.Run()
	Decoration.Run()
	Badge.Run()
	Stats.Run()
	QpsWarnClean.Run()
	Room.Run()

	// 定时系统通知任务：每分钟检查一次到期的预约推送
	every("notification-jobs", time.Minute, func() { model.ProcessPendingNotificationJobs() })

	// QPS 自动解封：原为 qps.go 内 5 分钟裸 ticker，现纳入统一调度（锁 key qps:auto_unban 保持不变）
	every("qps-auto-unban", 5*time.Minute, func() { middleware.QpsAutoUnbanTick() })

	if Timer != nil {
		Timer.Start()
	}
}
