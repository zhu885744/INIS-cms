package controller

import (
	"context"
	"database/sql"
	"fmt"
	"inis/app/facade"
	"inis/app/model"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type Install struct {
	base
}

const (
	defaultHostPort      = 3306
	defaultCharset       = "utf8mb4"
	defaultHostName      = "localhost"
	databaseConfigFile   = "config/database.toml"
	installLockFile      = "install.lock"
	defaultAdminNickname = "系统管理员"
	// adminPasswordMin / adminPasswordMax 管理员密码长度（安装时由用户自行填写）
	adminPasswordMin = 8
	adminPasswordMax = 32
)

// 安装参数格式约束（写进 TOML / DSN 之前先卡住明显非法的值）
var (
	dbHostPattern    = regexp.MustCompile(`^[A-Za-z0-9._:\[\]-]{1,255}$`)
	dbCharsetPattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,32}$`)
	// adminAccountPattern 管理员账号：与用户表 validator 的口径一致（字母数字，4-32 位）
	adminAccountPattern = regexp.MustCompile(`^[A-Za-z0-9]{4,32}$`)
	// adminEmailPattern 管理员邮箱：安装页必填，格式宽松但必须像邮箱
	adminEmailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

// installMu - 安装流程串行化：并发点「初始化」时不能各建一个管理员，
// 也不能让 connect-db / lock 与 init-db 交叉写配置和数据库。
var installMu sync.Mutex

// guardInstalled - 安装完成后禁止再次调用写安装状态的接口
//
// 不拦截 check / INDEX：安装页自身需要它们显示「已安装」状态。
func (this *Install) guardInstalled(ctx *gin.Context) bool {
	if facade.Installed() {
		this.json(ctx, nil, facade.Lang(ctx, "系统已安装，如需重装请先删除配置"), DefaultErrorCode)
		return true
	}
	return false
}

// hasUnsafeChar - TOML / DSN 里都不能静默丢弃的字符
//
// 控制字符会被 tomlSafe 丢掉，导致用户填的密码与最终写入的不一致；
// "${" 会触发 utils.Replace 的二次替换。两类都直接拒绝，给出明确提示。
func hasUnsafeChar(value string) bool {
	if strings.Contains(value, "${") {
		return true
	}
	for _, char := range value {
		if char < 0x20 || char == 0x7f {
			return true
		}
	}
	return false
}

// tomlSafe - TOML 基本字符串转义
//
// 安装参数是直接替换进 "..." 模板里的：值里出现引号 / 反斜杠 / 换行就会截断当前字符串
// 甚至注入新的配置行（例如把 mysql.hostname 改成攻击者主机）。这里统一转义并丢弃控制字符。
func tomlSafe(value string) string {
	var buff strings.Builder
	for _, char := range value {
		switch {
		case char == '\\':
			buff.WriteString(`\\`)
		case char == '"':
			buff.WriteString(`\"`)
		case char < 0x20 || char == 0x7f:
			// 控制字符（换行 / 制表等）会破坏 TOML 行结构，直接丢弃
		default:
			buff.WriteRune(char)
		}
	}
	return buff.String()
}

