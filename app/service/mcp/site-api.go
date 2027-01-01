package mcp

import (
	"fmt"
	"inis/app/model"
	"inis/app/transport/api/controller"
	"sort"
	"strings"

	"github.com/spf13/cast"
)

/**
 * 全站控制器 MCP 接入
 *
 * 按 controller.Controllers 自动为每个控制器生成 <resource>_api 工具，
 * 再依据 model.AuthRuleCatalog() 提供 site_api_catalog 目录查询。
 * 这样新增控制器后，路由与 MCP 工具会自动保持同步，无需再手写工具清单。
 *
 * 所有调用统一走 invokeAPI（Params / Rule / Restriction / CaptchaGuard + 原控制器），
 * 权限点与业务校验与站内接口完全一致。
 */

type catalogAction struct {
	Method string `json:"method"`
	Action string `json:"action"`
	Name   string `json:"name"`
	Type   string `json:"type"`
}

var apiCatalog = buildApiCatalog()

func buildApiCatalog() map[string][]catalogAction {
	result := make(map[string][]catalogAction)
	seen := make(map[string]bool)
	for _, rule := range model.AuthRuleCatalog() {
		route := strings.TrimPrefix(rule.Route, "/api/")
		idx := strings.Index(route, "/")
		resource, action := route, ""
		if idx > 0 {
			resource, action = route[:idx], route[idx+1:]
		}
		if _, ok := controller.Controllers[resource]; !ok {
			continue
		}
		method := strings.ToUpper(strings.TrimSpace(rule.Method))
		key := resource + "|" + method + "|" + action
		if seen[key] {
			continue
		}
		seen[key] = true
		result[resource] = append(result[resource], catalogAction{
			Method: method,
			Action: action,
			Name:   rule.Name,
			Type:   rule.Type,
		})
	}
	for resource := range result {
		sort.Slice(result[resource], func(i, j int) bool {
			a, b := result[resource][i], result[resource][j]
			if a.Action != b.Action {
				return a.Action < b.Action
			}
			return a.Method < b.Method
		})
	}
	return result
}

// defaultActionMethod - 按权限规则推断该 action 默认使用的 HTTP 方法
func defaultActionMethod(resource, action string) string {
	for _, item := range apiCatalog[resource] {
		if item.Action == action {
			return item.Method
		}
	}
	return ""
}

func sortedCatalogResources() []string {
	keys := make([]string, 0, len(apiCatalog))
	for key := range apiCatalog {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func dynamicTools() []toolSpec {
	keys := make([]string, 0, len(controller.Controllers))
	for key := range controller.Controllers {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	result := make([]toolSpec, 0, len(keys)+1)
	for _, key := range keys {
		result = append(result, toolSpec{
			Name:        key + "_api",
			Description: fmt.Sprintf("调用站点 %s 控制器的任意 API 方法；action 可通过 site_api_catalog 查询，arguments 为原接口参数。", key),
			InputSchema: schema(map[string]any{
				"action":    str("接口方法名，如 all / one / save / remove；留空动作的路由可不传"),
				"method":    str("HTTP 方法：GET / POST / PUT / DELETE；省略时按权限规则自动选择"),
				"arguments": map[string]any{"type": "object", "description": "透传给站内控制器的参数对象，字段由各控制器自身白名单校验"},
			}, "action"),
			fields:   []string{"action", "method", "arguments"},
			dynamic:  true,
			resource: key,
		})
	}
	result = append(result, toolSpec{
		Name:        "site_api_catalog",
		Description: "查询全站所有控制器可用的 API 方法（resource / method / action / 中文名 / 权限类型），用于构造 <resource>_api 调用。",
		InputSchema: schema(map[string]any{
			"resource": str("可选：按控制器名筛选，如 notification / config"),
			"method":   str("可选：按 HTTP 方法筛选，如 GET / POST"),
		}),
		fields:  []string{"resource", "method"},
		catalog: true,
	})
	return result
}

func catalogResult(args map[string]any) map[string]any {
	resourceFilter := strings.TrimSpace(cast.ToString(args["resource"]))
	methodFilter := strings.ToUpper(strings.TrimSpace(cast.ToString(args["method"])))
	resources := make([]map[string]any, 0)
	total := 0
	for _, resource := range sortedCatalogResources() {
		if resourceFilter != "" && resourceFilter != resource {
			continue
		}
		items := make([]catalogAction, 0)
		for _, item := range apiCatalog[resource] {
			if methodFilter != "" && item.Method != methodFilter {
				continue
			}
			items = append(items, item)
		}
		if len(items) == 0 {
			continue
		}
		total += len(items)
		resources = append(resources, map[string]any{
			"resource": resource,
			"actions":  items,
		})
	}
	return map[string]any{
		"total_actions": total,
		"resources":     resources,
	}
}

func resolveToolCall(tool toolSpec, args map[string]any) (method, resource, action string, filtered map[string]any) {
	if !tool.dynamic {
		return tool.method, tool.resource, toolAction(tool, args), filterArguments(tool, args)
	}
	method = strings.ToUpper(strings.TrimSpace(cast.ToString(args["method"])))
	resource = tool.resource
	action = strings.TrimSpace(cast.ToString(args["action"]))
	if method == "" {
		method = defaultActionMethod(resource, action)
	}
	callArgs, _ := args["arguments"].(map[string]any)
	if callArgs == nil {
		callArgs = map[string]any{}
	}
	return method, resource, action, callArgs
}
