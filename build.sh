#!/bin/bash
# inis 单文件打包脚本（Linux / macOS）
#
# 作用：构建站点主题（Mellow）与后台（admin）两个前端产物，分别同步到
# theme/dist 与 adminui/dist，再用 -tags embed 编译，
# 得到一个「自带主题 + 后台」的可执行文件：部署时只要「二进制 + config 目录」。
#
# 前端是根目录 npm workspace（Mellow / admin / shared），依赖装在根 node_modules。
#
# 用法：
#   bash build.sh                      # 按当前系统/架构编译，并内嵌前端
#   bash build.sh linux amd64          # 交叉编译到 Linux x86_64
#   bash build.sh linux arm64          # 交叉编译到 Linux ARM64（鲲鹏 / 树莓派）
#   bash build.sh linux amd64 skip     # 跳过前端构建（不内嵌主题，行为与老版本一致）
#
# 产物：./dist/inis_<os>_<arch>[.exe]
set -euo pipefail

cd "$(dirname "$0")"

GOOS_TARGET="${1:-$(go env GOOS)}"
GOARCH_TARGET="${2:-$(go env GOARCH)}"
SKIP_FRONT="${3:-}"

OUT_DIR="./dist"
OUT_NAME="inis_${GOOS_TARGET}_${GOARCH_TARGET}"
[ "$GOOS_TARGET" = "windows" ] && OUT_NAME="${OUT_NAME}.exe"

SITE_DIR="Mellow"
ADMIN_DIR="admin"
EMBED_DIR="theme/dist"
ADMIN_EMBED_DIR="adminui/dist"
TAGS=""

if [ "$SKIP_FRONT" = "skip" ]; then
  echo "[跳过] 按要求不重新构建前端"
elif command -v node >/dev/null 2>&1 && command -v npm >/dev/null 2>&1; then
  if [ ! -d "node_modules" ]; then
    echo "[下载] 前端依赖（workspace：Mellow / admin / shared）..."
    npm install --no-fund --no-audit
  fi
  echo "[构建] 站点主题（$SITE_DIR）..."
  npm run build -w Mellow
  echo "[构建] 管理后台（$ADMIN_DIR）..."
  npm run build -w admin
else
  echo "[警告] 未安装 Node.js，跳过前端构建（本次不内嵌主题与后台）"
fi

if [ -f "$SITE_DIR/dist/index.html" ] && [ -f "$ADMIN_DIR/dist/index.html" ]; then
  echo "[打包] 拷贝前端产物到 $EMBED_DIR 与 $ADMIN_EMBED_DIR ..."
  rm -rf "$EMBED_DIR"
  mkdir -p "$EMBED_DIR"
  cp -R "$SITE_DIR/dist/." "$EMBED_DIR/"

  rm -rf "$ADMIN_EMBED_DIR"
  mkdir -p "$ADMIN_EMBED_DIR"
  cp -R "$ADMIN_DIR/dist/." "$ADMIN_EMBED_DIR/"

  TAGS="-tags embed"
  echo "[成功] 站点与后台产物已就绪，编译时打进二进制"
else
  echo "[警告] 没找到 $SITE_DIR/dist/index.html 或 $ADMIN_DIR/dist/index.html，本次编译不内嵌主题与后台"
  echo "       部署时仍需把主题文件放进 public 目录，后台会走 adminui/dist 磁盘兜底"
fi

echo "[编译] $GOOS_TARGET/$GOARCH_TARGET ..."
mkdir -p "$OUT_DIR"
CGO_ENABLED=0 GOOS="$GOOS_TARGET" GOARCH="$GOARCH_TARGET" \
  go build $TAGS -ldflags "-s -w -buildid=" -trimpath -o "$OUT_DIR/$OUT_NAME" main.go

echo "[完成] $OUT_DIR/$OUT_NAME（$(du -h "$OUT_DIR/$OUT_NAME" | cut -f1)）"