// validateAdminPassword - 校验安装页填写的管理员密码
//
// 返回空串表示通过，否则是给用户看的中文提示。
// 要求：8-32 位、同时包含字母和数字、首尾不留空格。
// 不再由服务端生成口令：装站的人自己设密码，才记得住、也不用把明文经过网络回显。
func validateAdminPassword(password string) string {
	if password != strings.TrimSpace(password) {
		return "管理员密码首尾不能包含空格！"
	}

	length := len([]rune(password))
	if length < adminPasswordMin || length > adminPasswordMax {
		return fmt.Sprintf("管理员密码长度需为 %d-%d 位！", adminPasswordMin, adminPasswordMax)
	}

	var hasLetter, hasDigit bool
	for _, char := range password {
		switch {
		case char >= '0' && char <= '9':
			hasDigit = true
		case (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z'):
			hasLetter = true
		}
	}

	if !hasLetter || !hasDigit {
		return "管理员密码需同时包含字母和数字！"
	}

	return ""
}

// IGET - GET请求本体
func (this *Install) IGET(ctx *gin.Context) {
	allow := map[string]any{
		"check": this.check,
	}
	this.handleHTTPMethod(ctx, allow)
}

// IPOST - POST请求本体
func (this *Install) IPOST(ctx *gin.Context) {
	allow := map[string]any{
		"lock":       this.lock,
		"init-db":    this.initDB,
		"connect-db": this.connectDB,
	}
	this.handleHTTPMethod(ctx, allow)
}

// IPUT - PUT请求本体
func (this *Install) IPUT(ctx *gin.Context) {
	this.handleHTTPMethod(ctx, map[string]any{})
}

// IDEL - DELETE请求本体
func (this *Install) IDEL(ctx *gin.Context) {
	this.handleHTTPMethod(ctx, map[string]any{})
}

// INDEX - GET请求本体
func (this *Install) INDEX(ctx *gin.Context) {
	this.json(ctx, map[string]any{
		"system": this.getSystemInfo(ctx),
	}, facade.Lang(ctx, defaultResponseMsg), DefaultSuccessCode)
}

// connectDB - 连接数据库
func (this *Install) connectDB(ctx *gin.Context) {
	installMu.Lock()
	defer installMu.Unlock()
	if this.guardInstalled(ctx) {
		return
	}

	params := this.params(ctx, map[string]any{
		"hostport": defaultHostPort,
		"charset":  defaultCharset,
		"hostname": defaultHostName,
	})

	// 验证必填参数
	params, ok := this.validateRequiredParams(ctx, "username", "database", "password")
	if !ok {
		return
	}

	charset := strings.TrimSpace(cast.ToString(params["charset"]))
	hostname := strings.TrimSpace(cast.ToString(params["hostname"]))
	hostport := strings.TrimSpace(cast.ToString(params["hostport"]))
	username := cast.ToString(params["username"])
	database := cast.ToString(params["database"])
	password := cast.ToString(params["password"])

	// 参数合法性：这些值会被写进 TOML 与 DSN，不能是任意字符串
	if !dbHostPattern.MatchString(hostname) {
		this.json(ctx, nil, facade.Lang(ctx, "数据库地址格式不正确！"), DefaultErrorCode)
		return
	}
	if port, err := strconv.Atoi(hostport); err != nil || port < 1 || port > 65535 {
		this.json(ctx, nil, facade.Lang(ctx, "数据库端口不正确！"), DefaultErrorCode)
		return
	}
	if !dbCharsetPattern.MatchString(charset) {
		this.json(ctx, nil, facade.Lang(ctx, "数据库编码不正确！"), DefaultErrorCode)
		return
	}
	if len(username) > 128 || len(database) > 128 || len(password) > 256 {
		this.json(ctx, nil, facade.Lang(ctx, "数据库连接信息过长！"), DefaultErrorCode)
		return
	}
	if hasUnsafeChar(username) || hasUnsafeChar(database) || hasUnsafeChar(password) {
		this.json(ctx, nil, facade.Lang(ctx, "数据库连接信息包含不可用字符（控制字符或 ${ 占位符）！"), DefaultErrorCode)
		return
	}

	// 用驱动构造器生成 DSN：@ : / ? ( 等字符由驱动转义，不能再手拼
	driverConfig := mysqldriver.Config{
		User:                 username,
		Passwd:               password,
		Net:                  "tcp",
		Addr:                 net.JoinHostPort(hostname, hostport),
		DBName:               database,
		Params:               map[string]string{"charset": charset},
		ParseTime:            true,
		Loc:                  time.Local,
		AllowNativePasswords: true,
	}

	// gorm.Open 是懒连接，必须显式 Ping 才是真的「测试连接」
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: driverConfig.FormatDSN()}), &gorm.Config{})
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "数据库连接失败：%v", err.Error()), DefaultErrorCode)
		return
	}

	sqlDB, err := db.DB()
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "数据库连接失败：%v", err.Error()), DefaultErrorCode)
		return
	}
	defer func(sqlDB *sql.DB) {
		_ = sqlDB.Close()
	}(sqlDB)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "数据库连接失败：%v", err.Error()), DefaultErrorCode)
		return
	}

	// 创建配置文件
	//
	// 所有用户输入都走 tomlSafe：TOML 基本字符串里的引号 / 反斜杠 / 换行必须转义，
	// 否则一个带换行的密码就能往 database.toml 里注入额外配置行。
	item := utils.File().Save(strings.NewReader(utils.Replace(facade.TempDatabase, map[string]any{
		"${mysql.hostname}": tomlSafe(hostname),
		"${mysql.hostport}": tomlSafe(hostport),
		"${mysql.username}": tomlSafe(username),
		"${mysql.database}": tomlSafe(database),
		"${mysql.password}": tomlSafe(password),
		"${mysql.charset}":  tomlSafe(charset),
		"${mysql.migrate}":  "true",
	})), databaseConfigFile)
	if item.Error != nil {
		this.json(ctx, nil, facade.Lang(ctx, "写入数据库配置失败：%v", item.Error.Error()), DefaultErrorCode)
		return
	}

	this.json(ctx, nil, facade.Lang(ctx, defaultResponseMsg), DefaultSuccessCode)
}

