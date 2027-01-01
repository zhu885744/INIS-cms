package model

import (
	"fmt"
	"inis/app/facade"
	"strings"
	"time"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"gorm.io/plugin/soft_delete"
)

/**
 * 私聊 / 群聊消息通知（独立于站内通知 inis_notification）
 *
 * 与站内信的区别：
 *   - 站内通知（inis_notification）承载审核、点赞、评论、系统公告等站点事件；
 *   - 本表只承载「好友 / 群聊」两类社交事件，对应 Mellow 聊天联系人面板上
 *     预留的「好友通知」「群通知」两个入口，由独立控制器 chat-notification 提供接口；
 *   - 因此不能写进 inis_notification，否则聊天通知会混进消息中心、受站内信
 *     偏好与未读计数干扰，也无法在聊天侧独立已读 / 清空。
 *
 * 投递策略：只落库不依赖 WebSocket；在线实时提醒由 PushChatNotification 钩子
 * 单播「有新通知」事件，前端收到后按需刷新，离线用户下次打开聊天面板仍可拉取。
 */

const (
	ChatNotifyKindFriend = "friend" // 好友通知
	ChatNotifyKindGroup  = "group"  // 群通知
)

const (
	ChatNotifyTypeFollow       = "follow"        // 有人关注你（好友申请）
	ChatNotifyTypeMutual       = "mutual"        // 对方回关，成为互关好友
	ChatNotifyTypePrivateMsg   = "private_msg"   // 收到离线私信
	ChatNotifyTypePrivateShare = "private_share" // 收到离线分享卡片
	ChatNotifyTypePat          = "pat"           // 被拍一拍
	ChatNotifyTypeChatRevoke   = "chat_revoke"   // 对方撤回私信
	ChatNotifyTypeJoinRequest  = "join_request"  // 有人申请入群（推给群主 / 管理员）
	ChatNotifyTypeJoinApproved = "join_approved" // 入群申请已通过
	ChatNotifyTypeJoinRejected = "join_rejected" // 入群申请被拒绝
	ChatNotifyTypeRoomInvite   = "room_invite"   // 被邀请入群
	ChatNotifyTypeRoomKick     = "room_kick"     // 被移出群聊
	ChatNotifyTypeRoomRole     = "room_role"     // 群角色变更
	ChatNotifyTypeRoomDissolve = "room_dissolve" // 群聊被解散
	ChatNotifyTypeRoomMute     = "room_mute"     // 被禁言
	ChatNotifyTypeRoomMention  = "room_mention"  // 群聊里被 @
	ChatNotifyTypeRoomAnnounce = "room_announce" // 群公告发布
)

// chatNotifyAggregateWindow - 同类未读通知的合并窗口：
// 离线私信 / 群 @ 这类高频事件在窗口内合并成一条，避免刷屏；
// 关注、审批、踢人等有独立语义的事件不合并。
const chatNotifyAggregateWindow = 24 * time.Hour

type ChatNotification struct {
	Id             int                   `gorm:"type:int(32); comment:主键;" json:"id"`
	Uid            int                   `gorm:"type:int(32); index:idx_chat_notify_uid; comment:接收用户ID;" json:"uid"`
	FromUid        int                   `gorm:"type:int(32); comment:触发用户ID;" json:"from_uid"`
	Kind           string                `gorm:"type:varchar(16); comment:通知分组 friend/group;" json:"kind"`
	Type           string                `gorm:"type:varchar(32); comment:通知类型;" json:"type"`
	Title          string                `gorm:"type:varchar(128); comment:通知标题;" json:"title"`
	Content        string                `gorm:"type:varchar(1024); comment:通知内容;" json:"content"`
	BindType       string                `gorm:"type:varchar(32); comment:关联实体类型 user/room/chat;" json:"bind_type"`
	BindId         int                   `gorm:"type:int(32); comment:关联实体ID;" json:"bind_id"`
	IsRead         int                   `gorm:"type:int(2); default:0; comment:是否已读;" json:"is_read"`
	AggregateCount int                   `gorm:"type:int(12); default:1; comment:合并数量;" json:"aggregate_count"`
	Json           any                   `gorm:"type:longtext; comment:JSON数据;" json:"json"`
	CreateTime     int64                 `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
	UpdateTime     int64                 `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
	DeleteTime     soft_delete.DeletedAt `gorm:"comment:删除时间; default:0;" json:"delete_time"`
}

