package model

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"inis/app/facade"

	"github.com/spf13/cast"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

/**
 * 群聊：用户自建的群聊（多房间）
 *
 * 与公共大厅（id=1）共用 chat_rooms / chat_room_messages 两张表：
 *   - 大厅是「登录即成员」，不写 chat_room_members，靠 PublicRoomId 直接放行；
 *   - 自建群靠 chat_room_members 维护成员与角色（群主 / 管理员 / 成员）；
 *   - 「需审批」的群用 chat_room_join_requests 走申请流程。
 *
 * 这里只做数据与规则，任何 socket 推送都不在此处发生：
 * model 不能反向 import socket（socket 已经 import model），
 * 推送统一由 API 控制器在落库成功后调用 socketctrl 完成。
 */

// ---------- 成员与权限 ----------

// RoomRoleName - 角色中文名（前端展示 / 后台名单用）
func RoomRoleName(role int) string {
	switch role {
	case ChatRoomRoleOwner:
		return "群主"
	case ChatRoomRoleAdmin:
		return "管理员"
	default:
		return "成员"
	}
}

// RoomIsMember - 是否群成员；公共大厅对所有登录用户开放
func RoomIsMember(roomId, uid int) bool {

	if roomId <= 0 || uid <= 0 {
		return false
	}
	if roomId == PublicRoomId {
		return true
	}

	var count int64
	facade.DB.Drive().Model(&ChatRoomMembers{}).
		Where("room_id = ? AND uid = ?", roomId, uid).Count(&count)

	return count > 0
}

// RoomRole - 我在群里的角色；非成员返回 -1，公共大厅返回成员（0）
func RoomRole(roomId, uid int) int {

	if roomId <= 0 || uid <= 0 {
		return -1
	}
	if roomId == PublicRoomId {
		return ChatRoomRoleMember
	}

	var row ChatRoomMembers
	if err := facade.DB.Drive().
		Where("room_id = ? AND uid = ?", roomId, uid).First(&row).Error; err != nil {
		return -1
	}

	return row.Role
}

// roomOwnerUid - 群主 uid（直接读 chat_rooms.owner_uid）
//
// 与主体里的 RoomRole 分开：那一个依赖成员表，这里读房间行的权威字段。
func roomOwnerUid(roomId int) int {

	if roomId <= 0 || roomId == PublicRoomId {
		return 0
	}

	var room ChatRooms
	facade.DB.Drive().Select("id", "owner_uid").Where("id = ?", roomId).First(&room)

	return room.OwnerUid
}

// RoomCanManage - 群主（或超级管理员）：改名 / 公告 / 解散 / 设管理员 / 踢人
//
// 光看成员表不够：建群时写群主成员行失败（或成员行被误删）会让真正的群主
// 突然什么都干不了，而 chat_rooms.owner_uid 明明还指着他。这里用 owner_uid 兜底。
func RoomCanManage(roomId, uid int) bool {

	if IsRootAdmin(uid) {
		return true
	}
	if RoomRole(roomId, uid) == ChatRoomRoleOwner {
		return true
	}

	return roomOwnerUid(roomId) == uid
}

// RoomCanModerate - 群主 / 群管理员（或超级管理员）：撤回 / 禁言
func RoomCanModerate(roomId, uid int) bool {

	if IsRootAdmin(uid) {
		return true
	}

	role := RoomRole(roomId, uid)
	if role == ChatRoomRoleOwner || role == ChatRoomRoleAdmin {
		return true
	}

	// 同 RoomCanManage：群主成员行缺失时仍应保留管理权
	return roomOwnerUid(roomId) == uid
}

// RoomMemberUids - 群成员 uid 列表；公共大厅返回空（调用方应改为全员广播）
func RoomMemberUids(roomId int) []int {

	if roomId <= 0 || roomId == PublicRoomId {
		return []int{}
	}

	uids := make([]int, 0, 64)
	facade.DB.Drive().Model(&ChatRoomMembers{}).
		Where("room_id = ?", roomId).Pluck("uid", &uids)

	return uids
}

// refreshMemberCount - 重算成员数（入群 / 退群 / 踢人 / 审批通过后调用）
//
// 用 COUNT 重算而不是 +1/-1：并发入群时自增会漂移，
// 而列表页展示的人数差一个人没人会在意，漂移了反而难查。
func refreshMemberCount(roomId int) {
	refreshMemberCountWith(facade.DB.Drive(), roomId)
}

// refreshMemberCountWith - 在指定连接（通常是事务）里重算成员数
//
// 事务内必须用 tx：走 facade.DB 会另开连接，看不到本事务刚插入的成员行。
func refreshMemberCountWith(db *gorm.DB, roomId int) {

	if db == nil || roomId <= 0 || roomId == PublicRoomId {
		return
	}

	var count int64
	db.Model(&ChatRoomMembers{}).
		Where("room_id = ?", roomId).Count(&count)

	db.Model(&ChatRooms{}).
		Where("id = ?", roomId).Update("member_count", count)
}

// ---------- 建群门槛 ----------

// RoomCanCreate - 是否允许建群，返回 (是否允许, 原因)
//
// 门槛是「或」关系：注册满 RoomCreateMinDays 天，或经验值达到 RoomCreateMinExp。
// 超级管理员不受限（后台排障时不该被自己的规则挡住）。
func RoomCanCreate(uid int) (bool, string) {

	if uid <= 0 {
		return false, "请先登录！"
	}
	if IsRootAdmin(uid) {
		return true, ""
	}

	var user Users
	if err := facade.DB.Drive().Where("id = ?", uid).First(&user).Error; err != nil || user.Id <= 0 {
		return false, "用户不存在！"
	}
	if user.Status != UserStatusNormal {
		return false, "账号状态异常，暂时不能创建群聊！"
	}

	var owned int64
	facade.DB.Drive().Model(&ChatRooms{}).
		Where("owner_uid = ?", uid).Count(&owned)
	if owned >= ChatRoomCreateMaxOwned {
		return false, fmt.Sprintf("每人最多创建 %d 个群聊！", ChatRoomCreateMaxOwned)
	}

	if user.Exp >= ChatRoomCreateMinExp {
		return true, ""
	}

	if user.CreateTime > 0 {
		days := (time.Now().Unix() - user.CreateTime) / 86400
		if days >= ChatRoomCreateMinDays {
			return true, ""
		}
		return false, fmt.Sprintf("注册满 %d 天或经验达到 %d 才能创建群聊！", ChatRoomCreateMinDays, ChatRoomCreateMinExp)
	}

	return false, fmt.Sprintf("经验达到 %d 才能创建群聊！", ChatRoomCreateMinExp)
}

