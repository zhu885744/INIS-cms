package theme

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

/**
 * 本地从源码启动时的前端产物准备
 *
 * 背景：go run main.go 不带 -tags embed，二进制里没有前端；如果 theme/dist 还没准备，
 * 本地打开就是「资源不存在」。
 *
 * 做法：启动前按需执行一次 `npm run build`，再把 Mellow/dist 同步到 theme/dist。
 * 只在「当前目录确实像源码仓库」（Mellow/package.json 存在）且没有内嵌主题时执行；
 * 正式部署通常只有二进制 + config，不会触发。任何失败都只打印提示，不阻塞后端启动。
 */

const (
	// frontSourceDir 前端工程目录（源码仓库里才有）
	frontSourceDir = "Mellow"
	// frontDistDir 前端构建产物
	frontDistDir = "Mellow/dist"
	// themeDistDir 后端读取的主题产物目录
	themeDistDir = "theme/dist"
)

// EnsureLocalBuild - 本地运行时按需构建前端并同步到 theme/dist
//
// 触发条件（全部满足）：
//   - 当前二进制没有内嵌主题（即不是 -tags embed 构建）；
//   - 当前目录有 Mellow/package.json（源码仓库）；
//   - theme/dist/index.html 不存在，或 Mellow/src 里有文件比它更新。
//
// 已经装好依赖（Mellow/node_modules）才会构建；缺依赖时只提示 npm install，
// 避免在启动阶段做联网安装这种不可控的事。
func EnsureLocalBuild() {
	if dist != nil {
		return
	}

	if _, err := os.Stat(filepath.Join(frontSourceDir, "package.json")); err != nil {
		return
	}

	if !needFrontBuild() {
		return
	}

	if _, err := os.Stat(filepath.Join(frontSourceDir, "node_modules")); err != nil {
		fmt.Println("[inis] 检测到前端源码但还没安装依赖：请先在 Mellow 目录执行 npm install")
		return
	}

	fmt.Println("[inis] 正在构建前端（Mellow）...")

	command := exec.Command("npm", "run", "build")
	command.Dir = frontSourceDir
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr

	if err := command.Run(); err != nil {
		fmt.Printf("[inis] 前端构建失败：%v（继续使用现有 theme/dist）\n", err)
		return
	}

	if err := syncFrontDist(); err != nil {
		fmt.Printf("[inis] 同步前端产物失败：%v\n", err)
		return
	}

	fmt.Println("[inis] 前端产物已同步到 theme/dist")
}

// needFrontBuild - 是否需要重新构建前端
func needFrontBuild() bool {
	info, err := os.Stat(filepath.Join(themeDistDir, "index.html"))
	if err != nil {
		// 产物不存在：首次运行
		return true
	}

	distTime := info.ModTime()
	newest := distTime

	// 入口文件与构建配置改了也要重打包（例如 vite.config.js、package.json）
	for _, name := range []string{"package.json", "vite.config.js", "vite.config.ts", "index.html"} {
		if item, err := os.Stat(filepath.Join(frontSourceDir, name)); err == nil && item.ModTime().After(newest) {
			newest = item.ModTime()
		}
	}

	// 源码目录取最新修改时间：文件多时只比较时间戳，不读内容
	_ = filepath.WalkDir(filepath.Join(frontSourceDir, "src"), func(_ string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if item, err := entry.Info(); err == nil && item.ModTime().After(newest) {
			newest = item.ModTime()
		}
		return nil
	})

	// 留 1 秒余量，避免文件系统时间精度导致的反复构建
	return newest.After(distTime.Add(time.Second))
}

// syncFrontDist - 用 Mellow/dist 覆盖 theme/dist
func syncFrontDist() error {
	source := os.DirFS(frontDistDir)
	if _, err := os.Stat(filepath.Join(frontDistDir, "index.html")); err != nil {
		return fmt.Errorf("没有找到 %s/index.html", frontDistDir)
	}

	if err := os.RemoveAll(themeDistDir); err != nil {
		return err
	}
	if err := os.MkdirAll(themeDistDir, 0o755); err != nil {
		return err
	}

	return os.CopyFS(themeDistDir, source)
}
