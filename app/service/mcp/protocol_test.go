package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func postMCP(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	Handler(ctx)
	return rec
}

func TestProtocolInitializeAndToolsList(t *testing.T) {
	orig := authenticate
	authenticate = func(ctx *gin.Context) (map[string]any, error) {
		return map[string]any{"id": 1}, nil
	}
	defer func() { authenticate = orig }()

	rec := postMCP(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize 状态码 = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Mcp-Session-Id") == "" {
		t.Fatal("initialize 未返回 Mcp-Session-Id")
	}
	var initResp rpcResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &initResp); err != nil {
		t.Fatal(err)
	}
	result, _ := initResp.Result.(map[string]any)
	if result["protocolVersion"] != "2025-06-18" {
		t.Fatalf("protocolVersion = %v", result["protocolVersion"])
	}

	rec = postMCP(t, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	var listResp rpcResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	list, _ := listResp.Result.(map[string]any)["tools"].([]any)
	if len(list) < 10 {
		t.Fatalf("工具数量过少：%d", len(list))
	}
}

func TestProtocolRequiresAuth(t *testing.T) {
	rec := postMCP(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未鉴权应返回 401，实际 %d", rec.Code)
	}
}

func TestProtocolGetNotAllowed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/mcp", nil)
	Handler(ctx)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp 应返回 405，实际 %d", rec.Code)
	}
}

func TestToolArgumentValidation(t *testing.T) {
	tool, ok := findTool("article_save")
	if !ok {
		t.Fatal("缺少 article_save 工具")
	}
	args := map[string]any{"title": "标题", "content": "正文", "uid": 999}
	if err := validateArguments(tool, args); err == nil {
		t.Fatal("非法参数 uid 应被拒绝")
	}
	args = map[string]any{"title": "标题", "content": "正文"}
	if err := validateArguments(tool, args); err != nil {
		t.Fatalf("合法参数被拒绝：%v", err)
	}
	filtered := filterArguments(tool, args)
	if len(filtered) != 2 {
		t.Fatalf("透传字段数不正确：%v", filtered)
	}
}

func TestListFilterArgumentsTranslateToWhereAndLike(t *testing.T) {
	tool, ok := findTool("article_list")
	if !ok {
		t.Fatal("缺少 article_list 工具")
	}
	args := map[string]any{
		"page": 1, "limit": 1, "status": 1, "audit": 1,
		"uid": 2, "category_id": 3, "keyword": "年终总结",
	}
	if err := validateArguments(tool, args); err != nil {
		t.Fatalf("合法参数被拒绝：%v", err)
	}
	filtered := filterArguments(tool, args)
	if _, exists := filtered["status"]; exists {
		t.Fatal("扁平 status 不应直接透传")
	}
	where, ok := filtered["where"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 where 条件：%v", filtered)
	}
	if where["status"] != 1 || where["audit"] != 1 || where["uid"] != 2 {
		t.Fatalf("where 条件不正确：%v", where)
	}
	group, ok := where["group"].(map[string]any)
	if !ok || group["$like"] != "%|3|%" {
		t.Fatalf("分类条件不正确：%v", where["group"])
	}
	like, ok := filtered["like"].([]string)
	if !ok || len(like) != 2 || like[0] != "title|年终总结" || like[1] != "abstract|年终总结" {
		t.Fatalf("like 条件不正确：%v", filtered["like"])
	}
	if toolAction(tool, args) != "all" {
		t.Fatal("article_list 应调用 all")
	}

	search, ok := findTool("content_search")
	if !ok {
		t.Fatal("缺少 content_search 工具")
	}
	searchArgs := map[string]any{"keyword": "INIS", "type": "article", "page": 1, "limit": 10}
	if toolAction(search, searchArgs) != "article" {
		t.Fatal("content_search 应按 type 调用 article 方法")
	}
	if _, exists := filterArguments(search, searchArgs)["type"]; exists {
		t.Fatal("type 不应透传为查询参数")
	}
}
