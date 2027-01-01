// Package adminui - 后台管理端的静态产物
//
// 后台与主题彻底分开：
//   - 站点页面走 theme（默认主题 / 后续可安装的主题）；
//   - /admin、/admin/* 走本包，永远不受主题切换影响。
//
// 构建方式与 theme 一致：
//
//	go build ./...          不带后台产物：dist 为 nil，本地开发时读磁盘 adminui/dist
//	go build -tags embed    把 adminui/dist 打进二进制（构建脚本先构建 admin/ 并同步）
//
// 产物结构：adminui/dist/index.html 与 dist/static/*，由独立工程 admin/ 构建（`npm run build -w admin`）。
package adminui

import (
	"hash/fnv"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/unti-io/go-utils/utils"
)

// dist - 后台产物文件系统；默认构建为 nil，-tags embed 时由 admin_embed.go 赋值
var dist fs.FS

// File - 后台产物里的一个文件
type File struct {
	Name  string
	Body  []byte
	Type  string
	ETag  string
	Cache string
}

// Ready - 当前二进制里是否打包了后台产物
func Ready() bool {
	return dist != nil
}

// Serve - 处理后台工程提供的系统页请求，命中返回 true
//
// 系统页包括：
//   - /admin/**               管理后台
//   - /auth/login|register|forgot|oauth  统一认证页
//   - /install/**             安装向导
//
// 这些页面随后端一起内嵌，不依赖任何前台主题；主题自带的同名前端页面
// 不再覆盖这些系统路径（见 config/app.go 的 NoRoute）。
//
// 例外：/auth/oauth/finish 是前台主题（Mellow）的 relay 票据落地页，
// 必须留给主题产物接管，否则会被 admin 的 SPA 兜底接走并重定向到 /admin/dashboard。
//
// 规则：
//   - /auth、/install 等前缀本身及其子路径 → index.html（history 模式回退）
//   - /admin/static/...                  → static/...（带 hash 的静态资源）
//   - 其它扩展名文件存在则原样返回，否则仍回退 index.html
func Serve(ctx *gin.Context, urlPath string) bool {
	// 前台登录回跳页：交回主题路由（见 Mellow/src/router/index.js 的 oauth-finish）
	if urlPath == "/auth/oauth/finish" {
		return false
	}

	prefix := ""
	for _, item := range []string{"/admin", "/auth", "/install"} {
		if urlPath == item || strings.HasPrefix(urlPath, item+"/") {
			prefix = item
			break
		}
	}
	if prefix == "" {
		return false
	}

	source := dist
	if source == nil {
		source = diskDist()
		if source == nil {
			return false
		}
	}

	relative := strings.TrimPrefix(strings.TrimPrefix(urlPath, prefix), "/")
	relative = strings.TrimPrefix(path.Clean("/"+relative), "/")

	// 静态资源 / 图标：存在就直接返回
	if relative != "" && relative != "." {
		if file := load(source, relative); file != nil {
			write(ctx, file)
			return true
		}
		// 带扩展名但文件不存在：不回退 HTML，避免把 JS 请求喂成 index.html
		if path.Ext(relative) != "" {
			return false
		}
	}

	// SPA 回退：/admin、/admin/dashboard、/admin/users/... 都返回后台入口
	if file := load(source, "index.html"); file != nil {
		write(ctx, file)
		return true
	}

	return false
}

// diskDist - 本地开发时的后台产物目录（adminui/dist）
func diskDist() fs.FS {
	if _, err := os.Stat(filepath.Join("adminui", "dist", "index.html")); err != nil {
		return nil
	}
	return os.DirFS(filepath.Join("adminui", "dist"))
}

// load - 读文件并补上响应元信息
func load(source fs.FS, name string) *File {
	body, err := fs.ReadFile(source, name)
	if err != nil {
		return nil
	}

	return &File{
		Name:  name,
		Body:  body,
		Type:  contentType(name),
		ETag:  etag(body),
		Cache: cacheControl(name),
	}
}

// write - 写响应（含 ETag 304）
func write(ctx *gin.Context, file *File) {
	ctx.Header("Content-Type", file.Type)
	ctx.Header("Cache-Control", file.Cache)
	ctx.Header("ETag", file.ETag)

	if !ctx.Writer.Written() {
		if match := ctx.GetHeader("If-None-Match"); match != "" && strings.Contains(match, file.ETag) {
			ctx.Status(http.StatusNotModified)
			return
		}
	}

	ctx.Status(http.StatusOK)
	_, _ = ctx.Writer.Write(file.Body)
}

// contentType - 按扩展名给出 Content-Type
func contentType(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))

	item := strings.TrimSpace(utils.Mime.Type(ext))
	if item == "" {
		item = mimeFallback[ext]
	}
	if item == "" {
		return "application/octet-stream"
	}

	if strings.HasPrefix(item, "text/") || item == "application/javascript" ||
		item == "application/json" || item == "application/manifest+json" {
		return item + "; charset=utf-8"
	}

	return item
}

// mimeFallback - go-utils 未覆盖、前端产物常见的类型
var mimeFallback = map[string]string{
	"webp":        "image/webp",
	"avif":        "image/avif",
	"woff":        "font/woff",
	"woff2":       "font/woff2",
	"ttf":         "font/ttf",
	"otf":         "font/otf",
	"eot":         "application/vnd.ms-fontobject",
	"map":         "application/json",
	"wasm":        "application/wasm",
	"webmanifest": "application/manifest+json",
	"mjs":         "application/javascript",
}

// cacheControl - 缓存策略：入口 HTML 回源，静态资源长缓存
func cacheControl(name string) string {
	switch {
	case strings.HasPrefix(name, "static/"):
		return "public, max-age=31536000, immutable"
	case strings.HasSuffix(name, ".html"):
		return "no-cache"
	default:
		return "public, max-age=3600"
	}
}

// etag - 内容指纹
func etag(body []byte) string {
	hash := fnv.New32a()
	_, _ = hash.Write(body)
	return `"` + strconv.FormatUint(uint64(hash.Sum32()), 16) + `"`
}
