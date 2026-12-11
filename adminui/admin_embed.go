//go:build embed

// 打包后台产物进二进制：需要 adminui/dist 目录存在。
//
// 构建方式（build.bat / build.sh / GoReleaser 已封装）：
//
//	npm run build:admin --prefix Mellow      # 产出 Mellow/admin-dist
//	# 把 Mellow/admin-dist/* 拷到 adminui/dist/，并把 admin.html 改名为 index.html
//	go build -tags embed -o inis main.go
//
// 目录不存在时直接编译报错，避免打了 embed 标签却忘了准备后台产物。
package adminui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

func init() {
	if sub, err := fs.Sub(embedded, "dist"); err == nil {
		dist = sub
	}
}
