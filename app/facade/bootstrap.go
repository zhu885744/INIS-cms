package facade

import (
	"fmt"
	"os"
	"regexp"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

// ============================== 启动自检：配置目录与配置文件 ==============================
//
// 场景：把编译好的二进制（前端已内嵌）单独拷到服务器运行时，config 目录可能整份都不存在。
//
// 为什么需要自己补：go-utils 的 viper.Read() 在「文件不存在」时并不会写入 Content
// （它的实现是 `if !os.IsNotExist(err) && !Is.Empty(Content)` 才写，与注释里的意图相反），
// 所以配置文件不会自动生成，只能一路报「配置初始化错误」。
//
// 这里在包内最早的 init（app.go 的 init）里补齐：
//   - 目录：config、config/i18n、runtime、runtime/cache
//   - 配置文件：app / cache / log / sms / storage（内容取自 template.go 的模板）
//
// 注意：**不**建根目录的 storage —— 见下面 ensureBootstrap 里的说明。
//
// 两个刻意不生成的文件：
//   - database.toml：由安装向导写入，提前生成空文件会让「先配好数据库才能完成安装」的校验失效；
//   - crypt.toml：登录会话配置，由 crypt.go 自己按模板生成与读写（这里只要保证 config 目录存在）。

// 其余配置文件名（app / cache / crypt 三个已在各自文件里定义）
const (
	ConfigNameLog     = "log"
	ConfigNameSMS     = "sms"
	ConfigNameStorage = "storage"
)

// 安装状态相关文件（安装向导、中间件、启动自检共用同一口径）
const (
	// InstallLockFile 历史安装锁：仅用于兼容老站点（其 app.toml 里还没有 installed 键），
	// 存在表示尚未完成安装；新版本不再生成这个文件，判据见 Installed
	InstallLockFile = "install.lock"
	// DatabaseConfigFile 数据库配置：由安装向导的第二步写入
	DatabaseConfigFile = "config/database.toml"
)

// Installed - 是否已完成安装
//
// 判定口径：`config/app.toml` 的 `[app] installed` 为 true，**且**数据库配置已生成。
//
// 为什么用配置项而不是继续用 install.lock：
//   - 安装锁是个「文件是否存在」的隐式约定，发布包里不带它，运维看到根目录少个文件
//     根本不知道这意味着什么；配置项写在同一份 app.toml 里，语义自解释、可备份可审查；
//   - 只把二进制拷到服务器（没有任何锁）时同样会被引导去安装向导 —— 因为模板里
//     installed 默认就是 false，不必依赖「文件不存在」这种反推。
//
// 两个条件缺一不可：
//   - database.toml 丢失时一律判「未安装」，否则会带着空 DSN 启动，连安装向导都打不开；
//   - 老配置（升级上来的站点）没有 installed 键，回退旧口径 install.lock 是否存在。
func Installed() bool {
	if !utils.File().Exist(DatabaseConfigFile) {
		return false
	}

	// 配置还没加载起来（启动最早期）：一律按未安装处理。
	// 这里不能落到下面的旧口径兜底 —— 那样「database.toml 已写、installed 还是 false」
	// 的全新安装会被误判成已装好，直接去连一个还没初始化的库。
	if AppToml == nil || AppToml.Viper == nil {
		return false
	}

	// 直接读底层 viper：utils.ViperResponse.Get 把 bool 的 false 当成空值会回退默认值
	//（与 SocketEnabled 同一类坑），这里用 nil 判断「配置项是否存在」
	if value := AppToml.Viper.Get("app.installed"); value != nil {
		return cast.ToBool(value)
	}

	// 兼容：老站点的 app.toml 里还没有 installed 这一行
	return !utils.File().Exist(InstallLockFile)
}

// installedLinePattern - app.toml 里 installed 的键值行（只替换值，保留行尾注释）
var installedLinePattern = regexp.MustCompile(`(?m)^(\s*installed\s*=\s*)(true|false)\b`)

// appSectionPattern - app.toml 的 [app] 段头
var appSectionPattern = regexp.MustCompile(`(?m)^\[app\]\s*$`)

// WriteInstalled - 把 config/app.toml 的 installed 开关写成指定值
//
// 安装向导最后一步与「重新安装」都走这里：只改这一行，文件其余内容（注释、顺序、
// 其它配置）原样保留；老配置没有该键时补到 [app] 段首。
//
// 写完立刻 ReadInConfig 刷新内存值：fsnotify 有毫秒级延迟，而安装向导紧接着就会
// 回读安装状态，不能等热更新。config 包的 app.toml 监听会顺带重建 HTTP 服务
// （既有行为，Shutdown 会等当前请求返回，安装响应不会被打断）。
func WriteInstalled(value bool) error {
	path := fmt.Sprintf("%s/%s.%s", ConfigPath, ConfigNameApp, ModeToml)

	content := appTomlContent()
	if utils.File().Exist(path) {
		if raw := utils.File().Byte(path).Byte; len(raw) > 0 {
			content = string(raw)
		}
	}

	line := fmt.Sprintf("installed   = %t", value)
	switch {
	case installedLinePattern.MatchString(content):
		// $1 保留原有的缩进、键名与等号，只换值（行尾注释同理不受影响）
		content = installedLinePattern.ReplaceAllString(content, "${1}"+fmt.Sprintf("%t", value))
	case appSectionPattern.MatchString(content):
		content = appSectionPattern.ReplaceAllString(content, "[app]\n"+line)
	default:
		content = "[app]\n" + line + "\n\n" + content
	}

	// 保留原文件权限：有的部署会把 config 收紧成 600
	mode := os.FileMode(0644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}

	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		return err
	}

	if AppToml != nil && AppToml.Viper != nil {
		if err := AppToml.Viper.ReadInConfig(); err != nil {
			// 读失败不影响已经写进磁盘的值，下一次热更新/重启仍会生效
			fmt.Printf("[inis] 重新读取 app.toml 失败：%v\n", err)
		}
	}

	return nil
}

