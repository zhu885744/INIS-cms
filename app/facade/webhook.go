package facade

/**
 * Webhook 出站签名与投递（不依赖 model，避免循环引用）
 *
 * 签名口径：HMAC-SHA256(secret, raw body) → 小写 hex，放 X-INIS-Signature 头。
 * 订阅方验签时按收到的原始 body 重算即可；另附 X-INIS-Timestamp（ unix 秒 ）
 * 与 X-INIS-Event（事件名，从 payload 的 event 字段取），便于防重放与路由。
 */

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"
)

// webhookHTTPClient - 复用连接；超时交给 context，避免单个慢订阅卡死 worker
var webhookHTTPClient = &http.Client{}

// Sign - HMAC-SHA256 签名（hex 编码）
func Sign(payload, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify - 校验签名（hmac.Equal 防时序侧信道）
func Verify(payload, secret, sig string) bool {
	expect := Sign(payload, secret)
	return hmac.Equal([]byte(expect), []byte(sig))
}

// Post - 投递一条 Webhook，返回 (HTTP 状态码, 响应体摘要, error)
//
// timeout <= 0 时用 10 秒兜底；响应体最多读 64KB，避免异常订阅方把内存撑爆。
// X-INIS-Event 从 payload 的 event 字段取（WebhookEnqueue / test 都会带上），
// 订阅方既可以看头，也可以直接解析 body。
func Post(url string, payload []byte, secret string, timeout time.Duration) (int, string, error) {

	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "INIS-Webhook/1.0")
	req.Header.Set("X-INIS-Signature", Sign(string(payload), secret))
	req.Header.Set("X-INIS-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))

	var envelope struct {
		Event string `json:"event"`
	}
	if json.Unmarshal(payload, &envelope) == nil && envelope.Event != "" {
		req.Header.Set("X-INIS-Event", envelope.Event)
	}

	resp, err := webhookHTTPClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return resp.StatusCode, "", err
	}

	return resp.StatusCode, string(body), nil
}