// validateRoomJoinQuestion - 校验入群问题与答案
//
//	4（问答审核）：题目必填，答案可选（群主人工判断，答案只作对照）；
//	5（答对才进）：题目与答案都必填，否则所有人都会被挡在门外。
func validateRoomJoinQuestion(joinType int, question, answer string) error {

	if len([]rune(question)) > 100 {
		return errors.New("入群问题不能超过 100 个字！")
	}
	if len([]rune(answer)) > 100 {
		return errors.New("问题答案不能超过 100 个字！")
	}

	switch joinType {
	case ChatRoomJoinQuestionReview:
		if strings.TrimSpace(question) == "" {
			return errors.New("请设置入群问题（用户需要回答后才能申请）！")
		}
	case ChatRoomJoinQuestionMatch:
		if strings.TrimSpace(question) == "" {
			return errors.New("请设置入群问题（用户答对才能入群）！")
		}
		if strings.TrimSpace(answer) == "" {
			return errors.New("请设置问题答案（答对才能入群，答案不会公开）！")
		}
	}

	return nil
}

// ---------- 房间读写 ----------

// RoomCreate - 创建群聊，创建者自动成为群主
func RoomCreate(ownerUid int, params map[string]any) (map[string]any, error) {

	if ok, reason := RoomCanCreate(ownerUid); !ok {
		return nil, errors.New(reason)
	}

	name := strings.TrimSpace(cast.ToString(params["name"]))
	if len([]rune(name)) < 2 || len([]rune(name)) > 30 {
		return nil, errors.New("群聊名称需要 2 ~ 30 个字！")
	}

	description := strings.TrimSpace(cast.ToString(params["description"]))
	if len([]rune(description)) > 200 {
		return nil, errors.New("群聊简介不能超过 200 个字！")
	}

	avatar := strings.TrimSpace(cast.ToString(params["avatar"]))
	if avatar != "" && !isRoomMediaUrl(avatar) {
		return nil, errors.New("头像地址不合法！")
	}

	joinType := cast.ToInt(params["join_type"])
	if joinType < ChatRoomJoinFree || joinType > ChatRoomJoinQuestionMatch {
		return nil, errors.New("入群方式不正确！")
	}

	joinQuestion := strings.TrimSpace(cast.ToString(params["join_question"]))
	joinAnswer := strings.TrimSpace(cast.ToString(params["join_answer"]))
	if err := validateRoomJoinQuestion(joinType, joinQuestion, joinAnswer); err != nil {
		return nil, err
	}

	// 非问答类不保存题目与答案：前端可能把上一次选「问答」时填的内容一起提交上来，
	// 存进去之后 join_question 会跟着 chatRoomItem 露出去，看起来像这个群在问一个没人回答的问题
	if joinType != ChatRoomJoinQuestionReview && joinType != ChatRoomJoinQuestionMatch {
		joinQuestion, joinAnswer = "", ""
	}

	room := ChatRooms{
		Name:         name,
		Description:  description,
		Avatar:       avatar,
		Status:       1,
		OwnerUid:     ownerUid,
		JoinType:     joinType,
		JoinQuestion: joinQuestion,
		JoinAnswer:   joinAnswer,
		MemberCount:  1,
		// 初始上限按群主当前等级解锁的档位来（至少 200）
		MaxMembers: RoomMaxMembersForLevel(UserLevelValue(ownerUid)),
	}

	// 建群与「写群主成员行」放同一个事务。
	//
	// 之前成员行写失败只记一行日志：房间创建成功了，但群里没有群主这条成员记录，
	// RoomRole 返回 -1，群主连改名 / 解散 / 设管理员都做不了。
	err := facade.DB.Drive().Transaction(func(tx *gorm.DB) error {

		// 群号冲突就换号重试：room_no 上有唯一索引，撞号时 Create 直接报错。
		// 原来先 roomNoExists 再插入，两步之间没有锁，并发建群仍可能拿到同一个号。
		var lastErr error
		for attempt := 0; attempt < 5; attempt++ {
			room.Id = 0
			room.RoomNo = newRoomNo()
			if room.RoomNo == "" {
				return errors.New("群号分配失败，请稍后重试！")
			}

			lastErr = tx.Create(&room).Error
			if lastErr == nil {
				break
			}
			if !isDuplicateError(lastErr) {
				return lastErr
			}
		}
		if lastErr != nil {
			return errors.New("群号分配冲突，请稍后重试！")
		}

		member := ChatRoomMembers{
			RoomId:   room.Id,
			Uid:      ownerUid,
			Role:     ChatRoomRoleOwner,
			JoinTime: time.Now().Unix(),
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error; err != nil {
			return err
		}

		// 用真实 COUNT 回填：构造时写的 MemberCount=1 在成员行异常时是虚的
		refreshMemberCountWith(tx, room.Id)

		return nil
	})

	if err != nil {
		if facade.Log != nil {
			facade.Log.Error(map[string]any{"error": err.Error(), "owner_uid": ownerUid}, "创建群聊失败")
		}
		return nil, errors.New("创建失败，请稍后重试！")
	}

	// 事务里重算过人数，内存中的 room 还是旧值，重新读一次再返回
	var created ChatRooms
	if err := facade.DB.Drive().Where("id = ?", room.Id).First(&created).Error; err == nil {
		room = created
	}

	return chatRoomItem(&room), nil
}

// isDuplicateError - 是否为唯一索引冲突（群号并发分配时用）
func isDuplicateError(err error) bool {

	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())

	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "unique constraint")
}

