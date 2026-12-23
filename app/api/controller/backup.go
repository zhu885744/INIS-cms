package controller

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"

	"inis/app/facade"
)

// 站点备份与迁移（HTTP 层）
//
// 路由：/api/backup/<method>
//   - GET  preview ：只读预览（表/行数、附件、驱动），不生成文件
//   - GET  export  ：流式 zip 下载（manifest.json + volumes/*.json.gz + attachments/*）
//   - POST validate：上传备份 zip → 校验格式/SHA256 → 返回预览（不写库）
//   - POST restore ：上传备份 zip + confirm=yes → 事务恢复（仅超管）
//
// 所有写操作都先鉴权再处理上传；restore 强制 confirm=yes 二次确认，杜绝「上传即覆盖」。

type Backup struct {
	base
}

const (
	// backupUploadMaxSize - 单个备份包上传上限。
	// 这里没有沿用 docs importDocs 的 32MB：备份本身就是「多卷 gzip」的归档，
	// 默认单卷 20MB，稍大的站点两卷就超 32MB；上限放在 512MB，同时用解压总量/单条目
	// 双重限制防 zip-bomb。
	backupUploadMaxSize  = 512 << 20
	backupMaxExtractSize = 2 << 30 // 解压后总大小上限 2GB
	backupMaxEntrySize   = 512 << 20
)

// backupNameRe - 文件名安全字符集（用于拼 Content-Disposition）
var backupNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// IGET - 只读接口：preview / export
func (this *Backup) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))
	allow := map[string]any{
		"preview": this.preview,
		"export":  this.export,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

// IPOST - 写接口：validate / restore
func (this *Backup) IPOST(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))
	allow := map[string]any{
		"validate": this.validate,
		"restore":  this.restore,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

// IPUT / IDEL - 备份不走写方法
func (this *Backup) IPUT(ctx *gin.Context) { this.readonly(ctx) }
func (this *Backup) IDEL(ctx *gin.Context) { this.readonly(ctx) }

func (this *Backup) readonly(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "备份接口只支持 preview / export / validate / restore！"), 405)
}

func (this *Backup) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

// ============================== 预览 ==============================

// preview - 只读：列出可备份的表与行数、附件数量、当前存储驱动
func (this *Backup) preview(ctx *gin.Context) {
	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return
	}
	c, cancel := context.WithTimeout(ctx.Request.Context(), 2*time.Minute)
	defer cancel()

	data, err := facade.BackupPreview(c)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "获取备份预览失败：%s", err.Error()), 400)
		return
	}
	this.json(ctx, data, facade.Lang(ctx, "查询成功！"), 200)
}

// ============================== 导出 ==============================

// export - 流式 zip 下载
//
// 注意：一旦往 ctx.Writer 写了 zip，HTTP 状态码与响应头就锁死了，
// 后续错误只能记日志（这正是 docs.go 导出范本的约定）。因此所有可能失败的
// 生成步骤都在写头之前完成。
func (this *Backup) export(ctx *gin.Context) {
	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return
	}

	masked := strings.EqualFold(strings.TrimSpace(ctx.Query("masked")), "1") ||
		strings.EqualFold(strings.TrimSpace(ctx.Query("masked")), "true")
	volume := cast.ToInt(ctx.Query("volume"))
	if volume <= 0 {
		volume = facade.BackupDefaultVolumeMB
	}
	if volume > facade.BackupMaxVolumeMB {
		volume = facade.BackupMaxVolumeMB
	}

	c, cancel := context.WithTimeout(ctx.Request.Context(), 15*time.Minute)
	defer cancel()

	dir, manifest, err := facade.ExportTables(c, masked, volume)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "生成备份失败：%s", err.Error()), 400)
		return
	}
	defer os.RemoveAll(dir)

	if err := facade.ExportAttachments(c, dir, &manifest); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "打包附件失败：%s", err.Error()), 400)
		return
	}

	fileName := backupFileName(manifest.INISVersion)
	// 先写响应头，再开写 zip；中途出错不能再改状态码
	ctx.Header("Content-Type", "application/zip")
	ctx.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fileName))

	writer := zip.NewWriter(ctx.Writer)
	defer func() { _ = writer.Close() }()

	err = filepath.Walk(dir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		header := &zip.FileHeader{Name: filepath.ToSlash(rel), Method: zip.Deflate}
		header.SetModTime(time.Now())
		dst, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(dst, src)
		return err
	})
	// 敏感操作审计：导出可能含用户数据，记录操作者/规模便于追溯
	facade.Log.Info(map[string]any{
		"user_id":   this.user(ctx).Id,
		"tables":    len(manifest.Tables),
		"volumes":   len(manifest.Volumes),
		"masked":    masked,
		"attachments": manifest.AttachmentCount,
		"stream_err": err != nil,
	}, "管理员导出站点备份")

	if err != nil {
		// 响应已开写，无法再返回 JSON；只记录错误供排查
		facade.Log.Error(map[string]any{"error": err.Error()}, "站点备份 zip 流式写入失败")
	}
}

// ============================== 上传公共逻辑 ==============================

