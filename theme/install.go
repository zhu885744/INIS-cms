package theme

// 主题包安装（zip）
//
// 上传的 zip 只有一个约定：根目录（或唯一一层子目录）里要有 theme.json，
// 且清单 entry 指向的目录里要有 index.html。其余文件按原结构解到 themes/<key>/。
//
// 安全约束（上传的是压缩包，必须当成不可信输入）：
//   - 大小上限：zip ≤ 32MB、解压总量 ≤ 256MB、单文件 ≤ 32MB、条目数 ≤ 5000（防压缩炸弹）；
//   - 路径：拒绝绝对路径、..、反斜杠、符号链接，解压后必须仍在主题目录内；
//   - key：只允许小写字母 / 数字 / 中划线，且不能是内置主题的 key；
//   - 安装先解到临时目录、校验通过后再整体 rename，失败不会留下半个主题。

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// PackZipMaxSize 主题包大小上限（32MB，前端提示文案与此一致）
	PackZipMaxSize = 32 << 20
	// packUnpackMaxBytes 解压后的总大小上限
	packUnpackMaxBytes = 256 << 20
	// packUnpackMaxFile 单文件解压上限
	packUnpackMaxFile = 32 << 20
	// packUnpackMaxFiles 压缩包内条目数上限
	packUnpackMaxFiles = 5000
	// packManifestMaxSize theme.json 自身的大小上限
	packManifestMaxSize = 64 << 10
)

// packZipEntry - 待解压的条目（rel 已相对主题根目录）
type packZipEntry struct {
	rel  string
	file *zip.File
}

// InstallPack - 安装一个主题 zip
//
// reader 为上传内容，size 为上传声明的大小（用于第一道限流）。
// overwrite 为 true 时允许覆盖同名主题（覆盖失败会恢复旧目录）。
func InstallPack(reader io.Reader, size int64, overwrite bool) (Pack, error) {
	if size <= 0 {
		return Pack{}, fmt.Errorf("主题包内容为空")
	}
	if size > PackZipMaxSize {
		return Pack{}, fmt.Errorf("主题包不能超过 %dMB", PackZipMaxSize>>20)
	}

	// 先落临时文件：zip 需要随机读（zip.OpenReader 只接受文件路径），
	// 同时再限一次长度，防止声明的 size 与实际内容不一致
	tmp, err := os.CreateTemp("", "inis-theme-*.zip")
	if err != nil {
		return Pack{}, fmt.Errorf("创建临时文件失败：%v", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	written, err := io.Copy(tmp, io.LimitReader(reader, PackZipMaxSize+1))
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Pack{}, fmt.Errorf("读取主题包失败：%v", err)
	}
	if written > PackZipMaxSize {
		return Pack{}, fmt.Errorf("主题包不能超过 %dMB", PackZipMaxSize>>20)
	}

	archive, err := zip.OpenReader(tmpPath)
	if err != nil {
		return Pack{}, fmt.Errorf("主题包不是有效的 zip 文件")
	}
	defer archive.Close()

	entries, prefix, err := collectPackEntries(archive.File)
	if err != nil {
		return Pack{}, err
	}

	// 清单必须在根目录（或唯一一层子目录）里，且大小可控
	var manifestRaw []byte
	for _, entry := range entries {
		if entry.rel == PackManifest {
			if entry.file.UncompressedSize64 > packManifestMaxSize {
				return Pack{}, fmt.Errorf("%s 过大", PackManifest)
			}
			manifestRaw, err = readZipFile(entry.file, packManifestMaxSize)
			if err != nil {
				return Pack{}, fmt.Errorf("读取 %s 失败", PackManifest)
			}
			break
		}
	}
	if len(manifestRaw) == 0 {
		return Pack{}, fmt.Errorf("主题包根目录缺少 %s", PackManifest)
	}

	var manifest Manifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return Pack{}, fmt.Errorf("主题清单格式错误：%v", err)
	}

	key := normalizePackKey(manifest.Key)
	if key == "" {
		// 清单没写 key 时用根目录名（单层目录包），再不行就报错
		key = normalizePackKey(strings.Trim(prefix, "/"))
	}
	if key == "" {
		return Pack{}, fmt.Errorf("主题清单缺少 key（或用单层目录名命名主题包）")
	}
	if key == PackBuiltinKey {
		return Pack{}, fmt.Errorf("%s 是内置主题的标识，请换一个 key", PackBuiltinKey)
	}
	if !packKeyPattern.MatchString(key) {
		return Pack{}, fmt.Errorf("主题 key 只能是小写字母、数字与中划线（2-32 位）")
	}

	if strings.TrimSpace(manifest.Name) == "" {
		return Pack{}, fmt.Errorf("主题清单缺少 name")
	}

	// 产物目录必须真的存在 index.html，否则装完就是白屏
	entry := manifest.entry()
	indexRel := path.Join(entry, "index.html")
	found := false
	for _, item := range entries {
		if item.rel == indexRel {
			found = true
			break
		}
	}
	if !found {
		return Pack{}, fmt.Errorf("主题产物缺少 %s（entry=%s）", indexRel, entry)
	}

	if err := os.MkdirAll(PacksDir, 0o755); err != nil {
		return Pack{}, fmt.Errorf("创建主题目录失败：%v", err)
	}

	target := filepath.Join(PacksDir, key)
	if info, statErr := os.Stat(target); statErr == nil && info.IsDir() {
		if !overwrite {
			return Pack{}, fmt.Errorf("已安装同名主题（%s），如需覆盖请勾选「覆盖安装」", key)
		}
	}

	// 解压到临时目录，全部写完再整体换上去：中途失败不会破坏已有主题
	staging, err := os.MkdirTemp(PacksDir, ".install-")
	if err != nil {
		return Pack{}, fmt.Errorf("创建临时目录失败：%v", err)
	}
	// rename 成功后 staging 已不存在，这句只会清理失败路径
	defer os.RemoveAll(staging)

	for _, item := range entries {
		if err := writeZipEntry(staging, item); err != nil {
			return Pack{}, err
		}
	}

	if err := replacePackDir(staging, target); err != nil {
		return Pack{}, err
	}

	// 安装后立刻失效缓存：同名覆盖时旧的文件系统缓存必须重读
	invalidatePackCache(key)
	invalidatePackCache("")

	return Pack{
		Key:         key,
		Name:        manifest.Name,
		Version:     manifest.Version,
		Description: manifest.Description,
		Author:      manifest.Author,
		Active:      ActivePackKey() == key,
		HasPreview:  PreviewFile(key) != nil,
		Settings:    manifest.Settings,
	}, nil
}