// RoomList - 房间列表
//
// scope：
//   - mine     我加入的群（不含大厅，大厅由前端固定入口展示）
//   - discover 可发现并加入的群（不含「仅邀请」、不含我已在的）
//   - all      全部（后台管理用）
func RoomList(uid int, scope, keyword string, size int) []map[string]any {

	result := make([]map[string]any, 0)
	scope = strings.ToLower(strings.TrimSpace(scope))
	// 关键词提前归一化：discover 分支要据此决定「是否排除已加入的群」
	keyword = strings.TrimSpace(keyword)

	// 列表长度：前端「发现群聊」按 50 条拉，后台由调用方自己分页
	if size <= 0 || size > 100 {
		size = 50
	}

	db := facade.DB.Drive().Model(&ChatRooms{})

	var myRooms []ChatRoomMembers
	if uid > 0 {
		facade.DB.Drive().Model(&ChatRoomMembers{}).Where("uid = ?", uid).Find(&myRooms)
	}
	joined := make(map[int]int, len(myRooms))
	for _, item := range myRooms {
		joined[item.RoomId] = item.Role
	}

	switch scope {
	case "mine":
		if uid <= 0 {
			return result
		}
		ids := make([]int, 0, len(myRooms))
		for _, item := range myRooms {
			ids = append(ids, item.RoomId)
		}
		if len(ids) == 0 {
			return result
		}
		db = db.Where("id IN ?", ids)
	case "discover":
		// 大厅是全员隐式成员，前端固定入口展示，不在「发现」里重复出现
		db = db.Where("id <> ? AND status = 1 AND join_type <> ?", PublicRoomId, ChatRoomJoinInvite)
		// 浏览发现页时排除已加入的；用关键词（群号 / 群名）搜索时保留，
		// 结果里的 joined 标记会告诉前端「你已经在群里」，避免让人以为搜错了
		if len(joined) > 0 && keyword == "" {
			ids := make([]int, 0, len(joined))
			for id := range joined {
				ids = append(ids, id)
			}
			db = db.Where("id NOT IN ?", ids)
		}
	case "random":
		// 随机推荐：范围与「发现」完全一致（排除大厅、邀请制、已加入），
		// 区别只是排序打乱，用来给「换一批」用
		db = db.Where("id <> ? AND status = 1 AND join_type <> ?", PublicRoomId, ChatRoomJoinInvite)
		if len(joined) > 0 {
			ids := make([]int, 0, len(joined))
			for id := range joined {
				ids = append(ids, id)
			}
			db = db.Where("id NOT IN ?", ids)
		}
	}

	if keyword != "" {
		// 群号精确匹配 + 群名模糊：群号是给人抄的，多一位都不该命中
		db = db.Where("(name LIKE ? OR room_no = ?)", "%"+keyword+"%", keyword)
	}

	// 默认按活跃度；随机推荐直接交给数据库打乱。
	// RAND() 是 MySQL 方言（换库时要改成 RANDOM() 之类），群总量只有几十上百，成本可接受。
	order := "last_msg_id desc, id asc"
	if scope == "random" {
		order = "RAND()"
	}

	var rooms []ChatRooms
	if err := db.Order(order).Limit(size).Find(&rooms).Error; err != nil {
		return result
	}

	if len(rooms) == 0 {
		return result
	}

	// 最后一条消息的摘要：批量查，避免每行一次 SQL
	lastIds := make([]int, 0, len(rooms))
	for _, room := range rooms {
		if room.LastMsgId > 0 {
			lastIds = append(lastIds, room.LastMsgId)
		}
	}
	briefs := make(map[int]map[string]any, len(lastIds))
	if len(lastIds) > 0 {
		var rows []ChatRoomMessages
		facade.DB.Drive().Where("id IN ?", lastIds).Find(&rows)
		for i := range rows {
			briefs[rows[i].Id] = roomLastMessage(&rows[i])
		}
	}

	// 未读数一次算完：之前每个房间单独调 roomUnread，50 条列表就是 50 次 SQL
	unreadMap := roomUnreadBatch(uid, rooms)

	for i := range rooms {
		item := chatRoomItem(&rooms[i])
		role, ok := joined[rooms[i].Id]
		item["joined"] = ok
		item["my_role"] = -1
		if ok {
			item["my_role"] = role
		}
		item["last_message"] = briefs[rooms[i].LastMsgId]
		item["unread"] = unreadMap[rooms[i].Id]
		result = append(result, item)
	}

	return result
}

// roomLastMessage - 列表页的最后一条消息摘要
func roomLastMessage(item *ChatRoomMessages) map[string]any {

	if item == nil || item.Id <= 0 {
		return nil
	}

	return map[string]any{
		"id":          item.Id,
		"uid":         item.Uid,
		"msg_type":    item.MsgType,
		"content":     ChatPreview(item.MsgType, item.Content),
		"is_revoked":  item.IsRevoked,
		"create_time": item.CreateTime,
	}
}