func InitChatNotification() {
	if err := facade.DB.Drive().AutoMigrate(&ChatNotification{}); err != nil {
		facade.Log.Error(map[string]any{"error": err}, "ChatNotification表迁移失败")
		return
	}
	EnsureIndex("inis_chat_notification", "idx_chat_notify_uid_kind_create",
		"CREATE INDEX idx_chat_notify_uid_kind_create ON inis_chat_notification(uid, kind, create_time)")
	EnsureIndex("inis_chat_notification", "idx_chat_notify_uid_kind_read",
		"CREATE INDEX idx_chat_notify_uid_kind_read ON inis_chat_notification(uid, kind, is_read)")
}

// PushChatNotification - 聊天通知实时推送钩子（与 PushNotification 相互独立）
// 由 app/transport/socket/controller/init 注入，避免 model 反向 import socket。
var PushChatNotification func(uid int, payload map[string]any)

func pushChatNotificationRealtime(item *ChatNotification) {
	if PushChatNotification == nil || item == nil || item.Id <= 0 || item.Uid <= 0 {
		return
	}
	PushChatNotification(item.Uid, map[string]any{
		"type": "chat-notification",
		"to":   fmt.Sprintf("user_%d", item.Uid),
		"data": map[string]any{
			"id":          item.Id,
			"kind":        item.Kind,
			"type":        item.Type,
			"title":       item.Title,
			"content":     item.Content,
			"bind_type":   item.BindType,
			"bind_id":     item.BindId,
			"create_time": item.CreateTime,
		},
	})
}

// ChatNotifyNickname - 用于拼通知文案的公开昵称，缺省回退「有人」
func ChatNotifyNickname(uid int) string {
	if uid <= 0 {
		return "有人"
	}
	info, _ := facade.DB.Model(&Users{}).Find(uid)
	nickname := strings.TrimSpace(cast.ToString(cast.ToStringMap(info)["nickname"]))
	if nickname == "" {
		return "有人"
	}
	return nickname
}

// ChatNotifyRoomName - 用于拼通知文案的群名称
func ChatNotifyRoomName(roomId int) string {
	if roomId <= 0 {
		return "群聊"
	}
	var room ChatRooms
	if err := facade.DB.Drive().Where("id = ?", roomId).First(&room).Error; err != nil {
		return "群聊"
	}
	if strings.TrimSpace(room.Name) == "" {
		return "群聊"
	}
	return room.Name
}

// CreateChatNotification - 落库一条好友 / 群通知并触发实时提醒
//
// typ 属于高频合并类型时，24 小时内同一 (uid, kind, type, from_uid, bind_id) 的
// 未读记录会合并计数并更新正文，避免离线期间被大量私信 / @ 刷屏。
func (this *ChatNotification) CreateChatNotification(uid, fromUid int, kind, typ, title, content, bindType string, bindId int) (*ChatNotification, error) {
	if uid <= 0 || utils.Is.Empty(kind) || utils.Is.Empty(title) {
		return nil, nil
	}

	aggregate := utils.InArray(typ, []string{ChatNotifyTypePrivateMsg, ChatNotifyTypePrivateShare, ChatNotifyTypeRoomMention})
	if aggregate {
		exist, _ := facade.DB.Model(&ChatNotification{}).Where([]any{
			[]any{"uid", "=", uid},
			[]any{"kind", "=", kind},
			[]any{"type", "=", typ},
			[]any{"from_uid", "=", fromUid},
			[]any{"bind_id", "=", bindId},
			[]any{"is_read", "=", 0},
			[]any{"create_time", ">=", time.Now().Add(-chatNotifyAggregateWindow).Unix()},
		}).Find()

		if !utils.Is.Empty(exist) {
			count := cast.ToInt(exist["aggregate_count"]) + 1
			_, err := facade.DB.Model(&ChatNotification{}).
				Where("id", cast.ToInt(exist["id"])).
				Update(map[string]any{
					"content":         content,
					"aggregate_count": count,
					"update_time":     time.Now().Unix(),
				})
			if err != nil {
				facade.Log.Warn(map[string]any{"uid": uid, "error": err.Error()}, "合并聊天通知失败")
			} else {
				merged := &ChatNotification{
					Id:             cast.ToInt(exist["id"]),
					Uid:            uid,
					FromUid:        fromUid,
					Kind:           kind,
					Type:           typ,
					Title:          title,
					Content:        fmt.Sprintf("%s（%d 条）", content, count),
					BindType:       bindType,
					BindId:         bindId,
					AggregateCount: count,
				}
				pushChatNotificationRealtime(merged)
				return merged, nil
			}
		}
	}

	item := &ChatNotification{
		Uid:            uid,
		FromUid:        fromUid,
		Kind:           kind,
		Type:           typ,
		Title:          title,
		Content:        content,
		BindType:       bindType,
		BindId:         bindId,
		IsRead:         0,
		AggregateCount: 1,
	}
	if _, err := facade.DB.Model(&ChatNotification{}).Create(item); err != nil {
		facade.Log.Error(map[string]any{"error": err, "uid": uid, "kind": kind}, "创建聊天通知失败")
		return nil, err
	}
	pushChatNotificationRealtime(item)
	return item, nil
}

