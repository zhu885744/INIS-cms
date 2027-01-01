package controller

/**
 * 私聊 / 群聊消息通知（/api/chat-notification）
 *
 * 独立控制器，不走 notification.go：
 *   - 数据落在独立的 inis_chat_notification 表，按 kind=friend / group 分组；
 *   - 对应 Mellow 聊天联系人面板预留的「好友通知」「群通知」两个入口；
 *   - 与站内通知（消息中心）的未读数、已读状态、偏好设置完全隔离。
 *
 * 权限：所有接口均需登录，且只能读写自己的通知；kind 只接受 friend / group。
 * 缓存：GET 查询按「方法 + 路径 + 参数 + uid」缓存，写操作同步清 chat-notification 标签。
 */

import (
	"fmt"
	"inis/app/facade"
	"inis/app/model"
	"math"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

type ChatNotification struct {
	base
}

const chatNotificationBatchLimit = 200

func (this *ChatNotification) IGET(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))
	allow := map[string]any{
		"list":         this.list,
		"all":          this.list,
		"count":        this.count,
		"unread-count": this.unreadCount,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
	}
}

func (this *ChatNotification) IPOST(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：不支持的请求方式！"), 405)
}

func (this *ChatNotification) IPUT(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))
	allow := map[string]any{
		"read":     this.read,
		"read-all": this.readAll,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
	this.delCache()
}

func (this *ChatNotification) IDEL(ctx *gin.Context) {
	method := strings.ToLower(ctx.Param("method"))
	allow := map[string]any{
		"remove": this.remove,
		"clear":  this.clear,
	}
	if err := this.call(allow, method, ctx); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "方法调用错误：%v", err.Error()), 405)
		return
	}
	this.delCache()
}

func (this *ChatNotification) INDEX(ctx *gin.Context) {
	this.json(ctx, nil, facade.Lang(ctx, "没什么用！"), 202)
}

func (this *ChatNotification) delCache() {
	if !cast.ToBool(facade.CacheToml.Get("open")) || facade.Cache == nil {
		return
	}
	if !facade.Cache.DelTags([]any{"[GET]", "chat-notification"}) {
		facade.Log.Warn(map[string]any{"tag": "[GET]chat-notification"}, "清理聊天通知缓存未命中或失败")
	}
}

func (this *ChatNotification) cacheKey(ctx *gin.Context) string {
	return fmt.Sprintf("%v&uid=%v", this.cache.name(ctx), this.meta.user(ctx).Id)
}

func (this *ChatNotification) getFromCache(ctx *gin.Context, key string) (any, bool) {
	if !this.cache.enable(ctx) || facade.Cache == nil || !facade.Cache.Has(key) {
		return nil, false
	}
	return facade.Cache.Get(key), true
}

func (this *ChatNotification) setCache(ctx *gin.Context, key string, data any) {
	if this.cache.enable(ctx) && facade.Cache != nil {
		facade.Cache.Set(key, data)
	}
}

func (this *ChatNotification) loginUid(ctx *gin.Context) (int, bool) {
	uid := this.meta.user(ctx).Id
	if uid <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "请先登录！"), 401)
		return 0, false
	}
	return uid, true
}

func (this *ChatNotification) validKind(ctx *gin.Context, kind string) bool {
	if kind == "" || kind == model.ChatNotifyKindFriend || kind == model.ChatNotifyKindGroup {
		return true
	}
	this.json(ctx, nil, facade.Lang(ctx, "通知分组不合法！"), 400)
	return false
}

func (this *ChatNotification) list(ctx *gin.Context) {
	uid, ok := this.loginUid(ctx)
	if !ok {
		return
	}
	params := this.params(ctx, map[string]any{"page": 1, "order": "create_time desc"})
	kind := strings.TrimSpace(cast.ToString(params["kind"]))
	if !this.validKind(ctx, kind) {
		return
	}
	isRead := -1
	if raw, exists := params["is_read"]; exists && !utils.Is.Empty(raw) {
		isRead = cast.ToInt(raw)
	}
	page := cast.ToInt(params["page"])
	if page < 1 {
		page = 1
	}
	limit := this.meta.limit(ctx)

	cacheName := this.cacheKey(ctx)
	if cached, hit := this.getFromCache(ctx, cacheName); hit {
		data := cast.ToStringMap(cached)
		this.json(ctx, gin.H{
			"data":  data["data"],
			"count": data["count"],
			"page":  data["page"],
		}, facade.Lang(ctx, "查询成功！（来自缓存）"), 200)
		return
	}

	data, count := model.ChatNotificationList(uid, kind, isRead, page, limit, cast.ToString(params["order"]))
	result := gin.H{
		"data":  data,
		"count": count,
		"page":  math.Ceil(float64(count) / float64(limit)),
	}
	this.setCache(ctx, cacheName, result)
	this.json(ctx, result, facade.Lang(ctx, "查询成功！"), 200)
}

