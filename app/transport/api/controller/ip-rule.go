package controller

/**
 * IP 黑白名单统一控制器
 *
 * 路由 key 仍为 ip-black / ip-white（权限 hash = Sum32("[METHOD]/api/{key}/{path}")，
 * key 一旦变化老权限组会全部 403），因此由 route 初始化时设置 Kind 来区分两者：
 *
 *   "ip-black": &controller.IpRule{Kind: "black"}
 *   "ip-white": &controller.IpRule{Kind: "white"}
 *
 * 两个 model 表结构不同（黑名单有等级/时长/解封时间等字段），不能合并，
 * 所有差异通过 descriptor（Kind + allow* 切片 + validator 名 + 缓存 tag）分支处理。
 */

import (
	"errors"
	"fmt"
	"inis/app/common/validator"
	"inis/app/facade"
	"inis/app/model"
	"math"
	"net"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

// IpRule 统一 IP 黑白名单控制器。Kind 取 "black" / "white"，必须导出以便 route 初始化。
type IpRule struct {
	base
	Kind string
}

const (
	ipBlackAllowFields = "ip,cause,remark,json,text,level,duration,expire_time,is_permanent,violation_count"
	ipBlackAllowQuery  = "id"
	ipWhiteAllowFields = "ip,remark,json,text"
	ipWhiteAllowQuery  = "id"
)

// allowSlice 把逗号分隔的字段名常量转成 utils.In.Array 需要的 []any
func allowSlice(s string) []any {
	parts := strings.Split(s, ",")
	result := make([]any, 0, len(parts))
	for _, part := range parts {
		result = append(result, part)
	}
	return result
}

var (
	ipBlackAllowFieldsSlice = allowSlice(ipBlackAllowFields)
	ipBlackAllowQuerySlice  = allowSlice(ipBlackAllowQuery)
	ipWhiteAllowFieldsSlice = allowSlice(ipWhiteAllowFields)
	ipWhiteAllowQuerySlice  = allowSlice(ipWhiteAllowQuery)

	// batch 时 white 只处理 ip/remark；black 支持全部可写字段（含等级/时长）
	ipWhiteBatchAllowFieldsSlice = []any{"ip", "remark"}

	blackLevelFields = []any{"level", "duration", "expire_time", "is_permanent"}
)

// ============================== descriptor ==============================

// isBlack 当前 descriptor 是否为黑名单
func (this *IpRule) isBlack() bool {
	return this.Kind == "black"
}

// validatorName 验证器名，与 validator.NewValid 的 case 一一对应
func (this *IpRule) validatorName() string {
	if this.isBlack() {
		return "ip-black"
	}
	return "ip-white"
}

// cacheTag delCache 使用的 tag，与旧控制器字面量完全一致
func (this *IpRule) cacheTag() string {
	if this.isBlack() {
		return "ip-black"
	}
	return "ip-white"
}

// allowFields 当前种类允许写入的字段
func (this *IpRule) allowFields() []any {
	if this.isBlack() {
		return ipBlackAllowFieldsSlice
	}
	return ipWhiteAllowFieldsSlice
}

// allowQuery 当前种类允许按字段精确查询的字段
func (this *IpRule) allowQuery() []any {
	if this.isBlack() {
		return ipBlackAllowQuerySlice
	}
	return ipWhiteAllowQuerySlice
}

// batchAllowFields 批量导入时当前种类允许处理的字段
func (this *IpRule) batchAllowFields() []any {
	if this.isBlack() {
		return ipBlackAllowFieldsSlice
	}
	return ipWhiteBatchAllowFieldsSlice
}

// model 返回一个对应种类的空 model 指针，供 facade.DB.Model 使用
func (this *IpRule) model() any {
	if this.isBlack() {
		return &model.IpBlack{}
	}
	return &model.IpWhite{}
}

// models 返回一个对应种类的空 model 切片指针，供列表查询使用
func (this *IpRule) models() any {
	if this.isBlack() {
		return &[]model.IpBlack{}
	}
	return &[]model.IpWhite{}
}

// newTable 创建带默认时间戳的 model 指针（create 用）
func (this *IpRule) newTable() any {
	now := time.Now().Unix()
	if this.isBlack() {
		return &model.IpBlack{CreateTime: now, UpdateTime: now}
	}
	return &model.IpWhite{CreateTime: now, UpdateTime: now}
}

// setStructField utils.Struct.Set 需要具体结构体指针，按种类分派
func (this *IpRule) setStructField(table any, key string, val any) {
	switch t := table.(type) {
	case *model.IpBlack:
		utils.Struct.Set(t, key, val)
	case *model.IpWhite:
		utils.Struct.Set(t, key, val)
	}
}

// tableId 取新建记录的主键
func (this *IpRule) tableId(table any) int {
	switch t := table.(type) {
	case *model.IpBlack:
		return t.Id
	case *model.IpWhite:
		return t.Id
	}
	return 0
}

// ============================== IP / CIDR 校验 ==============================

// validIpOrCIDR 校验单个 IP 或 CIDR 网段
func validIpOrCIDR(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if net.ParseIP(value) != nil {
		return true
	}
	_, _, err := net.ParseCIDR(value)
	return err == nil
}

// normalizeIpValue IP 统一转大写（保留原逻辑）；CIDR 大小写无意义，保持原样
func normalizeIpValue(val any) any {
	s := strings.TrimSpace(cast.ToString(val))
	if net.ParseIP(s) != nil {
		return strings.ToUpper(s)
	}
	return s
}

// checkIp 校验 params 中的 ip 字段；返回空串表示通过
func (this *IpRule) checkIp(params map[string]any) string {
	val, ok := params["ip"]
	if !ok || utils.Is.Empty(val) {
		return ""
	}
	check := func(s string) string {
		if s = strings.TrimSpace(s); s != "" && !validIpOrCIDR(s) {
			return "IP 或 CIDR 格式不正确"
		}
		return ""
	}
	switch v := val.(type) {
	case []any:
		for _, item := range v {
			if msg := check(cast.ToString(item)); msg != "" {
				return msg
			}
		}
	case []string:
		for _, item := range v {
			if msg := check(item); msg != "" {
				return msg
			}
		}
	default:
		return check(cast.ToString(val))
	}
	return ""
}

// parseBatchItems items 支持字符串数组或换行分隔字符串（也兼容二者混用）
func parseBatchItems(val any) []any {
	var raws []any
	switch v := val.(type) {
	case []any:
		raws = v
	case []string:
		raws = make([]any, 0, len(v))
		for _, s := range v {
			raws = append(raws, s)
		}
	case string:
		raws = []any{v}
	default:
		return nil
	}

	out := make([]any, 0, len(raws))
	for _, raw := range raws {
		s, isString := raw.(string)
		if !isString {
			out = append(out, raw)
			continue
		}
		for _, line := range strings.Split(s, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
	}
	return out
}

// banDurationByLevel 按封禁等级返回默认时长（小时）
func banDurationByLevel(level int) int64 {
	switch level {
	case 1:
		return 1
	case 2:
		return 24
	case 3:
		return 24 * 7
	default:
		return 1
	}
}

// ============================== 公共查询方法 ==============================

func (this *IpRule) buildQuery(query *facade.ModelStruct, params map[string]any) *facade.ModelStruct {
	return query.
		IWhere(params["where"]).
		IOr(params["or"]).
		ILike(params["like"]).
		INot(params["not"]).
		INull(params["null"]).
		INotNull(params["notNull"])
}

func (this *IpRule) withTrashOptions(query *facade.ModelStruct, params map[string]any) *facade.ModelStruct {
	if cast.ToBool(params["onlyTrashed"]) {
		query = query.OnlyTrashed()
	}
	if cast.ToBool(params["withTrashed"]) {
		query = query.WithTrashed()
	}
	return query
}

func (this *IpRule) getFromCache(ctx *gin.Context, cacheName string) (any, bool) {
	if !this.cache.enable(ctx) || !facade.Cache.Has(cacheName) {
		return nil, false
	}
	return facade.Cache.Get(cacheName), true
}

func (this *IpRule) setCache(ctx *gin.Context, cacheName string, data any) {
	if this.cache.enable(ctx) {
		go facade.Cache.Set(cacheName, data)
	}
}

func (this *IpRule) processFieldValue(val any) any {
	switch utils.Get.Type(val) {
	case "map":
		return utils.Json.Encode(val)
	case "2d slice":
		return utils.Json.Encode(val)
	case "slice":
		return strings.Join(cast.ToStringSlice(val), ",")
	}
	return val
}

// maskIPData 对 IP 脱敏；管理员（permit 口径）直返原值，不做脱敏
func (this *IpRule) maskIPData(ctx *gin.Context, data any) any {
	if data == nil || this.meta.permit(ctx) {
		return data
	}
	switch v := data.(type) {
	case map[string]any:
		if ip, ok := v["ip"]; ok {
			v["ip"] = facade.Comm.MaskIP(cast.ToString(ip))
		}
		return v
	case []map[string]any:
		for i, item := range v {
			if ip, ok := item["ip"]; ok {
				v[i]["ip"] = facade.Comm.MaskIP(cast.ToString(ip))
			}
		}
		return v
	case []any:
		for i, item := range v {
			if m, ok := item.(map[string]any); ok {
				if ip, ok2 := m["ip"]; ok2 {
					m["ip"] = facade.Comm.MaskIP(cast.ToString(ip))
				}
				v[i] = m
			}
		}
		return v
	}
	return data
}

func (this *IpRule) aggregateQuery(ctx *gin.Context, aggFunc func(query *facade.ModelStruct, field string) any) (any, string) {
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(this.model()), params)
	query = this.buildQuery(query, params).Order(params["order"])

	ids := utils.Unity.Keys(params["ids"])
	if !utils.Is.Empty(ids) {
		query = query.WhereIn("id", ids)
	}

	fields := utils.Unity.Keys(params["field"])
	if utils.Is.Empty(fields) {
		return nil, ""
	}

	cacheName := this.cache.name(ctx)
	if cached, ok := this.getFromCache(ctx, cacheName); ok {
		msg[1] = "（来自缓存）"
		data = cached
	} else {
		result := make(map[string]any)
		for _, val := range fields {
			result[cast.ToString(val)] = aggFunc(query, cast.ToString(val))
		}
		data = result
		this.setCache(ctx, cacheName, data)
	}

	if !utils.Is.Empty(data) {
		msg[0] = "数据请求成功！"
	}

	return data, facade.Lang(ctx, strings.Join(msg, ""))
}

// ============================== 路由入口 ==============================

func (this *IpRule) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"one":    this.one,
		"all":    this.all,
		"sum":    this.sum,
		"min":    this.min,
		"max":    this.max,
		"rand":   this.rand,
		"count":  this.count,
		"column": this.column,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
}