// roomUnreadBatch - 批量算多个群的未读数（列表页用，一次 SQL 代替 N 次）
//
// 水位条件与 roomUnread 完全一致：
//   - last_read_id > 0  → 只算 id 大于水位的
//   - last_read_id <= 0 → 只算入群之后的（join_time 为 0 视为 0 未读）
func roomUnreadBatch(uid int, rooms []ChatRooms) map[int]int {

	result := make(map[int]int, len(rooms))
	if uid <= 0 || len(rooms) == 0 {
		return result
	}

	ids := make([]int, 0, len(rooms))
	for _, room := range rooms {
		if room.Id > 0 && room.Id != PublicRoomId {
			ids = append(ids, room.Id)
		}
	}
	if len(ids) == 0 {
		return result
	}

	// 表名走 gorm 的命名策略，避免把 inis_ 前缀硬编码在 SQL 里
	msgTable := facade.DB.Drive().NamingStrategy.TableName("ChatRoomMessages")
	memberTable := facade.DB.Drive().NamingStrategy.TableName("ChatRoomMembers")

	type unreadRow struct {
		RoomId int
		Count  int
	}

	rows := make([]unreadRow, 0, len(ids))
	facade.DB.Drive().Raw(`
		SELECT msg.room_id AS room_id, COUNT(*) AS count
		FROM `+msgTable+` msg
		JOIN `+memberTable+` m ON m.room_id = msg.room_id AND m.uid = ?
		WHERE msg.room_id IN ?
		  AND (
			(m.last_read_id > 0 AND msg.id > m.last_read_id)
			OR (m.last_read_id <= 0 AND m.join_time > 0 AND msg.create_time >= m.join_time)
		  )
		GROUP BY msg.room_id
	`, uid, ids).Scan(&rows)

	for _, row := range rows {
		result[row.RoomId] = row.Count
	}

	return result
}

// roomUnread - 我的未读数（大厅不统计；不是成员返回 0）
func roomUnread(roomId, uid int) int {

	if roomId <= 0 || roomId == PublicRoomId || uid <= 0 {
		return 0
	}

	var member ChatRoomMembers
	if err := facade.DB.Drive().
		Where("room_id = ? AND uid = ?", roomId, uid).First(&member).Error; err != nil {
		return 0
	}

	if member.LastReadId <= 0 {
		// 从没点开过：只算「我入群之后」的消息，别把入群前几百条都算成未读。
		// JoinTime 为 0（老数据 / 异常写入）时按 0 未读处理 —— 否则
		// create_time >= 0 会把整个群的历史消息全算到他头上。
		if member.JoinTime <= 0 {
			return 0
		}

		var count int64
		facade.DB.Drive().Model(&ChatRoomMessages{}).
			Where("room_id = ? AND create_time >= ?", roomId, member.JoinTime).Count(&count)
		return int(count)
	}

	var count int64
	facade.DB.Drive().Model(&ChatRoomMessages{}).
		Where("room_id = ? AND id > ?", roomId, member.LastReadId).Count(&count)

	return int(count)
}

// RoomDetail - 房间详情 + 我的状态
func RoomDetail(roomId, uid int) (map[string]any, error) {

	if roomId <= 0 {
		return nil, errors.New("群聊不存在！")
	}

	var room ChatRooms
	if err := facade.DB.Drive().Where("id = ?", roomId).First(&room).Error; err != nil || room.Id <= 0 {
		return nil, errors.New("群聊不存在或已解散！")
	}

	role := -1
	joined := roomId == PublicRoomId
	lastReadId := 0
	muteNotify := 0

	if roomId != PublicRoomId && uid > 0 {
		var member ChatRoomMembers
		if err := facade.DB.Drive().
			Where("room_id = ? AND uid = ?", roomId, uid).First(&member).Error; err == nil {
			joined = true
			role = member.Role
			lastReadId = member.LastReadId
			muteNotify = member.MuteNotify
		} else if IsRootAdmin(uid) {
			// 超级管理员进任意群都能看（后台审消息 / 排障），但不写成员行
			joined = true
			role = ChatRoomRoleMember
		}
	}

	item := chatRoomItem(&room)
	// 入群答案只给能管理该群的人：普通成员看到答案等于把门禁密码公开
	if RoomCanManage(roomId, uid) {
		item["join_answer"] = room.JoinAnswer
	}
	item["joined"] = joined
	item["my_role"] = role
	item["last_read_id"] = lastReadId
	item["mute_notify"] = muteNotify
	item["unread"] = roomUnread(roomId, uid)
	item["is_root_admin"] = IsRootAdmin(uid)

	return item, nil
}

