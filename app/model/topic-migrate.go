package model

import (
	"fmt"
	"strings"

	"inis/app/facade"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

// RenameTagsToTopicRules - 标签管理接口更名为话题（/api/tags/* → /api/topic/*）后，
// 把已落库的权限组 rules 里的旧 hash 换成新 hash（幂等）。
//
// 为什么必须迁移：权限 hash = Sum32("[METHOD]route")，只由方法与路由决定。
// 路由改了但权限组里存的还是旧 hash，反查出来是 /api/tags/*，匹配不上新请求路径，
// 非 all 权限组的管理员会全部 403。
//
// 只改 auth_group.rules；auth_rules 旧行由 PruneAuthRules 按 deprecatedAuthRules 软删。
// 调用点：EnsureAuthRules（安装迁移 + 每次启动的维护任务，已有 panic 保护）。
func RenameTagsToTopicRules() {
	if facade.DB == nil || !facade.Installed() {
		return
	}

	// 标准模块的 16 条规则：GET one/all/sum/min/max/rand/count/column，
	// POST save/create，PUT update/restore，DELETE remove/delete/clear
	type methodPath struct{ method, path string }
	actions := []methodPath{}
	for _, p := range []string{"one", "all", "sum", "min", "max", "rand", "count", "column"} {
		actions = append(actions, methodPath{"GET", p})
	}
	for _, p := range []string{"save", "create"} {
		actions = append(actions, methodPath{"POST", p})
	}
	for _, p := range []string{"update", "restore"} {
		actions = append(actions, methodPath{"PUT", p})
	}
	for _, p := range []string{"remove", "delete", "clear"} {
		actions = append(actions, methodPath{"DELETE", p})
	}

	remap := make(map[string]string, len(actions)+1)
	for _, a := range actions {
		old := utils.Hash.Sum32(fmt.Sprintf("[%s]/api/tags/%s", a.method, a.path))
		newHash := utils.Hash.Sum32(fmt.Sprintf("[%s]/api/topic/%s", a.method, a.path))
		remap[old] = newHash
	}
	// INDEX：/api/tags → /api/topic
	remap[utils.Hash.Sum32("[GET]/api/tags")] = utils.Hash.Sum32("[GET]/api/topic")

	rows, err := facade.DB.Model(&AuthGroup{}).WithTrashed().Column("id", "rules")
	if err != nil {
		return
	}

	updated := 0
	for _, row := range cast.ToSlice(rows) {
		item := cast.ToStringMap(row)
		id := cast.ToInt(item["id"])
		rules := cast.ToString(item["rules"])
		if id <= 0 || rules == "" || rules == "all" {
			continue
		}

		parts := strings.Split(rules, ",")
		changed := false
		seen := make(map[string]bool, len(parts))
		for i, part := range parts {
			part = strings.TrimSpace(part)
			if next, ok := remap[part]; ok {
				part = next
				changed = true
			}
			if part == "" || seen[part] {
				continue
			}
			seen[part] = true
			parts[i] = part
		}
		if !changed {
			continue
		}

		clean := make([]string, 0, len(seen))
		for part := range seen {
			clean = append(clean, part)
		}
		if _, err := facade.DB.Model(&AuthGroup{}).Where("id", id).Update(map[string]any{
			"rules": strings.Join(clean, ","),
		}); err == nil {
			updated++
		}
	}

	if updated > 0 {
		// 规则缓存与用户权限列表缓存都要清，否则老管理员继续拿旧结论
		facade.Cache.DelTags([]any{"rule"})
		facade.Cache.DelTags([]any{"user["})
		if facade.Log != nil {
			facade.Log.Info(map[string]any{"groups": updated}, "已迁移权限组的标签→话题接口权限")
		}
	}
}
