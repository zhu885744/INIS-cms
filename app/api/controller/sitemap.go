package controller

import (
	"fmt"
	"strings"
	"time"

	"inis/app/facade"
	"inis/app/model"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

/**
 * 对外分发的两个纯 XML 端点
 *
 *   GET /sitemap.xml    给搜索引擎的站点地图（文章 + 文档）
 *   GET /docs/rss.xml   文档更新订阅（与文章 RSS 分开，订阅者各取所需）
 *
 * 为什么单独做而不是塞进 /api/rss/index：
 *   - 爬虫与阅读器习惯直接访问根路径下的这两个固定地址；
 *   - 文档的更新节奏与文章不同，混在一个 feed 里对订阅者不友好。
 *
 * 只输出「已发布 + 公开」的内容：受限文档（登录 / 角色组）不进 sitemap，
 * 否则爬虫抓到的是 401 页面，反而影响收录。
 */

// feedSiteURL - 站点地址：优先 app.url，其次 rss.url
func feedSiteURL() string {

	site := strings.TrimSpace(cast.ToString(facade.AppToml.Get("app.url", "")))
	if site == "" {
		site = strings.TrimSpace(cast.ToString(facade.AppToml.Get("rss.url", "")))
	}

	return strings.TrimRight(site, "/")
}

// feedEscape - XML 文本转义
func feedEscape(text string) string {

	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)

	return replacer.Replace(text)
}

// docsGroupSlugMap - 目录 id → slug（URL 里要拼目录段）
func docsGroupSlugMap() map[int]string {

	var groups []model.DocsGroup
	facade.DB.Model(&groups).Where("status", 1).Select()

	result := make(map[int]string, len(groups))
	for _, group := range groups {
		slug := strings.TrimSpace(group.Slug)
		if slug == "" {
			slug = fmt.Sprintf("group-%d", group.Id)
		}
		result[group.Id] = slug
	}

	return result
}

// Sitemap - GET /sitemap.xml
func Sitemap(ctx *gin.Context) {

	site := feedSiteURL()
	if site == "" {
		ctx.Data(200, "text/plain; charset=utf-8",
			[]byte("请先在后台「网站设置」或 config/app.toml 里配置站点地址"))
		return
	}

	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	builder.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")

	appendURL := func(loc string, lastmod int64) {
		builder.WriteString("  <url><loc>" + feedEscape(loc) + "</loc>")
		if lastmod > 0 {
			builder.WriteString("<lastmod>" + time.Unix(lastmod, 0).Format("2006-01-02") + "</lastmod>")
		}
		builder.WriteString("</url>\n")
	}

	appendURL(site+"/", 0)

	// 文档：只收公开且已发布的
	groupSlug := docsGroupSlugMap()
	var docs []model.Docs
	facade.DB.Model(&docs).Where("status", 1).Where("visible", 1).Select()
	for _, doc := range docs {
		group := groupSlug[doc.Gid]
		if group == "" {
			group = "-"
		}
		appendURL(fmt.Sprintf("%s/docs/%s/%s/%s", site, doc.Version, group, doc.Slug), doc.UpdateTime)
	}

	// 文章：审核通过且已到发布时间
	var articles []model.Article
	facade.DB.Model(&articles).
		Where("audit", 1).
		Where("publish_time", "<=", time.Now().Unix()).
		Where("publish_time", "!=", 0).
		Select()
	for _, article := range articles {
		appendURL(fmt.Sprintf("%s/archives/%d", site, article.Id), article.PublishTime)
	}

	builder.WriteString("</urlset>")

	ctx.Data(200, "application/xml; charset=utf-8", []byte(builder.String()))
}

// DocsFeed - GET /docs/rss.xml（最近更新的文档）
func DocsFeed(ctx *gin.Context) {

	site := feedSiteURL()
	if site == "" {
		ctx.Data(200, "text/plain; charset=utf-8",
			[]byte("请先在后台「网站设置」或 config/app.toml 里配置站点地址"))
		return
	}

	siteName := strings.TrimSpace(cast.ToString(facade.AppToml.Get("rss.name", "文档更新")))
	siteDesc := strings.TrimSpace(cast.ToString(facade.AppToml.Get("rss.description", "")))

	groupSlug := docsGroupSlugMap()

	var docs []model.Docs
	facade.DB.Model(&docs).
		Where("status", 1).
		Where("visible", 1).
		Order("update_time desc, id desc").
		Limit(30).
		Select()

	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	builder.WriteString(`<rss version="2.0">` + "\n")
	builder.WriteString("  <channel>\n")
	builder.WriteString("    <title>" + feedEscape(siteName+" · 文档") + "</title>\n")
	builder.WriteString("    <link>" + feedEscape(site+"/docs") + "</link>\n")
	builder.WriteString("    <description>" + feedEscape(siteDesc) + "</description>\n")
	builder.WriteString("    <language>zh-CN</language>\n")

	for _, doc := range docs {
		group := groupSlug[doc.Gid]
		if group == "" {
			group = "-"
		}
		link := fmt.Sprintf("%s/docs/%s/%s/%s", site, doc.Version, group, doc.Slug)

		builder.WriteString("    <item>\n")
		builder.WriteString("      <title>" + feedEscape(doc.Title) + "</title>\n")
		builder.WriteString("      <link>" + feedEscape(link) + "</link>\n")
		builder.WriteString("      <guid isPermaLink=\"true\">" + feedEscape(link) + "</guid>\n")
		if doc.UpdateTime > 0 {
			builder.WriteString("      <pubDate>" +
				time.Unix(doc.UpdateTime, 0).Format(time.RFC1123Z) + "</pubDate>\n")
		}
		builder.WriteString("    </item>\n")
	}

	builder.WriteString("  </channel>\n")
	builder.WriteString("</rss>")

	ctx.Data(200, "application/rss+xml; charset=utf-8", []byte(builder.String()))
}
