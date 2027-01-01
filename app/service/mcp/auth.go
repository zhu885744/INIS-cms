package mcp

import (
	"errors"
	"fmt"
	"inis/app/facade"
	"inis/app/model"
	middle "inis/app/transport/api/middleware"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

/**
 * MCP 身份鉴权
 *
 * 两种凭证，二选一，均不做匿名放行：
 *  1. Authorization: Bearer <站点登录会话> —— 以该用户自身身份与权限执行工具；
 *  2. i-api-key: <后台 API 密钥> —— 后台「API 密钥」里的启用中密钥，
 *     绑定到 SYSTEM_MCP_UID（默认 1）指定的服务账号，适合 Claude / CodeBuddy 等外部客户端。
 *
 * 开关：SYSTEM_MCP_ENABLE = 0 时整个 /mcp 端点关闭（404）。
 */

const (
	configMcpEnable = "SYSTEM_MCP_ENABLE"
	configMcpUid    = "SYSTEM_MCP_UID"
)

var (
	errMcpDisabled  = errors.New("MCP 服务未开启")
	errUnauthorized = errors.New("缺少有效的 MCP 访问凭证")
)

func mcpConfig(key string) string {
	if facade.DB == nil {
		return ""
	}
	item, _ := facade.DB.Model(&model.Config{}).Where("key", key).Find()
	return cast.ToString(item["value"])
}

func mcpEnabled() bool {
	value := mcpConfig(configMcpEnable)
	if value == "" {
		// 配置表尚未初始化时默认开启，但仍强制鉴权
		return true
	}
	return cast.ToBool(value)
}

func serviceUid() int {
	uid := cast.ToInt(mcpConfig(configMcpUid))
	if uid <= 0 {
		uid = 1
	}
	return uid
}

// resolveIdentity 解析 MCP 请求身份，返回可直接挂到 gin.Context["user"] 的用户资料
func resolveIdentity(ctx *gin.Context) (map[string]any, error) {
	if !mcpEnabled() {
		return nil, errMcpDisabled
	}

	// 1) 登录会话：Bearer <sid> 或裸 sid（与站内 Authorization 头一致）
	token := strings.TrimSpace(ctx.GetHeader("Authorization"))
	token = strings.TrimSpace(strings.TrimPrefix(token, "Bearer"))
	token = strings.TrimSpace(strings.TrimPrefix(token, "bearer"))
	if token != "" {
		user, err := middle.AuthenticateToken(token, facade.SessionScopeUser)
		if err != nil {
			return nil, errUnauthorized
		}
		return user, nil
	}

	// 2) API 密钥：复用后台「API 密钥」表，校验启用与有效期
	apiKey := strings.TrimSpace(ctx.GetHeader("i-api-key"))
	if apiKey == "" {
		return nil, errUnauthorized
	}
	if facade.DB == nil {
		return nil, errUnauthorized
	}
	item, _ := facade.DB.Model(&model.ApiKeys{}).Where("value", strings.ToUpper(apiKey)).Find()
	if len(item) == 0 {
		return nil, errUnauthorized
	}
	record := model.ApiKeys{
		Id:         cast.ToInt(item["id"]),
		Status:     cast.ToInt(item["status"]),
		ExpireTime: cast.ToInt64(item["expire_time"]),
	}
	if !record.Usable(time.Now().Unix()) {
		return nil, errUnauthorized
	}
	go model.ApiKeyTouch(record.Id)

	user, err := middle.AuthenticateUser(serviceUid(), facade.SessionExpire())
	if err != nil {
		return nil, fmt.Errorf("MCP 服务账号不可用：%w", err)
	}
	return user, nil
}
