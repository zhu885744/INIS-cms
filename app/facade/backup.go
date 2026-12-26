package facade

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cast"
)

// 站点备份与迁移（facade 层）
//
// 设计要点：
//   - 导出：逐表分批读库 → 按大小切卷 → 每卷 gzip + SHA256 → 写临时目录；
//     调用方（controller）负责把临时目录流式打成 zip 并清理。
//   - 脱敏：只改「导出副本」，绝不改库；被脱敏的备份不能用于完整恢复（manifest.Masked 标记）。
//   - 恢复：**事务**内先清表再按卷写回；表名白名单校验（防注入）；附件按 save_path 还原并防目录穿越；
//     config/*.toml 只列清单、不自动覆盖（覆盖会把站点锁死在旧密钥/旧配置上）。
//   - 所有耗时函数接收 context，循环里检查取消，避免大库/大文件卡死请求。

const (
	// BackupFormatVersion - 备份包格式版本；不兼容的格式变更必须升这个号
	BackupFormatVersion = "1.0"

	// BackupDefaultVolumeMB - 默认单卷未压缩 JSON 上限（MB）
	BackupDefaultVolumeMB = 20
	// BackupMaxVolumeMB - 单卷上限（MB），防止接口传一个超大值把内存吃满
	BackupMaxVolumeMB = 200

	backupBatchSize      = 500 // 单批读库/写库行数
	backupManifestName   = "manifest.json"
	backupVolumesDir     = "volumes"
	backupAttachmentsDir = "attachments"
	backupTablePrefix    = "inis_"
)

// backupTableNameRe - 表名白名单：只允许字母数字下划线，杜绝 SQL 注入
var backupTableNameRe = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// backupSensitiveFieldNames - 通用敏感列名（命中即脱敏，不论哪张表）
var backupSensitiveFieldNames = map[string]bool{
	"password": true, "passwd": true, "pwd": true,
	"secret": true, "secret_id": true, "secret_key": true,
	"api_key": true, "access_key": true, "session_key": true,
	"sms_key": true, "token": true, "access_token": true,
}

// backupSensitiveConfigKeyRe - config 表里「值本身是密钥」的 key 模式
var backupSensitiveConfigKeyRe = regexp.MustCompile(`(?i)(api_key|secret|token|password|sms|cos|mail|crypt|session)`)

// BackupTableMeta - 表清单条目
type BackupTableMeta struct {
	Name string `json:"name"`
	Rows int64  `json:"rows"`
}