// RoomJoin - 入群
//
//	message：申请留言 / 验证消息（join_type 1 / 3）
//	answer ：入群问题的回答（join_type 4 / 5）
//
// 返回值 joined/pending 二选一：
//   - joined  = true  → 已经是 / 刚成为成员
//   - pending = true  → 已提交申请，等群主或管理员审批
func RoomJoin(roomId, uid int, message, answer string) (map[string]any, error) {

	if roomId <= 0 || uid <= 0 {
		return nil, errors.New("参数不完整！")
	}

	var room ChatRooms
	if err := facade.DB.Drive().Where("id = ?", roomId).First(&room).Error; err != nil || room.Id <= 0 {
		return nil, errors.New("群聊不存在或已解散！")
	}
	if room.Status != 1 {
		return nil, errors.New("群聊已关闭，暂时不能加入！")
	}

	if roomId == PublicRoomId {
		return map[string]any{"joined": true, "pending": false, "room": chatRoomItem(&room)}, nil
	}

	if RoomIsMember(roomId, uid) {
		return map[string]any{"joined": true, "pending": false, "room": chatRoomItem(&room)}, nil
	}

	message = strings.TrimSpace(message)
	answer = strings.TrimSpace(answer)

	// 直接入群的方式（自由加入 / 答对问题）才需要立刻校验人数；
	// 审批类在「通过申请」时校验，否则人满了会让申请永远停在待审。
	if room.MaxMembers > 0 && room.MemberCount >= room.MaxMembers {
		switch room.JoinType {
		case ChatRoomJoinFree, ChatRoomJoinQuestionMatch:
			return nil, errors.New("群聊人数已满！")
		}
	}

	// 直接入群（自由 / 答对问题）
	joinDirect := func() (map[string]any, error) {
		var joined ChatRooms

		err := facade.DB.Drive().Transaction(func(tx *gorm.DB) error {

			// 先锁房间行再校验容量：原来是「读 MemberCount → 判断 → 插入」，
			// 并发入群时两个请求都能看到「还有空位」，一起挤进来。
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ?", roomId).First(&joined).Error; err != nil {
				return errors.New("群聊不存在或已解散！")
			}
			if joined.Status != 1 {
				return errors.New("群聊已关闭，暂时不能加入！")
			}
			if joined.MaxMembers > 0 && joined.MemberCount >= joined.MaxMembers {
				return errors.New("群聊人数已满！")
			}

			member := ChatRoomMembers{
				RoomId:   roomId,
				Uid:      uid,
				Role:     ChatRoomRoleMember,
				JoinTime: time.Now().Unix(),
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error; err != nil {
				return errors.New("入群失败，请稍后重试！")
			}

			refreshMemberCountWith(tx, roomId)

			return nil
		})
		if err != nil {
			return nil, err
		}

		// 与其他分支统一形状：都返回 chatRoomItem（之前这里用的是 Info，字段集不一致）
		joined.MemberCount++
		return map[string]any{"joined": true, "pending": false, "room": chatRoomItem(&joined)}, nil
	}

	// 提交待审申请（已有待审就不重复插入，避免群主看到一屏同一个人）
	submitRequest := func(msg, ans string) (map[string]any, error) {
		var exist ChatRoomJoinRequests
		if err := facade.DB.Drive().
			Where("room_id = ? AND uid = ? AND status = ?", roomId, uid, ChatRoomRequestPending).
			First(&exist).Error; err == nil && exist.Id > 0 {
			// 已有待审申请：用本次内容覆盖。
			// 否则答错题 / 写错留言后想改，只能等群主驳回再重新申请。
			facade.DB.Drive().Model(&ChatRoomJoinRequests{}).Where("id = ?", exist.Id).
				Updates(map[string]any{
					"message": truncateRunes(msg, 120),
					"answer":  truncateRunes(ans, 200),
				})

			return map[string]any{"joined": false, "pending": true, "room": chatRoomItem(&room)}, nil
		}

		request := ChatRoomJoinRequests{
			RoomId:  roomId,
			Uid:     uid,
			Status:  ChatRoomRequestPending,
			Message: truncateRunes(msg, 120),
			Answer:  truncateRunes(ans, 200),
		}
		if err := facade.DB.Drive().Create(&request).Error; err != nil {
			return nil, errors.New("申请提交失败，请稍后重试！")
		}
		return map[string]any{"joined": false, "pending": true, "room": chatRoomItem(&room)}, nil
	}

	switch room.JoinType {
	case ChatRoomJoinFree:
		return joinDirect()

	case ChatRoomJoinApprove:
		return submitRequest(message, "")

	case ChatRoomJoinVerifyMessage:
		if len([]rune(message)) < 2 {
			return nil, errors.New("请填写验证消息（至少 2 个字）！")
		}
		return submitRequest(message, "")

	case ChatRoomJoinQuestionReview:
		// 群主没配题目时退化为普通审批，否则这个群谁也进不来
		if strings.TrimSpace(room.JoinQuestion) == "" {
			return submitRequest(message, "")
		}
		if answer == "" {
			return nil, errors.New("请先回答问题！")
		}
		// 问题文本一起存进申请记录：群主之后改题，旧申请也还能看懂当时问的是什么
		return submitRequest(room.JoinQuestion, answer)

	case ChatRoomJoinQuestionMatch:
		// 题目 / 答案缺失时同样退化为普通审批，避免把所有人挡在门外
		if strings.TrimSpace(room.JoinQuestion) == "" || strings.TrimSpace(room.JoinAnswer) == "" {
			return submitRequest(message, "")
		}

		// 已被锁定就直接拒；只有答错才计数，答对后清零
		if err := roomJoinAnswerGuard(roomId, uid); err != nil {
			return nil, err
		}
		if !roomJoinAnswerMatch(answer, room.JoinAnswer) {
			roomJoinAnswerFail(roomId, uid)
			return nil, errors.New("回答不正确，请再试一次！")
		}
		roomJoinAnswerReset(roomId, uid)
		return joinDirect()
	}

	return nil, errors.New("该群聊仅限邀请加入！")
}

// roomJoinAnswerMatch - 入群答案比对：忽略首尾空白与英文大小写
func roomJoinAnswerMatch(input, expected string) bool {
	return strings.EqualFold(strings.TrimSpace(input), strings.TrimSpace(expected))
}

// roomJoinAnswerGuard - 是否因答错太多次被锁定（只读，不计数）
//
// 「答对才能进」的群，问题通常很短，不限次数等于把答案当密码暴力枚举。
// 语义：从第一次答错起的 10 分钟内最多错 5 次，答对后计数清零。
//
// 之前是「每次尝试都计数（连答对也算）+ 每次续期 10 分钟」：
// 第 6 次即使答对也被拒，而且窗口一直往后滑，永远等不到解锁。
func roomJoinAnswerGuard(roomId, uid int) error {

	if facade.Cache == nil {
		return nil
	}

	if cast.ToInt(facade.Cache.Get(roomJoinAnswerKey(roomId, uid))) >= 5 {
		return errors.New("回答错误次数过多，请 10 分钟后再试！")
	}

	return nil
}

// roomJoinAnswerFail - 记一次答错（窗口从第一次失败开始算，不随每次重试续期）
func roomJoinAnswerFail(roomId, uid int) {

	if facade.Cache == nil {
		return
	}

	if count, ok := facade.Cache.Incr(roomJoinAnswerKey(roomId, uid)); ok && count == 1 {
		facade.Cache.Expire(roomJoinAnswerKey(roomId, uid), 10*time.Minute)
	}
}

// roomJoinAnswerReset - 答对后清空计数，避免「错 5 次后答对」还留着快触发的锁
func roomJoinAnswerReset(roomId, uid int) {

	if facade.Cache == nil {
		return
	}

	facade.Cache.Del(roomJoinAnswerKey(roomId, uid))
}

func roomJoinAnswerKey(roomId, uid int) string {
	return fmt.Sprintf("room_join_try:%d:%d", roomId, uid)
}

