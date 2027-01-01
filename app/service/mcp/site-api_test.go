package mcp

import (
	"inis/app/transport/api/controller"
	"testing"
)

func TestAllControllersHaveMcpTools(t *testing.T) {
	for key := range controller.Controllers {
		if _, ok := findTool(key + "_api"); !ok {
			t.Fatalf("控制器 %s 缺少对应的 MCP 工具 %s_api", key, key)
		}
	}
	if _, ok := findTool("site_api_catalog"); !ok {
		t.Fatal("缺少 site_api_catalog 目录工具")
	}
	if len(apiCatalog) == 0 {
		t.Fatal("API 目录为空")
	}
	actions := 0
	for _, items := range apiCatalog {
		actions += len(items)
	}
	t.Logf("控制器 %d 个，MCP 工具 %d 个，目录动作 %d 个", len(controller.Controllers), len(tools), actions)
	if len(tools) < len(controller.Controllers)+18 {
		t.Fatalf("工具数量不足：%d", len(tools))
	}
}

func TestCatalogAndDynamicToolResolution(t *testing.T) {
	catalog := catalogResult(map[string]any{"resource": "notification"})
	if len(catalog["resources"].([]map[string]any)) != 1 {
		t.Fatalf("按资源筛选结果不正确：%v", catalog)
	}
	if method := defaultActionMethod("notification", "send-system"); method != "POST" {
		t.Fatalf("notification/send-system 默认方法 = %q, want POST", method)
	}
	if method := defaultActionMethod("article", "all"); method != "GET" {
		t.Fatalf("article/all 默认方法 = %q, want GET", method)
	}

	tool, ok := findTool("notification_api")
	if !ok {
		t.Fatal("缺少 notification_api")
	}
	args := map[string]any{
		"action":    "send-system",
		"arguments": map[string]any{"title": "站点通知", "content": "内容", "target_type": "all"},
	}
	if err := validateArguments(tool, args); err != nil {
		t.Fatalf("合法动态工具参数被拒绝：%v", err)
	}
	method, resource, action, filtered := resolveToolCall(tool, args)
	if method != "POST" || resource != "notification" || action != "send-system" {
		t.Fatalf("调用解析错误：%s %s/%s", method, resource, action)
	}
	if filtered["title"] != "站点通知" || filtered["target_type"] != "all" {
		t.Fatalf("参数透传错误：%v", filtered)
	}

	if err := validateArguments(tool, map[string]any{"action": "send-system", "arguments": "bad"}); err == nil {
		t.Fatal("arguments 非对象应被拒绝")
	}
	if err := validateArguments(tool, map[string]any{"action": "send-system", "uid": 1}); err == nil {
		t.Fatal("顶层非法参数 uid 应被拒绝")
	}
}
