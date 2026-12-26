package model

import (
	"strings"

	"inis/app/facade"
)

// FlushContentCache - 内容状态变化后的统一缓存失效入口
//
// 背景：开启 Redis API 缓存后，文章 / 动态 / 评论 / 页面 / 友链的公开列表与详情
// 都会被缓存；审核驳回（含云端机审异步回写）、举报移除、话题主持人删内容等路径
// 如果只改数据库不通知缓存，其他访客仍会命中旧缓存看到已下架内容。
//
// 这里做两件事：
//  1. 提升对应资源的缓存版本号：所有 GET 缓存键都带 &cv=<版本>，版本一变旧键立即失效，
//     且能避免「审核前发出的读请求在审核后把旧数据写回缓存」的竞态；
//  2. 按标签清理旧键，释放 Redis 内存（旧版本键即使不清理也会在 TTL 后过期）。
//
// targetTypes 支持 article / moment(moments) / comment / pages / links / topic(topics)；
// 与内容无关的缓存（如 feed / search）也随版本号联动失效。
func FlushContentCache(targetTypes ...string) {
	if facade.Cache == nil {
		return
	}

	resources := make([]string, 0, 8)
	tags := make([]string, 0, 8)
	seenResource := make(map[string]bool)
	seenTag := make(map[string]bool)
	flushStats := false

	addResource := func(name string) {
		if name == "" || seenResource[name] {
			return
		}
		seenResource[name] = true
		resources = append(resources, name)
	}
	addTag := func(tag string) {
		if tag == "" || seenTag[tag] {
			return
		}
		seenTag[tag] = true
		tags = append(tags, tag)
	}

	for _, raw := range targetTypes {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "article":
			for _, name := range []string{"article", "topic", "topics", "article-group", "users", "search"} {
				addResource(name)
			}
			for _, tag := range []string{"article", "topic", "topics", "tags", "article-group"} {
				addTag(tag)
			}
			flushStats = true
		case "moment", "moments":
			for _, name := range []string{"moments", "users", "search"} {
				addResource(name)
			}
			addTag("moments")
			flushStats = true
		case "comment":
			addResource("comment")
			addTag("comment")
		case "pages", "page":
			for _, name := range []string{"pages", "search"} {
				addResource(name)
			}
			addTag("pages")
		case "links", "link":
			for _, name := range []string{"links", "search"} {
				addResource(name)
			}
			addTag("links")
		case "topic", "topics":
			for _, name := range []string{"topic", "topics", "search"} {
				addResource(name)
			}
			for _, tag := range []string{"topic", "topics", "tags"} {
				addTag(tag)
			}
		case "users", "user":
			for _, name := range []string{"users", "search"} {
				addResource(name)
			}
			addTag("users")
		}
	}

	if len(resources) > 0 {
		facade.BumpContentCacheVersion(resources...)
	}
	for _, tag := range tags {
		facade.Cache.DelTags([]any{"[GET]", tag})
	}
	if flushStats {
		// 认证申请条件里有「已发布文章 / 动态数」，内容审核状态变化后同步刷新
		CertStatsFlushAll()
	}
}