// ensureBootstrap - 确保目录与配置文件就绪（幂等）
//
// 这里刻意**不建**根目录的 storage：storage.toml 里 [local] path = "storage" 指的是
// 「public 下的子目录」，本地存储驱动写文件时会自己拼上前缀 public/ ——
// 实际的上传目录是 public/storage/…（见 storage.go 的 LocalStorageStruct.Path）。
// 而且 go-utils 的 File().Save 会自动创建父目录，也不需要预建。
// 之前这里建出来的根目录 storage/ 是空的，没有任何代码读它，删除即可。
func ensureBootstrap() {
	for _, dir := range []string{
		ConfigPath,
		ConfigPath + "/i18n",
		"runtime",
		"runtime/cache", // cache.toml 里 [file] path 的默认值
	} {
		ensureDir(dir)
	}

	ensureConfigFile(ConfigNameApp, appTomlContent())
	ensureConfigFile(ConfigNameCache, cacheTomlContent())
	ensureConfigFile(ConfigNameLog, logTomlContent())
	ensureConfigFile(ConfigNameSMS, smsTomlContent())
	ensureConfigFile(ConfigNameStorage, storageTomlContent())
	// 敏感词库独立成文件（见 facade/sensitive.go），与 app.toml 解耦
	ensureConfigFile(ConfigNameSensitive, sensitiveTomlContent())
	// 云端审核凭据独立成文件（见 facade/audit.go），按权限与词库分开管理
	ensureConfigFile(ConfigNameAudit, auditTomlContent())
}

// ensureDir - 目录不存在就创建
//
// 这里只能用 fmt 输出：本函数在 ensureLogReady 之前执行，此时 Log 仍为 nil。
func ensureDir(dir string) {
	if utils.File().Exist(dir) {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Printf("[inis] 创建目录失败：%s（%v）\n", dir, err)
	}
}

// ensureConfigFile - 配置文件不存在就用模板生成一份（已存在的不覆盖）
func ensureConfigFile(name string, content string) {
	path := fmt.Sprintf("%s/%s.%s", ConfigPath, name, ModeToml)

	if utils.File().Exist(path) {
		return
	}

	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		fmt.Printf("[inis] 生成配置文件失败：%s（%v）\n", path, err)
		return
	}

	fmt.Printf("[inis] 已生成默认配置文件：%s\n", path)
}

// ---------------------------------------------------------------------------
// 以下是各配置文件的模板内容：与对应的 loader 共用同一份，避免两处维护
// ---------------------------------------------------------------------------

// appTomlContent - app.toml 内容
func appTomlContent() string {
	return utils.Replace(TempApp, nil)
}

// sensitiveTomlContent - sensitive.toml 内容
func sensitiveTomlContent() string {
	return utils.Replace(TempSensitive, nil)
}

// cacheTomlContent - cache.toml 内容
func cacheTomlContent() string {
	return utils.Replace(TempCache, map[string]any{
		"${open}":           "false",
		"${default}":        DefaultCacheDriver,
		"${local.expire}":   300,
		"${redis.host}":     "localhost",
		"${redis.port}":     "6379",
		"${redis.password}": "",
		"${redis.expire}":   "2 * 60 * 60",
		"${redis.prefix}":   "inis:",
		"${redis.database}": 0,
		"${file.expire}":    "2 * 60 * 60",
		"${file.path}":      "runtime/cache",
		"${file.prefix}":    "inis_",
		"${ram.expire}":     "2 * 60 * 60",
	})
}

