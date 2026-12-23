package facade

import (
	"strings"

	"github.com/spf13/cast"
)

// ============================== 多实例一致性审计（只读） ==============================
//
// 目的：把「哪些状态真的跨实例共享、哪些还留在单个进程内存里」讲清楚，供后台审计页展示。
//
// 判定口径只有一条：cache.toml 的 default = redis 才算分布式。
// file / ram 驱动的 Incr / SetNX / Expire 都是进程内锁模拟，多实例部署时各自为政，
// 不能当作跨实例一致。
//
// 本文件只做只读汇总，不读写任何缓存键、不改任何状态。

// ConsistencyService - 一致性审计服务（无状态）
type ConsistencyService struct{}

// Consistency - 全局单例，控制器通过 facade.Consistency.Snapshot() 调用
var Consistency = &ConsistencyService{}

// CacheDriver - 当前缓存驱动（redis / file / ram，非法值回落到 file）
func (this *ConsistencyService) CacheDriver() string {
	if CacheToml == nil {
		return CacheModeFile
	}

	driver := strings.ToLower(strings.TrimSpace(cast.ToString(CacheToml.Get("default"))))
	switch driver {
	case CacheModeRedis, CacheModeFile, CacheModeRAM:
		return driver
	default:
		return CacheModeFile
	}
}

// IsDistributed - 是否具备真正的跨实例共享能力
func (this *ConsistencyService) IsDistributed() bool {
	return this.CacheDriver() == CacheModeRedis
}

// CacheOpen - 缓存是否已启用（仅影响配置缓存一类的读路径，不改变驱动判定）
func (this *ConsistencyService) CacheOpen() bool {
	return CacheToml != nil && cast.ToBool(CacheToml.Get("open"))
}

// Snapshot - 各类关键状态的分布快照
//
// 返回结构：
//
//	{
//	  driver, distributed, cache_open,
//	  items: [{name, key_prefix, layer, distributed, note}, ...],
//	  summary: {total, shared, local}
//	}
//
// 说明文案里的「滞后窗口」指多实例下的最坏情况：
//   - 缓存型状态：Redis 下读同一份 key，无同步延迟；file/ram 下各实例互不可见；
//   - 进程内存型状态：只在各自实例内有效，刷新周期即最大滞后窗口。
func (this *ConsistencyService) Snapshot() map[string]any {
	driver := this.CacheDriver()
	distributed := driver == CacheModeRedis
	cacheOpen := this.CacheOpen()

	cacheNote := "file/ram 驱动为进程内模拟，多实例各自一份；切换 redis 后才能真正跨实例共享"
	if distributed {
		cacheNote = "redis 驱动下读写同一份 key，Incr / SetNX 为跨实例原子操作，无同步延迟"
	}

	// 缓存型状态：共享与否完全取决于驱动
	cacheDistributed := distributed
	// 进程内存型状态：无论什么驱动都不跨实例
	const localOnly = false

	items := []map[string]any{
		{
			"name": "登录会话", "key_prefix": "session:{sid}", "layer": "cache",
			"distributed": cacheDistributed, "note": "会话数据存缓存；" + cacheNote,
		},
		{
			"name": "滑块验证码", "key_prefix": "captcha-slider-*", "layer": "cache",
			"distributed": cacheDistributed, "note": "校验读同一 key；" + cacheNote,
		},
		{
			"name": "图片验证码", "key_prefix": "captcha-image-*", "layer": "cache",
			"distributed": cacheDistributed, "note": "校验读同一 key；" + cacheNote,
		},
		{
			"name": "QPS 限流 / 告警", "key_prefix": "qps:*", "layer": "cache",
			"distributed": cacheDistributed, "note": "按秒分桶计数 + 分布式锁；" + cacheNote,
		},
		{
			"name": "发送验证码窗口", "key_prefix": "send-code-guard-*", "layer": "cache",
			"distributed": cacheDistributed, "note": "发送频次窗口；" + cacheNote,
		},
		{
			"name": "验证码限频", "key_prefix": "sign-code-freq-*", "layer": "cache",
			"distributed": cacheDistributed, "note": "短信验证码请求限频；" + cacheNote,
		},
		{
			"name": "申诉限频", "key_prefix": "appeal-freq-*", "layer": "cache",
			"distributed": cacheDistributed, "note": "申诉提交限频；" + cacheNote,
		},
		{
			"name": "WAF 规则快照", "key_prefix": "进程内 wafMu / wafCfg", "layer": "memory",
			"distributed": localOnly, "note": "每 30 秒刷新；多实例各自缓存，规则变更最多滞后 30 秒",
		},
		{
			"name": "IP 封禁快照", "key_prefix": "进程内 ip-ban 快照", "layer": "memory",
			"distributed": localOnly, "note": "30 秒 TTL；解封后本实例 ResetIpBanCache 只清自己，其它实例最多滞后 30 秒",
		},
		{
			"name": "Socket 在线用户", "key_prefix": "进程内 hub.clients / userClients", "layer": "memory",
			"distributed": localOnly, "note": "连接只在本实例；多实例下在线列表与定向推送不完整，需粘性会话或共享在线表",
		},
		{
			"name": "QPS 缓存熔断", "key_prefix": "进程内 qpsCacheDown", "layer": "memory",
			"distributed": localOnly, "note": "每实例独立熔断 30 秒，互不影响；缓存恢复后自动结束",
		},
	}

	shared := 0
	for _, item := range items {
		if ok, _ := item["distributed"].(bool); ok {
			shared++
		}
	}

	return map[string]any{
		"driver":      driver,
		"distributed": distributed,
		"cache_open":  cacheOpen,
		"note":        cacheNote,
		"items":       items,
		"summary": map[string]any{
			"total":  len(items),
			"shared": shared,
			"local":  len(items) - shared,
		},
	}
}
