package theme

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"inis/app/facade"

	"github.com/unti-io/go-utils/utils"
)

// buildZip - 组装测试用主题包
func buildZip(t *testing.T, files map[string]string) []byte {
	t.Helper()

	buffer := new(bytes.Buffer)
	writer := zip.NewWriter(buffer)

	for name, body := range files {
		item, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := item.Write([]byte(body)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buffer.Bytes()
}

func chdirTemp(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	return dir
}

const testManifest = `{"key":"aurora","name":"Aurora","version":"1.0.0","description":"测试主题","author":"tester"}`

func TestInstallListPreviewRemove(t *testing.T) {
	chdirTemp(t)

	body := buildZip(t, map[string]string{
		"theme.json":       testManifest,
		"dist/index.html":  "<!doctype html><title>aurora</title>",
		"dist/static/a.js": "console.log('aurora')",
		"screenshot.png":   "\x89PNG\r\n\x1a\ntest",
		"README.md":        "ignored",
	})

	pack, err := InstallPack(bytes.NewReader(body), int64(len(body)), false)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if pack.Key != "aurora" || pack.Name != "Aurora" {
		t.Fatalf("unexpected pack: %+v", pack)
	}

	// 文件落位
	raw, err := os.ReadFile(filepath.Join(PacksDir, "aurora", "dist", "index.html"))
	if err != nil || !strings.Contains(string(raw), "aurora") {
		t.Fatalf("index.html missing: %v", err)
	}

	// 预览图
	file := PreviewFile("aurora")
	if file == nil {
		t.Fatal("preview not found")
	}
	if !strings.HasPrefix(file.Type, "image/png") {
		t.Fatalf("preview type: %s", file.Type)
	}
	if file.Name != PackPreview {
		t.Fatalf("preview name: %s", file.Name)
	}

	// 列表里能看到
	found := false
	for _, item := range ListPacks() {
		if item.Key == "aurora" {
			found = true
			if item.Name != "Aurora" || item.BuiltIn || item.Active {
				t.Fatalf("list item: %+v", item)
			}
		}
	}
	if !found {
		t.Fatal("pack not listed")
	}

	// 重复安装需要显式覆盖
	if _, err := InstallPack(bytes.NewReader(body), int64(len(body)), false); err == nil {
		t.Fatal("duplicate install should fail")
	}

	// 覆盖安装
	if _, err := InstallPack(bytes.NewReader(body), int64(len(body)), true); err != nil {
		t.Fatalf("overwrite install: %v", err)
	}

	if err := RemovePack("aurora"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(PacksDir, "aurora")); !os.IsNotExist(err) {
		t.Fatal("pack dir still exists")
	}
}

func TestInstallWithSingleRootDir(t *testing.T) {
	chdirTemp(t)

	body := buildZip(t, map[string]string{
		"aurora/theme.json":      `{"name":"Aurora","version":"1.0.0"}`,
		"aurora/dist/index.html": "<!doctype html>",
	})

	pack, err := InstallPack(bytes.NewReader(body), int64(len(body)), false)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if pack.Key != "aurora" {
		t.Fatalf("key from dir: %s", pack.Key)
	}
}

func TestInstallRejectsUnsafe(t *testing.T) {
	chdirTemp(t)

	cases := map[string]map[string]string{
		"missing manifest": {"dist/index.html": "x"},
		"missing index":    {"theme.json": `{"key":"aurora","name":"Aurora"}`},
		"builtin key":      {"theme.json": `{"key":"mellow","name":"Mellow"}`, "dist/index.html": "x"},
		"bad key":          {"theme.json": `{"key":"../evil","name":"Evil"}`, "dist/index.html": "x"},
		"traversal":        {"theme.json": `{"key":"aurora","name":"Aurora"}`, "dist/index.html": "x", "../evil.txt": "x"},
		"deep nesting":     {"a/b/theme.json": `{"key":"aurora","name":"Aurora"}`, "a/b/dist/index.html": "x"},
	}

	for name, files := range cases {
		body := buildZip(t, files)
		if _, err := InstallPack(bytes.NewReader(body), int64(len(body)), false); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}

func TestActivePackGuards(t *testing.T) {
	chdirTemp(t)

	// 主题不存在
	if err := SetActivePack("nope"); err == nil {
		t.Fatal("expected error for missing pack")
	}

	// 内置主题恒可用
	if err := SetActivePack("mellow"); err != nil {
		t.Fatalf("builtin activate: %v", err)
	}

	// 未安装时 ActivePackKey 恒为内置（安装向导只在内置产物里）
	body := buildZip(t, map[string]string{
		"theme.json":      `{"key":"aurora","name":"Aurora"}`,
		"dist/index.html": "<!doctype html>",
	})
	if _, err := InstallPack(bytes.NewReader(body), int64(len(body)), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := SetActivePack("aurora"); err != nil {
		t.Fatalf("activate aurora: %v", err)
	}
	if got := ActivePackKey(); got != PackBuiltinKey {
		t.Fatalf("before install active=%s, want %s", got, PackBuiltinKey)
	}

	// 产物目录能解析出来，且 Lookup 从主题里取文件
	source := packEntryFS("aurora")
	if source == nil {
		t.Fatal("pack fs nil")
	}
	file := loadIn(source, "index.html")
	if file == nil || !strings.Contains(string(file.Body), "doctype") {
		t.Fatal("pack index.html not loadable")
	}
}

// markInstalled - 在临时目录里伪造「已安装」状态
//
// facade.Installed() 只看 config/database.toml 是否存在 + config/app.toml 的 app.installed，
// 不需要真的连数据库，所以测试里可以用一份最小配置模拟装好之后的站点。
func markInstalled(t *testing.T) {
	t.Helper()

	if err := os.MkdirAll("config", 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.WriteFile("config/database.toml", []byte(""), 0o644); err != nil {
		t.Fatalf("write database.toml: %v", err)
	}
	if err := os.WriteFile("config/app.toml", []byte("[app]\ninstalled = true\n"), 0o644); err != nil {
		t.Fatalf("write app.toml: %v", err)
	}

	old := facade.AppToml
	item := utils.Viper(utils.ViperModel{Path: "config", Mode: "toml", Name: "app"}).Read()
	if item.Error != nil {
		t.Fatalf("read app.toml: %v", item.Error)
	}
	facade.AppToml = &item
	t.Cleanup(func() { facade.AppToml = old })
}

// TestLookupUsesActivePack - 装好之后 Lookup 必须优先从启用的主题里取文件
func TestLookupUsesActivePack(t *testing.T) {
	chdirTemp(t)
	markInstalled(t)

	body := buildZip(t, map[string]string{
		"theme.json":       `{"key":"aurora","name":"Aurora"}`,
		"dist/index.html":  "<!doctype html><title>AURORA THEME</title>",
		"dist/static/a.js": "console.log('aurora')",
	})
	if _, err := InstallPack(bytes.NewReader(body), int64(len(body)), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := SetActivePack("aurora"); err != nil {
		t.Fatalf("activate: %v", err)
	}

	if got := ActivePackKey(); got != "aurora" {
		t.Fatalf("active=%s, want aurora", got)
	}

	index := Lookup("/")
	if index == nil || !strings.Contains(string(index.Body), "AURORA THEME") {
		t.Fatal("index.html should come from active pack")
	}

	asset := Lookup("/static/a.js")
	if asset == nil || !strings.Contains(string(asset.Body), "aurora") {
		t.Fatal("static asset should come from active pack")
	}

	// 深链（主题里没有对应目录）返回 nil，由 config/app.go 的 handleThemeRoute 再回退到 index.html
	if Lookup("/user/profile") != nil {
		t.Fatal("unknown deep link should miss")
	}

	// 卸载当前主题会被拒绝
	if err := RemovePack("aurora"); err == nil {
		t.Fatal("removing active pack should fail")
	}

	// 切回内置后不再读主题文件
	if err := SetActivePack(PackBuiltinKey); err != nil {
		t.Fatalf("back to builtin: %v", err)
	}
	if Lookup("/static/a.js") != nil {
		t.Fatal("builtin should not contain pack asset")
	}
}

// TestAuthPagesFallback - 主题没声明 auth_pages 时，认证页入口回退内置主题
func TestAuthPagesFallback(t *testing.T) {
	chdirTemp(t)
	markInstalled(t)

	install := func(manifest string) {
		t.Helper()
		body := buildZip(t, map[string]string{
			"theme.json":      manifest,
			"dist/index.html": "<!doctype html><title>aurora</title>",
		})
		if _, err := InstallPack(bytes.NewReader(body), int64(len(body)), true); err != nil {
			t.Fatalf("install: %v", err)
		}
	}

	install(`{"key":"aurora","name":"Aurora"}`)
	if err := SetActivePack("aurora"); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if ActivePackAuthPages() {
		t.Fatal("未声明 auth_pages 时应回退内置认证页")
	}

	install(`{"key":"aurora","name":"Aurora","auth_pages":true}`)
	if err := SetActivePack("aurora"); err != nil {
		t.Fatalf("reactivate: %v", err)
	}
	if !ActivePackAuthPages() {
		t.Fatal("声明 auth_pages 后应使用主题自己的认证页")
	}

	// 内置主题恒为 true
	if err := SetActivePack(PackBuiltinKey); err != nil {
		t.Fatalf("back to builtin: %v", err)
	}
	if !ActivePackAuthPages() {
		t.Fatal("builtin should always provide auth pages")
	}
}

// TestActivePackInfo - 后台概览展示的「当前主题名称 / 版本」
func TestActivePackInfo(t *testing.T) {
	chdirTemp(t)
	markInstalled(t)

	// 未启用外部主题：内置主题的名称与版本口径与 ListPacks 一致
	if name, version := ActivePackInfo(); name != "Mellow" || version != "内置" {
		t.Fatalf("builtin info = (%s, %s), want (Mellow, 内置)", name, version)
	}

	body := buildZip(t, map[string]string{
		"theme.json":      `{"key":"aurora","name":"Aurora","version":"1.2.3"}`,
		"dist/index.html": "<!doctype html>",
	})
	if _, err := InstallPack(bytes.NewReader(body), int64(len(body)), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := SetActivePack("aurora"); err != nil {
		t.Fatalf("activate: %v", err)
	}

	if name, version := ActivePackInfo(); name != "Aurora" || version != "1.2.3" {
		t.Fatalf("active info = (%s, %s), want (Aurora, 1.2.3)", name, version)
	}
}

// TestThemeSettingsInPack - 主题设置 schema 从清单下发，内置主题提供侧栏与悬浮按钮入口
func TestThemeSettingsInPack(t *testing.T) {
	chdirTemp(t)
	markInstalled(t)

	builtin := ListPacks()[0]
	if builtin.Settings == nil || len(builtin.Settings.Fields) != 2 ||
		builtin.Settings.Fields[0].Type != "component" || builtin.Settings.Fields[0].Component != "sidebar" ||
		builtin.Settings.Fields[1].Component != "float-buttons" {
		t.Fatalf("builtin settings = %+v", builtin.Settings)
	}

	manifest := `{"key":"aurora","name":"Aurora","settings":{"title":"Aurora 设置","fields":[{"key":"accent","label":"强调色","type":"color","default":"#ff0000"}]}}`
	body := buildZip(t, map[string]string{
		"theme.json":      manifest,
		"dist/index.html": "<!doctype html>",
	})
	pack, err := InstallPack(bytes.NewReader(body), int64(len(body)), false)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if pack.Settings == nil || pack.Settings.Title != "Aurora 设置" || len(pack.Settings.Fields) != 1 {
		t.Fatalf("installed settings = %+v", pack.Settings)
	}
	for _, item := range ListPacks() {
		if item.Key == "aurora" {
			if item.Settings == nil || item.Settings.Fields[0].Key != "accent" {
				t.Fatalf("list settings = %+v", item.Settings)
			}
			return
		}
	}
	t.Fatal("aurora not found in packs")
}

// TestLookupBuiltinSkipsActivePack - 认证页回退只能取内置产物，不能命中当前主题
func TestLookupBuiltinSkipsActivePack(t *testing.T) {
	chdirTemp(t)
	markInstalled(t)

	body := buildZip(t, map[string]string{
		"theme.json":      `{"key":"aurora","name":"Aurora"}`,
		"dist/index.html": "<!doctype html><title>AURORA THEME</title>",
	})
	if _, err := InstallPack(bytes.NewReader(body), int64(len(body)), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := SetActivePack("aurora"); err != nil {
		t.Fatalf("activate: %v", err)
	}

	old := dist
	dist = fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<title>BUILTIN THEME</title>")},
	}
	t.Cleanup(func() { dist = old })

	if file := Lookup("/index.html"); file == nil || !strings.Contains(string(file.Body), "AURORA THEME") {
		t.Fatal("Lookup should prefer active pack")
	}
	if file := LookupBuiltin("/index.html"); file == nil || !strings.Contains(string(file.Body), "BUILTIN THEME") {
		t.Fatal("LookupBuiltin should skip active pack")
	}
}