// SendFriendChatNotify / SendGroupChatNotify - 业务侧投递入口
// 站内信与聊天通知互不干扰；任何异常只记日志，绝不打断主流程。
func SendFriendChatNotify(uid, fromUid int, typ, title, content, bindType string, bindId int) {
	defer func() {
		if r := recover(); r != nil {
			facade.Log.Error(map[string]any{"error": r, "uid": uid}, "发送好友通知时发生panic")
		}
	}()
	if uid <= 0 || uid == fromUid {
		return
	}
	if _, err := (&ChatNotification{}).CreateChatNotification(uid, fromUid, ChatNotifyKindFriend, typ, title, content, bindType, bindId); err != nil {
		facade.Log.Warn(map[string]any{"uid": uid, "error": err.Error()}, "好友通知发送失败")
	}
}

func SendGroupChatNotify(uid, fromUid int, typ, title, content, bindType string, bindId int) {
	defer func() {
		if r := recover(); r != nil {
			facade.Log.Error(map[string]any{"error": r, "uid": uid}, "发送群通知时发生panic")
		}
	}()
	if uid <= 0 {
		return
	}
	if _, err := (&ChatNotification{}).CreateChatNotification(uid, fromUid, ChatNotifyKindGroup, typ, title, content, bindType, bindId); err != nil {
		facade.Log.Warn(map[string]any{"uid": uid, "error": err.Error()}, "群通知发送失败")
	}
}

// SendOfflinePrivateChatNotify - 离线私信 / 分享卡片的好友通知
// 在线用户已有 WebSocket 私聊实时送达，不再重复写通知；离线用户落一条合并通知，
// 打开「好友通知」即可看到谁发来了什么，点击直达会话。
func SendOfflinePrivateChatNotify(fromUid, toUid int, msgType, content, bindType string, bindId int, offline bool) {
	if !offline || fromUid <= 0 || toUid <= 0 || fromUid == toUid {
		return
	}
	nickname := ChatNotifyNickname(fromUid)
	summary := strings.TrimSpace(content)
	runes := []rune(summary)
	if len(runes) > 60 {
		summary = string(runes[:60]) + "…"
	}
	if summary == "" {
		summary = "[消息]"
	}
	if msgType == "image" && summary == "[图片]" {
		summary = "[图片]"
	}
	typ := ChatNotifyTypePrivateMsg
	title := "收到新私信"
	if bindType == "share" {
		typ = ChatNotifyTypePrivateShare
		title = "收到分享卡片"
	}
	SendFriendChatNotify(toUid, fromUid, typ, title, nickname+"："+summary, bindType, bindId)
}

// SendGroupManagersChatNotify - 给群主 / 管理员投递群通知（入群申请等）
func SendGroupManagersChatNotify(roomId, fromUid int, typ, title, content string) {
	if roomId <= 0 || roomId == PublicRoomId {
		return
	}
	var uids []int
	facade.DB.Drive().Model(&ChatRoomMembers{}).
		Where("room_id = ? AND role IN ?", roomId, []int{ChatRoomRoleOwner, ChatRoomRoleAdmin}).
		Pluck("uid", &uids)
	for _, uid := range uids {
		SendGroupChatNotify(uid, fromUid, typ, title, content, "room", roomId)
	}
}

