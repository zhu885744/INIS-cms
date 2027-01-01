package timer

import (
	"os"
	"path/filepath"
	"regexp"
	"time"

	"inis/app/facade"

	"github.com/spf13/cast"
)

// 日志日期目录：YYYY-MM-DD（与 facade/log.go 的写入格式一致）
var logDirAllow = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// LogCleanStruct - 本地日志文件清理
type LogCleanStruct struct{}

var LogClean *LogCleanStruct

// Run - 每 3 天清理一次过期日志目录
//
// lumberjack 自身按 log.toml 的 age 在写入时清理单个日志文件；
// 这里额外按「日期目录」清理，保证即使某天没有日志写入也不会残留空目录 / 旧文件。
// 保留天数直接读 log.toml 的 age（默认 7 天），不另建配置。
func (this *LogCleanStruct) Run() {
	dailyAt("log-clean", "0 3 */3 * * *", func() {
		if !tryLock("log-clean", 24*time.Hour) {
			return
		}
		cleanExpiredLogDirs()
	})
}

// cleanExpiredLogDirs - 删除 runtime/logs/ 下早于保留期的日期目录
func cleanExpiredLogDirs() {
	age := cast.ToInt(facade.LogTomlValue("age", 7))
	if age <= 0 {
		return
	}

	root := filepath.Join("runtime", "logs")
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}

	cutoff := time.Now().AddDate(0, 0, -age).Format("2006-01-02")
	removed := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// 日期目录名形如 2026-12-21，字符串比较即可判断先后
		if entry.Name() >= cutoff {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		// 防穿越：只删 runtime/logs 下、名字是日期格式的目录
		if !logDirAllow.MatchString(entry.Name()) {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			if facade.Log != nil {
				facade.Log.Warn(map[string]any{"dir": dir, "error": err.Error()}, "清理过期日志目录失败")
			}
			continue
		}
		removed++
	}

	if removed > 0 && facade.Log != nil {
		facade.Log.Info(map[string]any{"count": removed, "keep_days": age}, "已清理过期日志目录")
	}
}