// openUpload - 校验并解压上传的备份 zip 到临时目录
// 返回 (目录, 清理函数, 是否成功)；失败时已通过 this.json 返回响应
func (this *Backup) openUpload(ctx *gin.Context) (string, func(), bool) {
	file, err := ctx.FormFile("file")
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "请选择要上传的备份文件！"), 400)
		return "", nil, false
	}
	if file.Size <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "文件内容为空！"), 400)
		return "", nil, false
	}
	if file.Size > backupUploadMaxSize {
		this.json(ctx, nil, facade.Lang(ctx, "备份文件不能超过 512MB！"), 400)
		return "", nil, false
	}
	if !strings.HasSuffix(strings.ToLower(file.Filename), ".zip") {
		this.json(ctx, nil, facade.Lang(ctx, "只支持 .zip 备份包！"), 400)
		return "", nil, false
	}

	reader, err := file.Open()
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "读取备份文件失败！"), 400)
		return "", nil, false
	}
	defer reader.Close()

	dir, err := os.MkdirTemp("", "inis-restore-*")
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "创建临时目录失败！"), 400)
		return "", nil, false
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if err := backupExtractZip(reader, file.Size, dir); err != nil {
		cleanup()
		this.json(ctx, nil, facade.Lang(ctx, "解压备份包失败：%s", err.Error()), 400)
		return "", nil, false
	}
	return dir, cleanup, true
}

// backupExtractZip - 安全解压：拒绝绝对路径与 .. 穿越，限制单条目与总大小，兼容 GBK 文件名
func backupExtractZip(reader io.ReaderAt, size int64, dir string) error {
	archive, err := zip.NewReader(reader, size)
	if err != nil {
		return err
	}
	root := filepath.Clean(dir)
	total := int64(0)
	for _, entry := range archive.File {
		name := decodeZipName(entry) // 与 docs 导入共用：Windows 压缩工具写出的 GBK 文件名
		name = strings.ReplaceAll(name, "\\", "/")
		clean := filepath.Clean(filepath.FromSlash(name))
		if clean == "." || clean == ".." || filepath.IsAbs(clean) ||
			strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return errors.New("压缩包包含非法路径：" + name)
		}
		target := filepath.Clean(filepath.Join(root, clean))
		if target != root && !strings.HasPrefix(target, root+string(filepath.Separator)) {
			return errors.New("压缩包包含非法路径：" + name)
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		if entry.UncompressedSize64 > uint64(backupMaxEntrySize) {
			return errors.New("压缩包内单个文件过大：" + name)
		}
		total += int64(entry.UncompressedSize64)
		if total > backupMaxExtractSize {
			return errors.New("解压后总大小超过 2GB！")
		}

		rc, err := entry.Open()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			_ = rc.Close()
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, backupMaxEntrySize+1))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

// ============================== 校验 / 恢复 ==============================

// validate - 上传备份包，校验格式版本/SHA256/卷完整性，返回预览（不写库）
func (this *Backup) validate(ctx *gin.Context) {
	if !this.meta.permit(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：当前账号未被授予该权限点！"), 403)
		return
	}
	dir, cleanup, ok := this.openUpload(ctx)
	if !ok {
		return
	}
	defer cleanup()

	c, cancel := context.WithTimeout(ctx.Request.Context(), 5*time.Minute)
	defer cancel()
	preview, err := facade.ImportValidate(c, dir)
	if err != nil {
		this.json(ctx, preview, facade.Lang(ctx, "校验失败：%s", err.Error()), 400)
		return
	}
	this.json(ctx, preview, facade.Lang(ctx, "校验通过！"), 200)
}

// restore - 危险操作：仅超管 + confirm=yes，解压 → 校验 → 事务恢复
func (this *Backup) restore(ctx *gin.Context) {
	if !this.meta.root(ctx) {
		this.json(ctx, nil, facade.Lang(ctx, "无权限：仅超级管理员可恢复备份！"), 403)
		return
	}
	// 二次确认：必须在解压/写库之前拦下，杜绝「上传即覆盖」
	if confirm := strings.TrimSpace(ctx.PostForm("confirm")); confirm != "yes" {
		this.json(ctx, nil, facade.Lang(ctx, "危险操作：请提供 confirm=yes 二次确认！"), 400)
		return
	}

	dir, cleanup, ok := this.openUpload(ctx)
	if !ok {
		return
	}
	defer cleanup()

	vc, vcancel := context.WithTimeout(ctx.Request.Context(), 5*time.Minute)
	defer vcancel()
	if _, err := facade.ImportValidate(vc, dir); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "恢复前校验失败：%s", err.Error()), 400)
		return
	}

	rc, rcancel := context.WithTimeout(ctx.Request.Context(), 30*time.Minute)
	defer rcancel()
	result, err := facade.Restore(rc, dir)
	if err != nil {
		facade.Log.Error(map[string]any{
			"user_id": this.user(ctx).Id,
			"error":   err.Error(),
		}, "管理员恢复站点备份失败")
		this.json(ctx, result, facade.Lang(ctx, "恢复失败：%s", err.Error()), 400)
		return
	}

	facade.Log.Info(map[string]any{
		"user_id":   this.user(ctx).Id,
		"tables":    result.TablesRestored,
		"rows":      result.RowsRestored,
		"attachments": result.AttachmentsRestored,
		"masked":    result.Masked,
	}, "管理员恢复站点备份")

	this.json(ctx, result, facade.Lang(ctx, "恢复完成！"), 200)
}

// backupFileName - inis-backup-<version>-<date>.zip（版本号做字符白名单，防止响应头注入）
func backupFileName(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		version = "unknown"
	}
	version = backupNameRe.ReplaceAllString(version, "-")
	version = strings.Trim(version, "-")
	return fmt.Sprintf("inis-backup-%s-%s.zip", version, time.Now().Format("20060102-150405"))
}