// collectPackEntries - 规整压缩包条目，确定主题根前缀
//
// 允许两种结构：
//
//	theme.json + dist/...                 （根目录就是主题根）
//	aurora/theme.json + aurora/dist/...   （单层目录包，压缩时最常见的形态）
func collectPackEntries(files []*zip.File) ([]packZipEntry, string, error) {
	if len(files) == 0 {
		return nil, "", fmt.Errorf("主题包是空的")
	}

	entries := make([]packZipEntry, 0, len(files))
	var total uint64

	for _, file := range files {
		name := strings.ReplaceAll(file.Name, "\\", "/")
		name = strings.TrimPrefix(name, "./")

		// 系统垃圾与隐藏文件不参与主题
		if name == "" || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		if base := path.Base(strings.TrimSuffix(name, "/")); base == ".DS_Store" || strings.HasPrefix(base, "._") {
			continue
		}

		if file.Mode()&os.ModeSymlink != 0 {
			return nil, "", fmt.Errorf("主题包不能包含符号链接：%s", name)
		}
		if file.FileInfo().IsDir() {
			continue
		}

		// 先按原始名判断穿越：path.Clean 会把 "../evil.txt" 静默规整成 "evil.txt"，
		// 不能靠规整后的结果判断（那等于把攻击路径悄悄改成合法路径）
		if strings.HasPrefix(name, "/") || hasDotDotSegment(name) || hasWindowsDrive(name) {
			return nil, "", fmt.Errorf("主题包包含非法路径：%s", name)
		}

		clean := path.Clean(name)
		if clean == "." || clean == "" || strings.HasPrefix(clean, "../") || strings.Contains(clean, "\\") {
			return nil, "", fmt.Errorf("主题包包含非法路径：%s", name)
		}
		name = clean

		if file.UncompressedSize64 > packUnpackMaxFile {
			return nil, "", fmt.Errorf("主题包内文件过大：%s", name)
		}

		total += file.UncompressedSize64
		if total > packUnpackMaxBytes {
			return nil, "", fmt.Errorf("主题包解压后超过 %dMB", packUnpackMaxBytes>>20)
		}
		if len(entries) >= packUnpackMaxFiles {
			return nil, "", fmt.Errorf("主题包内文件过多（上限 %d 个）", packUnpackMaxFiles)
		}

		entries = append(entries, packZipEntry{rel: name, file: file})
	}

	if len(entries) == 0 {
		return nil, "", fmt.Errorf("主题包是空的")
	}

	// 找清单，确定主题根前缀
	prefix := ""
	manifestFound := false
	for _, entry := range entries {
		if entry.rel != PackManifest && !strings.HasSuffix(entry.rel, "/"+PackManifest) {
			continue
		}
		prefix = strings.TrimSuffix(entry.rel, PackManifest)
		manifestFound = true
		break
	}
	if !manifestFound {
		return nil, "", fmt.Errorf("主题包根目录缺少 %s", PackManifest)
	}

	// 只允许「根目录」或「唯一一层子目录」：更深的嵌套几乎都是压缩时多套了一层目录
	if trimmed := strings.TrimSuffix(prefix, "/"); trimmed != "" {
		if strings.Contains(trimmed, "/") {
			return nil, "", fmt.Errorf("主题包目录层级过深：请把 %s 放在压缩包根目录", PackManifest)
		}
	}

	// 去掉前缀，得到相对主题根目录的路径
	relative := make([]packZipEntry, 0, len(entries))
	for _, entry := range entries {
		if prefix != "" && !strings.HasPrefix(entry.rel, prefix) {
			// 前缀目录之外的文件（如压缩时混进的说明文件）直接忽略
			continue
		}
		rel := strings.TrimPrefix(entry.rel, prefix)
		if rel == "" {
			continue
		}
		relative = append(relative, packZipEntry{rel: rel, file: entry.file})
	}

	if len(relative) == 0 {
		return nil, "", fmt.Errorf("主题包是空的")
	}

	sort.Slice(relative, func(i, j int) bool { return relative[i].rel < relative[j].rel })

	return relative, prefix, nil
}