func (this *IpRule) IPOST(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"save":   this.save,
		"create": this.create,
		"batch":  this.batch,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		// white 旧实现 POST/PUT 返回 400，black 返回 405，保持兼容
		code := 405
		if !this.isBlack() {
			code = 400
		}
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), code)
		return
	}

	go this.delCache()
}

func (this *IpRule) IPUT(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"update":  this.update,
		"restore": this.restore,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		code := 405
		if !this.isBlack() {
			code = 400
		}
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), code)
		return
	}

	go this.delCache()
}

func (this *IpRule) IDEL(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))

	allow := map[string]any{
		"remove": this.remove,
		"delete": this.delete,
		"clear":  this.clear,
	}
	err := this.call(allow, method, ctx)

	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}

	go this.delCache()
}

func (this *IpRule) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

func (this *IpRule) delCache() {
	facade.Cache.DelTags([]any{"[GET]", this.cacheTag()})
}

// ============================== 查询 ==============================

func (this *IpRule) one(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	table := this.model()

	for key, val := range params {
		if utils.In.Array(key, this.allowQuery()) {
			this.setStructField(table, key, val)
		}
	}

	cacheName := this.cache.name(ctx)
	if cached, ok := this.getFromCache(ctx, cacheName); ok {
		msg[1] = "（来自缓存）"
		data = cached
	} else {
		query := this.withTrashOptions(facade.DB.Model(table), params)
		query = this.buildQuery(query, params)
		item, _ := query.Where(table).Find()
		data = facade.Comm.WithField(item, params["field"])
		this.setCache(ctx, cacheName, data)
	}

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	this.json(ctx, this.maskIPData(ctx, data), facade.Lang(ctx, strings.Join(msg, "")), code)
}