// RoomLeave - 退群（群主不能直接退，需先解散）
func RoomLeave(roomId, uid int) error {

	if roomId <= 0 || uid <= 0 {
		return errors.New("参数不完整！")
	}
	if roomId == PublicRoomId {
		return errors.New("公共群聊不能退出！")
	}

	role := RoomRole(roomId, uid)
	if role < 0 {
		return errors.New("你还不是该群聊的成员！")
	}
	if role == ChatRoomRoleOwner {
		return errors.New("群主不能退出，请先解散群聊！")
	}

	if err := facade.DB.Drive().Unscoped().
		Where("room_id = ? AND uid = ?", roomId, uid).
		Delete(&ChatRoomMembers{}).Error; err != nil {
		return errors.New("退出失败，请稍后重试！")
	}

	// 成员的禁言记录一并清掉：人都不在群里了，名单里留着没有意义
	facade.DB.Drive().Unscoped().
		Where("room_id = ? AND uid = ?", roomId, uid).
		Delete(&ChatRoomMutes{})

	refreshMemberCount(roomId)

	return nil
}

// RoomDissolve - 解散群聊（群主 / 超级管理员；大厅不可解散）
//
// 房间软删除、成员与申请物理删除；消息保留（后台还能查历史），
// 但前台因为房间查不到而无法再进入。
func RoomDissolve(roomId, uid int) error {

	if roomId <= 0 {
		return errors.New("参数不完整！")
	}
	if roomId == PublicRoomId {
		return errors.New("公共群聊不能解散！")
	}

	var room ChatRooms
	if err := facade.DB.Drive().Where("id = ?", roomId).First(&room).Error; err != nil || room.Id <= 0 {
		return errors.New("群聊不存在或已解散！")
	}

	if !RoomCanManage(roomId, uid) {
		return errors.New("只有群主可以解散群聊！")
	}

	db := facade.DB.Drive()

	if err := db.Delete(&ChatRooms{}, roomId).Error; err != nil {
		return errors.New("解散失败，请稍后重试！")
	}

	db.Unscoped().Where("room_id = ?", roomId).Delete(&ChatRoomMembers{})
	db.Unscoped().Where("room_id = ?", roomId).Delete(&ChatRoomJoinRequests{})
	db.Unscoped().Where("room_id = ?", roomId).Delete(&ChatRoomMutes{})

	return nil
}

// RoomPublicMembers - 公共大厅的「成员」：全部注册用户（分页）
//
// 大厅是所有人默认加入，成员名单就是用户表本身。数据量可能很大，
// 所以必须分页；keyword 支持按昵称模糊 / 用户号精确查找（方便定位要禁言的人）。
func RoomPublicMembers(page, size int, keyword string) ([]map[string]any, int64) {

	result := make([]map[string]any, 0)
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 50
	}

	db := facade.DB.Drive().Model(&Users{})
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		db = db.Where("(nickname LIKE ? OR user_no = ?)", "%"+keyword+"%", keyword)
	}

	// Session 克隆：Count 之后复用同一个连接再 Find 会带着 SELECT COUNT 的残留
	var total int64
	db.Session(&gorm.Session{}).Count(&total)

	var users []Users
	db.Select("id", "user_no", "nickname", "avatar").
		Order("id desc").
		Offset((page - 1) * size).
		Limit(size).
		Find(&users)

	for i := range users {
		result = append(result, map[string]any{
			"uid":       users[i].Id,
			"role":      ChatRoomRoleMember,
			"role_name": RoomRoleName(ChatRoomRoleMember),
			"joined":    true,
			"user": map[string]any{
				"id":       users[i].Id,
				"user_no":  users[i].UserNo,
				"nickname": users[i].Nickname,
				"avatar":   users[i].Avatar,
			},
		})
	}

	return result, total
}

// RoomRecentSpeakers - 最近在该房间发过言的人
//
// 公共大厅没有成员表（所有登录用户隐式加入），成员面板改用「最近发言」代替：
// 管理动作本来就是针对某个具体捣乱的人，他必然发过言。
func RoomRecentSpeakers(roomId int, limit int) []map[string]any {

	result := make([]map[string]any, 0)
	if roomId <= 0 {
		return result
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}

	type speaker struct {
		Uid      int
		LastTime int64
	}

	rows := make([]speaker, 0, limit)
	facade.DB.Drive().Model(&ChatRoomMessages{}).
		Select("uid, MAX(create_time) AS last_time").
		Where("room_id = ?", roomId).
		Where("uid > 0").
		Group("uid").
		Order("last_time desc").
		Limit(limit).
		Scan(&rows)

	uids := make([]int, 0, len(rows))
	for _, item := range rows {
		uids = append(uids, item.Uid)
	}
	users := roomUserBriefs(uids)

	for _, item := range rows {
		entry := map[string]any{
			"uid":       item.Uid,
			"role":      ChatRoomRoleMember,
			"role_name": RoomRoleName(ChatRoomRoleMember),
			"joined":    true,
			"last_time": item.LastTime,
		}
		if user, ok := users[item.Uid]; ok {
			entry["user"] = user
		}

		result = append(result, entry)
	}

	return result
}

// roomUserBriefs - 批量取用户基础资料（成员 / 申请列表展示用）
//
// 只返回 uid 的话，前端要展示名单还得再查一遍用户表，很容易变成 N+1。
func roomUserBriefs(uids []int) map[int]map[string]any {

	result := make(map[int]map[string]any, len(uids))
	if len(uids) == 0 {
		return result
	}

	var users []Users
	facade.DB.Drive().Select("id", "user_no", "nickname", "avatar").
		Where("id IN ?", uids).Find(&users)

	for i := range users {
		result[users[i].Id] = map[string]any{
			"id":       users[i].Id,
			"user_no":  users[i].UserNo,
			"nickname": users[i].Nickname,
			"avatar":   users[i].Avatar,
		}
	}

	return result
}