// initDB - 初始化数据库
func (this *Install) initDB(ctx *gin.Context) {
	installMu.Lock()
	defer installMu.Unlock()
	if this.guardInstalled(ctx) {
		return
	}
	if !utils.File().Exist(databaseConfigFile) {
		this.json(ctx, nil, facade.Lang(ctx, "请先完成数据库配置！"), DefaultErrorCode)
		return
	}

	defer func() {
		if err := recover(); err != nil {
			this.json(ctx, nil, fmt.Sprintf("数据库初始化失败：%v", err), DefaultInternalServerErrorCode)
			return
		}
	}()

	// 管理员账号 / 密码 / 邮箱 / 昵称由安装页填写
	params := this.params(ctx)
	account := strings.TrimSpace(cast.ToString(params["admin_account"]))
	password := cast.ToString(params["admin_password"])
	email := strings.TrimSpace(cast.ToString(params["admin_email"]))
	nickname := strings.TrimSpace(cast.ToString(params["admin_nickname"]))
	if nickname == "" {
		nickname = defaultAdminNickname
	}

	// 先校验参数再建表：否则表建完了却发现账号不合规，会留下「装了半个」的库
	if !adminAccountPattern.MatchString(account) {
		this.json(ctx, nil, "管理员账号需为 4-32 位字母或数字！", DefaultErrorCode)
		return
	}
	if email == "" {
		this.json(ctx, nil, "管理员邮箱不能为空！", DefaultErrorCode)
		return
	}
	if len([]rune(email)) > 128 || !adminEmailPattern.MatchString(email) {
		this.json(ctx, nil, "管理员邮箱格式不正确或超过 128 字符！", DefaultErrorCode)
		return
	}
	if len([]rune(nickname)) > 32 {
		this.json(ctx, nil, "管理员昵称不能超过 32 字符！", DefaultErrorCode)
		return
	}
	if msg := validateAdminPassword(password); msg != "" {
		this.json(ctx, nil, msg, DefaultErrorCode)
		return
	}

	// 初始化数据库
	facade.WatchDB(false)

	// 初始化数据表
	model.InitTable()

	// 创建安装页指定的超级管理员
	if err := this.createAdmin(account, password, email, nickname); err != nil {
		this.json(ctx, nil, err.Error(), DefaultErrorCode)
		return
	}

	fmt.Printf("\n[inis] ============================================\n")
	fmt.Printf("[inis] 超级管理员账号已创建\n")
	fmt.Printf("[inis]   账号：%s\n", account)
	fmt.Printf("[inis]   邮箱：%s\n", email)
	fmt.Printf("[inis]   昵称：%s\n", nickname)
	fmt.Printf("[inis]   密码：安装时自行填写，仅安装者本人知道\n")
	fmt.Printf("[inis] 如忘记密码，可到数据库重置或重新安装。\n")
	fmt.Printf("[inis] ============================================\n\n")

	this.json(ctx, map[string]any{"admin_account": account}, facade.Lang(ctx, defaultResponseMsg), DefaultSuccessCode)
}

