package middleware

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"

	"inis/app/facade"
	"inis/app/model"
)

/**
 * 内置 WAF（全局轻量中间件）
 *
 * 命中写告警日志；mode=observe（默认）只记录不拦截，mode=block 命中即返回 403。
 * 规则引擎见 facade/waf.go，配置见 config 表 SYSTEM_WAF（切 block 前先看一段时间误报率）。
 *
 * 硬性边界：
 *   - 只查 UA / URL / query / referer / host，绝不读 body —— 否则会毁掉 multipart 上传
 *     和 WebSocket 握手，也会和 Params 中间件的 MaxBytesReader 重复解析。
 *   - 静态资源（路径含 .）直接跳过，与 GinLogger 的口径一致，避免每个 js/css 都跑规则。
 *   - 30 秒进程内配置快照，零 DB / 缓存往返；配置读取失败沿用旧快照或默认放行（fail-open）。
 *   - gin.Context 会被池化复用：日志字段全部同步取值快照，绝不丢给异步 goroutine。
 */

const wafCacheName = "config[SYSTEM_WAF]"

var (
	wafMu     sync.RWMutex
	wafCfg    facade.WafConfig
	wafLoaded time.Time
)

// wafConfig 进程内快照 → 缓存 → 数据库，三级取配置。
func wafConfig() facade.WafConfig {
	wafMu.RLock()
	if !wafLoaded.IsZero() && time.Since(wafLoaded) < 30*time.Second {
		cfg := wafCfg
		wafMu.RUnlock()
		return cfg
	}
	wafMu.RUnlock()

	wafMu.Lock()
	defer wafMu.Unlock()

	// 双检：等锁期间可能已被其它请求刷新
	if !wafLoaded.IsZero() && time.Since(wafLoaded) < 30*time.Second {
		return wafCfg
	}

	cfg := facade.DefaultWafConfig()
	var item map[string]any

	cacheState := cast.ToBool(facade.CacheToml.Get("open"))
	if cacheState && facade.Cache != nil && facade.Cache.Has(wafCacheName) {
		item = cast.ToStringMap(facade.Cache.Get(wafCacheName))
	} else {
		found, err := facade.DB.Model(&model.Config{}).Where("key", "SYSTEM_WAF").Find()
		if err != nil {
			// fail-open：查询失败时沿用旧快照，绝不能因配置故障影响请求
			if !wafLoaded.IsZero() {
				return wafCfg
			}
			wafCfg, wafLoaded = cfg, time.Now()
			return cfg
		}
		item = found
		if cacheState && facade.Cache != nil {
			go facade.Cache.Set(wafCacheName, item)
		}
	}

	if len(item) > 0 {
		cfg = facade.ParseWafConfig(item["value"], item["json"])
	}
	wafCfg, wafLoaded = cfg, time.Now()
	return cfg
}

// Waf 全局 WAF 中间件（观察模式）
func Waf() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		cfg := wafConfig()
		if !cfg.Enabled {
			ctx.Next()
			return
		}

		path := ctx.Request.URL.Path

		// 静态资源与首页：跳过（与 GinLogger 口径一致）
		if strings.Contains(path, ".") || path == "/" {
			ctx.Next()
			return
		}

		// 豁免路径优先：安装 / 系统页绝不能被 WAF 拦住
		if facade.WafExempt(path, append(defaultWafExemptPaths(), cfg.ExemptPaths...)) {
			ctx.Next()
			return
		}

		// 只查请求头与 URL，不碰 body
		fields := []struct{ name, value string }{
			{"ua", ctx.GetHeader("User-Agent")},
			{"referer", ctx.GetHeader("Referer")},
			{"host", ctx.Request.Host},
			{"url", path},
			{"query", ctx.Request.URL.RawQuery},
		}

		blocked := false
		for _, f := range fields {
			for _, hit := range facade.WafInspect(cfg, f.name, f.value) {
				// 同步快照，绝不把 ctx 丢给异步 goroutine（gin.Context 池化复用）
				facade.Log.Warn(map[string]any{
					"waf_rule":   hit.Rule,
					"waf_field":  hit.Field,
					"waf_sample": hit.Sample,
					"ip":         ctx.ClientIP(),
					"method":     ctx.Request.Method,
					"path":       path,
					"mode":       cfg.Mode,
				}, "WAF命中")
				blocked = true
			}
		}

		// 观察模式只记录、继续放行；拦截模式命中即返回 403（与 local.go 的响应格式一致）。
		if blocked && cfg.Mode == facade.WafModeBlock {
			ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code": 403,
				"msg":  facade.Lang(ctx, "请求被安全策略拦截！"),
				"data": nil,
			})
			return
		}

		ctx.Next()
	}
}

// defaultWafExemptPaths 系统级豁免：安装流程 / 认证页 / 静态产物入口
func defaultWafExemptPaths() []string {
	return []string{"/dev/install", "/install", "/auth/", "/theme-preview"}
}