// RoomMembers - 成员列表（群主 / 管理员排前面）
func RoomMembers(roomId int, limit int) []map[string]any {

	result := make([]map[string]any, 0)
	if roomId <= 0 || roomId == PublicRoomId {
		return result
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}

	var rows []ChatRoomMembers
	facade.DB.Drive().Model(&ChatRoomMembers{}).
		Where("room_id = ?", roomId).
		Order("role desc, id asc").Limit(limit).Find(&rows)

	uids := make([]int, 0, len(rows))
	for _, row := range rows {
		uids = append(uids, row.Uid)
	}
	users := roomUserBriefs(uids)

	for _, row := range rows {
		item := map[string]any{
			"uid":          row.Uid,
			"role":         row.Role,
			"role_name":    RoomRoleName(row.Role),
			"mute_notify":  row.MuteNotify,
			"last_read_id": row.LastReadId,
			"join_time":    row.JoinTime,
		}
		// 顺手带上昵称 / 头像 / 用户号，前端不用再按 uid 反查
		if user, ok := users[row.Uid]; ok {
			item["user"] = user
		}

		result = append(result, item)
	}

	return result
}

// RoomSetRole - 设置 / 撤销群管理员（只有群主或超级管理员能操作）
func RoomSetRole(roomId, operatorUid, targetUid, role int) error {

	if roomId <= 0 || targetUid <= 0 {
		return errors.New("参数不完整！")
	}
	if roomId == PublicRoomId {
		return errors.New("公共群聊不需要设置管理员！")
	}
	if !RoomCanManage(roomId, operatorUid) {
		return errors.New("只有群主可以设置管理员！")
	}
	if role != ChatRoomRoleMember && role != ChatRoomRoleAdmin {
		return errors.New("只能设置为成员或管理员！")
	}
	if targetUid == operatorUid {
		return errors.New("不能修改自己的角色！")
	}

	var member ChatRoomMembers
	if err := facade.DB.Drive().
		Where("room_id = ? AND uid = ?", roomId, targetUid).First(&member).Error; err != nil {
		return errors.New("该用户不在群聊里！")
	}
	if member.Role == ChatRoomRoleOwner {
		return errors.New("不能修改群主的角色！")
	}

	if err := facade.DB.Drive().Model(&ChatRoomMembers{}).
		Where("id = ?", member.Id).Update("role", role).Error; err != nil {
		return errors.New("设置失败，请稍后重试！")
	}

	return nil
}

// RoomKick - 移出成员（群主 / 管理员；管理员不能踢管理员与群主）
func RoomKick(roomId, operatorUid, targetUid int) error {

	if roomId <= 0 || targetUid <= 0 {
		return errors.New("参数不完整！")
	}
	if roomId == PublicRoomId {
		return errors.New("公共群聊不能移除成员！")
	}
	if !RoomCanModerate(roomId, operatorUid) {
		return errors.New("没有权限移除成员！")
	}
	if targetUid == operatorUid {
		return errors.New("不能移除自己！")
	}

	targetRole := RoomRole(roomId, targetUid)
	if targetRole < 0 {
		return errors.New("该用户不在群聊里！")
	}
	if targetRole == ChatRoomRoleOwner {
		return errors.New("不能移除群主！")
	}
	// 管理员只能踢普通成员：同级互踢会让群管理变成斗殴现场
	if targetRole == ChatRoomRoleAdmin && !IsRootAdmin(operatorUid) &&
		RoomRole(roomId, operatorUid) != ChatRoomRoleOwner {
		return errors.New("管理员不能移除其他管理员！")
	}

	return RoomLeave(roomId, targetUid)
}

// RoomAddMember - 群主 / 管理员直接拉人（「仅邀请」的群只能这样进人）
//
// 与 RoomJoin 的区别：这里不看 join_type，也不需要对方申请；
// 但同样受人数上限约束，且目标必须真实存在。
func RoomAddMember(roomId, operatorUid, targetUid int) error {

	if roomId <= 0 || targetUid <= 0 {
		return errors.New("参数不完整！")
	}
	if roomId == PublicRoomId {
		return errors.New("公共大厅不需要邀请！")
	}
	if !RoomCanModerate(roomId, operatorUid) {
		return errors.New("没有权限邀请成员！")
	}
	if targetUid == operatorUid {
		return errors.New("不能邀请自己！")
	}

	var user Users
	if err := facade.DB.Drive().Select("id", "status").Where("id = ?", targetUid).First(&user).Error; err != nil || user.Id <= 0 {
		return errors.New("用户不存在！")
	}
	if user.Status != UserStatusNormal {
		return errors.New("该账号状态异常，暂时不能邀请！")
	}

	if RoomIsMember(roomId, targetUid) {
		return errors.New("该用户已经在群聊里了！")
	}

	return facade.DB.Drive().Transaction(func(tx *gorm.DB) error {

		// 锁房间行后再校验容量，避免与其它入群路径并发时超员
		var room ChatRooms
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", roomId).First(&room).Error; err != nil || room.Id <= 0 {
			return errors.New("群聊不存在或已解散！")
		}
		if room.MaxMembers > 0 && room.MemberCount >= room.MaxMembers {
			return errors.New("群聊人数已满！")
		}

		member := ChatRoomMembers{
			RoomId:   roomId,
			Uid:      targetUid,
			Role:     ChatRoomRoleMember,
			JoinTime: time.Now().Unix(),
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error; err != nil {
			return errors.New("邀请失败，请稍后重试！")
		}

		refreshMemberCountWith(tx, roomId)

		return nil
	})
}

