package model

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"inis/app/facade"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

/**
 * 群聊人数上限：按群主等级解锁
 *
 * 规则：后台维护一张「等级 → 人数」档位表（存 config 表的 json 字段），
 * 群主的当前等级决定他的群最多能扩到多少人。
 *   - 建群时按群主当时的等级取上限（不低于基础 200）；
 *   - 群主等级升上去之后，可在群设置里点「升级人数上限」自助扩容；
 *   - 超级管理员也能在后台直接改某个群的上限（不必等群主升级）。
 *
 * 为什么按群主等级而不是「群等级」：这个项目已经有完整的用户等级体系
 * （Level 表 + exp），再造一套群经验会让「谁的群能扩」变成两个口径；
 * 而且群主等级本身也代表了他对社区的投入。
 *
 * 为什么不自动升级：自动升级意味着「经验一涨上限就变」，
 * 但降级 / 刷经验时又得回调，很容易出现「上限比成员数还小」的尴尬；
 * 让群主主动点一次，语义清楚、也可审计。
 */

const (
	// RoomMaxMembersConfigKey - 档位表在 config 表的 key（值存在 json 字段）
	RoomMaxMembersConfigKey = "ROOM_MAX_MEMBERS_RULES"
	// RoomMaxMembersHardCap - 单群人数上限硬顶，防后台把上限填成天文数字
	RoomMaxMembersHardCap = 10000
)

// RoomMaxMembersDefaultRules - 默认档位：0 级 200 人，5 级 500 人，10 级 1000 人
//
// 档位刻意压在 0 / 5 / 10：站点的等级不一定开到 20 级（默认种子只到 7 级），
// 门槛设得比最高等级还高，那一档就永远解锁不了，看起来像功能坏了。
// 后台可以随时增删改，这里只是「没配置过」时的保守默认。
func RoomMaxMembersDefaultRules() []map[string]any {
	return []map[string]any{
		{"level": 0, "members": ChatRoomMaxMembers},
		{"level": 5, "members": 500},
		{"level": 10, "members": 1000},
	}
}

// RoomRateLimitOptions - 发言频率可选档位（0 = 不限）
func RoomRateLimitOptions() []int {
	return []int{0, 5, 10, 20, 50}
}

// ---------- 档位表读写 ----------

// RoomMaxMembersRules - 读取档位表（缺省 / 非法值都收敛成默认档）
func RoomMaxMembersRules() []map[string]any {

	config := roomLimitConfig()
	rules := normalizeRoomLimitRules(cast.ToSlice(config["rules"]))
	if len(rules) == 0 {
		return RoomMaxMembersDefaultRules()
	}

	return rules
}

// SaveRoomMaxMembersRules - 保存档位表，返回收敛后的结果
func SaveRoomMaxMembersRules(input []any) ([]map[string]any, error) {

	rules := normalizeRoomLimitRules(input)
	if len(rules) == 0 {
		return nil, errors.New("至少要保留一档人数上限！")
	}

	jsonValue := utils.Json.Encode(map[string]any{"rules": rules})
	now := time.Now().Unix()

	exist, _ := facade.DB.Model(&Config{}).WithTrashed().
		Where("key", RoomMaxMembersConfigKey).Exist()

	var err error
	if exist {
		_, err = facade.DB.Model(&Config{}).WithTrashed().
			Where("key", RoomMaxMembersConfigKey).
			Update(map[string]any{"json": jsonValue, "update_time": now})
	} else {
		table := Config{
			Key:        RoomMaxMembersConfigKey,
			Json:       jsonValue,
			Remark:     "群聊人数上限档位（等级 → 人数）",
			CreateTime: now,
			UpdateTime: now,
		}
		_, err = facade.DB.Model(&table).Create(&table)
	}

	if err != nil {
		facade.Log.Error(map[string]any{"error": err.Error()}, "保存群聊人数档位失败")
		return nil, errors.New("保存失败，请稍后重试！")
	}

	if facade.Cache != nil {
		facade.Cache.Del("config[" + RoomMaxMembersConfigKey + "]")
		facade.Cache.DelTags([]any{"[GET]", "config"})
	}

	return rules, nil
}

