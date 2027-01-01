package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	global "inis/app/common/middleware"
	"inis/app/transport/api/controller"
	middle "inis/app/transport/api/middleware"
	"net/http/httptest"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

/**
 * MCP 工具 → 站内控制器复用
 *
 * 不另写一套内容读写 SQL：用 httptest 构造一个与真实 API 等价的 gin.Context，
 * 依次跑 Params() / Rule() / Restriction() / CaptchaGuard()，再调用对应控制器的
 * IGET / IPOST / IPUT / IDEL。这样鉴权、权限点、用户限制、滑块验证、字段白名单、
 * 敏感词、审核状态流转、站内信、图片机审与缓存失效全部沿用站内接口，
 * MCP 不会成为绕过业务规则的旁路。
 */

const mcpMaxResponseRunes = 96 << 10

type apiResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

func newController(resource string) controller.ApiInterface {
	return controller.Controllers[resource]
}

func invokeAPI(parent *gin.Context, user map[string]any, method, resource, action string, args map[string]any) (apiResponse, error) {
	api := newController(resource)
	if api == nil {
		return apiResponse{}, fmt.Errorf("未知工具资源：%s", resource)
	}

	body, err := json.Marshal(args)
	if err != nil {
		return apiResponse{}, fmt.Errorf("参数序列化失败：%w", err)
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	path := "/api/" + resource
	if action != "" {
		path += "/" + action
	}
	ctx.Request = httptest.NewRequest(method, path, bytes.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	if ua := parent.Request.Header.Get("User-Agent"); ua != "" {
		ctx.Request.Header.Set("User-Agent", ua)
	}
	ctx.Request.RemoteAddr = parent.Request.RemoteAddr
	ctx.Params = gin.Params{{Key: "method", Value: action}}
	ctx.Set("user", user)

	// 与真实路由完全一致的参数解析与权限点校验
	global.Params()(ctx)
	if ctx.IsAborted() {
		return decodeAPIResponse(rec.Body.Bytes())
	}
	middle.Rule()(ctx)
	if ctx.IsAborted() {
		return decodeAPIResponse(rec.Body.Bytes())
	}
	middle.Restriction()(ctx)
	if ctx.IsAborted() {
		return decodeAPIResponse(rec.Body.Bytes())
	}
	middle.CaptchaGuard()(ctx)
	if ctx.IsAborted() {
		return decodeAPIResponse(rec.Body.Bytes())
	}

	switch strings.ToUpper(method) {
	case "GET":
		api.IGET(ctx)
	case "POST":
		api.IPOST(ctx)
	case "PUT":
		api.IPUT(ctx)
	case "DELETE":
		api.IDEL(ctx)
	default:
		return apiResponse{}, fmt.Errorf("不支持的请求方式：%s", method)
	}

	return decodeAPIResponse(rec.Body.Bytes())
}

func decodeAPIResponse(raw []byte) (apiResponse, error) {
	if len(raw) == 0 {
		return apiResponse{Code: 500, Msg: "控制器未返回响应"}, nil
	}
	var result apiResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return apiResponse{}, fmt.Errorf("解析站内响应失败：%w", err)
	}
	return result, nil
}

// truncateResponseText - 防止一次工具调用把超长内容塞满模型上下文
func truncateResponseText(text string) string {
	runes := []rune(text)
	if len(runes) <= mcpMaxResponseRunes {
		return text
	}
	return string(runes[:mcpMaxResponseRunes]) + "\n...（响应过长已截断）"
}

func responseText(resp apiResponse) string {
	if resp.Code == 204 {
		return "无可操作数据"
	}
	out, err := json.Marshal(gin.H{"code": resp.Code, "msg": resp.Msg, "data": resp.Data})
	if err != nil {
		return cast.ToString(resp.Msg)
	}
	return truncateResponseText(string(out))
}
