package search

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"inis/app/facade"
	"inis/app/model"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

// mysql_like - 内置本地检索后端
//
// 逻辑直接搬自控制器原来的 searchTable[T]：多列 LIKE OR + 可见性条件 + Count + 分页，
// 排序、字段、audit/status 等口径保持不变；默认后端就是它，因此搜索接口行为不变。
type mysqlLikeBackend struct{}

func init() {
	facade.Register(facade.SearchBackendMysqlLike, &mysqlLikeBackend{})
}

func (this *mysqlLikeBackend) Search(ctx context.Context, kind, term string, fields []string, extraWhere map[string]any, order string, page, limit int) ([]map[string]any, bool, error) {
	if term == "" || len(fields) == 0 || page < 1 || limit < 1 {
		return []map[string]any{}, false, nil
	}

	switch kind {
	case "article":
		return searchRows[model.Article](ctx, term, fields, extraWhere, order, page, limit)
	case "pages":
		return searchRows[model.Pages](ctx, term, fields, extraWhere, order, page, limit)
	case "tags":
		return searchRows[model.Tags](ctx, term, fields, extraWhere, order, page, limit)
	case "users":
		return searchRows[model.Users](ctx, term, fields, extraWhere, order, page, limit)
	case "links":
		return searchRows[model.Links](ctx, term, fields, extraWhere, order, page, limit)
	case "moments":
		return searchRows[model.Moments](ctx, term, fields, extraWhere, order, page, limit)
	}

	// 未知类型不查库，保持与原 searchTable 调用方一一对应的行为
	return []map[string]any{}, false, nil
}

// columnNameRegex - 后端侧兜底校验：字段名只允许字母数字下划线
// 控制器已经过了 searchFieldsWhitelist，这里只是防止其他调用方绕过白名单。
var columnNameRegex = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// buildExtraWhere - 把 map 形态的可见性条件拼成 `col = ?` AND 串
// map 遍历无序，先对键排序，保证生成 SQL 稳定（参数顺序与之一一对应）。
func buildExtraWhere(extraWhere map[string]any) (string, []any) {
	if len(extraWhere) == 0 {
		return "", nil
	}

	keys := make([]string, 0, len(extraWhere))
	for key := range extraWhere {
		if columnNameRegex.MatchString(key) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "", nil
	}

	conditions := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys))
	for _, key := range keys {
		conditions = append(conditions, "`"+key+"` = ?")
		args = append(args, extraWhere[key])
	}
	return strings.Join(conditions, " AND "), args
}

// searchRows - 分页查询：多取一条判断是否还有下一页，不再做全表 COUNT
//
// 以前先 Count 再 Find，两次都是前导 % 的 LIKE 全表扫描；现在只查一页（limit+1），
// 命中即返回，代价从「两遍全表」降到「一遍全表 + 取 limit+1 行」。
func searchRows[T any](ctx context.Context, term string, fields []string, extraWhere map[string]any, order string, page, limit int) ([]map[string]any, bool, error) {
	conditions := make([]string, 0, len(fields))
	args := make([]any, 0, len(fields)+len(extraWhere))
	for _, field := range fields {
		if !columnNameRegex.MatchString(field) {
			continue
		}
		conditions = append(conditions, "`"+field+"` LIKE ?")
		args = append(args, term)
	}
	if len(conditions) == 0 {
		return []map[string]any{}, false, nil
	}

	where := "(" + strings.Join(conditions, " OR ") + ")"
	if extraSQL, extraArgs := buildExtraWhere(extraWhere); extraSQL != "" {
		where += " AND " + extraSQL
		args = append(args, extraArgs...)
	}

	drive := facade.DB.Drive()
	if ctx != nil {
		drive = drive.WithContext(ctx)
	}

	var items []T
	if err := drive.Model(new(T)).Where(where, args...).
		Order(order).Limit(limit + 1).Offset((page - 1) * limit).
		Find(&items).Error; err != nil {
		return []map[string]any{}, false, err
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	// 转成统一 map 形态；gorm 的 AfterFind hook 在 Find 时已执行，与原实现一致
	decoded := utils.Json.Decode(utils.Json.Encode(items))
	rows := make([]map[string]any, 0, len(items))
	for _, val := range cast.ToSlice(decoded) {
		rows = append(rows, cast.ToStringMap(val))
	}
	return rows, hasMore, nil
}