// roomLimitConfig - 读配置（带缓存，缓存键与 config 控制器一致）
func roomLimitConfig() map[string]any {

	cacheName := "config[" + RoomMaxMembersConfigKey + "]"
	cacheState := cast.ToBool(facade.CacheToml.Get("open"))

	if cacheState && facade.Cache != nil && facade.Cache.Has(cacheName) {
		return cast.ToStringMap(facade.Cache.Get(cacheName))
	}

	item, _ := facade.DB.Model(&Config{}).Where("key", RoomMaxMembersConfigKey).Find()
	config := cast.ToStringMap(cast.ToStringMap(item)["json"])

	if cacheState && facade.Cache != nil {
		go facade.Cache.Set(cacheName, config)
	}

	return config
}

// normalizeRoomLimitRules - 归一化档位：类型转换、排序、同等级去重、夹紧取值范围
//
// 第一档固定为「等级 0」，否则低等级用户的群会没有可用上限（配置被删空时尤其明显）。
func normalizeRoomLimitRules(input []any) []map[string]any {

	type tier struct {
		level   int
		members int
	}

	byLevel := make(map[int]int, len(input))
	for _, item := range input {
		row := cast.ToStringMap(item)
		level := cast.ToInt(row["level"])
		members := cast.ToInt(row["members"])

		if level < 0 {
			level = 0
		}
		if members < ChatRoomMaxMembers {
			members = ChatRoomMaxMembers
		}
		if members > RoomMaxMembersHardCap {
			members = RoomMaxMembersHardCap
		}
		// 同一等级只保留更大的上限：后台手滑填两行时，别让小的那行生效
		if exist, ok := byLevel[level]; !ok || members > exist {
			byLevel[level] = members
		}
	}

	if _, ok := byLevel[0]; !ok {
		byLevel[0] = ChatRoomMaxMembers
	}

	tiers := make([]tier, 0, len(byLevel))
	for level, members := range byLevel {
		tiers = append(tiers, tier{level: level, members: members})
	}
	sort.Slice(tiers, func(i, j int) bool { return tiers[i].level < tiers[j].level })

	result := make([]map[string]any, 0, len(tiers))
	for _, item := range tiers {
		result = append(result, map[string]any{
			"level":   item.level,
			"members": item.members,
		})
	}

	return result
}

// ---------- 等级与上限 ----------

// RoomLevelMaxValue - 站点当前最高等级值（等级表里最大的 value）
//
// 后台配门槛时用来提示「超过最高等级的档位不会生效」：
// 等级表里没有 10 级，配一档「10 级 1000 人」就等于永远解锁不了。
func RoomLevelMaxValue() int {
	var level Level
	if err := facade.DB.Drive().Order("value desc").First(&level).Error; err != nil || level.Id <= 0 {
		return 0
	}
	return level.Value
}

// UserLevelValue - 用户当前等级值（Level.value）；查不到时按 0 处理
func UserLevelValue(uid int) int {

	if uid <= 0 {
		return 0
	}

	var user Users
	if err := facade.DB.Drive().Where("id = ?", uid).First(&user).Error; err != nil || user.Id <= 0 {
		return 0
	}

	var level Level
	if err := facade.DB.Drive().Where("exp <= ?", user.Exp).
		Order("exp desc").First(&level).Error; err != nil || level.Id <= 0 {
		return 0
	}

	return level.Value
}

// RoomMaxMembersForLevel - 该等级可解锁的单群人数上限
func RoomMaxMembersForLevel(level int) int {

	result := ChatRoomMaxMembers

	for _, item := range RoomMaxMembersRules() {
		if cast.ToInt(item["level"]) > level {
			continue
		}
		if members := cast.ToInt(item["members"]); members > result {
			result = members
		}
	}

	return result
}

// roomNextLimitTier - 比当前等级更高的第一档（没有则为 nil）
func roomNextLimitTier(level int) map[string]any {
	for _, item := range RoomMaxMembersRules() {
		if cast.ToInt(item["level"]) > level {
			return item
		}
	}
	return nil
}