func (this *IpRule) all(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx, map[string]any{
		"page":  1,
		"order": "create_time desc",
	})

	table := this.model()
	page := cast.ToInt(params["page"])
	limit := this.meta.limit(ctx)
	result := this.models()

	query := this.withTrashOptions(facade.DB.Model(result), params)
	query = this.buildQuery(query, params)
	count, _ := query.Where(table).Count()

	cacheName := this.cache.name(ctx)
	if cached, ok := this.getFromCache(ctx, cacheName); ok {
		msg[1] = "（来自缓存）"
		data = cached
	} else {
		item, _ := query.Where(table).Limit(limit).Page(page).Order(params["order"]).Select()
		data = utils.ArrayMapWithField(item, params["field"])
		this.setCache(ctx, cacheName, data)
	}

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	this.json(ctx, gin.H{
		"data":  this.maskIPData(ctx, data),
		"count": count,
		"page":  math.Ceil(float64(count) / float64(limit)),
	}, facade.Lang(ctx, strings.Join(msg, "")), code)
}

func (this *IpRule) rand(ctx *gin.Context) {
	params := this.params(ctx)
	limit := this.meta.limit(ctx)
	except := utils.Unity.Ids(params["except"])
	onlyTrashed := cast.ToBool(params["onlyTrashed"])
	withTrashed := cast.ToBool(params["withTrashed"])

	query := facade.DB.Model(this.model()).OnlyTrashed(onlyTrashed).WithTrashed(withTrashed)
	if !utils.Is.Empty(except) {
		query = query.Where("id", "NOT IN", except)
	}

	ids := utils.Rand.Slice(utils.Unity.Ids(query.Column("id")), limit)

	mold := facade.DB.Model(this.models()).Where("id", "IN", ids)
	mold.OnlyTrashed(onlyTrashed).WithTrashed(withTrashed)
	mold = this.buildQuery(mold, params)

	items, _ := mold.Select()
	data := utils.Array.MapWithField(utils.Rand.MapSlice(items), params["field"])

	if utils.Is.Empty(data) {
		this.json(ctx, nil, facade.Lang(ctx, "无数据！"), 204)
		return
	}

	this.json(ctx, this.maskIPData(ctx, data), facade.Lang(ctx, "好的！"), 200)
}

