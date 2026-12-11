package facade

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
)

/**
 * 安装令牌（Install Token）
 *
 * 背景：安装向导必须在「还没装好」的站点上可用，而这段时间 /dev/install/* 是公网可达的。
 * 只要有人抢先调用 connect-db + init-db + lock，就能把站点指向自己的数据库并完成「抢装」。
 *
 * 做法：未安装时在 config/install.token 生成一次性随机令牌（0600），启动日志打印出来；
 * 请求必须带上它（X-Install-Token 头或 install_token 参数）才能操作安装接口，远程与本机一律适用
 * （同机 Nginx 回源的 RemoteAddr 也是 127.0.0.1，放行 loopback 等于放行反代后面的所有人）。
 * 只有令牌无法落盘时才降级为「仅 loopback」，避免只读文件系统把本地安装堵死。
 *
 * 安装完成后令牌文件会被删除：安装接口本身也已被 Install 中间件关闭。
 */

// InstallTokenFile 安装令牌文件（config 目录不对外提供访问）
const InstallTokenFile = "config/install.token"

var (
	installTokenMu    sync.Mutex
	installTokenReady bool
	installTokenValue string
)

// InstallToken - 读取（不存在则生成）安装令牌
//
// 返回空串表示令牌生成/读取失败，调用方应按「拒绝」处理。
func InstallToken() string {

	installTokenMu.Lock()
	defer installTokenMu.Unlock()

	if installTokenReady {
		return installTokenValue
	}
	installTokenReady = true

	if raw, err := os.ReadFile(InstallTokenFile); err == nil {
		if value := strings.TrimSpace(string(raw)); value != "" {
			installTokenValue = value
			return installTokenValue
		}
	}

	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}

	installTokenValue = hex.EncodeToString(buf)

	if err := os.WriteFile(InstallTokenFile, []byte(installTokenValue+"\n"), 0600); err != nil {
		fmt.Printf("[inis] 安装令牌写入失败：%v\n", err)
	}

	return installTokenValue
}

// VerifyInstallToken - 校验调用方提交的安装令牌（恒定时间比较）
func VerifyInstallToken(input string) bool {

	expected := InstallToken()
	if expected == "" {
		return false
	}

	input = strings.TrimSpace(input)
	if input == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(input), []byte(expected)) == 1
}

// ClearInstallToken - 安装完成后删除令牌文件（内存值一并清空）
func ClearInstallToken() {

	installTokenMu.Lock()
	defer installTokenMu.Unlock()

	if err := os.Remove(InstallTokenFile); err != nil && !os.IsNotExist(err) {
		fmt.Printf("[inis] 安装令牌文件删除失败：%v\n", err)
	}

	installTokenReady = false
	installTokenValue = ""
}