// RoomLimitInfo - 群的人数上限信息（前台群设置 / 后台详情共用）
func RoomLimitInfo(roomId int) map[string]any {

	room := (&ChatRooms{}).Info(roomId)
	ownerUid := cast.ToInt(room["owner_uid"])
	maxMembers := cast.ToInt(room["max_members"])

	info := map[string]any{
		"room_id":      roomId,
		"room_no":      room["room_no"],
		"member_count": cast.ToInt(room["member_count"]),
		"max_members":  maxMembers,
		"rate_limit":   cast.ToInt(room["rate_limit"]),
		"mute_all":     cast.ToInt(room["mute_all"]),
		"rules":        RoomMaxMembersRules(),
		"options":      RoomRateLimitOptions(),
	}

	// 大厅与官方群（owner_uid=0）不限人数，没有「升级」这个概念
	if ownerUid <= 0 {
		info["unlimited"] = true
		info["level"] = 0
		info["allowed"] = 0
		info["can_upgrade"] = false
		info["next"] = nil
		return info
	}

	// 自建群被超管手动设成「0 = 不限」后，等级档位不再适用：
	// 否则 allowed（如 200）> 0 会一直被算成「可升级」，前台就永远挂着升级按钮。
	if maxMembers <= 0 {
		info["unlimited"] = true
		info["owner_uid"] = ownerUid
		info["level"] = UserLevelValue(ownerUid)
		info["allowed"] = 0
		info["can_upgrade"] = false
		info["next"] = nil
		return info
	}

	level := UserLevelValue(ownerUid)
	allowed := RoomMaxMembersForLevel(level)

	info["unlimited"] = false
	info["owner_uid"] = ownerUid
	info["level"] = level
	info["allowed"] = allowed
	info["can_upgrade"] = allowed > maxMembers
	info["next"] = roomNextLimitTier(level)

	return info
}

// RoomUpgradeMembers - 群主按自己的当前等级把人数上限升到可解锁值
//
// 只能升不能降：降人数会让现有成员超出上限，后续入群直接失败，
// 需要降的话由超级管理员在后台明确操作。
func RoomUpgradeMembers(roomId, operatorUid int) (map[string]any, error) {

	if roomId <= 0 || operatorUid <= 0 {
		return nil, errors.New("参数不完整！")
	}
	if roomId == PublicRoomId {
		return nil, errors.New("公共大厅不限制人数，无需升级！")
	}

	var room ChatRooms
	if err := facade.DB.Drive().Where("id = ?", roomId).First(&room).Error; err != nil || room.Id <= 0 {
		return nil, errors.New("群聊不存在或已解散！")
	}

	if !RoomCanManage(roomId, operatorUid) {
		return nil, errors.New("只有群主可以升级人数上限！")
	}

	// 超管已经把上限设成「不限」：再升级反而会把上限降回档位值
	if room.MaxMembers <= 0 {
		return nil, errors.New("该群当前不限人数，无需升级！")
	}

	level := UserLevelValue(room.OwnerUid)
	allowed := RoomMaxMembersForLevel(level)

	if allowed <= room.MaxMembers {
		return nil, fmt.Errorf("群主当前 %d 级，可解锁的上限已经是 %d 人，再升一级才能继续扩容！", level, allowed)
	}

	if err := facade.DB.Drive().Model(&ChatRooms{}).Where("id = ?", roomId).
		Updates(map[string]any{"max_members": allowed, "update_time": time.Now().Unix()}).Error; err != nil {
		return nil, errors.New("升级失败，请稍后重试！")
	}

	return RoomLimitInfo(roomId), nil
}

// RoomSetMaxMembers - 超级管理员手动设置单群人数上限（可越过等级档位）
//
// members 传 0 表示「不限人数」；其它值至少 10 人，避免出现「上限 1 人」这种废群。
func RoomSetMaxMembers(roomId, members int) (map[string]any, error) {

	if roomId <= 0 {
		return nil, errors.New("群聊不存在！")
	}
	if roomId == PublicRoomId {
		return nil, errors.New("公共大厅固定不限人数，无需设置！")
	}
	if members < 0 || members > RoomMaxMembersHardCap {
		return nil, fmt.Errorf("人数上限需要在 0 ~ %d 之间（0 = 不限）！", RoomMaxMembersHardCap)
	}
	if members > 0 && members < 10 {
		return nil, errors.New("人数上限至少 10 人（0 表示不限）！")
	}

	if err := facade.DB.Drive().Model(&ChatRooms{}).Where("id = ?", roomId).
		Updates(map[string]any{"max_members": members, "update_time": time.Now().Unix()}).Error; err != nil {
		return nil, errors.New("设置失败，请稍后重试！")
	}

	return RoomLimitInfo(roomId), nil
}
