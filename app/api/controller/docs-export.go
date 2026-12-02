package controller

import (
	"archive/zip"
	"fmt"
	"path"
	"strings"

	"inis/app/facade"
	"inis/app/model"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

/**
 * 文档导出：把一个项目（或项目下的某个目录）打包成 Markdown + zip
 *
 * 为什么要有：导入早就支持 zip → 目录树，但导出只能靠数据库备份。
 * 换文档站（VitePress / Docusaurus / Hugo）、迁移服务器、留档都需要
 * 「目录结构 + .md 文件」这种通用格式。
 *
 * 输出结构（与导入能互相还原）：
 *
 *	<项目 slug>/
 *	  README.md           项目名 + 说明 + 文档清单
 *	  <目录 slug>/
 *	    <文档 slug>.md    front-matter（title / slug / sort）+ 正文
 *
 * 只导出已发布文档；目录按 pid 逐层拼成真实文件夹。
 */
func (this *Docs) export(ctx *gin.Context) {

	params := this.params(ctx, map[string]any{"version": "latest"})
	version := strings.TrimSpace(cast.ToString(params["version"]))
	if version == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "version"), 400)
		return
	}

	var project model.DocsProject
	facade.DB.Model(&model.DocsProject{}).Where("slug", version).Scan(&project)
	if project.Id == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "项目不存在！"), 404)
		return
	}

	// 只导某个目录时带上 gid：连同它的子目录一起导出
	gid := cast.ToInt(params["gid"])
	scopeGroups := make(map[int]bool)

	var groups []model.DocsGroup
	facade.DB.Model(&groups).Where("version", version).Select()

	groupIndex := make(map[int]model.DocsGroup, len(groups))
	children := make(map[int][]int, len(groups))
	for _, group := range groups {
		groupIndex[group.Id] = group
		children[group.Pid] = append(children[group.Pid], group.Id)
	}

	if gid > 0 {
		// 领域：从 gid 往下递归收集子目录
		queue := []int{gid}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			if scopeGroups[current] {
				continue
			}
			scopeGroups[current] = true
			queue = append(queue, children[current]...)
		}
	}

	// 目录 id → 相对路径（多级目录拼成 a/b/c）
	groupPath := make(map[int]string, len(groups))
	var resolve func(id int) string
	resolve = func(id int) string {
		if id <= 0 {
			return ""
		}
		if cached, ok := groupPath[id]; ok {
			return cached
		}

		group, ok := groupIndex[id]
		if !ok {
			return ""
		}

		parent := ""
		if group.Pid > 0 && group.Pid != id {
			parent = resolve(group.Pid)
		}

		segment := group.Slug
		if segment == "" {
			segment = fmt.Sprintf("group-%d", group.Id)
		}
		if parent != "" {
			segment = parent + "/" + segment
		}

		groupPath[id] = segment
		return segment
	}

	var docs []model.Docs
	facade.DB.Model(&docs).
		Where("version", version).
		Where("status", 1).
		Order("sort asc, id asc").
		Select()

	// 先写响应头，再往 ctx.Writer 里写 zip；中途出错只能记日志（已经开写了）
	ctx.Header("Content-Type", "application/zip")
	ctx.Header("Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s.zip"`, project.Slug))

	writer := zip.NewWriter(ctx.Writer)
	defer func() {
		_ = writer.Close()
	}()

	base := project.Slug
	if base == "" {
		base = "docs"
	}

	// 项目说明：即使只剩 zip 也能看出这是什么
	if file, err := writer.Create(path.Join(base, "README.md")); err == nil {
		_, _ = file.Write([]byte(docsExportReadme(project, docs)))
	}

	for _, doc := range docs {
		if gid > 0 && !scopeGroups[doc.Gid] {
			continue
		}

		name := doc.Slug
		if name == "" {
			name = fmt.Sprintf("doc-%d", doc.Id)
		}

		target := path.Join(base, name+".md")
		if dir := resolve(doc.Gid); dir != "" {
			target = path.Join(base, dir, name+".md")
		}

		file, err := writer.Create(target)
		if err != nil {
			facade.Log.Error(map[string]any{"path": target, "error": err.Error()}, "导出文档失败")
			continue
		}
		_, _ = file.Write([]byte(docsExportMarkdown(doc)))
	}
}

// docsExportMarkdown - 单篇文档转 Markdown（front-matter 与导入的解析口径一致）
func docsExportMarkdown(doc model.Docs) string {

	var builder strings.Builder

	builder.WriteString("---\n")
	builder.WriteString(fmt.Sprintf("title: %s\n", docsExportQuote(doc.Title)))
	builder.WriteString(fmt.Sprintf("slug: %s\n", docsExportQuote(doc.Slug)))
	builder.WriteString(fmt.Sprintf("sort: %d\n", doc.Sort))
	builder.WriteString("---\n\n")
	builder.WriteString(doc.Content)
	builder.WriteString("\n")

	return builder.String()
}

// docsExportReadme - 项目 README
func docsExportReadme(project model.DocsProject, docs []model.Docs) string {

	var builder strings.Builder

	builder.WriteString(fmt.Sprintf("# %s\n\n", project.Name))
	if strings.TrimSpace(project.Description) != "" {
		builder.WriteString(project.Description)
		builder.WriteString("\n\n")
	}

	builder.WriteString(fmt.Sprintf("共导出 %d 篇文档。\n\n", len(docs)))
	builder.WriteString("## 文档清单\n\n")
	for _, doc := range docs {
		builder.WriteString(fmt.Sprintf("- %s（%s.md）\n", doc.Title, doc.Slug))
	}

	return builder.String()
}

// docsExportQuote - front-matter 的值统一加双引号（含冒号 / 井号时也不会被 YAML 吃掉）
func docsExportQuote(value string) string {

	value = strings.ReplaceAll(strings.TrimSpace(value), `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)

	return `"` + value + `"`
}