// createAdmin - 按安装页填写的账号 / 密码 / 邮箱 / 昵称创建超级管理员
//
// 只建账号，不返回明文密码：密码是用户自己填的，服务端不需要回显。
func (this *Install) createAdmin(account, password, email, nickname string) (err error) {
	defer func() {
		if item := recover(); item != nil {
			err = fmt.Errorf("创建管理员失败：%v", item)
		}
	}()

	table := model.Users{}
	if row, _ := facade.DB.Model(&model.Users{}).WithTrashed().Where("account", account).Find(); !utils.Is.Empty(row) {
		// 重试 / 重复初始化：账号已经是超级管理员时同步更新本页填写的信息再算成功，
		// 否则提示换一个，避免把库里已有的普通用户意外提权。
		if uid := cast.ToInt(row["id"]); uid > 0 && model.IsRootAdmin(uid) {
			if _, updateErr := facade.DB.Model(&model.Users{}).Where("id", uid).Update(map[string]any{
				"email":    email,
				"nickname": nickname,
				"password": utils.Password.Create(password),
			}); updateErr != nil {
				return fmt.Errorf("更新管理员信息失败：%v", updateErr)
			}
			return nil
		}
		return fmt.Errorf("账号 %s 已存在，请更换一个！", account)
	}

	table.Account = account
	table.Email = email
	table.Password = utils.Password.Create(password)
	table.Nickname = nickname

	if _, createErr := facade.DB.Model(&table).Create(&table); createErr != nil {
		facade.Log.Error(map[string]any{
			"error": createErr,
		}, "创建管理员用户失败")
		return fmt.Errorf("创建管理员失败：%v", createErr)
	}

	// 超级管理员权限挂在 auth_group 的 admin 组上（内置成员是 |1|）。
	// 全新安装时这个用户就是 1 号，无需处理；库里已有数据时新用户不是 1 号，
	// 这里显式加入，避免「装完登录却没有后台权限」。
	if table.Id > 1 {
		(&model.AuthGroup{}).Auth(table.Id, 1, false)
	}
	if facade.Cache != nil {
		facade.Cache.DelTags([]any{"user["})
	}

	return nil
}

// lock - 完成安装
//
// 安装状态现在写在 config/app.toml 的 [app] installed 开关里（见 facade.Installed），
// 不再依赖根目录那个空的 install.lock。这里只改配置，不改数据库。
func (this *Install) lock(ctx *gin.Context) {
	installMu.Lock()
	defer installMu.Unlock()
	if this.guardInstalled(ctx) {
		return
	}
	if ok := utils.File().Exist(databaseConfigFile); !ok {
		this.json(ctx, nil, facade.Lang(ctx, "请先完成数据库配置！"), DefaultErrorCode)
		return
	}

	// 不能只凭 database.toml 存在就标记已安装：必须真的有超级管理员，否则装完谁都登不进去
	facade.WatchDB(false)
	users, err := facade.DB.Model(&[]model.Users{}).Select()
	if err != nil || len(users) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "未找到任何用户，请先完成管理员初始化！"), DefaultErrorCode)
		return
	}
	hasRootAdmin := false
	for _, row := range users {
		if model.IsRootAdmin(cast.ToInt(row["id"])) {
			hasRootAdmin = true
			break
		}
	}
	if !hasRootAdmin {
		this.json(ctx, nil, facade.Lang(ctx, "未找到超级管理员，请先完成管理员初始化！"), DefaultErrorCode)
		return
	}

	if err := facade.WriteInstalled(true); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "写入安装状态失败：%v", err.Error()), DefaultErrorCode)
		return
	}

	// 安装完成后安装令牌立即作废：令牌文件删除，避免残留文件被后续版本误用
	facade.ClearInstallToken()

	// 兼容旧版本：install.lock 曾经是唯一判据，降级回旧二进制时仍然认它。
	// 新版部署根本不会生成这个文件，不存在不算失败。
	if utils.File().Exist(installLockFile) {
		if item := utils.File().Path(installLockFile).Remove(); item.Error != nil {
			facade.Log.Error(map[string]any{"error": item.Error.Error()}, "移除历史安装锁失败（不影响安装）")
		}
	}

	this.json(ctx, nil, facade.Lang(ctx, defaultResponseMsg), DefaultSuccessCode)
}

// check - 安装状态
//
// data 为 true 表示已完成安装（口径见 facade.Installed：installed 为 true 且数据库配置已生成）。
func (this *Install) check(ctx *gin.Context) {
	this.json(ctx, facade.Installed(), facade.Lang(ctx, defaultResponseMsg), DefaultSuccessCode)
}
