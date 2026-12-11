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
 * 做法：启动前按需构建站点（Mellow）与后台（admin），再分别同步到 theme/dist 与 adminui/dist。
 * 前端是根目录 npm workspace（Mellow / admin / shared），依赖装在根 node_modules。
 * 只在「当前目录确实像源码仓库」（Mellow/package.json 存在）且没有内嵌主题时执行；
 * 正式部署通常只有二进制 + config，不会触发。任何失败都只打印提示，不阻塞后端启动。
 */

const (
	// siteSourceDir 站点主题工程目录（源码仓库里才有）
	siteSourceDir = "Mellow"
	// siteDistDir 站点/默认主题构建产物
	siteDistDir = "Mellow/dist"
	// adminSourceDir 后台独立工程目录
	adminSourceDir = "admin"
	// adminBuildDir 后台构建产物
	adminBuildDir = "admin/dist"
	// sharedDir 站点与后台共用的核心前端
	sharedDir = "shared"
	// routerDir 根目录依赖（npm workspace）
	nodeModulesDir = "node_modules"
	// themeDistDir 后端读取的主题产物目录
	themeDistDir = "theme/dist"
	// adminDistDir 后端读取的后台产物目录
	adminDistDir = "adminui/dist"
)

// EnsureLocalBuild - 本地运行时按需构建前端并同步产物
//
// 站点（默认主题）与后台是两个独立构建，产物分别同步到 theme/dist 与 adminui/dist。
// 触发条件（全部满足）：
//   - 当前二进制没有内嵌主题（即不是 -tags embed 构建）；
//   - 当前目录有 Mellow/package.json（源码仓库）；
//   - theme/dist/index.html 或 adminui/dist/index.html 不存在，或源码比它们更新。
//
// 已装依赖（根 node_modules）才会构建；缺依赖时只提示 npm install。
func EnsureLocalBuild() {
	if dist != nil {
		return
	}

	if _, err := os.Stat(filepath.Join(siteSourceDir, "package.json")); err != nil {
		return
	}

	needTheme := needFrontBuild(themeDistDir, "index.html", siteSourceDir)
	needAdmin := needFrontBuild(adminDistDir, "index.html", adminSourceDir)
	if !needTheme && !needAdmin {
		return
	}

	if _, err := os.Stat(nodeModulesDir); err != nil {
		fmt.Println("[inis] 检测到前端源码但还没安装依赖：请先在仓库根目录执行 npm install")
		return
	}

	fmt.Println("[inis] 正在构建前端（站点 + 后台）...")

	// 根目录 workspace 命令：npm run build -w Mellow / -w admin
	for _, workspace := range []string{"Mellow", "admin"} {
		command := exec.Command("npm", "run", "build", "-w", workspace)
		command.Dir = "."
		command.Stdout = os.Stdout
		command.Stderr = os.Stderr

		if err := command.Run(); err != nil {
			fmt.Printf("[inis] 前端构建失败（%s）：%v（继续使用现有产物）\n", workspace, err)
			return
		}
	}

	if err := syncFrontDist(); err != nil {
		fmt.Printf("[inis] 同步主题产物失败：%v\n", err)
		return
	}
	if err := syncAdminDist(); err != nil {
		fmt.Printf("[inis] 同步后台产物失败：%v\n", err)
		return
	}

	fmt.Println("[inis] 前端产物已同步到 theme/dist 与 adminui/dist")
}

// needFrontBuild - 目标产物是否存在/过期（工程源码或共享层更新都算过期）
func needFrontBuild(targetDir, indexName, sourceDir string) bool {
	info, err := os.Stat(filepath.Join(targetDir, indexName))
	if err != nil {
		// 产物不存在：首次运行
		return true
	}

	distTime := info.ModTime()
	newest := distTime

	// 入口文件与构建配置改了也要重打包（例如 vite.config.js、package.json）
	for _, name := range []string{
		"package.json",
		"vite.config.js",
		"index.html",
	} {
		if item, err := os.Stat(filepath.Join(sourceDir, name)); err == nil && item.ModTime().After(newest) {
			newest = item.ModTime()
		}
	}

	// 源码目录取最新修改时间：文件多时只比较时间戳，不读内容
	for _, dir := range []string{filepath.Join(sourceDir, "src"), sharedDir} {
		_ = filepath.WalkDir(dir, func(_ string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if item, err := entry.Info(); err == nil && item.ModTime().After(newest) {
				newest = item.ModTime()
			}
			return nil
		})
	}

	// 留 1 秒余量，避免文件系统时间精度导致的反复构建
	return newest.After(distTime.Add(time.Second))
}

// syncFrontDist - 用 Mellow/dist 覆盖 theme/dist
func syncFrontDist() error {
	source := os.DirFS(siteDistDir)
	if _, err := os.Stat(filepath.Join(siteDistDir, "index.html")); err != nil {
		return fmt.Errorf("没有找到 %s/index.html", siteDistDir)
	}

	if err := os.RemoveAll(themeDistDir); err != nil {
		return err
	}
	if err := os.MkdirAll(themeDistDir, 0o755); err != nil {
		return err
	}

	return os.CopyFS(themeDistDir, source)
}

// syncAdminDist - 用 admin/dist 覆盖 adminui/dist
func syncAdminDist() error {
	source := os.DirFS(adminBuildDir)
	if _, err := os.Stat(filepath.Join(adminBuildDir, "index.html")); err != nil {
		return fmt.Errorf("没有找到 %s/index.html", adminBuildDir)
	}

	if err := os.RemoveAll(adminDistDir); err != nil {
		return err
	}
	if err := os.MkdirAll(adminDistDir, 0o755); err != nil {
		return err
	}

	return os.CopyFS(adminDistDir, source)
}