// ChatNotificationList - 分页查询聊天通知（带触发用户公开昵称）
func ChatNotificationList(uid int, kind string, isRead int, page, limit int, order string) ([]map[string]any, int64) {
	if uid <= 0 {
		return []map[string]any{}, 0
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	where := "WHERE n.uid = ? AND (n.delete_time IS NULL OR n.delete_time = 0)"
	args := []any{uid}
	if kind == ChatNotifyKindFriend || kind == ChatNotifyKindGroup {
		where += " AND n.kind = ?"
		args = append(args, kind)
	}
	if isRead == 0 || isRead == 1 {
		where += " AND n.is_read = ?"
		args = append(args, isRead)
	}

	order = strings.ToLower(strings.TrimSpace(order))
	if !utils.InArray(order, []string{"create_time desc", "create_time asc", "id desc", "id asc"}) {
		order = "create_time desc"
	}

	from := "FROM inis_chat_notification n " +
		"LEFT JOIN inis_users u ON u.id = n.from_uid " + where

	var count int64
	facade.DB.Drive().Raw("SELECT COUNT(*) "+from, args...).Scan(&count)

	fields := "SELECT n.id, n.uid, n.from_uid, n.kind, n.type, n.title, n.content, " +
		"n.bind_type, n.bind_id, n.is_read, n.aggregate_count, n.`json`, " +
		"u.nickname AS from_nickname, u.avatar AS from_avatar, " +
		"n.create_time, n.update_time "

	listArgs := append(args, limit, (page-1)*limit)
	var data []map[string]any
	if err := facade.DB.Drive().Raw(fields+from+fmt.Sprintf(" ORDER BY n.%s LIMIT ? OFFSET ?", order), listArgs...).Scan(&data).Error; err != nil {
		facade.Log.Error(map[string]any{"error": err.Error(), "uid": uid}, "查询聊天通知失败")
	}
	return data, count
}

// ChatNotificationUnreadCount - 未读数（kind 为空时统计好友 + 群通知总数）
func ChatNotificationUnreadCount(uid int, kind string) int64 {
	if uid <= 0 {
		return 0
	}
	query := facade.DB.Model(&ChatNotification{}).Where("uid", uid).Where("is_read", 0)
	if kind == ChatNotifyKindFriend || kind == ChatNotifyKindGroup {
		query = query.Where("kind", kind)
	}
	count, _ := query.Count()
	return count
}

// MarkChatNotificationRead - 标记单条已读（只能操作自己的）
func MarkChatNotificationRead(uid, id int) error {
	if uid <= 0 || id <= 0 {
		return fmt.Errorf("参数不完整")
	}
	_, err := facade.DB.Model(&ChatNotification{}).
		Where("id", id).Where("uid", uid).
		Update(map[string]any{"is_read": 1})
	return err
}

// MarkChatNotificationAllRead - 全部标记已读（可按好友 / 群分组）
func MarkChatNotificationAllRead(uid int, kind string) error {
	if uid <= 0 {
		return fmt.Errorf("请先登录！")
	}
	query := facade.DB.Model(&ChatNotification{}).Where("uid", uid).Where("is_read", 0)
	if kind == ChatNotifyKindFriend || kind == ChatNotifyKindGroup {
		query = query.Where("kind", kind)
	}
	_, err := query.Update(map[string]any{"is_read": 1})
	return err
}

// RemoveChatNotifications - 按 ID 软删除自己的聊天通知（可按分组限定）
func RemoveChatNotifications(uid int, ids []int, kind string) error {
	if uid <= 0 || len(ids) == 0 {
		return nil
	}
	query := facade.DB.Model(&ChatNotification{}).Where("uid", uid).WhereIn("id", ids)
	if kind == ChatNotifyKindFriend || kind == ChatNotifyKindGroup {
		query = query.Where("kind", kind)
	}
	_, err := query.Delete(ids)
	return err
}

// ClearChatNotifications - 清空自己的聊天通知（可按分组限定）
func ClearChatNotifications(uid int, kind string) error {
	if uid <= 0 {
		return fmt.Errorf("请先登录！")
	}
	query := facade.DB.Model(&ChatNotification{}).Where("uid", uid)
	if kind == ChatNotifyKindFriend || kind == ChatNotifyKindGroup {
		query = query.Where("kind", kind)
	}
	ids, _ := query.Column("id")
	idList := utils.Unity.Ids(ids)
	if len(idList) == 0 {
		return nil
	}
	_, err := query.WhereIn("id", idList).Delete(idList)
	return err
}
