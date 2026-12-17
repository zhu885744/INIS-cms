package facade

import (
	"regexp"
	"strings"

	"github.com/spf13/cast"
)

/**
 * 内置 WAF 规则引擎（纯函数，不依赖 gin）
 *
 * 设计边界：
 *   - 这里只做「匹配」，不做拦截、不读 body、不碰 ctx；中间件负责取哪些字段来查、命中后怎么做。
 *   - XSS 直接复用 Comm.DetectXSS（同一套高精度检测 + 实体解码防绕过），不另造规则。
 *   - SQL 注入 / 路径穿越 / 敏感路径 / 恶意 UA 用包级预编译正则，零分配、可高并发。
 *   - 观察模式下命中只记录日志，规则宁可误报也不漏报；切 block 前先看误报率。
 */

// WafModeObserve 观察模式：只记录命中，不拦截
const WafModeObserve = "observe"

// WafModeBlock 拦截模式：命中即返回业务错误码 403
const WafModeBlock = "block"

// 内置规则名（与 SYSTEM_WAF.json.rules 的键一致）
const (
	WafRuleXSS           = "xss"
	WafRuleSQLi          = "sqli"
	WafRuleTraversal     = "traversal"
	WafRuleBadUA         = "bad_ua"
	WafRuleSensitivePath = "sensitive_path"
)

var (
	// SQL 注入常见载荷：UNION SELECT / 恒真条件 / 延时函数 / 信息_schema / 堆叠查询
	wafSQLiRegex = regexp.MustCompile(`(?i)(union[\s/*]+select|\bor\b\s+\d+\s*=\s*\d+|'(\s*or\s*)?'?\d+'?\s*=\s*'?\d+|sleep\s*\(|benchmark\s*\(|waitfor\s+delay|pg_sleep\s*\(|information_schema|into\s+outfile|load_file\s*\(|xp_cmdshell|extractvalue\s*\(|updatexml\s*\()`)

	// 路径穿越：点目录、URL 编码变体、Linux / Windows 敏感文件
	wafTraversalRegex = regexp.MustCompile(`(?i)(\.\.[\\/]|\.\.%2f|\.\.%5c|%2e%2e[\\/]|/etc/passwd|/proc/self|\bwin\.ini\b|web-inf[\\/])`)

	// 敏感文件 / 后台探测路径
	wafSensitivePathRegex = regexp.MustCompile(`(?i)(/\.git(/|$)|/\.svn(/|$)|/\.env($|/)|/\.aws(/|$)|/wp-login\.php|/phpmyadmin|/actuator(/|$)|/\.htaccess$|/\.bak$|/backup(/|$))`)

	// 明确的扫描器 UA：不放行 curl / wget 这类可能是正常 API 调用的客户端
	wafBadUARegex = regexp.MustCompile(`(?i)(sqlmap|nikto|acunetix|netsparker|nessus|openvas|wpscan|dirbuster|gobuster|masscan|nmap|havij|arachni|zgrab)`)
)

// WafConfig WAF 运行配置（从 SYSTEM_WAF 解析）
type WafConfig struct {
	Enabled     bool
	Mode        string          // observe / block
	Rules       map[string]bool // 规则名 → 是否启用
	ExemptPaths []string        // 豁免路径前缀
}

// DefaultWafConfig 默认配置：开启观察模式、全部规则启用、无豁免
func DefaultWafConfig() WafConfig {
	return WafConfig{
		Enabled: true,
		Mode:    WafModeObserve,
		Rules: map[string]bool{
			WafRuleXSS:           true,
			WafRuleSQLi:          true,
			WafRuleTraversal:     true,
			WafRuleBadUA:         true,
			WafRuleSensitivePath: true,
		},
		ExemptPaths: []string{},
	}
}

// ParseWafConfig 从 config 表的 value / json 解析配置；
// 解析失败时返回默认配置（fail-open 由调用方按 Enabled 决定，这里只保证不 panic）。
func ParseWafConfig(value any, jsonRaw any) WafConfig {
	cfg := DefaultWafConfig()
	cfg.Enabled = cast.ToBool(value)

	extra := cast.ToStringMap(jsonRaw)
	if len(extra) == 0 {
		return cfg
	}

	if mode := cast.ToString(extra["mode"]); mode == WafModeBlock || mode == WafModeObserve {
		cfg.Mode = mode
	}

	if rules := cast.ToStringMap(extra["rules"]); len(rules) > 0 {
		for name := range cfg.Rules {
			if v, ok := rules[name]; ok {
				cfg.Rules[name] = cast.ToBool(v)
			}
		}
	}

	cfg.ExemptPaths = cast.ToStringSlice(extra["exempt_paths"])

	return cfg
}

// WafHit 一条命中记录
type WafHit struct {
	Rule   string // 规则名
	Field  string // 命中字段（url / query / ua / referer / host）
	Sample string // 脱敏后的载荷片段（截断 + 去控制字符）
}

// WafInspect 用指定规则检查单个字段值，返回命中列表。
// field 仅用于日志标注；value 为待检原文。
func WafInspect(cfg WafConfig, field, value string) []WafHit {
	if value == "" {
		return nil
	}

	hits := make([]WafHit, 0, 2)
	add := func(rule string) {
		hits = append(hits, WafHit{Rule: rule, Field: field, Sample: wafSample(value)})
	}

	// XSS：复用业务层同一套检测（含实体解码），避免两套规则标准漂移
	if cfg.Rules[WafRuleXSS] && Comm.DetectXSS(value) {
		add(WafRuleXSS)
	}
	if cfg.Rules[WafRuleSQLi] && wafSQLiRegex.MatchString(value) {
		add(WafRuleSQLi)
	}
	if cfg.Rules[WafRuleTraversal] && wafTraversalRegex.MatchString(value) {
		add(WafRuleTraversal)
	}
	if cfg.Rules[WafRuleSensitivePath] && wafSensitivePathRegex.MatchString(value) {
		add(WafRuleSensitivePath)
	}
	if cfg.Rules[WafRuleBadUA] && wafBadUARegex.MatchString(value) {
		add(WafRuleBadUA)
	}

	return hits
}

// WafExempt 判断路径是否属于豁免前缀（安装流程 / 后台等绝不能被 WAF 锁死）
func WafExempt(path string, exemptPaths []string) bool {
	for _, prefix := range exemptPaths {
		prefix = strings.TrimSpace(prefix)
		if prefix != "" && strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// wafSample 截断载荷用于日志：去掉控制字符，最多 160 字符，避免日志被单个超长参数撑爆
func wafSample(value string) string {
	value = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, value)
	runes := []rune(value)
	if len(runes) > 160 {
		return string(runes[:160]) + "…"
	}
	return value
}