func (this *IpRule) count(ctx *gin.Context) {
	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(this.model()), params)
	query = this.buildQuery(query, params)
	count, _ := query.Count()
	this.json(ctx, count, facade.Lang(ctx, "查询成功！"), 200)
}

func (this *IpRule) sum(ctx *gin.Context) {
	data, msg := this.aggregateQuery(ctx, func(query *facade.ModelStruct, field string) any {
		result, _ := query.Sum(field)
		return result
	})
	if data == nil && msg == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "field"), 400)
		return
	}
	this.json(ctx, data, msg, 200)
}

func (this *IpRule) min(ctx *gin.Context) {
	data, msg := this.aggregateQuery(ctx, func(query *facade.ModelStruct, field string) any {
		result, _ := query.Min(field)
		return result
	})
	if data == nil && msg == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "field"), 400)
		return
	}
	this.json(ctx, data, msg, 200)
}

func (this *IpRule) max(ctx *gin.Context) {
	data, msg := this.aggregateQuery(ctx, func(query *facade.ModelStruct, field string) any {
		result, _ := query.Max(field)
		return result
	})
	if data == nil && msg == "" {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "field"), 400)
		return
	}
	this.json(ctx, data, msg, 200)
}

func (this *IpRule) column(ctx *gin.Context) {
	code := 204
	msg := []string{"无数据！", ""}
	var data any

	params := this.params(ctx)
	query := this.withTrashOptions(facade.DB.Model(this.models()), params)
	query = this.buildQuery(query, params).Order(params["order"])

	ids := utils.Unity.Keys(params["ids"])
	if !utils.Is.Empty(ids) {
		query = query.WhereIn("id", ids)
	}

	cacheName := this.cache.name(ctx)
	if cached, ok := this.getFromCache(ctx, cacheName); ok {
		msg[1] = "（来自缓存）"
		data = cached
	} else {
		items, _ := query.Select()
		data = utils.ArrayMapWithField(items, params["field"])
		this.setCache(ctx, cacheName, data)
	}

	if !utils.Is.Empty(data) {
		code = 200
		msg[0] = "数据请求成功！"
	}

	this.json(ctx, this.maskIPData(ctx, data), facade.Lang(ctx, strings.Join(msg, "")), code)
}

// ============================== 写入 ==============================

func (this *IpRule) save(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.create(ctx)
	} else {
		this.update(ctx)
	}
}

