package theme

// 外部主题包（多主题）
//
// 目录约定：themes/<key>/theme.json + themes/<key>/<entry>/index.html
//
//   themes/
//     aurora/
//       theme.json       清单（名称 / 版本 / 作者 / 产物目录）
//       screenshot.png   预览图（固定文件名，放在主题根目录）
//       dist/            前端构建产物（默认目录名，可在清单里用 entry 改）
//         index.html
//         static/...
//
// 为什么内置主题不放进 themes/：
//   - 内置 Mellow 的产物由 go:embed（或 theme/dist 磁盘兜底）提供，是「一个二进制也能跑」的保底；
//   - 内置主题还必须承载安装向导 /install：未安装时第三方主题里多半没有这个页面，
//     所以安装完成前一律强制用内置主题（见 activeFS），避免装站的人被卡在白屏。
//
// 主题切换的生效方式：真的换一套静态产物（不是只改配色），由 config/app.go 的
// NoRoute → theme.Serve 按「当前启用主题」取文件；后台 /admin 由 adminui 独立托管，不受影响。

import (
	"encoding/json"
	"fmt"
	"inis/app/facade"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	// PackBuiltinKey 内置主题（Mellow）的固定 key；不可卸载、不可被同名主题覆盖
	PackBuiltinKey = "mellow"
	// PacksDir 外部主题包的根目录
	PacksDir = "themes"
	// PackManifest 主题清单文件名（放在主题根目录）
	PackManifest = "theme.json"
	// PackPreview 主题预览图：统一为根目录的 screenshot.png，不读清单字段
	PackPreview = "screenshot.png"
	// packDefaultEntry 清单没写 entry 时默认从 dist 目录取产物
	packDefaultEntry = "dist"
)

