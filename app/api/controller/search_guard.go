package controller

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"inis/app/facade"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

// 搜索接口保护参数
//
// 搜索是全站最重的接口（前导 % 的 LIKE 只能全表扫描），这里做三层保护：
//  1. 按 IP 的独立限速（不等同于全局 QPS，避免同一个 IP 靠多路径叠加绕过）；
//  2. 全局并发闸门：同一时刻最多放行 searchMaxConcurrent 个搜索，满了先等一小会儿再拒绝；
//  3. 单次查询 8 秒超时，避免慢查询长期占住数据库连接。
const (
	searchRateWindow    = 10 * time.Second
	searchRateMax       = 120 // 每 IP 每 10 秒
	searchMaxConcurrent = 32
	searchWaitTimeout   = 800 * time.Millisecond
	searchQueryTimeout  = 8 * time.Second
	searchCacheTTL      = 60 * time.Second
	searchCacheVersion  = "v1"
)

var searchSlots = make(chan struct{}, searchMaxConcurrent)

// searchGuard - 每个搜索请求的入口保护
//
// 返回的 release 在请求处理结束时由调用方 defer 调用；admitted=false 时已经写过 429 响应。
func (this *Search) searchGuard(ctx *gin.Context) (release func(), admitted bool) {
	if !searchRateAllow(ctx.ClientIP()) {
		this.json(ctx, nil, facade.Lang(ctx, "请求过于频繁！"), 429)
		return nil, false
	}
	if !searchAcquireSlot() {
		this.json(ctx, nil, facade.Lang(ctx, "请求过于频繁！"), 429)
		return nil, false
	}
	return searchReleaseSlot, true
}

// searchRateAllow - 按 IP 固定窗口限速（按秒分桶，桶键自动过期）
//
// 缓存不可用（未启用 / Redis 挂了）时直接放行：限流是保护性功能，
// 不能因为缓存故障把正常搜索全部拦掉，此时仍有并发闸门兜底。
func searchRateAllow(ip string) bool {
	if facade.Cache == nil {
		return true
	}

	window := int64(searchRateWindow / time.Second)
	if window < 1 {
		window = 1
	}
	bucket := time.Now().Unix() / window
	// key 只含字母数字与点：文件缓存直接把 key 当文件名，Windows 下不能出现 : / \ 等字符
	key := fmt.Sprintf("search.rate.%d.%s", bucket, searchKeyHash(ip))

	count, ok := facade.Cache.Incr(key)
	if !ok {
		return true
	}
	if count == 1 {
		// 过期时间没设上就删掉：否则这个桶会永久累积，之后所有请求都会被判超限
		if !facade.Cache.Expire(key, searchRateWindow+time.Second) {
			facade.Cache.Del(key)
			return true
		}
	}
	return count <= int64(searchRateMax)
}

// searchAcquireSlot - 抢占一个并发名额，满了最多等 searchWaitTimeout
func searchAcquireSlot() bool {
	select {
	case searchSlots <- struct{}{}:
		return true
	default:
	}

	timer := time.NewTimer(searchWaitTimeout)
	defer timer.Stop()
	select {
	case searchSlots <- struct{}{}:
		return true
	case <-timer.C:
		return false
	}
}

func searchReleaseSlot() {
	select {
	case <-searchSlots:
	default:
	}
}

// ---------- 结果缓存 + 并发合并 ----------

// searchGroup - 轻量 singleflight：相同 key 的并发查询只执行一次，其余等待共享结果
type searchGroup struct {
	mu    sync.Mutex
	calls map[string]*searchCall
}

type searchCall struct {
	wg  sync.WaitGroup
	val any
}

func (g *searchGroup) Do(key string, fn func() any) any {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*searchCall)
	}
	if call, ok := g.calls[key]; ok {
		g.mu.Unlock()
		call.wg.Wait()
		return call.val
	}
	call := &searchCall{}
	call.wg.Add(1)
	g.calls[key] = call
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		call.wg.Done()
	}()

	call.val = fn()
	return call.val
}

var searchFlight searchGroup

// cachedSearch - 搜索结果的统一入口：缓存 -> 并发合并 -> 限时查询
//
// build 返回 (结果, 是否可缓存)；数据库报错 / 超时的空结果不会写进缓存，
// 避免一次偶发失败在 TTL 内被反复命中。
func (this *Search) cachedSearch(kind, word string, fields []string, page, limit int, build func(ctx context.Context) (map[string]interface{}, bool)) map[string]interface{} {
	key := searchCacheKey(kind, word, fields, page, limit)
	if cached, ok := searchCacheGet(key); ok {
		return cached
	}

	value := searchFlight.Do(key, func() any {
		if cached, ok := searchCacheGet(key); ok {
			return cached
		}

		ctx, cancel := context.WithTimeout(context.Background(), searchQueryTimeout)
		defer cancel()

		result, cacheable := build(ctx)
		if result == nil {
			result = emptySearchResult(kind, page)
		}
		if cacheable {
			searchCacheSet(key, result)
		}
		return result
	})

	if result, ok := value.(map[string]interface{}); ok {
		return result
	}
	return emptySearchResult(kind, page)
}

func emptySearchResult(kind string, page int) map[string]interface{} {
	if page < 1 {
		page = 1
	}
	return map[string]interface{}{
		"data":     []map[string]any{},
		"count":    0,
		"page":     page,
		"has_more": false,
		"type":     kind,
	}
}

// searchCacheKey - 缓存键：只含类型 / 页码 / 条数 与关键词、字段的哈希
//
// 不把关键词原文拼进缓存键：避免中文 / 特殊字符在文件缓存下产生非法路径名，
// 也避免超长关键词撑大 key。
func searchCacheKey(kind, word string, fields []string, page, limit int) string {
	sorted := append([]string(nil), fields...)
	sort.Strings(sorted)
	version := facade.ContentCacheVersion("search")
	return fmt.Sprintf("search.%s.%s.%s.%d.%d.%s", searchCacheVersion, version, kind, page, limit, searchKeyHash(word+"\x00"+strings.Join(sorted, ",")))
}

func searchKeyHash(value string) string {
	sum := sha1.Sum([]byte(value))
	return hex.EncodeToString(sum[:])
}

func searchCacheEnabled() bool {
	if facade.Cache == nil {
		return false
	}
	// 与后台其它列表缓存保持一致：cache.toml 关闭缓存时不读写
	if facade.CacheToml != nil && !cast.ToBool(facade.CacheToml.Get("open")) {
		return false
	}
	return true
}

func searchCacheGet(key string) (map[string]interface{}, bool) {
	if !searchCacheEnabled() || !facade.Cache.Has(key) {
		return nil, false
	}
	result, ok := facade.Cache.Get(key).(map[string]interface{})
	return result, ok
}

func searchCacheSet(key string, value map[string]interface{}) {
	if !searchCacheEnabled() {
		return
	}
	facade.Cache.Set(key, value, searchCacheTTL)
}