// BackupVolumeMeta - 卷清单条目（file 为 zip 内的相对路径）
type BackupVolumeMeta struct {
	File   string `json:"file"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// BackupConfigFile - 配置文件提示项
//
// 只记录路径与 SHA256，**不导出内容**：config/*.toml 里含云存储 / 短信 / 加密密钥，
// 导出会把密钥复制进 zip；恢复时也不自动覆盖，避免旧配置把站点锁死。
type BackupConfigFile struct {
	Path        string `json:"path"`
	SHA256      string `json:"sha256"`
	Description string `json:"description"`
}

// Manifest - 备份清单（zip 根目录下的 manifest.json）
type Manifest struct {
	FormatVersion   string             `json:"format_version"`
	INISVersion     string             `json:"inis_version"`
	ExportTime      string             `json:"export_time"`
	TablePrefix     string             `json:"table_prefix"`
	Tables          []BackupTableMeta  `json:"tables"`
	Volumes         []BackupVolumeMeta `json:"volumes"`
	AttachmentCount int                `json:"attachment_count"` // 已打包的本地附件数
	CosOnly         int                `json:"cos_only"`         // 仅记录、不打包的 COS 附件数
	Masked          bool               `json:"masked"`
	VolumeSizeMB    int                `json:"volume_size_mb"`
	ConfigFiles     []BackupConfigFile `json:"config_files"`
}

// backupTableBlock - 单个卷里的一张表数据
type backupTableBlock struct {
	Table string           `json:"table"`
	Rows  []map[string]any `json:"rows"`
}

// backupVolumePayload - 单个卷的完整载荷
type backupVolumePayload struct {
	Blocks []backupTableBlock `json:"blocks"`
}

// BackupPreviewData - 只读预览（不生成文件）
type BackupPreviewData struct {
	Tables           []BackupTableMeta  `json:"tables"`
	AttachmentCount  int                `json:"attachment_count"`
	LocalAttachments int                `json:"local_attachments"`
	CosOnly          int                `json:"cos_only"`
	StorageDriver    string             `json:"storage_driver"`
	INISVersion      string             `json:"inis_version"`
	TablePrefix      string             `json:"table_prefix"`
	ConfigFiles      []BackupConfigFile `json:"config_files"`
}

// RestorePreview - 校验后的恢复预览（不写库）
type RestorePreview struct {
	FormatVersion   string             `json:"format_version"`
	INISVersion     string             `json:"inis_version"`
	ExportTime      string             `json:"export_time"`
	Masked          bool               `json:"masked"`
	Tables          []BackupTableMeta  `json:"tables"`
	TableCount      int                `json:"table_count"`
	RowCount        int64              `json:"row_count"`
	VolumeCount     int                `json:"volume_count"`
	AttachmentCount int                `json:"attachment_count"`
	CosOnly         int                `json:"cos_only"`
	SHA256OK        bool               `json:"sha256_ok"`
	ConfigFiles     []BackupConfigFile `json:"config_files"`
	Warnings        []string           `json:"warnings"`
}

// RestoreResult - 恢复结果
type RestoreResult struct {
	TablesRestored      int      `json:"tables_restored"`
	RowsRestored        int64    `json:"rows_restored"`
	AttachmentsRestored int      `json:"attachments_restored"`
	Masked              bool     `json:"masked"`
	ConfigManual        []string `json:"config_manual"` // 需人工比对的配置文件路径
	Warnings            []string `json:"warnings"`
}

// ============================== 只读预览 ==============================

// BackupPreview - 汇总可备份的表/行数、附件与配置，不写任何文件
func BackupPreview(ctx context.Context) (result BackupPreviewData, err error) {
	db := DB.Drive().WithContext(ctx)

	result.INISVersion = Version
	result.TablePrefix = backupTablePrefix
	result.Tables = make([]BackupTableMeta, 0)
	result.ConfigFiles = backupConfigFiles()

	if driver := cast.ToString(StorageToml.Get("default")); driver != "" {
		result.StorageDriver = driver
	} else {
		result.StorageDriver = "local"
	}

	tables, err := db.Migrator().GetTables()
	if err != nil {
		return result, fmt.Errorf("读取数据表失败：%w", err)
	}
	for _, name := range tables {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if !backupTableNameRe.MatchString(name) {
			continue
		}
		var count int64
		if err := db.Table(name).Count(&count).Error; err != nil {
			// 单表统计失败不阻断整体预览
			continue
		}
		result.Tables = append(result.Tables, BackupTableMeta{Name: name, Rows: count})
	}

	local, cos, aerr := attachmentCounts(ctx)
	if aerr != nil {
		// 附件表可能尚未迁移，忽略即可
		local, cos = 0, 0
	}
	result.LocalAttachments = local
	result.CosOnly = cos
	result.AttachmentCount = local + cos

	return result, nil
}

// ============================== 导出 ==============================

// ExportTables - 导出所有表到临时目录，返回（临时目录, manifest, error）
//
// masked=true 时对敏感字段脱敏（该备份不可用于完整恢复）；
// volumeSizeMB 为单卷未压缩 JSON 上限，<=0 时用默认值。
// 临时目录由调用方 defer os.RemoveAll 清理。
func ExportTables(ctx context.Context, masked bool, volumeSizeMB int) (string, Manifest, error) {
	manifest := Manifest{
		FormatVersion: BackupFormatVersion,
		INISVersion:   Version,
		ExportTime:    time.Now().Format("2006-01-02 15:04:05"),
		TablePrefix:   backupTablePrefix,
		Tables:        make([]BackupTableMeta, 0),
		Volumes:       make([]BackupVolumeMeta, 0),
		Masked:        masked,
		ConfigFiles:   backupConfigFiles(),
	}

	if volumeSizeMB <= 0 {
		volumeSizeMB = BackupDefaultVolumeMB
	}
	if volumeSizeMB > BackupMaxVolumeMB {
		volumeSizeMB = BackupMaxVolumeMB
	}
	manifest.VolumeSizeMB = volumeSizeMB
	volumeLimit := int64(volumeSizeMB) * 1024 * 1024

	dir, err := os.MkdirTemp("", "inis-backup-*")
	if err != nil {
		return "", manifest, fmt.Errorf("创建临时目录失败：%w", err)
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if err := os.MkdirAll(filepath.Join(dir, backupVolumesDir), 0755); err != nil {
		cleanup()
		return "", manifest, err
	}

	db := DB.Drive().WithContext(ctx)
	tables, err := db.Migrator().GetTables()
	if err != nil {
		cleanup()
		return "", manifest, fmt.Errorf("读取数据表失败：%w", err)
	}

	blocks := make([]backupTableBlock, 0, 8)
	blocksSize := int64(0)
	volumeIndex := 0
	flush := func() error {
		if len(blocks) == 0 {
			return nil
		}
		payload := backupVolumePayload{Blocks: blocks}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		var buf strings.Builder
		gz := gzip.NewWriter(&buf)
		if _, err := gz.Write(raw); err != nil {
			_ = gz.Close()
			return err
		}
		if err := gz.Close(); err != nil {
			return err
		}
		data := []byte(buf.String())
		sum := sha256.Sum256(data)
		name := fmt.Sprintf("%s/vol-%04d.json.gz", backupVolumesDir, volumeIndex+1)
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), data, 0644); err != nil {
			return err
		}
		manifest.Volumes = append(manifest.Volumes, BackupVolumeMeta{
			File: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]),
		})
		volumeIndex++
		blocks = make([]backupTableBlock, 0, 8)
		blocksSize = 0
		return nil
	}

	for _, name := range tables {
		if err := ctx.Err(); err != nil {
			cleanup()
			return "", manifest, err
		}
		if !backupTableNameRe.MatchString(name) {
			continue
		}

		var count int64
		if err := db.Table(name).Count(&count).Error; err != nil {
			continue
		}
		manifest.Tables = append(manifest.Tables, BackupTableMeta{Name: name, Rows: count})
		if count == 0 {
			continue
		}

		orderByID := db.Migrator().HasColumn(name, "id")
		offset := 0
		for {
			if err := ctx.Err(); err != nil {
				cleanup()
				return "", manifest, err
			}
			// 每批新建 statement，避免复用链时 Limit/Offset/Dest 互相污染
			query := db.Table(name)
			if orderByID {
				query = query.Order("id asc")
			}
			rows := make([]map[string]any, 0, backupBatchSize)
			if err := query.Limit(backupBatchSize).Offset(offset).Find(&rows).Error; err != nil {
				cleanup()
				return "", manifest, fmt.Errorf("读取表 %s 失败：%w", name, err)
			}
			if len(rows) == 0 {
				break
			}
			if masked {
				for _, row := range rows {
					maskBackupRow(name, row)
				}
			}
			raw, err := json.Marshal(rows)
			if err != nil {
				cleanup()
				return "", manifest, err
			}
			blocks = append(blocks, backupTableBlock{Table: name, Rows: rows})
			blocksSize += int64(len(raw))
			if blocksSize >= volumeLimit {
				if err := flush(); err != nil {
					cleanup()
					return "", manifest, err
				}
			}
			offset += len(rows)
			if int64(offset) >= count {
				break
			}
		}
	}
	if err := flush(); err != nil {
		cleanup()
		return "", manifest, err
	}
	if err := writeBackupManifest(dir, manifest); err != nil {
		cleanup()
		return "", manifest, err
	}
	return dir, manifest, nil
}

// ExportAttachments - 打包本地附件到 dir/attachments/，云存储（COS / 多吉云）附件只计数
//
// 会把更新后的 manifest 重新写回 dir/manifest.json。
func ExportAttachments(ctx context.Context, dir string, manifest *Manifest) error {
	var items []map[string]any
	if err := DB.Drive().WithContext(ctx).Table(backupTablePrefix+"attachment").
		Select("save_path", "storage_driver").Find(&items).Error; err != nil {
		// 附件表不存在时视为 0 个附件（迁移未完成的老库）
		manifest.AttachmentCount = 0
		manifest.CosOnly = 0
		return writeBackupManifest(dir, *manifest)
	}

	attachDir := filepath.Join(dir, backupAttachmentsDir)
	if err := os.MkdirAll(attachDir, 0755); err != nil {
		return err
	}
	defaultDriver := cast.ToString(StorageToml.Get("default"))
	if defaultDriver == "" {
		defaultDriver = "local"
	}

	packed, cosOnly := 0, 0
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		savePath := cast.ToString(item["save_path"])
		if savePath == "" {
			continue
		}
		driver := cast.ToString(item["storage_driver"])
		if driver == "" {
			driver = defaultDriver
		}
		if driver != "local" {
			cosOnly++
			continue
		}
		src, err := backupLocalAttachmentPath(savePath)
		if err != nil {
			continue
		}
		// zip 内相对路径：/storage/2026-09/26/a.jpg → attachments/storage/2026-09/26/a.jpg
		rel := strings.TrimPrefix(filepath.ToSlash(savePath), "/")
		if rel == "" || strings.HasPrefix(rel, "..") {
			continue
		}
		dst := filepath.Join(attachDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			continue
		}
		if err := backupCopyFile(src, dst); err != nil {
			// 单个附件缺失不阻断整体备份（记录缺失数量即可）
			continue
		}
		packed++
	}
	manifest.AttachmentCount = packed
	manifest.CosOnly = cosOnly
	return writeBackupManifest(dir, *manifest)
}

// ============================== 校验 ==============================

// ImportValidate - 校验备份目录：格式版本 / SHA256 / 卷文件齐全；返回预览，不写库
func ImportValidate(ctx context.Context, manifestPath string) (RestorePreview, error) {
	preview := RestorePreview{Warnings: make([]string, 0)}
	dir, err := backupResolveDir(manifestPath)
	if err != nil {
		return preview, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, backupManifestName))
	if err != nil {
		return preview, fmt.Errorf("读取 manifest.json 失败：%w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return preview, fmt.Errorf("manifest.json 解析失败：%w", err)
	}
	if manifest.FormatVersion != BackupFormatVersion {
		return preview, fmt.Errorf("备份格式版本不兼容（当前 %s，包内 %s）", BackupFormatVersion, manifest.FormatVersion)
	}

	preview.FormatVersion = manifest.FormatVersion
	preview.INISVersion = manifest.INISVersion
	preview.ExportTime = manifest.ExportTime
	preview.Masked = manifest.Masked
	preview.Tables = manifest.Tables
	preview.TableCount = len(manifest.Tables)
	for _, t := range manifest.Tables {
		preview.RowCount += t.Rows
	}
	preview.VolumeCount = len(manifest.Volumes)
	preview.AttachmentCount = manifest.AttachmentCount
	preview.CosOnly = manifest.CosOnly
	preview.ConfigFiles = manifest.ConfigFiles

	shaOK := true
	for _, vol := range manifest.Volumes {
		if err := ctx.Err(); err != nil {
			return preview, err
		}
		path := backupSafeJoin(dir, vol.File)
		if path == "" {
			preview.Warnings = append(preview.Warnings, "非法卷文件名："+vol.File)
			shaOK = false
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			preview.Warnings = append(preview.Warnings, "缺少卷文件："+vol.File)
			shaOK = false
			continue
		}
		if vol.Size > 0 && info.Size() != vol.Size {
			preview.Warnings = append(preview.Warnings, "卷大小不符："+vol.File)
			shaOK = false
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			preview.Warnings = append(preview.Warnings, "无法读取卷："+vol.File)
			shaOK = false
			continue
		}
		hasher := sha256.New()
		_, copyErr := io.Copy(hasher, f)
		_ = f.Close()
		if copyErr != nil || hex.EncodeToString(hasher.Sum(nil)) != vol.SHA256 {
			preview.Warnings = append(preview.Warnings, "SHA256 校验失败："+vol.File)
			shaOK = false
		}
	}
	preview.SHA256OK = shaOK
	if !shaOK {
		return preview, errors.New("备份包完整性校验失败：" + strings.Join(preview.Warnings, "；"))
	}
	if manifest.Masked {
		preview.Warnings = append(preview.Warnings, "该备份已脱敏，恢复后敏感字段为掩码，请勿用于完整迁移")
	}
	if len(manifest.ConfigFiles) > 0 {
		preview.Warnings = append(preview.Warnings, "配置文件需人工比对，恢复不会自动覆盖 config/*.toml")
	}
	return preview, nil
}

// ============================== 恢复 ==============================

// Restore - 按 manifest 把卷写回数据库（事务）+ 还原本地附件
//
// 调用方必须先确认 confirm=yes 并通过 ImportValidate；本函数不自动覆盖 config/*.toml。
func Restore(ctx context.Context, manifestPath string) (RestoreResult, error) {
	result := RestoreResult{Warnings: make([]string, 0)}
	dir, err := backupResolveDir(manifestPath)
	if err != nil {
		return result, err
	}
	preview, err := ImportValidate(ctx, dir)
	if err != nil {
		return result, err
	}
	result.Masked = preview.Masked
	for _, cf := range preview.ConfigFiles {
		result.ConfigManual = append(result.ConfigManual, cf.Path)
	}

	raw, err := os.ReadFile(filepath.Join(dir, backupManifestName))
	if err != nil {
		return result, err
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return result, err
	}

	// 当前库里真实存在的表：只写回白名单内的表，防止注入与误建表
	actual := make(map[string]bool)
	if tables, err := DB.Drive().Migrator().GetTables(); err == nil {
		for _, t := range tables {
			actual[t] = true
		}
	}

	tx := DB.Drive().WithContext(ctx).Begin()
	if tx.Error != nil {
		return result, fmt.Errorf("开启事务失败：%w", tx.Error)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	for _, vol := range manifest.Volumes {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		path := backupSafeJoin(dir, vol.File)
		if path == "" {
			return result, errors.New("非法卷文件名：" + vol.File)
		}
		f, err := os.Open(path)
		if err != nil {
			return result, err
		}
		gz, err := gzip.NewReader(f)
		if err != nil {
			_ = f.Close()
			return result, fmt.Errorf("卷解压失败 %s：%w", vol.File, err)
		}
		decoded, err := io.ReadAll(io.LimitReader(gz, 1<<30)) // 单卷解压上限 1GB
		_ = gz.Close()
		_ = f.Close()
		if err != nil {
			return result, fmt.Errorf("卷读取失败 %s：%w", vol.File, err)
		}
		var payload backupVolumePayload
		if err := json.Unmarshal(decoded, &payload); err != nil {
			return result, fmt.Errorf("卷解析失败 %s：%w", vol.File, err)
		}
		for _, block := range payload.Blocks {
			name := block.Table
			if !backupTableNameRe.MatchString(name) || !actual[name] {
				result.Warnings = append(result.Warnings, "跳过不存在或非法的数据表："+name)
				continue
			}
			quoted := "`" + name + "`"
			if err := tx.Exec("DELETE FROM " + quoted).Error; err != nil {
				return result, fmt.Errorf("清空表 %s 失败：%w", name, err)
			}
			if len(block.Rows) == 0 {
				continue
			}
			// CreateInBatches 会在同一事务内分批插入；float64/string 由 GORM 按列类型转换
			if err := tx.Table(name).CreateInBatches(block.Rows, backupBatchSize).Error; err != nil {
				return result, fmt.Errorf("写入表 %s 失败：%w", name, err)
			}
			result.TablesRestored++
			result.RowsRestored += int64(len(block.Rows))
		}
	}

	if err := tx.Commit().Error; err != nil {
		return result, fmt.Errorf("提交事务失败：%w", err)
	}
	committed = true

	// 附件还原在事务外：文件 IO 不可回滚，失败只记录，不影响已提交的数据库
	attachDir := filepath.Join(dir, backupAttachmentsDir)
	if info, err := os.Stat(attachDir); err == nil && info.IsDir() {
		err := filepath.Walk(attachDir, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(attachDir, path)
			if err != nil || rel == "" || strings.HasPrefix(rel, "..") {
				return nil
			}
			target, ok := backupAttachmentTarget(rel)
			if !ok {
				result.Warnings = append(result.Warnings, "跳过非法附件路径："+rel)
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				result.Warnings = append(result.Warnings, "创建附件目录失败："+rel)
				return nil
			}
			if err := backupCopyFile(path, target); err != nil {
				result.Warnings = append(result.Warnings, "还原附件失败："+rel)
			} else {
				result.AttachmentsRestored++
			}
			return nil
		})
		if err != nil {
			result.Warnings = append(result.Warnings, "扫描附件目录失败："+err.Error())
		}
	}

	return result, nil
}

// ============================== 内部辅助 ==============================

// backupResolveDir - manifestPath 允许传目录或目录里的 manifest.json
func backupResolveDir(p string) (string, error) {
	if p == "" {
		return "", errors.New("备份路径不能为空")
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return p, nil
	}
	if strings.EqualFold(filepath.Base(p), backupManifestName) {
		return filepath.Dir(p), nil
	}
	return "", errors.New("备份路径必须是目录或 manifest.json")
}

// backupSafeJoin - 拒绝绝对路径与 .. 穿越，返回 dir 下的安全路径
func backupSafeJoin(dir, rel string) string {
	rel = filepath.FromSlash(rel)
	if rel == "" || filepath.IsAbs(rel) {
		return ""
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return ""
	}
	joined := filepath.Clean(filepath.Join(dir, clean))
	root := filepath.Clean(dir)
	if joined != root && !strings.HasPrefix(joined, root+string(filepath.Separator)) {
		return ""
	}
	return joined
}

// backupLocalAttachmentPath - save_path（如 /storage/2026-09/26/a.jpg）→ 物理路径 public/storage/...
// 与 storage.go Delete 的防穿越口径一致：clean 后必须仍在 public/ 下。
func backupLocalAttachmentPath(savePath string) (string, error) {
	path := "public" + filepath.FromSlash(savePath)
	if !filepath.IsAbs(savePath) && !strings.HasPrefix(filepath.ToSlash(savePath), "/") {
		path = filepath.Join("public", filepath.FromSlash(savePath))
	}
	clean := filepath.Clean(path)
	if clean != "public" && !strings.HasPrefix(clean, "public"+string(filepath.Separator)) {
		return "", errors.New("非法的文件路径！")
	}
	return clean, nil
}

// backupAttachmentTarget - zip 内 attachments/ 下的相对路径 → public/ 下的还原目标
func backupAttachmentTarget(rel string) (string, bool) {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", false
	}
	target := filepath.Clean(filepath.Join("public", clean))
	if target != "public" && !strings.HasPrefix(target, "public"+string(filepath.Separator)) {
		return "", false
	}
	return target, true
}

// backupCopyFile - 流式复制文件（不整块读进内存）
func backupCopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// backupConfigFiles - 列出需人工处理的配置文件（只算 SHA256，不读内容进包）
func backupConfigFiles() []BackupConfigFile {
	names := []struct {
		Name string
		Desc string
	}{
		{"app", "应用配置"}, {"cache", "缓存配置"}, {"log", "日志配置"},
		{"sms", "短信配置（含密钥）"}, {"storage", "存储配置（含云存储密钥）"},
		{"sensitive", "敏感词库"}, {"audit", "审核配置（含密钥）"},
		{"database", "数据库配置"}, {"crypt", "加密配置（含会话密钥）"},
	}
	result := make([]BackupConfigFile, 0, len(names))
	for _, item := range names {
		path := fmt.Sprintf("%s/%s.%s", ConfigPath, item.Name, ModeToml)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		hasher := sha256.New()
		_, copyErr := io.Copy(hasher, f)
		_ = f.Close()
		sum := ""
		if copyErr == nil {
			sum = hex.EncodeToString(hasher.Sum(nil))
		}
		result = append(result, BackupConfigFile{Path: path, SHA256: sum, Description: item.Desc})
	}
	return result
}

// maskBackupRow - 对导出副本脱敏（不修改原库数据）
func maskBackupRow(table string, row map[string]any) {
	for key := range row {
		lower := strings.ToLower(key)
		if backupSensitiveFieldNames[lower] {
			row[key] = Comm.MaskSecret(cast.ToString(row[key]))
		}
	}
	// config 表：按 key 判断 value/json/text 是否含密钥
	if table != backupTablePrefix+"config" {
		return
	}
	key := cast.ToString(row["key"])
	if !backupSensitiveConfigKeyRe.MatchString(key) {
		return
	}
	for _, field := range []string{"value", "json", "text"} {
		if v, ok := row[field]; ok {
			row[field] = Comm.MaskSecret(cast.ToString(v))
		}
	}
}

// writeBackupManifest - 写 manifest.json（格式化，便于人工查看）
func writeBackupManifest(dir string, manifest Manifest) error {
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, backupManifestName), raw, 0644)
}

// attachmentCounts - 统计本地 / 云存储（字段名 cos 为兼容历史 JSON 保留）附件数量
func attachmentCounts(ctx context.Context) (local int, cos int, err error) {
	var rows []map[string]any
	if err := DB.Drive().WithContext(ctx).Table(backupTablePrefix + "attachment").
		Select("storage_driver").Find(&rows).Error; err != nil {
		return 0, 0, err
	}
	defaultDriver := cast.ToString(StorageToml.Get("default"))
	if defaultDriver == "" {
		defaultDriver = "local"
	}
	for _, item := range rows {
		driver := cast.ToString(item["storage_driver"])
		if driver == "" {
			driver = defaultDriver
		}
		if driver == "local" {
			local++
		} else {
			cos++
		}
	}
	return local, cos, nil
}