// createRecord 单条创建的核心逻辑，供 create / batch 复用。
// model 的 BeforeCreate 去重 hook 保持不变，重复 IP 会由这里返回错误。
func (this *IpRule) createRecord(params map[string]any) (int, error) {
	if err := validator.NewValid(this.validatorName(), params); err != nil {
		return 0, err
	}
	if msg := this.checkIp(params); msg != "" {
		return 0, errors.New(msg)
	}

	table := this.newTable()

	// black 的等级/时长优先级计算；white 没有这些字段
	if this.isBlack() {
		this.applyBlackLevel(table, params)
	}

	allowFields := this.allowFields()
	for key, val := range params {
		if !utils.In.Array(key, allowFields) {
			continue
		}
		if key == "ip" {
			val = normalizeIpValue(val)
		}
		// 等级相关字段已由 applyBlackLevel 按优先级算好，跳过直接赋值
		if this.isBlack() && utils.In.Array(key, blackLevelFields) {
			continue
		}
		this.setStructField(table, key, this.processFieldValue(val))
	}

	if _, err := facade.DB.Model(table).Create(table); err != nil {
		return 0, err
	}
	return this.tableId(table), nil
}

// applyBlackLevel 按 black 的优先级计算 level / is_permanent / duration / expire_time
func (this *IpRule) applyBlackLevel(table any, params map[string]any) {
	black, ok := table.(*model.IpBlack)
	if !ok {
		return
	}

	userLevel := cast.ToInt(params["level"])
	userIsPermanent := cast.ToBool(params["is_permanent"])
	userDuration := cast.ToInt64(params["duration"])
	userExpireTime := cast.ToInt64(params["expire_time"])

	// 默认 level = 1（1 小时）；指定 is_permanent 则永久封禁
	if userLevel == 0 && !userIsPermanent {
		userLevel = 1
	}
	if userLevel > 0 {
		black.Level = userLevel
	}
	if userIsPermanent {
		black.IsPermanent = true
		black.Duration = 0
		black.ExpireTime = 0
		return
	}

	black.IsPermanent = false
	if userDuration > 0 {
		black.Duration = userDuration
	} else if userLevel > 0 {
		black.Duration = banDurationByLevel(userLevel)
	}
	if userExpireTime > 0 {
		black.ExpireTime = userExpireTime
	} else if black.Duration > 0 {
		black.ExpireTime = time.Now().Unix() + black.Duration*3600
	}
}

func (this *IpRule) create(ctx *gin.Context) {
	params := this.params(ctx)

	id, err := this.createRecord(params)
	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": id}, facade.Lang(ctx, "创建成功！"), 200)
}

// batch 批量导入：items 为字符串数组或换行分隔字符串；每项可为 IP 字符串或参数对象。
// 逐条走 createRecord（含校验 / BeforeCreate 去重 / 等级计算），单条失败不影响其它。
func (this *IpRule) batch(ctx *gin.Context) {
	params := this.params(ctx)

	items := parseBatchItems(params["items"])
	if len(items) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "items"), 400)
		return
	}

	created := 0
	skipped := 0
	errs := make([]string, 0)

	for index, raw := range items {
		itemParams := this.batchItemParams(params, raw)
		_, err := this.createRecord(itemParams)
		if err != nil {
			skipped++
			errs = append(errs, fmt.Sprintf("第 %d 条：%s", index+1, err.Error()))
			continue
		}
		created++
	}

	this.json(ctx, gin.H{
		"created": created,
		"skipped": skipped,
		"errors":  errs,
	}, facade.Lang(ctx, "批量导入完成！"), 200)
}

// batchItemParams 合并请求公共参数与单条参数，并按 descriptor 过滤字段
func (this *IpRule) batchItemParams(base map[string]any, raw any) map[string]any {
	item := make(map[string]any, len(base)+1)
	for key, val := range base {
		item[key] = val
	}

	switch v := raw.(type) {
	case map[string]any:
		for key, val := range v {
			item[key] = val
		}
	case map[any]any:
		for key, val := range v {
			item[cast.ToString(key)] = val
		}
	default:
		item["ip"] = raw
	}

	allow := this.batchAllowFields()
	result := make(map[string]any, len(item))
	for key, val := range item {
		if utils.In.Array(key, allow) {
			result[key] = val
		}
	}
	return result
}

