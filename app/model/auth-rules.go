package model

import (
	"fmt"
	"inis/app/facade"
	"net/url"
	"strings"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

type AuthRules struct {
	Id     int    `gorm:"type:int(32); comment:主键;" json:"id"`
	Name   string `gorm:"comment:规则名称;" json:"name"`
	Method string `gorm:"comment:请求类型; default:'GET';" json:"method"`
	Route  string `gorm:"comment:路由;" json:"route"`
	Type   string `gorm:"default:'default'; comment:规则类型;" json:"type"`
	Hash   string `gorm:"comment:哈希值;" json:"hash"`
	Remark string `gorm:"comment:备注; default:Null;" json:"remark"`
	// 以下为公共字段
	Json       any                   `gorm:"type:longtext; comment:用于存储JSON数据;" json:"json"`
	Text       any                   `gorm:"type:longtext; comment:用于存储文本数据;" json:"text"`
	Result     any                   `gorm:"type:varchar(256); comment:不存储数据，用于封装返回结果;" json:"result"`
	CreateTime int64                 `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
	UpdateTime int64                 `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

// AfterFind - 查询Hook
func (this *AuthRules) AfterFind(tx *gorm.DB) (err error) {
	this.Text = cast.ToString(this.Text)
	this.Json = utils.Json.Decode(this.Json)
	return
}

// InitAuthRules - 初始化AuthRules表
func InitAuthRules() {
	facade.Log.Info(map[string]any{}, "==== InitAuthRules 开始执行 ====")

	err := facade.DB.Drive().AutoMigrate(&AuthRules{})
	if err != nil {
		facade.Log.Error(map[string]any{"error": err}, "AuthRules表迁移失败")
		return
	}
	facade.Log.Info(map[string]any{}, "AuthRules AutoMigrate执行完成")

	EnsureAuthRules()

	facade.Log.Info(map[string]any{}, "==== InitAuthRules 全部执行完毕 ====")
}

// EnsureAuthRules - 补齐缺失的权限规则（幂等，可重复执行）
//
// 为什么需要它：中间件（app/transport/api/middleware/rule.go）对「查不到规则」的接口会走默认分支
// （需要权限点），匿名请求会直接 401。而 saveAuthRules 只在 hash 不存在时插入，
// 因此新增接口的规则在**已安装**的库里不会自动出现——启动时补录一次即可解决。
//
// 同时顺带纠正历史数据里非法的规则类型（type=root → default），
// 并清理已下线接口残留的规则（见 PruneAuthRules）。
func EnsureAuthRules() {

	// 维护任务：任何异常都不应影响服务启动
	//
	// 调用方有两处：InitAuthRules（安装 / 迁移）与 timer.Run（每次启动）。
	// 后者跑在独立 goroutine 里，panic 不会被 gin 的 Recovery 接住 ——
	// 早期这里没做保护，DB 未就绪时直接 SIGSEGV，现象是「打印完服务已启动就退出」。
	defer func() {
		if err := recover(); err != nil {
			if facade.Log != nil {
				facade.Log.Error(map[string]any{"error": err}, "补齐权限规则时发生panic")
			}
		}
	}()

	// 数据库还没初始化（未安装 / 连接失败）：跳过，别在 nil 上操作
	if facade.DB == nil {
		return
	}

	// 未完成安装时没有数据库：直接跳过，避免空指针（定时任务也会先判断一次，这里是双保险）
	if !facade.Installed() {
		return
	}

	// 自愈：表被手工删除 / 迁移中断时，启动即重建。
	// 启动流程不会调用 InitAuthRules（那是安装期的一次性初始化），之前删表后重启
	// 只会一路报「表不存在 / 缺 WHERE 条件」，规则永远补不回来。
	// AutoMigrate 幂等：表存在时只补缺失的字段与索引。
	drive := facade.DB.Drive()
	if drive == nil {
		return
	}
	if err := drive.AutoMigrate(&AuthRules{}); err != nil {
		if facade.Log != nil {
			facade.Log.Error(map[string]any{"error": err.Error()}, "权限规则表迁移失败，跳过本次补录")
		}
		return
	}

	list := createAuthRules()
	if facade.Log != nil {
		facade.Log.Info(map[string]any{"count": len(list)}, "createAuthRules生成规则数量")
	}

	// 一次性取出现有 hash（含回收站，避免把已删除的规则又补回来）。
	// 查询失败必须早退：否则 exist 全为空，700+ 条规则会被重新 Create 一遍，
	// 撞唯一索引刷满 Duplicate 告警，还会放大数据库压力。
	rows, err := facade.DB.Model(&AuthRules{}).WithTrashed().Column("hash")
	if err != nil {
		if facade.Log != nil {
			facade.Log.Warn(map[string]any{"error": err.Error()}, "读取已有权限规则失败，跳过本次补录")
		}
		return
	}
	exist := make(map[string]bool)
	for _, hash := range cast.ToStringSlice(rows) {
		exist[hash] = true
	}

	created := 0
	for _, item := range list {
		method := strings.ToUpper(cast.ToString(item.Method))
		hash := utils.Hash.Sum32(fmt.Sprintf("[%s]%s", method, item.Route))
		if exist[hash] {
			continue
		}
		if saveAuthRules(item) {
			created++
		}
	}

	if created > 0 {
		facade.Log.Info(map[string]any{"created": created}, "已补齐缺失的权限规则")

		// 补录了规则说明权限集合变了，必须让「用户权限列表」缓存失效。
		// 该缓存 key 形如 user[uid][rule-group]、无过期时间（见 model/users.go 的 Rules），
		// 且不会因为 rule 缓存被清而失效 —— 老管理员会一直拿着「不含新接口」的旧列表，
		// 访问新后台页面持续 403（表现为「新功能页面打开是空的 / 无权限」）。
		facade.Cache.DelTags([]any{"user["})
	}

	NormalizeAuthRuleTypes()
	SyncAuthRuleNames()
	PruneAuthRules()
	// 术语迁移（聊天室 → 群聊）：权限规则名 / 后台页面名 / 配置备注里已落库的旧词一并纠正
	RenameChatRoomTerms()
	// 标签管理接口更名为话题：迁移权限组已落库的 hash（/api/tags/* → /api/topic/*）
	RenameTagsToTopicRules()
	// /chat 游客可见：只读接口的规则类型要跟着代码改成 common，老库里也要纠正
	SyncPublicRoomRules()
	// proxy 写方法：从「登录即放行」收紧为需要权限点
	SyncProxyRules()
	// auth-pages 收紧为后台专用：老库里存的是 common，也要纠正
	SyncAuthPagesRules()
}

// SyncAuthPagesRules - 把页面权限（auth-pages）的只读接口收紧为 default
//
// 背景：早期这组接口挂在 standardModule() 下，one / all / column 等都是 type=common，
// 匿名就能把后台菜单结构（名称、路径、备注）整份拉走。
//
// 规则表的 hash 只由 method + route 决定，改 createAuthRules 里的 type 不会影响
// 已落库的记录（EnsureAuthRules 见到 hash 存在就跳过），所以这里按路由显式同步一次。
func SyncAuthPagesRules() {

	// 维护任务：任何异常都不应影响服务启动
	defer func() {
		if err := recover(); err != nil {
			if facade.Log != nil {
				facade.Log.Error(map[string]any{"error": err}, "纠正页面权限规则类型时发生panic")
			}
		}
	}()

	if facade.DB == nil || !facade.Installed() {
		return
	}

	db := facade.DB.Drive()
	if db == nil {
		return
	}

	routes := []string{"one", "all", "sum", "min", "max", "rand", "count", "column"}

	updated := 0
	for _, route := range routes {
		// Unscoped：回收站里的规则一起纠正，恢复后不会又变回公开
		tx := db.Model(&AuthRules{}).Unscoped().
			Where("route = ? AND method = ? AND type <> ?", "/api/auth-pages/"+route, "GET", "default").
			Update("type", "default")
		if tx.Error != nil {
			continue
		}
		updated += int(tx.RowsAffected)
	}

	if updated <= 0 {
		return
	}

	if facade.Log != nil {
		facade.Log.Info(map[string]any{"rows": updated}, "已把页面权限接口的规则类型收紧为 default")
	}

	// 规则缓存（rule[METHOD][path]）与用户权限列表（user[uid][rule-group]）都要失效，
	// 否则老管理员会继续按「这些接口是 common」的旧结论放行。
	facade.Cache.DelTags([]any{"rule"})
	facade.Cache.DelTags([]any{"user["})
}

// SyncAuthRuleNames - 回填「没有模块前缀」的权限规则名称（幂等）
//
// 背景：createAuthRules 的 names 表早先漏了 log / stats / tip / topics / mention /
// feed / user-blocks / unlock / report 这几项，这批接口生成出来的名称只有「获取全部」
// 这种动作描述，后台「权限规则」里根本认不出属于哪个模块。
//
// 补 names 表只能让新库、新接口拿到前缀，旧库里已经落库的规则不会自己变，
// 这里按 hash 回填一次。只处理「名称不以【开头」的记录：规范名称一定是【xx API】xxx，
// 剩下的就是旧版生成的空前缀名称；管理员自定义的其它规则（hash 不在内置表里）不动。
func SyncAuthRuleNames() {

	// 维护任务：任何异常都不应影响服务启动
	defer func() {
		if err := recover(); err != nil {
			if facade.Log != nil {
				facade.Log.Error(map[string]any{"error": err}, "回填权限规则名称时发生panic")
			}
		}
	}()

	if facade.DB == nil || !facade.Installed() {
		return
	}

	db := facade.DB.Drive()
	if db == nil {
		return
	}

	var rows []AuthRules
	if err := db.Where("name NOT LIKE ?", "【%").Find(&rows).Error; err != nil || len(rows) == 0 {
		return
	}

	// hash -> 现有名称（都是缺前缀的）
	outdated := make(map[string]string, len(rows))
	for _, row := range rows {
		outdated[cast.ToString(row.Hash)] = cast.ToString(row.Name)
	}

	updated := 0
	for _, item := range createAuthRules() {
		name := cast.ToString(item.Name)
		if name == "" {
			continue
		}

		method := strings.ToUpper(cast.ToString(item.Method))
		hash := utils.Hash.Sum32(fmt.Sprintf("[%s]%s", method, item.Route))
		old, ok := outdated[cast.ToString(hash)]
		if !ok || old == name {
			continue
		}

		if err := db.Model(&AuthRules{}).Where("hash = ?", hash).Update("name", name).Error; err != nil {
			continue
		}
		updated++
	}

	if updated > 0 && facade.Log != nil {
		facade.Log.Info(map[string]any{"rows": updated}, "已补全权限规则名称的模块前缀")
	}
}

// SyncPublicRoomRules - 把游客可读的群聊接口规则纠正为 type=common（幂等）
//
// 背景：/chat 改成游客可见后，room/list、room/info、room/messages 必须是 common，
// 否则游客一进页面就被 401 拦掉。但规则的 hash 只由 method + route 生成，
// 改 type 不会产生新 hash —— EnsureAuthRules 的「缺失才插入」对老库完全无效，
// 库里那三条还是 login。这里按 method + route 定向回写，顺带清规则缓存。
func SyncPublicRoomRules() {

	// 维护任务：任何异常都不应影响服务启动
	defer func() {
		if err := recover(); err != nil {
			if facade.Log != nil {
				facade.Log.Error(map[string]any{"error": err}, "纠正群聊只读规则类型时发生panic")
			}
		}
	}()

	if facade.DB == nil || !facade.Installed() {
		return
	}

	db := facade.DB.Drive()
	if db == nil {
		return
	}

	routes := [][2]string{
		{"GET", "/api/room/list"},
		{"GET", "/api/room/info"},
		{"GET", "/api/room/messages"},
	}

	updated := 0
	for _, item := range routes {
		// Unscoped：回收站里的规则也一起纠正，与 NormalizeAuthRuleTypes 的 WithTrashed 同一口径。
		// 不动 delete_time，只改 type —— 管理员从回收站恢复后类型已是 common，
		// 不会出现「恢复了但游客一进 /chat 又被 401」的情况。
		tx := db.Model(&AuthRules{}).Unscoped().
			Where("route = ? AND method = ? AND type <> ?", item[1], item[0], "common").
			Update("type", "common")
		if tx.Error != nil {
			continue
		}
		updated += int(tx.RowsAffected)
	}

	if updated <= 0 {
		return
	}

	if facade.Log != nil {
		facade.Log.Info(map[string]any{"rows": updated}, "已把群聊只读接口的规则类型纠正为 common")
	}

	// 中间件按 method + path 缓存规则（标签 rule），不清缓存会继续按旧的 login 判定
	facade.Cache.DelTags([]any{"rule"})
}

// SyncProxyRules - 把代理接口的写方法规则从 login 收紧为 default（幂等）
//
// 背景：proxy 的 POST / PUT / PATCH / DELETE 最初都标成 type=login，任何登录用户
// 都能让服务器以任意方法向任意公网地址发请求（通用出站代理）。改为 type=default 后
// 需要权限点；但规则 hash 只由 method + route 决定，改 createAuthRules 不会更新老库，
// 因此这里按 method + route 定向回写一次。
func SyncProxyRules() {

	// 维护任务：任何异常都不应影响服务启动
	defer func() {
		if err := recover(); err != nil {
			if facade.Log != nil {
				facade.Log.Error(map[string]any{"error": err}, "收紧代理接口规则类型时发生panic")
			}
		}
	}()

	if facade.DB == nil || !facade.Installed() {
		return
	}

	db := facade.DB.Drive()
	if db == nil {
		return
	}

	updated := 0
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		tx := db.Model(&AuthRules{}).Unscoped().
			Where("route = ? AND method = ? AND type = ?", "/api/proxy", method, "login").
			Update("type", "default")
		if tx.Error != nil {
			continue
		}
		updated += int(tx.RowsAffected)
	}

	if updated <= 0 {
		return
	}

	if facade.Log != nil {
		facade.Log.Info(map[string]any{"rows": updated}, "已把代理接口写方法的权限规则收紧为 default")
	}

	facade.Cache.DelTags([]any{"rule"})
}

// NormalizeAuthRuleTypes - 纠正历史数据中非法的规则类型
//
// 早期初始化数据用过 type=root（exp/give、积分卡密、商品管理、动态置顶等），
// 但中间件只识别 common（免登录放行）/ login（登录即放行）/ 其余（需权限点）三类
// （见 app/transport/api/middleware/rule.go），root 的运行时行为与 default 完全一致，
// 属于错误的类型标注：会导致后台「默认」统计与筛选漏掉这些规则。
// 这里统一纠正为 default，保持与种子数据（createAuthRules）口径一致。
//
// 调用时机：InitAuthRules（安装/迁移）与 timer.Run（每次启动的一次性维护任务），
// 保证「播种时已修正」的规则之外，老库在启动时也能自动纠正。
func NormalizeAuthRuleTypes() {

	// 维护任务：任何异常都不应影响服务启动
	defer func() {
		if err := recover(); err != nil {
			facade.Log.Error(map[string]any{"error": err}, "纠正权限规则类型时发生panic")
		}
	}()

	// 未完成安装 / 数据库未就绪时直接跳过：
	// 不判空会在启动早期直接 panic，日志里只剩一条「纠正类型时发生panic」，
	// 反而掩盖真正的启动失败原因。
	if facade.DB == nil || !facade.Installed() {
		return
	}

	table := AuthRules{}
	// WithTrashed：回收站里的规则也一并纠正，避免恢复后类型又是旧值
	//
	// ⚠️ 这里用的是 facade.ModelStruct 的 Where，不是原生 gorm：
	// 它只认「字段 + 操作符 + 值」三段式（或「字段 + 值」两段式），
	// 传原生 SQL 片段（如 "type NOT IN ?"）会被当成字段名 → sanitizeColumn 返回空
	// → 条件被静默丢弃 → Update 缺 WHERE，报 "WHERE conditions required"。
	tx, err := facade.DB.Model(&table).WithTrashed().
		Where("type", "NOT IN", []string{"common", "login", "default"}).
		Update(map[string]any{"type": "default"})

	if err != nil {
		if facade.Log != nil {
			facade.Log.Warn(map[string]any{"error": err.Error()}, "修正权限规则类型失败")
		}
		return
	}

	if tx == nil || tx.RowsAffected <= 0 {
		return
	}

	if facade.Log != nil {
		facade.Log.Info(map[string]any{"rows": tx.RowsAffected}, "已把非标准的权限规则类型修正为 default")
	}

	// 规则缓存名为 rule[METHOD][path] 且无过期时间（见 middleware/rule.go 的 cacheRulePrefix）。
	// DelTags 的实现是 `*tag*` 子串匹配（Redis 用 SCAN 模式、BigCache 用 filepath.Match），
	// 所以 "rule" 同时命中中间件的 rule[...] 与后台列表的 auth-rules[...]，只需清一次。
	facade.Cache.DelTags([]any{"rule"})
}

// deprecatedAuthRules - 已下线接口的权限规则清单，启动时按 method + route 从库里清掉
//
// 格式：[请求方法, 路由]。将来下线别的接口时，往这里追加一行即可。
//
// ⚠️ 方法必须全大写（GET / POST / PUT / DELETE）：hash 由 `[METHOD]ROUTE` 算出，
// 写成小写会与规则表里的 hash 对不上，删除静默失效。
var deprecatedAuthRules = [][2]string{
	// 标签管理接口已整体更名为话题（/api/tags/* → /api/topic/*），旧路径不再注册
	{"GET", "/api/tags"},
	{"GET", "/api/tags/one"},
	{"GET", "/api/tags/all"},
	{"GET", "/api/tags/sum"},
	{"GET", "/api/tags/min"},
	{"GET", "/api/tags/max"},
	{"GET", "/api/tags/rand"},
	{"GET", "/api/tags/count"},
	{"GET", "/api/tags/column"},
	{"GET", "/api/tags/index"},
	{"POST", "/api/tags/save"},
	{"POST", "/api/tags/create"},
	{"PUT", "/api/tags/update"},
	{"PUT", "/api/tags/restore"},
	{"DELETE", "/api/tags/remove"},
	{"DELETE", "/api/tags/delete"},
	{"DELETE", "/api/tags/clear"},
	{"POST", "/api/comm/verify-email"},     // 注册邮箱验证（注册已用邮箱/短信验证码，功能已移除）
	{"POST", "/api/comm/send-verify-mail"}, // 重发注册验证邮件
	{"GET", "/api/stats/history"},          // 统计数据历史趋势（功能已移除：实时趋势 + 资源告警已覆盖需求）
	{"GET", "/api/stats/spans"},            // 统计数据跨度列表（同上）
	{"PUT", "/api/attachment/bind"},        // 附件绑定业务类型（控制器从未实现，调用只会返回 405）
	{"PUT", "/api/user-collects/restore"},  // 收藏恢复（controller 的 IPUT 只有 update / uncollect）
	{"PUT", "/api/user-likes/restore"},     // 点赞恢复（controller 的 IPUT 只有 update / unlike）
	{"POST", "/api/comment/repair-live"},   // 补全历史评论实况图（新部署站点无历史数据可补，接口已移除）
	// 站点统计模块已整体移除（控制器 / 模型 / 定时任务 / 前端页面都删了），
	// 但老库里的 3 条规则还在，后台权限页会多出一个点不到的模块
	{"GET", "/api/visit/stats"},
	{"GET", "/api/visit/status"},
	{"POST", "/api/visit/sync"},
}

// PruneAuthRules - 清理已下线接口残留的权限规则
//
// 为什么需要它：EnsureAuthRules 只补不删（见其注释），接口下线后老库里对应的规则记录
// 会一直留着 —— 后台「权限组」页出现两个点了也没用的开关，且规则缓存（rule[METHOD][path]，
// 无过期时间）里可能还存着它们。这里按 method + route 精确定位、软删除，并清空规则缓存。
//
// 调用时机：与 EnsureAuthRules 一致（InitAuthRules / timer.Run），先补录后清理。
func PruneAuthRules() {

	// 维护任务：任何异常都不应影响服务启动
	defer func() {
		if err := recover(); err != nil {
			facade.Log.Error(map[string]any{"error": err}, "清理已下线权限规则时发生panic")
		}
	}()

	// 未完成安装 / 数据库未就绪时跳过（原来只判了 Installed，
	// 安装中 DB 仍可能为 nil，会打出无意义的 panic 日志）
	if facade.DB == nil || !facade.Installed() {
		return
	}

	total := int64(0)
	for _, item := range deprecatedAuthRules {
		hash := utils.Hash.Sum32(fmt.Sprintf("[%s]%s", item[0], item[1]))
		// facade.ModelStruct 的两段式写法（字段 + 值），内部补成 `hash` = ?。
		// 不能传原生 SQL 片段：那样会被当成字段名、sanitizeColumn 返回空、条件丢失
		tx, err := facade.DB.Model(&AuthRules{}).Where("hash", hash).Delete()
		if err != nil {
			facade.Log.Warn(map[string]any{"error": err.Error(), "route": item[1]}, "清理已下线权限规则失败")
			continue
		}
		if tx != nil {
			total += tx.RowsAffected
		}
	}

	if total <= 0 {
		return
	}

	facade.Log.Info(map[string]any{"rows": total}, "已清理下线接口的权限规则")
	facade.Cache.DelTags([]any{"rule"})
}

// ============================== 规则模板 ==============================
//
// 全站 700+ 条规则里，绝大部分来自两类固定套路：
//  1. 通用只读接口：GET one/all/sum/min/max/rand/count/column（公开访问）
//  2. 通用增删改：PUT update/restore、POST save/create、DELETE remove/delete/clear
//
// 逐个手写既冗长，又容易漏标 type —— 标错会直接把公开接口变成 401、把管理接口
// 变成人人可访问。所以收敛成下面这些模板：一个标准模块 = 1 行声明。
//
// 写法与手写规则完全一致：extra 直接写 "path=xxx&type=yyy&name=zzz"，
// 用于追加该模块特有的接口（如 moments 的 set_top）。
// 只有「标准套路装不下」的模块（users / docs / goods 等混合了 common、login、
// default 三种类型）才继续逐条手写。

// readCommon - 通用只读接口（GET），type=common：免登录
func readCommon(extra ...string) []string {
	items := []string{
		"path=one&type=common",
		"path=all&type=common",
		"path=sum&type=common",
		"path=min&type=common",
		"path=max&type=common",
		"path=rand&type=common",
		"path=count&type=common",
		"path=column&type=common",
	}
	return append(items, extra...)
}

// readCommonOnly - 只开放其中几个只读接口（GET），type=common
func readCommonOnly(paths ...string) []string {
	items := make([]string, 0, len(paths))
	for _, path := range paths {
		items = append(items, "path="+path+"&type=common")
	}
	return items
}

// readPerm - 通用只读接口（GET），type=default：需要权限点（后台列表 / 统计）
//
// 基础项是「裸 path」（不带 path= / type= 前缀），由 createAuthRules 统一补成
// type=default，所以 extra 也必须传裸 path（如 "set_top"）。
// 要追加带类型的规则请用 readCommon(extra...) 或在 batch 里手写
// "path=xxx&type=yyy"，两种风格不要混用（混用会得到 type=default 的错误结果）。
func readPerm(extra ...string) []string {
	items := []string{"one", "all", "sum", "min", "max", "rand", "count", "column"}
	return append(items, extra...)
}

// permUpdate / permCreate / permDelete - 后台增删改，type=default：需要权限点
func permUpdate(extra ...string) []string { return append([]string{"update", "restore"}, extra...) }
func permCreate(extra ...string) []string { return append([]string{"save", "create"}, extra...) }
func permDelete(extra ...string) []string {
	return append([]string{"remove", "delete", "clear"}, extra...)
}

// loginUpdate / loginCreate / loginDelete - 用户自助增删改，type=login：登录即放行
func loginUpdate(extra ...string) []string {
	return append([]string{"path=update&type=login", "path=restore&type=login"}, extra...)
}

// loginUpdateOnly - 同 loginUpdate，但控制器没有 restore 接口的模块用它
// （点赞 / 收藏的 IPUT 只有 update 与撤销，见 deprecatedAuthRules 里清理的 restore）
func loginUpdateOnly(extra ...string) []string {
	return append([]string{"path=update&type=login"}, extra...)
}

func loginCreate(extra ...string) []string {
	return append([]string{"path=save&type=login", "path=create&type=login"}, extra...)
}

func loginDelete(extra ...string) []string {
	return append([]string{
		"path=remove&type=login",
		"path=delete&type=login",
		"path=clear&type=login",
	}, extra...)
}

// standardModule - 标准内容模块：读公开 + 增删改需权限点
//
// 适用于 tags / pages / article / banner 这类「前台随便看、后台才能改」的模型。
// readExtra 用于追加该模块特有的公开读接口。
func standardModule(readExtra ...string) map[string][]string {
	return map[string][]string{
		"GET":    readCommon(readExtra...),
		"PUT":    permUpdate(),
		"POST":   permCreate(),
		"DELETE": permDelete(),
	}
}

// permModule - 纯后台模块：读（列表 / 统计）与增删改都需要权限点
func permModule() map[string][]string {
	return map[string][]string{
		"GET":    readPerm(),
		"PUT":    permUpdate(),
		"POST":   permCreate(),
		"DELETE": permDelete(),
	}
}

// createAuthRules - 生成规则
// AuthRuleCatalog - 返回全部 API 权限规则清单（纯内存生成，不依赖数据库）
// MCP 的 site_api_catalog 工具据此向模型暴露每个控制器可用的 method / action 与中文名称。
func AuthRuleCatalog() []AuthRules {
	return createAuthRules()
}

func createAuthRules() (result []AuthRules) {

	batch := map[string]map[string][]string{
		"proxy": {
			// 代理接口：GET 用于外链预览（登录即可），写方法改为需要权限点。
			//
			// 原来五种方法一律 type=login，等于任何注册用户都能把服务器当通用出站代理
			//（任意方法 + 任意请求体 + 任意公网地址，把响应原样取回）。
			// GET 保留登录可用是产品需要（编辑器抓链接预览），并额外加了按用户的分钟级限流
			//（见 app/transport/api/controller/proxy.go 的 allowRequest）。
			"GET":    {"path=&name=代理 GET 请求&type=login"},
			"PUT":    {"path=&name=代理 PUT 请求&type=default"},
			"POST":   {"path=&name=代理 POST 请求&type=default"},
			"PATCH":  {"path=&name=代理 PATCH 请求&type=default"},
			"DELETE": {"path=&name=代理 DELETE 请求&type=default"},
		},
		"log": {
			// 日志解析（后台运维）：
			//   - 全部为只读接口，type=default —— 需要授予权限点才能查看；
			//   - 只允许读 runtime/ 下白名单目录里的 .log（见 controller/log.go 的 resolvePath）。
			"GET": {
				"path=dates&name=日志日期列表&type=default",
				"path=files&name=日志文件列表&type=default",
				"path=read&name=解析并读取日志&type=default",
			},
		},
		"mcp-log": {
			// MCP 工具调用日志（后台「查看日志」子页）：读写都需权限点
			"GET": {
				"path=all&type=default&name=MCP调用日志列表",
				"path=count&type=default&name=MCP调用日志数量",
				"path=stats&type=default&name=MCP调用日志统计",
			},
			"DELETE": {
				"path=remove&type=default&name=删除MCP调用日志",
				"path=clear&type=default&name=清空MCP调用日志",
			},
		},
		"stats": {
			// 数据统计（后台）：只有资源告警阈值。
			//   - 实时数据不走这里，而是 WebSocket 推送（见 app/transport/socket/controller/status.go）；
			//   - type=default：阈值会直接影响告警是否触发，不宜开放给普通用户。
			"GET": {
				"path=alert&name=统计告警阈值&type=default",
				"path=overview&name=概览统计数据&type=default",
			},
			"POST": {
				"path=alert&name=保存统计告警阈值&type=default",
			},
		},
		"tip": {
			// 积分打赏：
			//   - summary / stats 是内容页与用户主页的公开展示（次数 / 积分合计），免登录；
			//   - list 需要登录（自己的收发记录，或他人打赏墙）；
			//   - send 需要登录：扣的是当前用户的积分，收款人由后端按内容作者解析。
			"GET": {
				"path=summary&name=打赏概览&type=common",
				"path=stats&name=收到打赏统计&type=common",
				"path=list&name=打赏记录&type=login",
			},
			"POST": {
				"path=send&name=积分打赏&type=login",
			},
		},
		"docs": {
			// 文档站：
			//   - 前台阅读（详情 / 列表 / 目录树 / 搜索）免登录，可见性由文档自身的 visible 控制；
			//   - 反馈允许匿名提交（同一 IP 只记一条）；
			//   - 其余均为后台写操作，需要权限点。
			"GET": {
				"path=one&name=文档详情&type=common",
				"path=all&name=文档列表&type=common",
				"path=tree&name=文档目录树&type=common",
				"path=search&name=文档搜索&type=common",
				"path=count&name=文档统计&type=default",
				"path=history&name=文档历史&type=default",
				"path=feedback-stats&name=文档反馈统计&type=default",
				"path=export&name=导出文档&type=default",
				"path=recent&name=最近更新文档&type=common",
			},
			"POST": {
				"path=save&name=保存文档&type=default",
				"path=create&name=创建文档&type=default",
				"path=update&name=更新文档&type=default",
				"path=remove&name=删除文档&type=default",
				"path=restore&name=恢复文档&type=default",
				"path=delete&name=彻底删除文档&type=default",
				"path=sort&name=文档排序&type=default",
				"path=move&name=移动文档&type=default",
				"path=rollback&name=回滚文档&type=default",
				"path=feedback&name=文档反馈&type=common",
				"path=import&name=导入文档&type=default",
				"path=unlock&name=文档访问密码&type=common",
			},
			"PUT": {
				"path=save&name=保存文档&type=default",
				"path=update&name=更新文档&type=default",
				"path=sort&name=文档排序&type=default",
				"path=move&name=移动文档&type=default",
				"path=rollback&name=回滚文档&type=default",
				"path=restore&name=恢复文档&type=default",
			},
			"DELETE": {
				"path=remove&name=删除文档&type=default",
				"path=delete&name=彻底删除文档&type=default",
				"path=restore&name=恢复文档&type=default",
				"path=clear&name=清空文档回收站&type=default",
			},
		},
		"docs-project": {
			// 文档项目：前台项目列表（list）与单项目只读详情免登录，可见性由项目自身 visible 控制；
			// 其余为后台写操作，需要权限点。
			"GET": {
				"path=one&name=文档项目详情&type=common",
				"path=list&name=文档项目列表&type=common",
				"path=all&name=文档项目列表(后台)&type=default",
				"path=count&name=文档项目统计&type=default",
			},
			"POST": {
				"path=save&name=保存文档项目&type=default",
				"path=create&name=创建文档项目&type=default",
				"path=update&name=更新文档项目&type=default",
				"path=remove&name=删除文档项目&type=default",
				"path=restore&name=恢复文档项目&type=default",
				"path=delete&name=彻底删除文档项目&type=default",
				"path=sort&name=文档项目排序&type=default",
			},
			"PUT": {
				"path=save&name=保存文档项目&type=default",
				"path=update&name=更新文档项目&type=default",
				"path=restore&name=恢复文档项目&type=default",
				"path=sort&name=文档项目排序&type=default",
			},
			"DELETE": {
				"path=remove&name=删除文档项目&type=default",
				"path=delete&name=彻底删除文档项目&type=default",
				"path=restore&name=恢复文档项目&type=default",
				"path=clear&name=清空文档项目回收站&type=default",
			},
		},
		"docs-group": {
			// 文档目录：树与版本列表对前台公开，写操作需要权限点
			"GET": {
				"path=one&name=文档目录详情&type=common",
				"path=tree&name=文档目录树&type=common",
				"path=versions&name=文档版本列表&type=common",
				"path=all&name=文档目录列表&type=default",
				"path=count&name=文档目录统计&type=default",
			},
			"POST": {
				"path=save&name=保存文档目录&type=default",
				"path=create&name=创建文档目录&type=default",
				"path=update&name=更新文档目录&type=default",
				"path=remove&name=删除文档目录&type=default",
				"path=restore&name=恢复文档目录&type=default",
				"path=delete&name=彻底删除文档目录&type=default",
				"path=sort&name=目录排序&type=default",
				"path=move&name=移动目录&type=default",
				"path=copy-version&name=复制文档版本&type=default",
			},
			"PUT": {
				"path=save&name=保存文档目录&type=default",
				"path=update&name=更新文档目录&type=default",
				"path=sort&name=目录排序&type=default",
				"path=move&name=移动目录&type=default",
				"path=restore&name=恢复文档目录&type=default",
			},
			"DELETE": {
				"path=remove&name=删除文档目录&type=default",
				"path=delete&name=彻底删除文档目录&type=default",
				"path=restore&name=恢复文档目录&type=default",
			},
		},
		"comm": {
			"GET": {
				// 安全验证题：发送验证码被判定为频繁时前端弹窗用（公开接口）
				"path=captcha&name=滑块验证&type=common",
				"path=captcha-image&name=图片验证码&type=common",
				// 实时连接状态：前端建连前探测是否被管理员关闭（公开，未登录也要能读）
				"path=socket&name=实时连接状态&type=common",
				// 我的发布趋势：创作中心的近 7 天小柱图，只能看自己的数据
				"path=my-trend&name=我的发布趋势&type=login",
				// 安全页「登录会话」模块：列表 + 踢出指定/其他会话
				"path=sessions&name=我的登录会话&type=login",
			},
			"POST": {
				"path=login&name=传统和加密登录&type=common",
				"path=sign-code&name=验证码登录&type=common",
				"path=register&name=注册账户&type=common",
				"path=check-token&name=校验登录&type=common",
				"path=reset-password&name=重置密码&type=common",
				"path=logout&name=退出登录&type=common",
				// 后台管理会话：独立 cookie + scope=admin，需「有后台页面权限」的账号
				// 重新输入密码才能签发（见 controller/comm.go 的 adminLogin）。
				// 之所以标 common：签发时用户手里还没有后台会话，必须免登录才调得到，
				// 真正的门槛是「密码 + 后台页面权限」，不是登录态。
				"path=admin-login&name=签发后台管理会话&type=common",
				"path=admin-check&name=校验后台管理会话&type=common",
				"path=admin-logout&name=退出后台管理会话&type=common",
				"path=session-kick&name=踢出登录会话&type=login",
			},
			"DELETE": {
				"path=logout&name=退出登录&type=common",
				"path=admin-logout&name=退出后台管理会话&type=common",
			},
		},
		"oauth": {
			// 第三方登录（QQ / GitHub / Gitee）：
			//   - 登录 / 注册 / 绑定到当前账号：common（换 code 发 token，本身就是身份证明）；
			//   - 未绑定时回调页的两个选项（register / bind-account）：common ——
			//     身份由「一次性票据」证明（见 controller/OAuth.go 的 ticketIdentity），不需要登录态；
			//   - 我绑定了哪些 / 绑定 / 解绑：login（必须已登录，绑定的是「当前账号」）。
			// 注意 bind 在登录态下也用来绑定当前账号，所以标 login 而不是 common。
			"GET": {
				"path=config&name=获取第三方登录配置&type=common",
				"path=mine&name=我绑定的第三方账号&type=login",
				"path=qq&name=QQ 登录&type=common",
				"path=github&name=GitHub 登录&type=common",
				"path=gitee&name=Gitee 登录&type=common",
			},
			"POST": {
				"path=qq&name=QQ 登录&type=common",
				"path=github&name=GitHub 登录&type=common",
				"path=gitee&name=Gitee 登录&type=common",
				"path=register&name=第三方创建新账号&type=common",
				"path=bind-account&name=第三方绑定已有账号&type=common",
				"path=bind&name=绑定第三方账号&type=login",
				"path=unbind&name=解绑第三方账号&type=login",
				"path=ticket&name=生成跨域回跳票据&type=common",
				"path=ticket-exchange&name=兑换跨域回跳票据&type=common",
			},
			"PUT":    {"path=bind&name=绑定第三方账号&type=login"},
			"DELETE": {"path=unbind&name=解绑第三方账号&type=login"},
		},
		"toml": {
			"GET": {
				"path=sms&name=获取SMS服务配置",
				"path=cache&name=获取缓存服务配置",
				"path=crypt&name=获取加密服务配置",
				"path=log&name=获取日志服务配置",
				"path=storage&name=获取存储服务配置",
				"path=notification&name=获取通知配置",
				"path=sensitive&name=获取全站敏感词库",
				"path=sensitive-stats&name=获取敏感词命中统计",
				"path=audit&name=获取云端审核配置",
				"path=cors&name=获取跨域配置",
			},
			"PUT": {
				"path=sms&name=修改SMS服务配置",
				"path=sms-email&name=修改邮件服务配置",
				"path=sms-email-queue&name=修改邮件发件队列配置",
				"path=sms-aliyun&name=修改阿里云短信服务配置",
				"path=sms-aliyun-number-verify&name=修改阿里云号码验证配置",
				"path=sms-tencent&name=修改腾讯云短信服务配置",
				"path=crypt-session&name=修改登录会话配置",
				"path=cache-redis&name=修改Redis缓存配置",
				"path=cache-file&name=修改文件缓存配置",
				"path=cache-ram&name=修改内存缓存配置",
				"path=sms-drive&name=修改SMS驱动配置",
				"path=cache-default&name=修改缓存默认服务类型",
				"path=storage-default&name=修改存储默认服务类型",
				"path=storage-local&name=修改本地存储配置",
				"path=storage-cos&name=修改COS存储配置",
				"path=storage-dogecloud&name=修改多吉云存储配置",
				"path=storage-attachment&name=修改附件配置",
				"path=notification&name=修改通知配置",
				"path=sensitive&name=修改全站敏感词库",
				"path=audit&name=修改云端审核配置",
				"path=cors&name=修改跨域配置",
			},
			"POST": {
				"path=test-sms-email&name=发送测试邮件",
				"path=test-sms-aliyun&name=发送阿里云测试短信",
				"path=test-sms-aliyun-number-verify&name=发送阿里云号码验证服务测试短信",
				"path=test-sms-tencent&name=发送腾讯云测试短信",
				"path=test-redis&name=测试Redis连接",
				"path=test-cos&name=测试COS连接",
				"path=test-dogecloud&name=测试多吉云存储连接",
				"path=sensitive-test&name=测试敏感词规则",
				"path=sensitive-rollback&name=回滚敏感词库",
				"path=audit-test&name=测试云端审核",
			},
		},
		"topic": standardModule(),
		// 话题（Hashtag）：与话题管理同表，面向用户的读接口公开、写接口需登录
		// （管理侧的增删改在 topic 下，需要后台页面权限）
		"topics": {
			"GET": {
				"path=board&type=common&name=话题榜",
				"path=detail&type=common&name=话题详情",
				"path=content&type=common&name=话题内容聚合",
				"path=candidates&type=login&name=话题联想候选",
				"path=mine&type=login&name=我关注的话题",
			},
			"POST": {
				"path=follow&type=login&name=关注话题",
				"path=unfollow&type=login&name=取消关注话题",
				"path=moderator-update&type=login&name=主持人编辑话题",
				"path=pin&type=login&name=话题内置顶内容",
				"path=unpin&type=login&name=取消话题内置顶",
				"path=remove-content&type=login&name=移出话题",
				"path=delete-content&type=login&name=删除话题内内容",
			},
			"PUT": {
				"path=unfollow&type=login&name=取消关注话题",
				"path=unpin&type=login&name=取消话题内置顶",
			},
		},
		"users": {
			"GET": {
				"path=one&type=common",
				"path=batch&type=common&name=批量获取用户",
				"path=all&type=common",
				"path=sum&type=common",
				"path=min&type=common",
				"path=max&type=common",
				"path=rand&type=common",
				"path=count&type=common",
				"path=column&type=common",
				"path=blackroom&type=common&name=小黑屋公示",
				"path=account-rule&type=login&name=账号修改规则",
			},
			"PUT": {
				"restore",
				"path=update&type=login",
				"path=email&type=login&name=修改邮箱",
				"path=phone&type=login&name=修改手机号",
				"path=change-password&type=login&name=修改密码",
				"path=change-account&type=login&name=修改账号",
				"path=verify-code&type=login&name=发送身份验证码",
				"path=status&type=login&name=修改用户状态",
				"path=ban&name=封禁用户",
				"path=unban&name=解封用户",
				"path=clear-ban&name=清空用户封禁信息",
				"path=appeal-handle&name=处理申诉",
			},
			"POST": {
				"create", "save",
				"path=appeal&type=login&name=用户申诉",
				"path=appeal-public&type=common&name=封禁用户公开申诉",
			},
			"DELETE": {"remove", "delete", "clear", "path=destroy&type=login&name=注销账户"},
		},
		// 友链：任何人都能看，申请 / 管理自己的友链登录即可
		"links": {
			"GET":    readCommon(),
			"PUT":    loginUpdate(),
			"POST":   loginCreate(),
			"DELETE": loginDelete(),
		},
		"pages":  standardModule(),
		"level":  standardModule(),
		"banner": standardModule(),
		"config": {
			"GET":    readCommonOnly("one", "all", "count", "column"),
			"PUT":    permUpdate(),
			"POST":   permCreate(),
			"DELETE": permDelete(),
		},
		// 主题（后台）：配色读取公开（配色页与后台首屏都要用），
		// 保存配色 / 主题列表 / 启用 / 安装 / 卸载需要权限点
		"theme": {
			"GET": {
				"path=config&type=common&name=主题配色配置",
				"path=active&type=common&name=主题样式表",
				"path=packs&type=default&name=主题列表",
			},
			"POST": {
				"path=save&type=default&name=保存主题配色",
				"path=reset&type=default&name=重置主题配色",
				"path=pack-activate&type=default&name=启用主题",
				"path=pack-install&type=default&name=安装主题包",
				"path=pack-remove&type=default&name=卸载主题包",
			},
		},
		"article": standardModule("path=batch&type=common&name=批量获取文章"),
		"placard": standardModule(),
		// 评论：任何人的评论都能看，写 / 改 / 删自己的评论登录即可
		"comment": {
			"GET": readCommon(
				"path=flat&type=common&name=扁平化",
				"path=counts&type=common&name=批量评论数",
			),
			"PUT":    loginUpdate(),
			"POST":   loginCreate(),
			"DELETE": loginDelete(),
		},
		// @ 提及：候选列表只给「我关注的人」，登录即可用（写入没有独立接口 —— @ 在保存内容时解析）
		"mention": {
			"GET": {"path=candidates&type=login&name=@候选用户"},
		},
		// 聚合流（关注 / 推荐 / 热门）：**必须登录**
		// 它是按「我的关注关系」算出来的个性化数据，匿名开放相当于把全站关系链摊给爬虫；
		// 未登录时前端直接引导登录（见 views/feed/Index.vue）。
		// 频率限制沿用通用 QPS 中间件（middleware/qps.go），这里不重复登记。
		"feed": {
			"GET": {"path=all&type=login&name=聚合流"},
		},
		// 私聊（私信）：会话 / 历史 / 补拉 / 发送 / 送达确认 / 已读全部只要求登录 ——
		// 用户之间的基础社交能力，不设权限点；拉黑拦截在控制器里统一走 model.UserBlocks.CanInteract。
		// 实时送达走 WebSocket（/socket），本身不经过 HTTP 权限，所以不需要登记规则；
		// 但重连补拉与送达确认走 HTTP（/chat/sync、/chat/ack），必须在这里登记，否则会被中间件拦掉。
		"chat": {
			"GET": {
				"path=conversations&type=login&name=私信会话列表",
				"path=friends&type=login&name=私信互关好友",
				"path=messages&type=login&name=私信记录",
				"path=sync&type=login&name=私信增量补拉",
				"path=unread&type=login&name=私信未读数",
				"path=status&type=login&name=私信可发送状态",
			},
			"POST": {
				"path=send&type=login&name=发送私信",
				"path=share&type=login&name=分享内容到私信",
				"path=revoke&type=login&name=撤回私信",
				"path=delete&type=login&name=删除私信消息",
				"path=pat&type=login&name=拍一拍",
			},
			"PUT": {
				"path=ack&type=login&name=私信送达确认",
				"path=read&type=login&name=私信标记已读",
				// 一键已读：通知页兜底清掉「会话列表里没有入口」的未读，
				// 与单会话 read 同级别，只要求登录。
				"path=read-all&type=login&name=私信全部标记已读",
				// 会话置顶 / 免打扰是「我对这个会话」的本地偏好，只影响自己，
				// 登录即可，不设权限点。
				"path=pref&type=login&name=私信会话偏好设置",
			},
		},
		// 私信管理（后台）：会话列表 / 消息内容 / 撤回。
		// 与前台 chat 分开：这几个接口会读到用户的私密内容，必须是独立权限点，
		// 不能只要求登录；没有勾选权限点的账号调用会被中间件拦掉。
		"chat-admin": {
			"GET": {
				"path=conversations&type=default&name=私信会话列表",
				"path=messages&type=default&name=私信消息内容",
				"path=mutes&type=default&name=聊天禁言名单",
			},
			"POST": {
				"path=revoke&type=default&name=撤回聊天消息",
				"path=mute&type=default&name=禁言聊天用户",
				"path=unmute&type=default&name=解除聊天禁言",
			},
		},
		// 私聊 / 群聊消息通知（好友通知 / 群通知）：
		// 所有接口均需登录，且控制器按 uid 隔离，只读写自己的通知，不设额外权限点。
		"chat-notification": {
			"GET": {
				"path=list&type=login&name=聊天通知列表",
				"path=all&type=login&name=获取全部聊天通知",
				"path=count&type=login&name=聊天通知数量",
				"path=unread-count&type=login&name=聊天通知未读数",
			},
			"PUT": {
				"path=read&type=login&name=标记聊天通知已读",
				"path=read-all&type=login&name=聊天通知全部标记已读",
			},
			"DELETE": {
				"path=remove&type=login&name=删除聊天通知",
				"path=clear&type=login&name=清空聊天通知",
			},
		},
		// 群聊：/chat 页面游客可见，只读接口（列表 / 资料 / 大厅消息）放开给未登录用户。
		// 发言 / 撤回是普通用户的日常操作（type=login）；
		// 禁言 / 解禁 / 改资料额外要求「超级管理员」，那层判断在控制器里用
		// model.IsRootAdmin 做（root 权限组 + all 规则），这里不再拆权限点。
		"room": {
			"GET": {
				// 游客可读：只返回公共大厅与空列表，自建群的消息仍要成员身份
				"path=list&type=common&name=群聊列表",
				"path=info&type=common&name=群聊信息",
				"path=messages&type=common&name=群聊消息",
				"path=members&type=login&name=群聊成员",
				"path=requests&type=login&name=群聊入群申请",
				"path=invite&type=login&name=群聊邀请信息",
				"path=invites&type=login&name=群聊邀请列表",
				"path=mutes&type=login&name=群聊禁言名单",
				"path=auto-clear&type=login&name=群聊自动清空配置",
				"path=limits&type=login&name=群聊人数上限信息",
				"path=limit-rules&type=login&name=群聊人数门槛配置",
			},
			"POST": {
				"path=create&type=login&name=创建群聊",
				"path=join&type=login&name=加入群聊",
				"path=leave&type=login&name=退出群聊",
				"path=dissolve&type=login&name=解散群聊",
				"path=announce&type=login&name=发布群聊公告",
				"path=member-role&type=login&name=设置群聊管理员",
				"path=member-add&type=login&name=邀请群聊成员",
				"path=member-remove&type=login&name=移出群聊成员",
				"path=invite-create&type=login&name=生成群聊邀请",
				"path=join-by-code&type=login&name=凭邀请加入群聊",
				"path=request-handle&type=login&name=审批入群申请",
				"path=read&type=login&name=群聊已读上报",
				"path=send&type=login&name=群聊发言",
				"path=share&type=login&name=分享内容到群聊",
				"path=revoke&type=login&name=群聊撤回",
				"path=delete&type=login&name=删除群聊消息",
				"path=mute&type=login&name=群聊禁言",
				"path=unmute&type=login&name=群聊解禁",
				"path=mute-all&type=login&name=群聊全群禁言",
				"path=upgrade-members&type=login&name=升级群聊人数上限",
				"path=set-members&type=login&name=设置群聊人数上限",
			},
			"PUT": {
				"path=update&type=login&name=群聊资料修改",
				"path=auto-clear&type=login&name=保存群聊自动清空配置",
				"path=rate-limit&type=login&name=群聊发言频率限制",
				"path=limit-rules&type=login&name=保存群聊人数门槛配置",
			},
		},
		// 拉黑（黑名单）：拉黑 / 解除 / 状态查询都要登录；
		// 拉黑是**双向**生效的（见 model/user-blocks.go），不需要额外的权限点
		"user-blocks": {
			"GET": {
				"path=mine&type=login&name=我的拉黑列表",
				"path=status&type=login&name=是否已拉黑",
			},
			"POST": {"path=block&type=login&name=拉黑用户"},
			"PUT":  {"path=unblock&type=login&name=解除拉黑"},
		},
		// 内容可见范围（登录可见 / 付费可见）：
		//   - check 供详情页判断是否需要登录 / 兑换，必须允许匿名调用（登录时也能读到自己的状态）；
		//   - pay / list 需要登录。
		"unlock": {
			"GET": {
				"path=check&type=common&name=可见范围状态",
				"path=list&type=login&name=我的兑换记录",
			},
			"POST": {
				"path=pay&type=login&name=兑换内容可见权限",
			},
		},
		// 举报：前台提交 / 撤回自己的举报；后台列表与处理需要权限点（控制器里用 meta.permit 判定）
		"report": {
			"GET": {
				"path=mine&type=login&name=我的举报",
				"path=all&type=login&name=举报列表",
			},
			"POST":   {"path=create&type=login&name=提交举报"},
			"PUT":    {"path=handle&type=login&name=处理举报"},
			"DELETE": {"path=cancel&type=login&name=撤回举报"},
		},
		// 认证类型配置：
		//   - enable 是申请页渲染动态表单的数据源，免登录（前台展示用）；
		//   - 其余增删改查只给后台，type=default（需权限点），控制器里再用 meta.permit 判一次。
		"cert-type": {
			"GET": {
				"path=enable&type=common&name=启用中的认证类型",
				"path=all&type=login&name=认证类型列表",
			},
			"POST":   {"path=create&type=login&name=创建认证类型"},
			"PUT":    {"path=update&type=login&name=更新认证类型"},
			"DELETE": {"path=remove&type=login&name=删除认证类型"},
		},
		// 用户认证：公开读摘要 / 登录读自己的与提交 / 后台列表与审核走权限点
		"user-certification": {
			"GET": {
				"path=one&type=common&name=用户认证摘要",
				"path=mine&type=login&name=我的认证",
				"path=all&type=login&name=认证审核列表",
			},
			"POST": {
				"path=apply&type=login&name=提交认证申请",
				// 后台主动发放：运营核验过账号后直接授予，不必等用户提交
				"path=grant&type=login&name=授予用户认证",
			},
			"PUT": {
				"path=handle&type=login&name=审核认证申请",
				"path=edit&type=login&name=修改认证资料",
			},
			// 收回已发出的认证（记录会被物理删除，用户可重新申请）
			"DELETE": {"path=revoke&type=login&name=收回用户认证"},
		},
		"api-keys": permModule(),
		"auth-group": {
			"GET":    readPerm(),
			"PUT":    permUpdate("path=uids&name=更改用户权限"),
			"POST":   permCreate(),
			"DELETE": permDelete(),
		},
		"auth-rules": permModule(),
		// auth-pages 是后台菜单字典：早期用的 standardModule 让 one/all/column…
		// 全部 type=common（匿名可读），等于把后台结构公开，这里收紧为纯后台模块
		"auth-pages":  permModule(),
		"links-group": standardModule(),
		"article-group": standardModule(
			"path=tree&type=common&name=树形结构",
			"path=stats&type=common&name=分类文章数统计",
			"path=gate&type=common&name=分类可见范围查询",
		),
		"exp": {
			"GET": readCommon(
				"path=active&type=common&name=活跃度排行",
				"path=rules&type=common&name=经验任务规则",
			),
			"PUT": permUpdate(),
			"POST": permCreate(
				"path=give&type=default&name=发放经验值",
				"path=share&type=login&name=分享",
			),
			"DELETE": permDelete(),
		},
		// 签到（独立模块）：exp 里那几条 check-in 规则是老接口，保留只为兼容旧版前端
		"checkin": {
			"GET": {
				"path=status&type=login&name=签到状态",
				"path=calendar&type=login&name=签到日历",
				"path=rank&type=common&name=签到排行",
				"path=rules&type=common&name=签到规则",
			},
			"POST": {
				"path=sign&type=login&name=每日签到",
				"path=makeup&type=login&name=补签",
				"path=card-stock&type=default&name=卡密库存",
			},
		},
		"integral": {
			"GET": {
				"path=status&type=login&name=积分余额",
				"path=all&type=login&name=积分流水",
				"path=rules&type=common&name=积分任务规则",
				"path=tasks&type=login&name=今日任务进度",
				"path=rank&type=common&name=积分排行榜",
				"path=card-all&type=default&name=卡密列表",
				"path=card-stats&type=default&name=卡密统计",
				"path=card-export&type=default&name=导出未使用卡密",
				"path=card-mine&type=login&name=我的卡密",
			},
			"POST": {
				"path=give&type=default&name=调整积分",
				"path=card-generate&type=default&name=生成卡密",
				"path=card-import&type=default&name=导入自定义卡密",
				"path=card-bind&type=default&name=设置卡密兑换人",
				"path=card-redeem&type=login&name=卡密兑换积分",
			},
			"DELETE": {
				"path=card-remove&type=default&name=删除卡密",
				"path=card-delete&type=default&name=彻底删除卡密",
			},
		},
		"goods": {
			"GET": {
				"path=one&type=common&name=商品详情",
				"path=all&type=common&name=商品列表",
				"path=categories&type=common&name=商品分类",
				"path=orders&type=login&name=我的订单",
				"path=order-one&type=login&name=订单详情",
				"path=my-stats&type=login&name=我的兑换统计",
				"path=orders-all&type=default&name=全部订单",
				"path=stats&type=default&name=商城统计",
				"path=count&type=common&name=商品数量",
			},
			"PUT": {
				"path=update&type=default&name=更新商品",
				"path=restore&type=default&name=恢复商品",
				"path=order-status&type=default&name=更新订单状态",
				"path=cancel-order&type=login&name=取消订单",
				"path=receive&type=login&name=确认收货",
			},
			"POST": {
				"path=buy&type=login&name=购买商品",
				"path=save&type=default&name=保存商品",
				"path=create&type=default&name=创建商品",
			},
			"DELETE": {
				"path=remove&type=default&name=删除商品",
				"path=delete&type=default&name=彻底删除商品",
				"path=clear&type=default&name=清空回收站",
			},
		},
		// 装扮（头像框 / 头衔等）：shop/types/config 是前台匿名可见的公开接口，
		// mine/wearing/wear/unwear/buy 是登录用户的个人装扮操作，其余为管理端权限点。
		"decoration": {
			"GET": {
				"path=one&type=common&name=装扮详情",
				"path=all&type=common&name=装扮列表",
				"path=shop&type=common&name=装扮商城",
				"path=types&type=common&name=装扮类型",
				"path=config&type=common&name=装扮配置",
				"path=mine&type=login&name=我的装扮",
				"path=wearing&type=login&name=我佩戴的装扮",
				"path=user-decorations&type=default&name=查看用户装扮",
				"path=count&type=default&name=装扮统计",
			},
			"POST": {
				"path=wear&type=login&name=佩戴装扮",
				"path=unwear&type=login&name=卸下装扮",
				"path=buy&type=login&name=兑换装扮",
				"path=save&type=default&name=保存装扮",
				"path=create&type=default&name=新增装扮",
			},
			"PUT": {
				"path=update&type=default&name=更新装扮",
				"path=restore&type=default&name=恢复装扮",
				"path=grant&type=default&name=发放装扮",
				"path=revoke&type=default&name=回收装扮",
			},
			"DELETE": {
				"path=remove&type=default&name=删除装扮",
				"path=delete&type=default&name=彻底删除装扮",
				"path=clear&type=default&name=清空回收站",
			},
		},
		// 勋章：one/held 是前台可见的展示接口，mine 是登录用户自己的进度；
		// 定义管理、持有记录、发放/收回都是后台权限点（见 app/transport/api/controller/badge.go）
		"badge": {
			"GET": {
				"path=one&type=common&name=勋章详情",
				"path=held&type=common&name=用户获得的勋章",
				"path=wall&type=common&name=勋章馆与佩戴榜",
				"path=conditions&type=login&name=勋章条件清单",
				"path=mine&type=login&name=我的勋章",
				"path=all&type=default&name=勋章列表",
				"path=count&type=default&name=勋章统计",
				"path=column&type=default&name=勋章列查询",
				"path=records&type=default&name=勋章持有记录",
			},
			"POST": {
				"path=save&type=default&name=保存勋章",
				"path=create&type=default&name=新增勋章",
				"path=scan&type=default&name=重新判定勋章",
				"path=wear&type=login&name=佩戴勋章",
				"path=unwear&type=login&name=卸下勋章",
			},
			"PUT": {
				"path=update&type=default&name=更新勋章",
				"path=restore&type=default&name=恢复勋章",
				"path=grant&type=default&name=发放勋章",
				"path=revoke&type=default&name=收回勋章",
			},
			"DELETE": {
				"path=remove&type=default&name=删除勋章",
				"path=delete&type=default&name=彻底删除勋章",
				"path=clear&type=default&name=清空勋章回收站",
				"path=revoke&type=default&name=收回勋章",
			},
		},
		// 勋章分类（后台分类管理）：全部是后台权限点；前台分组不走这里，
		// 由 badge/mine 一次性返回（见 controller/badge.go 的 mine）
		"badge-category": {
			"GET": {
				"path=all&type=default&name=勋章分类列表",
				"path=one&type=default&name=勋章分类详情",
				"path=count&type=default&name=勋章分类统计",
				"path=column&type=default&name=勋章分类列查询",
			},
			"POST": {
				"path=save&type=default&name=保存勋章分类",
				"path=create&type=default&name=新增勋章分类",
				"path=move&type=default&name=移动勋章到分类",
			},
			"PUT": {
				"path=update&type=default&name=更新勋章分类",
				"path=restore&type=default&name=恢复勋章分类",
			},
			"DELETE": {
				"path=remove&type=default&name=删除勋章分类",
				"path=delete&type=default&name=彻底删除勋章分类",
				"path=clear&type=default&name=清空勋章分类回收站",
			},
		},
		// 续期下单：
		//   续期档位挂在每个勋章 / 装扮自己的 renew 字段上（后台在对应编辑表单里维护），
		//   所以这里只剩「给自己的资产续期」两个接口，登录即放行
		//   （控制器内再校验持有关系、档位与积分）。
		"renew": {
			"POST": {
				"path=badge&type=login&name=勋章续期",
				"path=decoration&type=login&name=装扮续期",
			},
		},
		"qps-warn": permModule(),
		// 运维增强：任务执行日志 / 运行指标 / 一致性审计（均归安全中心，只读）
		"audit-consistency": {
			"GET": {
				"path=snapshot&type=default&name=一致性快照",
				"path=driver&type=default&name=缓存驱动",
			},
		},
		// 审核闭环：复审工作台（写留痕 + 回写内容审核状态）
		"audit-queue": {
			"GET": {
				"path=all&type=default&name=审核留痕列表",
				"path=count&type=default&name=审核留痕数量",
				"path=pending&type=default&name=待审列表",
			},
			"POST": {
				"path=review&type=default&name=复审处置",
			},
			"DELETE": {
				"path=cancel&type=default&name=撤销留痕",
			},
		},
		// Webhook 开放平台：订阅管理 + 投递日志
		"webhook": {
			"GET": {
				"path=all&type=default&name=Webhook列表",
				"path=count&type=default&name=Webhook数量",
				"path=deliveries&type=default&name=投递日志",
			},
			"POST": {
				"path=create&type=default&name=创建Webhook",
				"path=test&type=default&name=测试投递",
			},
			"PUT": {
				"path=update&type=default&name=更新Webhook",
				"path=restore&type=default&name=恢复Webhook",
			},
			"DELETE": {
				"path=remove&type=default&name=移入回收站",
				"path=delete&type=default&name=彻底删除",
				"path=clear&type=default&name=清空回收站",
			},
		},
		// 站点备份与迁移：导出 / 校验 / 恢复（恢复额外要求 root）
		"backup": {
			"GET": {
				"path=preview&type=default&name=备份预览",
				"path=export&type=default&name=导出备份",
			},
			"POST": {
				"path=validate&type=default&name=校验备份包",
				"path=restore&type=default&name=恢复备份",
			},
		},
		// 聊天审核：私信 / 群聊命中词库的留证记录。
		// 只提供列表 / 数量 / 标记处理 / 删除 —— 禁言、封禁、撤回各有专门接口，这里不重复实现。
		"chat-moderation": {
			"GET": {
				"path=all&type=default&name=聊天审核列表",
				"path=count&type=default&name=聊天审核数量",
			},
			"PUT": {
				"path=handle&type=default&name=处理聊天违规记录",
			},
			"DELETE": {
				"path=remove&type=default&name=删除聊天审核记录",
			},
		},
		"ip-black": permModule(),
		"ip-white": permModule(),
		"search": {
			"GET": {
				"path=article&type=common&name=文章搜索",
				"path=pages&type=common&name=独立页面搜索",
				"path=tags&type=common&name=话题搜索",
				"path=users&type=common&name=用户搜索",
				"path=links&type=common&name=友链搜索",
				"path=moments&type=common&name=动态搜索",
				"path=all&type=common&name=全局搜索",
			},
		},
		"rss": {
			"GET": {
				"path=&type=common&name=RSS订阅源",
			},
		},
		"moments": {
			"GET": readCommon(
				"path=comment&type=common&name=获取动态评论",
				"path=comment_count&type=common&name=获取动态评论数量",
			),
			// 置顶是管理动作，即使是 PUT 也要权限点
			"PUT":    permUpdate("path=set_top&type=default&name=设置/取消置顶动态"),
			"POST":   permCreate(),
			"DELETE": permDelete(),
		},
		"attachment": {
			"GET": {
				"path=one&type=common&name=获取指定附件",
				"path=all&type=common&name=获取附件列表",
				"path=sum&type=common&name=求和",
				"path=min&type=common&name=最小值",
				"path=max&type=common&name=最大值",
				"path=rand&type=common&name=随机获取",
				"path=count&type=common&name=查询数量",
				"path=column&type=common&name=列查询",
				"path=list&type=login&name=获取我的附件",
				"path=emoji&type=common&name=获取表情列表",
				"path=storage&type=common&name=获取当前存储方式",
			},
			"POST": {
				"path=save&type=login&name=保存数据",
				"path=create&type=login&name=添加数据",
				"path=upload&type=login&name=上传附件",
				"path=batch&type=login&name=批量上传附件",
				"path=checkType&type=login&name=检查文件类型",
			},
			"PUT": {
				"path=update&type=login&name=更新数据",
				"path=restore&type=login&name=恢复数据",
			},
			"DELETE": {
				"path=remove&type=login&name=软删除",
				"path=delete&type=login&name=彻底删除",
				"path=clear&type=login&name=清空回收站",
			},
		},
		// 收藏：浏览公开、写入登录即可（都是自己的数据）
		"user-collects": {
			"GET": readCommon(
				"path=is-collected&type=login&name=检查是否已收藏",
				"path=collects&type=common&name=获取收藏列表",
				"path=counts&type=common&name=批量查询收藏数量",
			),
			"POST":   loginCreate("path=collect&type=login&name=收藏"),
			"PUT":    loginUpdateOnly("path=uncollect&type=login&name=取消收藏"),
			"DELETE": loginDelete(),
		},
		// 关注：关注 / 粉丝列表公开，关注动作登录即可（社交关系不设权限点）
		"user-follows": {
			"GET": readCommon(
				"path=following&type=common&name=获取关注列表",
				"path=followers&type=common&name=获取粉丝列表",
				"path=is-following&type=login&name=检查是否已关注",
				"path=counts&type=common&name=批量查询关注/粉丝数量",
				"path=relation&type=login&name=查询互关状态",
				"path=suggest&type=login&name=可能认识的人",
				"path=stats&type=common&name=获取社交数据卡片",
			),
			"POST": loginCreate("path=follow&type=login&name=关注用户"),
			"PUT":  loginUpdate("path=unfollow&type=login&name=取消关注"),
			// 移除粉丝：粉丝记录里 uid 是对方、follow_uid 是自己，不能复用 remove，
			// 单独开一个接口并同样只要求登录（社交关系不设权限点）
			"DELETE": loginDelete("path=remove-fans&type=login&name=移除粉丝"),
		},
		// 点赞：同上
		"user-likes": {
			"GET": readCommon(
				"path=is-liked&type=login&name=检查是否已点赞",
				"path=likes&type=common&name=获取点赞列表",
				"path=counts&type=common&name=批量查询点赞数量",
				"path=states&type=common&name=批量查询点赞状态",
			),
			"POST":   loginCreate("path=like&type=login&name=点赞"),
			"PUT":    loginUpdateOnly("path=unlike&type=login&name=取消点赞"),
			"DELETE": loginDelete(),
		},
		"notification": {
			"GET": {
				"path=one&type=login&name=获取指定通知",
				"path=all&type=login&name=获取全部通知",
				"path=sum&type=login",
				"path=min&type=login",
				"path=max&type=login",
				"path=rand&type=login",
				"path=count&type=login&name=查询通知数量",
				"path=column&type=login&name=列查询通知",
				"path=list&type=login&name=获取通知列表",
				"path=unread-count&type=login&name=获取未读通知数",
				"path=jobs&type=default&name=定时任务列表",
				"path=templates&type=default&name=通知模板列表",
				"path=send-logs&type=default&name=发送回执",
				"path=stats&type=default&name=通知统计",
				"path=preferences&type=login&name=获取通知偏好",
			},
			"POST": {
				"path=save&type=login",
				"path=create&type=login",
				"path=send-system&type=default&name=发送系统消息",
				"path=schedule&type=default&name=定时发送通知",
				"path=recall&type=default&name=撤回通知",
				"path=template-save&type=default&name=保存通知模板",
			},
			"PUT": {
				"path=update&type=login",
				"path=restore&type=login",
				"path=read&type=login&name=标记已读",
				"path=read-all&type=login&name=全部标记已读",
				"path=read-batch&type=login&name=批量标记已读",
				"path=job-cancel&type=default&name=取消定时任务",
				"path=preference-save&type=login&name=保存通知偏好",
			},
			"DELETE": {
				"path=remove&type=login&name=删除通知",
				"path=delete&type=login",
				"path=clear&type=login",
				"path=remove-all&type=login&name=清空通知",
				"path=template-remove&type=default&name=删除通知模板",
			},
		},
		// 双因素认证：状态与管理接口需登录；绑定向导与挑战校验支持凭一次性票据访问（type=common）
		"two-factor": {
			"GET": {
				"path=status&type=login&name=双因素认证状态",
				"path=devices&type=login&name=受信任设备列表",
			},
			"POST": {
				"path=setup-start&type=common&name=生成双因素绑定密钥",
				"path=setup-confirm&type=common&name=确认双因素绑定",
				"path=verify&type=common&name=校验双因素登录挑战",
				"path=disable&type=login&name=关闭双因素认证",
				"path=recovery&type=login&name=重新生成恢复码",
				"path=device-revoke&type=login&name=撤销受信任设备",
				"path=admin-reset&type=login&name=重置用户双因素认证",
			},
		},
	}

	// 接口名称
	names := map[string]string{
		"exp":                "【经验值 API】",
		"proxy":              "【代理 API】",
		"user-follows":       "【用户关注 API】",
		"user-likes":         "【用户点赞 API】",
		"user-collects":      "【用户收藏 API】",
		"user-blocks":        "【用户拉黑 API】",
		"comm":               "【公共 API】",
		"oauth":              "【第三方登录 API】",
		"topic":              "【话题 API】",
		"topics":             "【话题聚合 API】",
		"mention":            "【提及 API】",
		"level":              "【等级 API】",
		"pages":              "【独立页面 API】",
		"users":              "【用户 API】",
		"links":              "【友链 API】",
		"banner":             "【轮播 API】",
		"article":            "【文章 API】",
		"comment":            "【评论 API】",
		"placard":            "【公告 API】",
		"config":             "【配置 API】",
		"theme":              "【主题 API】",
		"toml":               "【服务配置 API】",
		"log":                "【日志 API】",
		"mcp-log":            "【MCP日志 API】",
		"stats":              "【统计 API】",
		"ip-black":           "【IP黑名单 API】",
		"ip-white":           "【IP白名单 API】",
		"qps-warn":           "【QPS预警 API】",
		"audit-consistency":  "【一致性审计 API】",
		"audit-queue":        "【复审工作台 API】",
		"webhook":            "【Webhook API】",
		"backup":             "【备份与迁移 API】",
		"api-keys":           "【接口密钥 API】",
		"auth-group":         "【权限分组 API】",
		"auth-pages":         "【页面权限 API】",
		"auth-rules":         "【权限规则 API】",
		"links-group":        "【友链分类 API】",
		"article-group":      "【文章分类 API】",
		"search":             "【搜索 API】",
		"rss":                "【RSS订阅 API】",
		"moments":            "【动态 API】",
		"feed":               "【聚合流 API】",
		"attachment":         "【附件 API】",
		"unlock":             "【内容解锁 API】",
		"notification":       "【消息通知 API】",
		"chat":               "【用户私聊 API】",
		"chat-admin":         "【聊天管理 API】",
		"chat-notification":  "【聊天通知 API】",
		"room":               "【群聊 API】",
		"chat-moderation":    "【聊天审核 API】",
		"report":             "【举报 API】",
		"cert-type":          "【认证类型 API】",
		"user-certification": "【用户认证 API】",
		"integral":           "【积分 API】",
		"tip":                "【打赏 API】",
		"goods":              "【商品 API】",
		"decoration":         "【装扮 API】",
		"badge":              "【勋章 API】",
		"badge-category":     "【勋章分类 API】",
		"renew":              "【续期 API】",
		"checkin":            "【签到 API】",
		"docs":               "【文档 API】",
		"docs-group":         "【文档目录 API】",
		"docs-project":       "【文档项目 API】",
		"two-factor":         "【双因素认证 API】",
	}

	// 基础方法
	methods := map[string]map[string]string{
		"GET": {
			"one":    "获取指定",
			"all":    "获取全部",
			"sum":    "求和",
			"min":    "最小值",
			"max":    "最大值",
			"rand":   "随机获取",
			"count":  "查询数量",
			"column": "列查询",
		},
		"POST": {
			"save":   "保存数据（推荐）",
			"create": "添加数据",
		},
		"PUT": {
			"update":  "更新数据",
			"restore": "恢复数据",
		},
		"DELETE": {
			"remove": "软删除（回收站）",
			"delete": "彻底删除",
			"clear":  "清空回收站",
		},
	}

	// 批量生成公共接口
	for key, value := range batch {

		// 模块前缀缺失时告警（每个模块只报一次）：
		// 名字缺前缀会让 SyncAuthRuleNames 的「修复历史名称」彻底失效 ——
		// 它拿这里生成的名字去覆盖旧值，而生成的名字本身就没前缀，永远对不上。
		prefix, hasPrefix := names[key]
		if !hasPrefix && facade.Log != nil {
			facade.Log.Warn(map[string]any{"module": key}, "权限规则模块缺少名称前缀配置（names 未登记该模块）")
		}

		for method, items := range value {
			for _, item := range items {

				param := map[string]string{
					"type": "default",
				}

				// 检查 item 是否包含 = 号
				if !strings.Contains(item, "=") {

					param["path"] = item

				} else {

					// 解析 "name=代理 GET 请求&path=&type=common"
					values, _ := url.ParseQuery(item)

					for name, text := range values {
						if len(text) == 1 {
							param[name] = text[0]
						} else {
							param[name] = cast.ToString(text)
						}
					}
				}

				result = append(result, AuthRules{
					Type:   param["type"],
					Method: strings.ToUpper(method),
					Route:  "/api/" + key + utils.Ternary[string](utils.Is.Empty(param["path"]), "", "/"+param["path"]),
					Name:   prefix + utils.Default(param["name"], methods[method][param["path"]]),
					Remark: param["remark"],
				})
			}
		}
	}
	return
}

// saveAuthRules 保存权限规则
//
// 返回值：是否真的插入了新记录。已存在 / 唯一索引冲突 / 出错都返回 false，
// 调用方据此统计「本次补录了多少条」，避免失败也计入 created。
func saveAuthRules(item AuthRules) (created bool) {
	defer func() {
		if err := recover(); err != nil {
			created = false
			if facade.Log != nil {
				facade.Log.Error(map[string]any{
					"error": err,
					"route": item.Route,
					"name":  item.Name,
				}, "保存权限规则时发生panic")
			}
		}
	}()

	method := strings.ToUpper(cast.ToString(item.Method))
	hash := utils.Hash.Sum32(fmt.Sprintf("[%s]%s", method, item.Route))

	table := AuthRules{
		Hash:   hash,
		Type:   item.Type,
		Remark: item.Remark,
		Name:   cast.ToString(item.Name),
		Method: cast.ToString(item.Method),
		Route:  cast.ToString(item.Route),
	}

	// facade.ModelStruct 的两段式（字段 + 值）：内部补成 `hash` = ?。
	// 不要传原生 SQL 片段，否则会被当成字段名、条件被丢弃
	exist, err := facade.DB.Model(&AuthRules{}).Where("hash", hash).Exist()
	if err != nil {
		// 查询异常，仅告警，不 return，继续尝试写入
		if facade.Log != nil {
			facade.Log.Warn(map[string]any{"error": err.Error(), "route": item.Route, "hash": hash}, "检查hash存在性查询异常，直接尝试写入")
		}
	}

	// 只有查询无错误并且确认存在，才跳过
	if err == nil && exist {
		return false
	}

	if _, err = facade.DB.Model(&AuthRules{}).Create(&table); err != nil {
		// 数据库唯一索引冲突直接忽略（并发创建 / 别的实例刚插过）
		if strings.Contains(err.Error(), "Duplicate entry") {
			return false
		}
		if facade.Log != nil {
			facade.Log.Error(map[string]any{"error": err.Error(), "route": item.Route, "hash": hash}, "自动添加规则失败")
		}
		return false
	}

	return true
}