// packKeyPattern - 主题 key 允许的写法：小写字母 / 数字 / 中划线，2-32 位
//
// key 会直接拼进文件路径（themes/<key>），必须严格限制，不能出现 . / \ 等字符。
var packKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Manifest - 主题清单（themes/<key>/theme.json）
type Manifest struct {
	// Key 目录名（清单里可选，写了必须与目录名一致）
	Key         string `json:"key"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Author      string `json:"author"`
	// Entry 产物目录（相对主题根目录，默认 dist）
	Entry string `json:"entry"`
	// AuthPages 已废弃：系统级 /auth/* 页面与安装向导由 admin 产物提供，
	// 不再由主题覆盖。保留字段只为兼容老清单解析，读写它都不影响系统行为。
	// 主题可以自带登录弹窗或自有前端路径的认证页，但不能占用 /auth/*。
	AuthPages bool `json:"auth_pages"`
	// Settings 主题自定义设置表单（由主题作者在清单里声明，后台按 schema 渲染）
	Settings *ThemeSettings `json:"settings,omitempty"`
}

// ThemeSettings - 主题设置表单定义
//
// 只描述「字段」，不承载值：值按主题 key 存在站点配置 Mellow_functions 的
// theme_settings 里（见 admin/src/views/ThemePacks.vue），主题运行时自行读取。
type ThemeSettings struct {
	Title       string              `json:"title"`
	Description string              `json:"description,omitempty"`
	Fields      []ThemeSettingField `json:"fields"`
}

// ThemeSettingField - 设置项
//
// Type 支持 text / textarea / number / switch / select / color / link / component：
// - link 只提供跳转入口，不写入配置值；
// - component 由后台按 Component 名渲染已有编辑器（如内置主题的 sidebar），保存由该组件负责。
type ThemeSettingField struct {
	Key         string               `json:"key"`
	Label       string               `json:"label"`
	Type        string               `json:"type"`
	Default     any                  `json:"default,omitempty"`
	Options     []ThemeSettingOption `json:"options,omitempty"`
	Placeholder string               `json:"placeholder,omitempty"`
	Hint        string               `json:"hint,omitempty"`
	Url         string               `json:"url,omitempty"`
	Component   string               `json:"component,omitempty"`
}

// ThemeSettingOption - select 类型的选项
type ThemeSettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// entry - 规整后的产物目录名
func (this Manifest) entry() string {
	value := strings.Trim(strings.TrimSpace(this.Entry), "/")
	if value == "" || strings.Contains(value, "..") || strings.Contains(value, "\\") {
		return packDefaultEntry
	}
	return value
}

// Pack - 提供给后台的主题条目
type Pack struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Author      string `json:"author"`
	// BuiltIn 内置主题：不可卸载、不能安装同名包
	BuiltIn bool `json:"builtin"`
	// Active 当前启用
	Active bool `json:"active"`
	// HasPreview 是否有预览图（前端据此决定显示图片还是占位）
	HasPreview bool `json:"has_preview"`
	// AuthPages 是否自带认证页；false 时 /auth/* 由内置主题渲染
	AuthPages bool `json:"auth_pages"`
	// Settings 主题设置表单；没有声明时后台不显示「设置」按钮
	Settings *ThemeSettings `json:"settings,omitempty"`
}

// builtinSettings - 内置 Mellow 的设置表单
//
// 侧边栏模块是复杂结构（见 shared/utils/sidebar.js），不适合塞进通用字段 schema，
// 用 component 字段把已有的可视化编辑器直接嵌进主题设置弹窗。
func builtinSettings() *ThemeSettings {
	return &ThemeSettings{
		Title:       "Mellow 主题设置",
		Description: "内置主题的可视化设置入口",
		Fields: []ThemeSettingField{
			{
				Key:       "sidebar",
				Label:     "个性侧边栏",
				Type:      "component",
				Component: "sidebar",
				Hint:      "管理前台右侧栏的模块与内容",
			},
			{
				Key:       "float_buttons",
				Label:     "右侧悬浮按钮",
				Type:      "component",
				Component: "float-buttons",
				Hint:      "管理前台右侧悬浮按钮与返回顶部入口",
			},
		},
	}
}

// activePackKey - 当前启用的主题 key（从数据库读回后由 SetActivePack 写入）
//
// 用 atomic.Value 而不是加锁字段：每个静态资源请求都会读它，读多写极少。
var activePackKey atomic.Value

// storedPackKey - 内存里记录的启用主题（空串表示没设置过）
func storedPackKey() string {
	if value, ok := activePackKey.Load().(string); ok {
		return value
	}
	return ""
}

// ActivePackKey - 当前实际生效的主题 key
//
// 三层兜底，任何一层不满足都落回内置主题：
//  1. 未完成安装：强制内置（安装向导只在内置产物里）；
//  2. 没有设置过 / 设置的就是内置；
//  3. 配置的主题已被删除、清单损坏或产物不完整（缺 index.html）。
func ActivePackKey() string {
	key := storedPackKey()
	if key == "" || key == PackBuiltinKey || !facade.Installed() {
		return PackBuiltinKey
	}
	if packEntryFS(key) == nil {
		return PackBuiltinKey
	}
	return key
}

// ActivePackAuthPages - 当前启用的主题是否自带认证页
//
// 内置主题恒为 true；外部主题看清单里的 auth_pages（缺省 false）。
// 返回 false 时，/auth/* 的入口 HTML 由内置主题提供（见 config/app.go NoRoute），
// 页面本身仍在内置 SPA 路由里渲染，URL 不变，登录态与接口调用都不受影响。
func ActivePackAuthPages() bool {
	key := ActivePackKey()
	if key == PackBuiltinKey {
		return true
	}

	manifest, err := readManifest(key)
	if err != nil {
		return false
	}

	return manifest.AuthPages
}

// ActivePackInfo - 当前启用主题的名称与版本（给后台概览 / 前端的「当前主题」展示用）
//
// 内置主题没有 theme.json，名称固定 Mellow、版本显示「内置」（与 ListPacks 口径一致）；
// 外部主题读清单，名称缺失时回退 key。
func ActivePackInfo() (name string, version string) {
	key := ActivePackKey()
	if key == PackBuiltinKey {
		return "Mellow", "内置"
	}

	manifest, err := readManifest(key)
	if err != nil {
		return key, ""
	}

	name = strings.TrimSpace(manifest.Name)
	if name == "" {
		name = key
	}
	return name, strings.TrimSpace(manifest.Version)
}

// SetActivePack - 设置启用主题（只改内存；落库由 model 层负责）
//
// 切换前先校验主题确实可用，避免把站点切到一个只会 404 的 key 上。
func SetActivePack(key string) error {
	key = normalizePackKey(key)
	if key == "" {
		key = PackBuiltinKey
	}

	if key != PackBuiltinKey {
		if !packKeyPattern.MatchString(key) {
			return fmt.Errorf("主题标识不合法：只允许小写字母、数字与中划线")
		}
		if _, err := readManifest(key); err != nil {
			return fmt.Errorf("主题不存在或缺少 %s", PackManifest)
		}
		if packEntryFS(key) == nil {
			return fmt.Errorf("主题产物不完整：未找到 index.html")
		}
	}

	activePackKey.Store(key)
	return nil
}

// normalizePackKey - 统一 key 写法（去空格、转小写）
func normalizePackKey(key string) string {
	return strings.ToLower(strings.TrimSpace(key))
}

// packCache - 已解析的主题产物文件系统缓存
//
// 缓存的是 fs.FS（os.DirFS），读文件仍是实时的，只在「安装 / 卸载 / 删除目录」时需要失效，
// 避免每个静态资源请求都去 stat + 读清单。
var (
	packMu    sync.RWMutex
	packCache = map[string]fs.FS{}
)

// packEntryFS - 主题产物目录的文件系统；主题不可用时返回 nil
func packEntryFS(key string) fs.FS {
	packMu.RLock()
	item := packCache[key]
	packMu.RUnlock()
	if item != nil {
		return item
	}

	manifest, err := readManifest(key)
	if err != nil {
		return nil
	}

	dir := filepath.Join(PacksDir, key, manifest.entry())
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		return nil
	}

	source := os.DirFS(dir)
	packMu.Lock()
	packCache[key] = source
	packMu.Unlock()
	return source
}

// invalidatePackCache - 清掉某个主题的产物缓存（key 为空表示全部）
func invalidatePackCache(key string) {
	packMu.Lock()
	defer packMu.Unlock()

	if key == "" {
		packCache = map[string]fs.FS{}
		return
	}
	delete(packCache, key)
}

// readManifest - 读取并做基本校验后的主题清单
//
// 目录名是唯一权威的 key：清单里写了 key 但与目录名不一致时直接报错，
// 避免「装进 themes/a 却自称 b」这种对不上的状态。
func readManifest(key string) (Manifest, error) {
	var manifest Manifest

	if !packKeyPattern.MatchString(key) {
		return manifest, fmt.Errorf("主题标识不合法")
	}

	raw, err := os.ReadFile(filepath.Join(PacksDir, key, PackManifest))
	if err != nil {
		return manifest, err
	}

	if err := json.Unmarshal(raw, &manifest); err != nil {
		return manifest, fmt.Errorf("主题清单格式错误：%v", err)
	}

	if value := normalizePackKey(manifest.Key); value != "" && value != key {
		return manifest, fmt.Errorf("主题清单的 key（%s）与目录名（%s）不一致", value, key)
	}

	manifest.Key = key
	if strings.TrimSpace(manifest.Name) == "" {
		manifest.Name = key
	}

	return manifest, nil
}

// ListPacks - 全部主题（内置主题恒在第一位）
func ListPacks() []Pack {
	active := ActivePackKey()

	items := []Pack{{
		Key:         PackBuiltinKey,
		Name:        "Mellow",
		Version:     "内置",
		Description: "站点自带主题，产物随程序内嵌或读取 theme/dist",
		Author:      "INIS",
		BuiltIn:     true,
		Active:      active == PackBuiltinKey,
		HasPreview:  PreviewFile(PackBuiltinKey) != nil,
		AuthPages:   true,
		Settings:    builtinSettings(),
	}}

	entries, err := os.ReadDir(PacksDir)
	if err != nil {
		// 目录还没建（没有任何外部主题）：只返回内置主题
		return items
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		key := entry.Name()
		if key == PackBuiltinKey {
			// 与内置主题同名的目录一律忽略：内置产物优先级更高，避免出现两个「Mellow」
			continue
		}

		manifest, err := readManifest(key)
		if err != nil {
			facade.Log.Error(map[string]any{"error": err.Error(), "key": key}, "主题清单无效，已跳过")
			continue
		}

		if packEntryFS(key) == nil {
			facade.Log.Error(map[string]any{"key": key}, "主题缺少 index.html，已跳过")
			continue
		}

		items = append(items, Pack{
			Key:         key,
			Name:        manifest.Name,
			Version:     manifest.Version,
			Description: manifest.Description,
			Author:      manifest.Author,
			Active:      active == key,
			HasPreview:  PreviewFile(key) != nil,
			AuthPages:   manifest.AuthPages,
			Settings:    manifest.Settings,
		})
	}

	// 内置主题固定在第一位，其余按名称排序，列表每次打开顺序稳定
	sort.SliceStable(items[1:], func(i, j int) bool {
		return strings.ToLower(items[1+i].Name) < strings.ToLower(items[1+j].Name)
	})

	return items
}

// PreviewFile - 主题预览图；统一读取主题根目录下的 screenshot.png，没有则返回 nil
//
// 内置主题没有 themes/<key> 目录，等价于从自己的产物根目录读取同名文件。
func PreviewFile(key string) *File {
	key = normalizePackKey(key)

	var source fs.FS
	if key == "" || key == PackBuiltinKey {
		source = dist
		if source == nil {
			source = diskDist()
		}
	} else {
		// 清单损坏 / 主题不存在时不从任意目录里读图
		if _, err := readManifest(key); err != nil {
			return nil
		}
		source = os.DirFS(filepath.Join(PacksDir, key))
	}

	if source == nil {
		return nil
	}
	return load(source, PackPreview)
}

// RemovePack - 卸载一个外部主题（只删 themes/<key>，不动内置主题与数据库记录）
func RemovePack(key string) error {
	key = normalizePackKey(key)

	if key == "" || key == PackBuiltinKey {
		return fmt.Errorf("内置主题不能卸载")
	}
	if !packKeyPattern.MatchString(key) {
		return fmt.Errorf("主题标识不合法")
	}
	if ActivePackKey() == key {
		return fmt.Errorf("当前正在使用该主题，请先切换到其他主题再卸载")
	}

	dir := filepath.Join(PacksDir, key)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("主题不存在")
	}

	// 先失效缓存再删目录：反过来的话缓存里还会留着已删除目录的 fs.FS，
	// 删除过程中正好有请求进来会读不到文件（虽然会落回内置，但没必要留这个窗口）
	invalidatePackCache(key)

	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("删除主题目录失败：%v", err)
	}

	return nil
}