func (this *ChatNotification) count(ctx *gin.Context) {
	uid, ok := this.loginUid(ctx)
	if !ok {
		return
	}
	kind := strings.TrimSpace(cast.ToString(this.params(ctx)["kind"]))
	if !this.validKind(ctx, kind) {
		return
	}
	this.json(ctx, model.ChatNotificationUnreadCount(uid, kind), facade.Lang(ctx, "查询成功！"), 200)
}

func (this *ChatNotification) unreadCount(ctx *gin.Context) {
	uid, ok := this.loginUid(ctx)
	if !ok {
		return
	}
	params := this.params(ctx)
	friend := model.ChatNotificationUnreadCount(uid, model.ChatNotifyKindFriend)
	group := model.ChatNotificationUnreadCount(uid, model.ChatNotifyKindGroup)
	kind := strings.TrimSpace(cast.ToString(params["kind"]))
	if kind != "" && !this.validKind(ctx, kind) {
		return
	}
	total := friend + group
	if kind == model.ChatNotifyKindFriend {
		total = friend
	} else if kind == model.ChatNotifyKindGroup {
		total = group
	}
	this.json(ctx, gin.H{
		"count":  total,
		"friend": friend,
		"group":  group,
	}, facade.Lang(ctx, "查询成功！"), 200)
}

func (this *ChatNotification) read(ctx *gin.Context) {
	uid, ok := this.loginUid(ctx)
	if !ok {
		return
	}
	id := cast.ToInt(this.params(ctx)["id"])
	if id <= 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "id"), 400)
		return
	}
	if err := model.MarkChatNotificationRead(uid, id); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "通知不存在或无权操作！"), 400)
		return
	}
	this.json(ctx, gin.H{"id": id}, facade.Lang(ctx, "标记已读成功！"), 200)
}

func (this *ChatNotification) readAll(ctx *gin.Context) {
	uid, ok := this.loginUid(ctx)
	if !ok {
		return
	}
	kind := strings.TrimSpace(cast.ToString(this.params(ctx)["kind"]))
	if !this.validKind(ctx, kind) {
		return
	}
	if err := model.MarkChatNotificationAllRead(uid, kind); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "全部标记已读失败！"), 400)
		return
	}
	this.json(ctx, gin.H{"kind": kind}, facade.Lang(ctx, "全部标记已读成功！"), 200)
}

func (this *ChatNotification) remove(ctx *gin.Context) {
	uid, ok := this.loginUid(ctx)
	if !ok {
		return
	}
	params := this.params(ctx)
	ids := utils.Unity.Ids(params["ids"])
	if len(ids) == 0 {
		this.json(ctx, nil, facade.Lang(ctx, "%s 不能为空！", "ids"), 400)
		return
	}
	if len(ids) > chatNotificationBatchLimit {
		this.json(ctx, nil, facade.Lang(ctx, "一次最多处理 %v 条，请分批操作！", chatNotificationBatchLimit), 400)
		return
	}
	kind := strings.TrimSpace(cast.ToString(params["kind"]))
	if !this.validKind(ctx, kind) {
		return
	}
	intIds := make([]int, 0, len(ids))
	for _, raw := range ids {
		if id := cast.ToInt(raw); id > 0 {
			intIds = append(intIds, id)
		}
	}
	if err := model.RemoveChatNotifications(uid, intIds, kind); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "删除失败！"), 400)
		return
	}
	this.json(ctx, gin.H{"ids": intIds}, facade.Lang(ctx, "删除成功！"), 200)
}

func (this *ChatNotification) clear(ctx *gin.Context) {
	uid, ok := this.loginUid(ctx)
	if !ok {
		return
	}
	kind := strings.TrimSpace(cast.ToString(this.params(ctx)["kind"]))
	if !this.validKind(ctx, kind) {
		return
	}
	if err := model.ClearChatNotifications(uid, kind); err != nil {
		this.json(ctx, nil, facade.Lang(ctx, "清空失败！"), 400)
		return
	}
	this.json(ctx, gin.H{"kind": kind}, facade.Lang(ctx, "清空成功！"), 200)
}
