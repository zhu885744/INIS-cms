package facade

import (
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/spf13/cast"
)

// Cursor - 游标分页标记
//
// 深分页（OFFSET (page-1)*limit）在大页码下会退化成全表扫描，
// 这里用「最后一条的 id + 方向」做游标，查询条件变成 id > after_id，
// 可以稳定命中主键索引。order 只记录方向，供调用方拼接 EncodeCursor。
type Cursor struct {
	LastID int64  // 最后一条记录的 id
	Order  string // asc / desc
}

// EncodeCursor - 把 lastId|order 编码成 URL 安全的 base64 字符串
//
// lastId <= 0 时返回空串（表示没有下一页），调用方可直接放进响应里。
func EncodeCursor(lastID int64, order string) string {
	if lastID <= 0 {
		return ""
	}
	dir := strings.ToLower(strings.TrimSpace(order))
	if dir != "desc" {
		dir = "asc"
	}
	raw := strconv.FormatInt(lastID, 10) + "|" + dir
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursor - 解码游标；格式非法 / 参数为空时返回 ok=false
func DecodeCursor(raw string) (Cursor, bool) {
	if strings.TrimSpace(raw) == "" {
		return Cursor{}, false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return Cursor{}, false
	}
	parts := strings.Split(string(decoded), "|")
	if len(parts) != 2 {
		return Cursor{}, false
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		return Cursor{}, false
	}
	dir := strings.ToLower(strings.TrimSpace(parts[1]))
	if dir != "asc" && dir != "desc" {
		return Cursor{}, false
	}
	return Cursor{LastID: id, Order: dir}, true
}

// ParseAfterId - 从统一参数表里读取 after_id（游标分页的简化形态）
//
// 兼容 query string / form / JSON 三种来源经 params 中间件合并后的类型；
// 非法（非数字、0、负数）一律返回 0，调用方据此判断「未启用游标」。
func ParseAfterId(params map[string]any) int64 {
	if params == nil {
		return 0
	}
	id := cast.ToInt64(params["after_id"])
	if id <= 0 {
		return 0
	}
	return id
}

// LastItemID - 取列表数据最后一条的 id，用于生成 next_after_id
//
// 兼容 []map[string]any（ModelStruct.Select / ArrayMapWithField 的返回）
// 与 []any（部分缓存反序列化结果）。取不到时返回 0，表示没有下一页。
func LastItemID(data any) int64 {
	switch rows := data.(type) {
	case []map[string]any:
		if len(rows) > 0 {
			return cast.ToInt64(rows[len(rows)-1]["id"])
		}
	case []any:
		if len(rows) > 0 {
			if item, ok := rows[len(rows)-1].(map[string]any); ok {
				return cast.ToInt64(item["id"])
			}
			return cast.ToInt64(rows[len(rows)-1])
		}
	}
	return 0
}