// logTomlContent - log.toml 内容
func logTomlContent() string {
	return utils.Replace(TempLog, map[string]any{
		"${on}":      "true",
		"${size}":    2,
		"${age}":     7,
		"${backups}": 20,
	})
}

// storageTomlContent - storage.toml 内容
func storageTomlContent() string {
	return utils.Replace(TempStorage, map[string]any{
		"${default}": "local",
		// 本地域名留空：full_url 存相对路径 /storage/xxx，直接由站点静态服务提供；
		// 之前默认成 "storage" 会拼出 storage/storage/xxx 这种无效地址
		"${local.domain}":         "",
		"${local.path}":           "storage",
		"${local.dir_rule}":       DefaultStorageDirRule,
		"${local.file_rule}":      DefaultStorageFileRule,
		"${cos.app_id}":           "",
		"${cos.secret_id}":        "",
		"${cos.secret_key}":       "",
		"${cos.bucket}":           "inis-cos",
		"${cos.region}":           "ap-guangzhou",
		"${cos.domain}":           "",
		"${cos.path}":             "inis",
		"${cos.dir_rule}":         DefaultStorageDirRule,
		"${cos.file_rule}":        DefaultStorageFileRule,
		"${dogecloud.access_key}": "",
		"${dogecloud.secret_key}": "",
		"${dogecloud.bucket}":     "",
		"${dogecloud.domain}":     "",
		"${dogecloud.path}":       "inis",
		"${dogecloud.dir_rule}":   DefaultStorageDirRule,
		"${dogecloud.file_rule}":  DefaultStorageFileRule,
		// 图片（含 avif / heic）、视频、压缩包、文档、文本
		// 不含 tif / tiff：imaging 处理 TIFF 有已知越界漏洞且上游无修复版本，
		// 默认不允许上传（已有站点若要放开，请在 storage.toml 自行添加，
		// 动态缩略图入口仍会按扩展名回原图，不会走到解码逻辑）
		// 默认不再允许 svg：SVG 是同源可执行文档，正则清洗无法穷尽绕过方式，
		// 上传即等于开放存储型 XSS。确有需要请在 config/storage.toml 里显式加回，
		// 且静态响应已带 CSP sandbox（见 config/app.go 的 handleStaticFile）。
		"${attachment.allow_extensions}": "jpg,jpeg,jfif,png,apng,gif,webp,bmp,ico,avif,heic,heif,mp4,m4v,mov,webm,mkv,avi,flv,wmv,3gp,mpg,mpeg,ogv,zip,rar,7z,tar,gz,tgz,bz2,tbz2,xz,txz,pdf,doc,docx,xls,xlsx,ppt,pptx,csv,txt,md",
		"${attachment.max_file_size}":    51200,
		"${attachment.concurrent_limit}": 5,
	})
}

// smsTomlContent - sms.toml 内容
func smsTomlContent() string {
	return utils.Replace(TempSMS, smsTomlOptions())
}

// smsTomlOptions - sms.toml 的默认占位符取值
func smsTomlOptions() map[string]any {
	opts := map[string]any{
		"${drive.sms}":                              "aliyun",
		"${drive.email}":                            "email",
		"${drive.default}":                          "email",
		"${email.host}":                             "smtp.qq.com",
		"${email.port}":                             465,
		"${email.account}":                          "xxx@qq.com",
		"${email.password}":                         "",
		"${email.nickname}":                         "inis",
		"${email.sign_name}":                        "inis",
		"${aliyun.access_key_id}":                   "",
		"${aliyun.access_key_secret}":               "",
		"${aliyun.endpoint}":                        "dysmsapi.aliyuncs.com",
		"${aliyun.sign_name}":                       "",
		"${aliyun.verify_code}":                     "",
		"${aliyun_number_verify.access_key_id}":     "",
		"${aliyun_number_verify.access_key_secret}": "",
		"${aliyun_number_verify.endpoint}":          "dypnsapi.aliyuncs.com",
		"${aliyun_number_verify.sign_name}":         "",
		"${aliyun_number_verify.template_code}":     "100001", // 号码验证专用模板
		"${tencent.secret_id}":                      "",
		"${tencent.secret_key}":                     "",
		"${tencent.endpoint}":                       "sms.tencentcloudapi.com",
		"${tencent.sms_sdk_app_id}":                 "",
		"${tencent.sign_name}":                      "",
		"${tencent.verify_code}":                    "",
		"${tencent.region}":                         "ap-guangzhou",
	}

	// 发件队列参数（[email] 段）：模板里是占位符，这里补上默认值
	for key, val := range MailQueueDefaultValues() {
		opts["${email."+key+"}"] = val
	}

	return opts
}
