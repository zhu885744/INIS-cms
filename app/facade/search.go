package facade

import (
	"context"
	"strings"
	"sync"

	"github.com/spf13/cast"
)

// 检索后端名称与配置键
const (
	// SearchBackendMysqlLike - 内置本地 LIKE 检索（默认）
	SearchBackendMysqlLike = "mysql_like"

	// SearchConfigKey - config 表里的检索后端配置键
	SearchConfigKey = "SYSTEM_SEARCH"
)

// SearchBackend - 全文检索后端抽象
//
// kind：article / pages / tags / users / links / moments
// term：normalizeSearchKeyword 产出的已转义 LIKE 模式串（外部后端可自行解释）
// fields：经过字段白名单过滤的检索列
// extraWhere：可见性条件（如 {"audit": 1, "status": 1}），键为列名、值为等值条件
// order：排序表达式（来自控制器常量，非用户输入）
// rows：统一返回 map 形态，避免把具体 model 类型泄漏到后端实现之外
// hasMore：是否还有下一页（多取一条判断，后端不再做精确的全表 COUNT）
type SearchBackend interface {
	Search(ctx context.Context, kind, term string, fields []string, extraWhere map[string]any, order string, page, limit int) (rows []map[string]any, hasMore bool, err error)
}

var (
	searchBackendMu       sync.RWMutex
	searchBackendRegistry = map[string]SearchBackend{}
)

// Register - 注册检索后端（同名覆盖）；空名 / nil 直接忽略
//
// 具体后端在自己的 init() 里调用本函数注册，facade 不反向依赖任何实现包。
func Register(name string, backend SearchBackend) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || backend == nil {
		return
	}
	searchBackendMu.Lock()
	searchBackendRegistry[name] = backend
	searchBackendMu.Unlock()
}

// LookupSearchBackend - 按名称查找已注册后端；未注册返回 nil
func LookupSearchBackend(name string) SearchBackend {
	searchBackendMu.RLock()
	defer searchBackendMu.RUnlock()
	return searchBackendRegistry[strings.ToLower(strings.TrimSpace(name))]
}

// searchBackendName - 读取 SYSTEM_SEARCH 的 value，非法 / 缺失回退 mysql_like
//
// 读配置口径与控制器一致：config[KEY] 缓存 + CacheToml.Get("open") 门控；
// 缓存未命中时直接查 config 表（facade 不能 import model，故按表名读取）。
func searchBackendName() string {
	name := SearchBackendMysqlLike
	cacheName := "config[" + SearchConfigKey + "]"

	var value any
	if CacheToml != nil && cast.ToBool(CacheToml.Get("open")) {
		if Cache.Has(cacheName) {
			value = Cache.Get(cacheName)
		}
	}

	if value == nil && DB != nil && DB.Drive() != nil {
		prefix := cast.ToString(DBToml.Get("mysql.prefix", "inis_"))
		var raw string
		err := DB.Drive().Table(prefix+"config").
			Select("value").Where("`key` = ?", SearchConfigKey).Limit(1).
			Row().Scan(&raw)
		if err == nil {
			value = raw
			if CacheToml != nil && cast.ToBool(CacheToml.Get("open")) {
				go Cache.Set(cacheName, raw)
			}
		}
	}

	if candidate := strings.ToLower(strings.TrimSpace(cast.ToString(value))); candidate != "" {
		name = candidate
	}
	return name
}

// fallbackSearchBackend - 注册表为空时的兜底：返回空结果，保证调用方不会 panic
type fallbackSearchBackend struct{}

func (fallbackSearchBackend) Search(ctx context.Context, kind, term string, fields []string, extraWhere map[string]any, order string, page, limit int) ([]map[string]any, bool, error) {
	return []map[string]any{}, false, nil
}

// Current - 当前生效的检索后端
func Current() SearchBackend {
	if backend := LookupSearchBackend(searchBackendName()); backend != nil {
		return backend
	}
	if backend := LookupSearchBackend(SearchBackendMysqlLike); backend != nil {
		return backend
	}
	return fallbackSearchBackend{}
}

// CurrentSearch - Current 的别名，供控制器按语义调用
func CurrentSearch() SearchBackend {
	return Current()
}