// writeZipEntry - 把一条条目写到主题目录（rel 已校验过）
func writeZipEntry(root string, entry packZipEntry) error {
	target := filepath.Join(root, filepath.FromSlash(entry.rel))

	// 再校验一次最终路径，避免不同平台对路径的解析差异绕过上面的检查
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("解析主题目录失败：%v", err)
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("解析文件路径失败：%v", err)
	}
	if absTarget != absRoot && !strings.HasPrefix(absTarget, absRoot+string(os.PathSeparator)) {
		return fmt.Errorf("主题包包含非法路径：%s", entry.rel)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("创建目录失败：%v", err)
	}

	body, err := readZipFile(entry.file, packUnpackMaxFile)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%v", entry.rel, err)
	}

	if err := os.WriteFile(target, body, 0o644); err != nil {
		return fmt.Errorf("写入文件失败：%v", err)
	}

	return nil
}

// hasDotDotSegment - 原始压缩包路径里是否有 .. 段
func hasDotDotSegment(name string) bool {
	for _, segment := range strings.Split(name, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

// hasWindowsDrive - 是否形如 C:/x（Windows 下会被当成绝对路径）
func hasWindowsDrive(name string) bool {
	if len(name) < 2 || name[1] != ':' {
		return false
	}
	char := name[0]
	return (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
}

// readZipFile - 从 zip 条目读取内容（限长）
func readZipFile(file *zip.File, limit int64) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	var buff bytes.Buffer
	if _, err := io.Copy(&buff, io.LimitReader(reader, limit+1)); err != nil {
		return nil, err
	}
	return buff.Bytes(), nil
}

// replacePackDir - 用临时目录替换主题目录（覆盖安装时先备份旧目录，失败可回滚）
func replacePackDir(staging, target string) error {
	backup := ""

	if _, err := os.Stat(target); err == nil {
		// 备份目录放在 themes/ 下，确保与目标同盘，rename 才是原子的
		tmp, err := os.MkdirTemp(PacksDir, ".old-")
		if err != nil {
			return fmt.Errorf("备份旧主题失败：%v", err)
		}
		backup = tmp

		// MkdirTemp 建出来的空目录 rename 会失败，先删掉
		if err := os.RemoveAll(backup); err != nil {
			return fmt.Errorf("备份旧主题失败：%v", err)
		}
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("备份旧主题失败：%v", err)
		}
	}

	if err := os.Rename(staging, target); err != nil {
		// 回滚：把旧主题放回去，避免覆盖失败后连原主题都没了
		if backup != "" {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("替换主题目录失败：%v", err)
	}

	// MkdirTemp 建出来的是 0700：换成常规目录权限，避免以其他用户部署时读不到主题文件
	_ = os.Chmod(target, 0o755)

	if backup != "" {
		_ = os.RemoveAll(backup)
	}

	return nil
}
