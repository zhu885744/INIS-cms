package controller

import (
	"database/sql"
	"fmt"
	"inis/app/facade"
	"inis/app/model"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type Install struct {
	base
}

const (
	defaultHostPort = 3306
	defaultCharset  = "utf8mb4"
	defaultHostName = "localhost"
	databaseConfigFile = "config/database.toml"
	installLockFile    = "install.lock"
	defaultAdminEmail   = "admin@admin.com"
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
)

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

	// 构建 DSN
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=%s&parseTime=True&loc=Local",
		username, password, hostname, hostport, database, charset)

	// 连接数据库
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		this.json(ctx, nil, fmt.Sprintf("数据库连接失败：%v", err.Error()), DefaultErrorCode)
		return
	}

	// 测试连接并关闭
	sqlDB, err := db.DB()
	if err != nil {
		this.json(ctx, nil, fmt.Sprintf("数据库连接失败：%v", err.Error()), DefaultErrorCode)
		return
	}
	defer func(sqlDB *sql.DB) {
		_ = sqlDB.Close()
	}(sqlDB)

	// 创建配置文件
	//
	// 所有用户输入都走 tomlSafe：TOML 基本字符串里的引号 / 反斜杠 / 换行必须转义，
	// 否则一个带换行的密码就能往 database.toml 里注入额外配置行。
	utils.File().Save(strings.NewReader(utils.Replace(facade.TempDatabase, map[string]any{
		"${mysql.hostname}": tomlSafe(hostname),
		"${mysql.hostport}": tomlSafe(hostport),
		"${mysql.username}": tomlSafe(username),
		"${mysql.database}": tomlSafe(database),
		"${mysql.password}": tomlSafe(password),
		"${mysql.charset}":  tomlSafe(charset),
		"${mysql.migrate}":  "true",
	})), databaseConfigFile)

	this.json(ctx, nil, facade.Lang(ctx, defaultResponseMsg), DefaultSuccessCode)
}

// initDB - 初始化数据库
func (this *Install) initDB(ctx *gin.Context) {
	defer func() {
		if err := recover(); err != nil {
			this.json(ctx, nil, fmt.Sprintf("数据库初始化失败：%v", err), DefaultInternalServerErrorCode)
			return
		}
	}()

	// 管理员账号与密码由安装页填写
	params := this.params(ctx)
	account := strings.TrimSpace(cast.ToString(params["admin_account"]))
	password := cast.ToString(params["admin_password"])

	// 先校验参数再建表：否则表建完了却发现账号不合规，会留下「装了半个」的库
	if !adminAccountPattern.MatchString(account) {
		this.json(ctx, nil, "管理员账号需为 4-32 位字母或数字！", DefaultErrorCode)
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
	if err := this.createAdmin(account, password); err != nil {
		this.json(ctx, nil, err.Error(), DefaultErrorCode)
		return
	}

	fmt.Printf("\n[inis] ============================================\n")
	fmt.Printf("[inis] 超级管理员账号已创建\n")
	fmt.Printf("[inis]   账号：%s\n", account)
	fmt.Printf("[inis]   密码：安装时自行填写，仅安装者本人知道\n")
	fmt.Printf("[inis] 如忘记密码，可到数据库重置或重新安装。\n")
	fmt.Printf("[inis] ============================================\n\n")

	this.json(ctx, map[string]any{"admin_account": account}, facade.Lang(ctx, defaultResponseMsg), DefaultSuccessCode)
}

// createAdmin - 按安装页填写的账号与密码创建超级管理员
//
// 只建账号，不返回明文密码：密码是用户自己填的，服务端不需要回显。
func (this *Install) createAdmin(account, password string) (err error) {
	defer func() {
		if item := recover(); item != nil {
			err = fmt.Errorf("创建管理员失败：%v", item)
		}
	}()

	table := model.Users{}
	if row, _ := facade.DB.Model(&model.Users{}).WithTrashed().Where("account", account).Find(); row != nil {
		// 重试 / 重复初始化：账号已经是超级管理员就直接算成功，否则提示换一个，
		// 避免把库里已有的普通用户意外提权，也避免刷新页面后卡在第三步。
		if uid := cast.ToInt(row["id"]); uid > 0 && model.IsRootAdmin(uid) {
			return nil
		}
		return fmt.Errorf("账号 %s 已存在，请更换一个！", account)
	}

	table.Account = account
	table.Email = defaultAdminEmail
	table.Password = utils.Password.Create(password)
	table.Nickname = defaultAdminNickname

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
	if ok := utils.File().Exist(databaseConfigFile); !ok {
		this.json(ctx, nil, facade.Lang(ctx, "请先完成数据库配置！"), DefaultErrorCode)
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
