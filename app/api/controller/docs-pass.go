package controller

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"inis/app/facade"
	"inis/app/model"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
	"golang.org/x/crypto/bcrypt"
)

/**
 * 文档访问密码
 *
 * 两层：项目级（作用于项目下所有文档）与文档级（覆盖项目设置）。
 * 只有「公开但带密码」的内容走这里；visible 的登录 / 角色组限制仍然优先。
 *
 * cookie 设计：
 *   scope|过期时间|HMAC(scope:过期时间)，密钥是密码的 bcrypt 哈希本身。
 *   攻击者拿不到哈希就无法伪造；管理员改密码后哈希变化，旧 cookie 自动作废。
 */

const (
	docsPassCookie = "inis_docs_pass"
	docsPassTTL    = 7 * 24 * time.Hour
	// docsPassTryLimit - 同一 IP 10 分钟内可尝试次数
	docsPassTryLimit = 10
)

// docsPassScope - 一次密码校验涉及的范围
type docsPassScope struct {
	Key   string // cookie 里的作用域：version 或 version#docsId
	Hash  string // bcrypt 哈希
	Label string // 提示文案里的范围（该文档 / 该项目）
}

// docsPassOf - 判断文档是否需要密码（文档级优先，其次项目级）
//
// 返回 Key 为空表示不需要密码。
func (this *Docs) docsPassOf(item *model.Docs) docsPassScope {

	if hash := strings.TrimSpace(item.PassHash); hash != "" {
		return docsPassScope{
			Key:   fmt.Sprintf("%s#%d", item.Version, item.Id),
			Hash:  hash,
			Label: "该文档",
		}
	}

	project := model.DocsProjectBySlug(item.Version)
	if project.Id > 0 {
		if hash := strings.TrimSpace(project.PassHash); hash != "" {
			return docsPassScope{
				Key:   item.Version,
				Hash:  hash,
				Label: "该项目",
			}
		}
	}

	return docsPassScope{}
}

// docsPassCookieValue - 生成 cookie 值
func docsPassCookieValue(scope, hash string) string {

	exp := time.Now().Add(docsPassTTL).Unix()

	mac := hmac.New(sha256.New, []byte(hash))
	mac.Write([]byte(fmt.Sprintf("%s:%d", scope, exp)))

	return fmt.Sprintf("%s|%d|%s", scope, exp, hex.EncodeToString(mac.Sum(nil)))
}

// docsPassAllowed - cookie 里的签名是否有效且未过期
func docsPassAllowed(ctx *gin.Context, scope, hash string) bool {

	raw, err := ctx.Cookie(docsPassCookie)
	if err != nil || raw == "" {
		return false
	}

	parts := strings.Split(raw, "|")
	if len(parts) != 3 || parts[0] != scope {
		return false
	}

	exp := cast.ToInt64(parts[1])
	if exp <= time.Now().Unix() {
		return false
	}

	mac := hmac.New(sha256.New, []byte(hash))
	mac.Write([]byte(fmt.Sprintf("%s:%d", scope, exp)))
	expect := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expect), []byte(parts[2]))
}

// docsPassRateGuard - 解锁尝试限流（缓存不可用时放行，不要因为缓存故障把人锁在门外）
func docsPassRateGuard(ip string) bool {

	if facade.Cache == nil || ip == "" {
		return true
	}

	key := "docs_pass_try:" + ip
	count, ok := facade.Cache.Incr(key)
	if !ok {
		return true
	}
	facade.Cache.Expire(key, 10*time.Minute)

	return count <= docsPassTryLimit
}

// unlock - 提交访问密码
//
// POST docs/unlock { version, password, id? }
//   - 带 id：校验该文档的密码（文档级），同时兼容项目级；
//   - 不带 id：校验项目密码。
//
// 成功后写入 7 天有效的 HttpOnly cookie。
func (this *Docs) unlock(ctx *gin.Context) {

	params := this.params(ctx)
	version := strings.TrimSpace(cast.ToString(params["version"]))
	password := cast.ToString(params["password"])
	docsId := cast.ToInt(params["id"])

	if version == "" || strings.TrimSpace(password) == "" {
		this.json(ctx, nil, facade.Lang(ctx, "请填写访问密码！"), 400)
		return
	}

	if !docsPassRateGuard(ctx.ClientIP()) {
		this.json(ctx, nil, facade.Lang(ctx, "尝试次数过多，请稍后再试！"), 429)
		return
	}

	scope := ""
	hash := ""

	// 文档级优先
	if docsId > 0 {
		var doc model.Docs
		facade.DB.Model(&model.Docs{}).
			Where("id", docsId).
			Where("version", version).
			Scan(&doc)

		if doc.Id == 0 {
			this.json(ctx, nil, facade.Lang(ctx, "文档不存在！"), 404)
			return
		}

		scope = fmt.Sprintf("%s#%d", version, doc.Id)
		hash = strings.TrimSpace(doc.PassHash)
	}

	// 文档没设密码 → 用项目的
	if hash == "" {
		project := model.DocsProjectBySlug(version)
		scope = version
		hash = strings.TrimSpace(project.PassHash)
	}

	if hash == "" {
		this.json(ctx, nil, facade.Lang(ctx, "该文档不需要访问密码！"), 400)
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		this.json(ctx, nil, facade.Lang(ctx, "访问密码不正确！"), 403)
		return
	}

	ctx.SetCookie(docsPassCookie, docsPassCookieValue(scope, hash),
		int(docsPassTTL.Seconds()), "/", "", false, true)

	this.json(ctx, gin.H{"scope": scope}, facade.Lang(ctx, "验证通过！"), 200)
}