// RoomRequests - 待审的入群申请
func RoomRequests(roomId int) []map[string]any {

	result := make([]map[string]any, 0)
	if roomId <= 0 || roomId == PublicRoomId {
		return result
	}

	var rows []ChatRoomJoinRequests
	facade.DB.Drive().Model(&ChatRoomJoinRequests{}).
		Where("room_id = ? AND status = ?", roomId, ChatRoomRequestPending).
		Order("id asc").Limit(100).Find(&rows)

	uids := make([]int, 0, len(rows))
	for _, row := range rows {
		uids = append(uids, row.Uid)
	}
	users := roomUserBriefs(uids)

	for _, row := range rows {
		item := map[string]any{
			"id":  row.Id,
			"uid": row.Uid,
			// message：留言 / 验证消息；join_type=4 时这里是当时的问题快照
			"message":     row.Message,
			"answer":      row.Answer,
			"status":      row.Status,
			"create_time": row.CreateTime,
		}
		// 审批列表要显示「谁申请」，同样避免前端按 uid 反查
		if user, ok := users[row.Uid]; ok {
			item["user"] = user
		}

		result = append(result, item)
	}

	return result
}

// RoomHandleRequest - 审批入群申请
func RoomHandleRequest(roomId, operatorUid, requestId int, approve bool) error {

	if roomId <= 0 || requestId <= 0 {
		return errors.New("参数不完整！")
	}
	if !RoomCanModerate(roomId, operatorUid) {
		return errors.New("没有权限审批入群申请！")
	}

	status := ChatRoomRequestRejected
	if approve {
		status = ChatRoomRequestApproved
	}

	// 整段放事务：原来「先标 approved 再插成员」两步独立，
	// 第二步失败时申请已经是「已通过」，群主看不到待处理项、用户也没进群，只能人工改库。
	return facade.DB.Drive().Transaction(func(tx *gorm.DB) error {

		var request ChatRoomJoinRequests
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND room_id = ?", requestId, roomId).First(&request).Error; err != nil {
			return errors.New("申请不存在！")
		}
		if request.Status != ChatRoomRequestPending {
			return errors.New("该申请已处理！")
		}

		// 通过前锁房间行并校验容量，免得与其它入群路径并发时超员
		if approve {
			var room ChatRooms
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ?", roomId).First(&room).Error; err != nil || room.Id <= 0 {
				return errors.New("群聊不存在或已解散！")
			}
			if room.MaxMembers > 0 && room.MemberCount >= room.MaxMembers {
				return errors.New("群聊人数已满，无法通过申请！")
			}
		}

		// 带上 status 条件：并发审批同一申请时只有一个能把 pending 改掉
		if err := tx.Model(&ChatRoomJoinRequests{}).
			Where("id = ? AND status = ?", request.Id, ChatRoomRequestPending).
			Updates(map[string]any{
				"status":       status,
				"operator_uid": operatorUid,
				"operate_time": time.Now().Unix(),
			}).Error; err != nil {
			return errors.New("处理失败，请稍后重试！")
		}

		if !approve {
			return nil
		}

		member := ChatRoomMembers{
			RoomId:   roomId,
			Uid:      request.Uid,
			Role:     ChatRoomRoleMember,
			JoinTime: time.Now().Unix(),
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error; err != nil {
			return errors.New("成员写入失败，请稍后重试！")
		}

		refreshMemberCountWith(tx, roomId)

		return nil
	})
}

// RoomMarkRead - 记录已读水位（进群 / 拉到最新消息后调用）
func RoomMarkRead(roomId, uid, lastId int) {

	if roomId <= 0 || roomId == PublicRoomId || uid <= 0 || lastId <= 0 {
		return
	}

	facade.DB.Drive().Model(&ChatRoomMembers{}).
		Where("room_id = ? AND uid = ? AND last_read_id < ?", roomId, uid, lastId).
		Update("last_read_id", lastId)
}

// RoomCountByOwner - 某人拥有的群数（后台 / 个人中心展示用）
func RoomCountByOwner(uid int) int64 {

	var count int64
	facade.DB.Drive().Model(&ChatRooms{}).Where("owner_uid = ?", uid).Count(&count)

	return count
}

// RoomListAll - 后台：全部房间（含官方大厅）
func RoomListAll(keyword string, page, size int) ([]map[string]any, int64) {

	db := facade.DB.Drive().Model(&ChatRooms{})
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		// 后台也支持按群号精确查：用户报障时给的往往是群号，不是群名
		db = db.Where("(name LIKE ? OR room_no = ?)", "%"+keyword+"%", keyword)
	}

	// Session 克隆：Count 会往 Statement 里写 SELECT COUNT(*)，
	// 复用同一个 *gorm.DB 再 Find 容易带着残留
	var total int64
	db.Session(&gorm.Session{}).Count(&total)

	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}

	var rooms []ChatRooms
	db.Order("id asc").Offset((page - 1) * size).Limit(size).Find(&rooms)

	// 群主信息：后台列表要显示「谁建的群」，批量查一次避免 N+1
	ownerIds := make([]int, 0, len(rooms))
	for i := range rooms {
		if rooms[i].OwnerUid > 0 {
			ownerIds = append(ownerIds, rooms[i].OwnerUid)
		}
	}
	owners := make(map[int]map[string]any, len(ownerIds))
	if len(ownerIds) > 0 {
		var users []Users
		facade.DB.Drive().Select("id", "nickname", "avatar").
			Where("id IN ?", ownerIds).Find(&users)
		for i := range users {
			owners[users[i].Id] = map[string]any{
				"id":       users[i].Id,
				"nickname": users[i].Nickname,
				"avatar":   users[i].Avatar,
			}
		}
	}

	result := make([]map[string]any, 0, len(rooms))
	for i := range rooms {
		item := chatRoomItem(&rooms[i])
		item["owner"] = owners[rooms[i].OwnerUid]
		item["last_message"] = roomLastMessageById(rooms[i].LastMsgId)
		result = append(result, item)
	}

	return result, total
}

// roomLastMessageById - 按消息 id 取摘要
func roomLastMessageById(id int) map[string]any {

	if id <= 0 {
		return nil
	}

	var row ChatRoomMessages
	if err := facade.DB.Drive().Where("id = ?", id).First(&row).Error; err != nil {
		return nil
	}

	return roomLastMessage(&row)
}
