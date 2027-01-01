package mcp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"inis/app/facade"
)

/**
 * MCP Streamable HTTP（JSON-RPC 2.0）服务端
 *
 * 端点：POST /mcp
 * 支持方法：initialize、notifications/initialized、ping、tools/list、tools/call
 * 不提供服务端主动推送的 SSE 流，GET / DELETE 返回 405（符合 Streamable HTTP 规范）。
 * 鉴权：每次请求都必须带登录会话或 i-api-key，见 auth.go。
 */

const (
	mcpProtocolVersion = "2025-06-18"
	mcpMaxBodyBytes    = 1 << 20
)

const (
	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
	rpcInternalError  = -32603
	rpcUnauthorized   = -32001
	rpcServerDisabled = -32002
)

type rpcRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      any            `json:"id,omitempty"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

var supportedVersions = map[string]bool{
	"2025-06-18": true,
	"2025-03-26": true,
	"2024-11-05": true,
}

// authenticate - 身份解析入口（单测可替换，避免依赖真实数据库与会话）
var authenticate = resolveIdentity

// Handler - /mcp 路由入口
func Handler(ctx *gin.Context) {
	if !mcpEnabled() {
		ctx.JSON(http.StatusNotFound, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: rpcServerDisabled, Message: "MCP 服务未开启"},
		})
		return
	}
	if strings.ToUpper(ctx.Request.Method) != http.MethodPost {
		ctx.Header("Allow", "POST")
		ctx.JSON(http.StatusMethodNotAllowed, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: rpcMethodNotFound, Message: "仅支持 POST /mcp"},
		})
		return
	}

	user, err := authenticate(ctx)
	if err != nil {
		code := http.StatusUnauthorized
		rpcCode := rpcUnauthorized
		if errors.Is(err, errMcpDisabled) {
			code = http.StatusNotFound
			rpcCode = rpcServerDisabled
		}
		ctx.JSON(code, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: rpcCode, Message: err.Error()},
		})
		return
	}

	body, err := io.ReadAll(io.LimitReader(ctx.Request.Body, mcpMaxBodyBytes))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: rpcParseError, Message: "读取请求体失败"},
		})
		return
	}

	// 支持 JSON-RPC 批量请求
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "[") {
		var batch []json.RawMessage
		if err := json.Unmarshal(body, &batch); err != nil {
			ctx.JSON(http.StatusBadRequest, rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: rpcParseError, Message: "JSON 解析失败"},
			})
			return
		}
		responses := make([]rpcResponse, 0, len(batch))
		for _, raw := range batch {
			if resp := handleOne(ctx, user, raw); resp != nil {
				responses = append(responses, *resp)
			}
		}
		if len(responses) == 0 {
			ctx.Status(http.StatusAccepted)
			return
		}
		ctx.JSON(http.StatusOK, responses)
		return
	}

	if resp := handleOne(ctx, user, body); resp != nil {
		ctx.JSON(http.StatusOK, *resp)
		return
	}
	ctx.Status(http.StatusAccepted)
}

func handleOne(ctx *gin.Context, user map[string]any, raw []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: rpcParseError, Message: "JSON 解析失败"},
		}
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcInvalidRequest, Message: "无效的 JSON-RPC 请求"},
		}
	}

	// 通知类请求没有 id，按规范不返回响应
	isNotification := req.ID == nil || (func() bool {
		s, ok := req.ID.(string)
		return ok && s == ""
	})()

	resp := &rpcResponse{JSONRPC: "2.0", ID: req.ID}

	switch req.Method {
	case "initialize":
		version := mcpProtocolVersion
		if requested := strings.TrimSpace(stringValue(req.Params["protocolVersion"])); supportedVersions[requested] {
			version = requested
		}
		ctx.Header("Mcp-Session-Id", uuid.NewString())
		resp.Result = map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "inis-mcp",
				"version": facade.Version,
			},
			"instructions": "INIS 全站 MCP 工具：既有精细内容工具，也有覆盖所有控制器的 <resource>_api 工具与 site_api_catalog 目录；所有调用以当前凭证对应用户的身份与权限执行。",
		}
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": tools}
	case "tools/call":
		name := strings.TrimSpace(stringValue(req.Params["name"]))
		if name == "" {
			resp.Error = &rpcError{Code: rpcInvalidParams, Message: "缺少工具名称 name"}
			break
		}
		args, _ := req.Params["arguments"].(map[string]any)
		resp.Result = callTool(ctx, user, name, args)
	default:
		resp.Error = &rpcError{Code: rpcMethodNotFound, Message: "不支持的方法：" + req.Method}
	}

	if isNotification {
		return nil
	}
	return resp
}

func stringValue(val any) string {
	switch v := val.(type) {
	case string:
		return v
	default:
		return ""
	}
}