// applyBlackUpdate 计算 black 更新时的封禁参数，通过 set 写回 async
func (this *IpRule) applyBlackUpdate(table any, params map[string]any, set func(string, any)) {
	black, ok := table.(*model.IpBlack)
	if !ok {
		return
	}

	userLevel := cast.ToInt(params["level"])
	userIsPermanent := cast.ToBool(params["is_permanent"])
	userDuration := cast.ToInt64(params["duration"])
	userExpireTime := cast.ToInt64(params["expire_time"])

	if userLevel > 0 || userIsPermanent {
		newLevel := userLevel
		if userLevel == 0 {
			newLevel = black.Level
		}
		if userLevel > 0 {
			set("level", newLevel)
		}

		if userIsPermanent {
			set("is_permanent", true)
			set("duration", 0)
			set("expire_time", 0)
			return
		}

		set("is_permanent", false)
		if userDuration > 0 {
			set("duration", userDuration)
		} else if newLevel > 0 {
			set("duration", banDurationByLevel(newLevel))
		} else if black.Duration > 0 {
			set("duration", black.Duration)
		}

		if userExpireTime > 0 {
			set("expire_time", userExpireTime)
		} else {
			var duration int64
			if userDuration > 0 {
				duration = userDuration
			} else if newLevel > 0 {
				duration = banDurationByLevel(newLevel)
			} else if black.Duration > 0 {
				duration = black.Duration
			}
			if duration > 0 {
				set("expire_time", time.Now().Unix()+duration*3600)
			}
		}
		return
	}

	// 只修改了时长或过期时间，未修改等级
	if userDuration > 0 || userExpireTime > 0 {
		if userDuration > 0 {
			set("duration", userDuration)
		}
		if userExpireTime > 0 {
			set("expire_time", userExpireTime)
		} else if userDuration > 0 {
			set("expire_time", time.Now().Unix()+userDuration*3600)
		}
		set("is_permanent", false)
	}
}

func (this *IpRule) update(ctx *gin.Context) {
	params := this.params(ctx)

	if utils.Is.Empty(params["id"]) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}

	if err := validator.NewValid(this.validatorName(), params); err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}
	if msg := this.checkIp(params); msg != "" {
		this.json(ctx, nil, msg, 400)
		return
	}

	table := this.model()
	async := utils.Async[map[string]any]()
	set := func(key string, val any) { async.Set(key, val) }

	// 先查询现有记录，用于计算新的封禁参数
	facade.DB.Model(this.model()).WithTrashed().Where("id", params["id"]).Scan(table)

	if this.isBlack() {
		this.applyBlackUpdate(table, params, set)
	}

	allowFields := this.allowFields()
	for key, val := range params {
		if !utils.In.Array(key, allowFields) {
			continue
		}
		// 等级相关字段已在上面处理过
		if this.isBlack() && utils.In.Array(key, blackLevelFields) {
			continue
		}
		if key == "ip" {
			val = normalizeIpValue(val)
		}
		set(key, this.processFieldValue(val))
	}

	_, err := facade.DB.Model(table).WithTrashed().Where("id", params["id"]).Update(async.Result())
	if err != nil {
		this.json(ctx, nil, err.Error(), 400)
		return
	}

	this.json(ctx, gin.H{"id": this.tableId(table)}, facade.Lang(ctx, "更新成功！"), 200)
}

// ============================== 删除 / 恢复 ==============================

func (this *IpRule) remove(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	item := facade.DB.Model(this.model())
	columnData, _ := item.WhereIn("id", ids).Column("id")
	ids = utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := item.Delete(ids)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *IpRule) delete(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	item := facade.DB.Model(this.model()).WithTrashed()
	ids = utils.Unity.Ids(item.WhereIn("id", ids).Column("id"))

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := item.Force().Delete(ids)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *IpRule) clear(ctx *gin.Context) {
	item := facade.DB.Model(this.model()).OnlyTrashed()

	columnData, _ := item.Column("id")
	ids := utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := item.Force().Delete()
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "清空失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "清空成功！"), 200)
}

func (this *IpRule) restore(ctx *gin.Context) {
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}

	item := facade.DB.Model(this.model()).OnlyTrashed().WhereIn("id", ids)
	columnData, _ := item.Column("id")
	ids = utils.Unity.Ids(columnData)

	if utils.Is.Empty(ids) {
		this.json(ctx, nil, facade.Lang(ctx, "无可操作数据！"), 204)
		return
	}

	_, err := facade.DB.Model(this.model()).OnlyTrashed().Restore(ids)
	if err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "恢复失败！"), 400)
		return
	}

	this.json(ctx, gin.H{"ids": ids}, facade.Lang(ctx, "恢复成功！"), 200)
}
