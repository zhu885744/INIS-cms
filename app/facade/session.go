package facade

/**
 * 登录会话（Session）—— 服务端会话，令牌本体不携带任何声明
 *
 * 项目已彻底移除 JWT，登录态完全由这里的服务端会话承担：
 *   - 令牌 = 32 字节随机数的 base64url（sid），不含 uid / 密码哈希，泄露也解析不出任何信息；
 *   - 会话数据存缓存（生产必须是 Redis）：session:{sid} → {uid, scope, hash, ver, ip, agent, created_at, last_seen, expire_at}；
 *   - 会话分作用域（scope）：user = 前台登录态，admin = 后台管理会话。
 *     两者 cookie 不同、有效期不同、互不通用，后台会话必须重新输密码才能签发；
 *   - 退出登录 / 改密 / 封禁 / 管理员强制下线 = 删除 session 或把用户会话版本号 +1，立即生效；
 *   - 滑动续期：请求间隔超过 1 小时才回写一次，避免每个请求都写 Redis。
 *
 * 为什么用「版本号」而不是列举会话：
 *   CacheInterface 没有 Set 结构（SADD），列举某个用户的全部 sid 需要额外的集合；
 *   版本号方案下「踢掉某用户全部会话」只是一次 INCR 语义（这里用读改写实现），
 *   会话在下次校验时版本不匹配即失效并惰性删除，不需要遍历。
 *
 * 部署要求：多实例必须使用 Redis 缓存（cache.toml 的 default = "redis"），
 *   文件 / 内存缓存无法跨实例共享会话；检测到非 Redis 时首次登录会打 warn 日志。
 */

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

const (
	// SessionKeyPrefix 会话键前缀（redis 里实际还会再叠加 cache.prefix）
	SessionKeyPrefix = "session:"
	// SessionVerPrefix 用户会话版本号键前缀
	SessionVerPrefix = "session:ver:"
	// SessionUserIndexPrefix 用户会话索引键前缀（存该用户所有前台会话的 sid 列表）
	SessionUserIndexPrefix = "session:uid:"
	// sessionUserLockPrefix 用户会话索引的互斥锁键前缀（同账号并发登录 / 踢人时串行化索引更新）
	sessionUserLockPrefix = "session:uid:lock:"
	// sessionUserLockTTL 会话索引锁的过期时间（防止进程异常后锁不释放）
	sessionUserLockTTL = 5 * time.Second
	// sessionUserLockWait 拿不到锁时最多等待多久
	sessionUserLockWait = 3 * time.Second
	// DefaultSessionExpire 默认会话有效期：15 天（与旧 JWT 保持一致）
	DefaultSessionExpire = "15 * 24 * 60 * 60"
	// DefaultAdminSessionExpire 默认后台管理会话有效期：2 小时
	// （后台会话可动配置与用户数据，有效期刻意远短于前台，过期需重新输密码）
	DefaultAdminSessionExpire = "2 * 60 * 60"
	// DefaultAdminTokenName 后台管理会话的默认 cookie 名（与前台 token 分开）
	DefaultAdminTokenName = "INIS_ADMIN_TOKEN"
	// DefaultSessionMaxDevices 默认同一账号最多同时在线的设备数（0 表示不限制）
	DefaultSessionMaxDevices = 5
	// sessionTouchInterval 滑动续期的最小间隔（秒）
	sessionTouchInterval = int64(3600)
	// sessionVerTTL 版本号保留时长：足够长，避免版本号过期后「旧会话复活」
	sessionVerTTL = 10 * 365 * 24 * time.Hour
	// sessionIndexTTL 会话索引保留时长：与版本号同样取超长，
	// 避免「一直滑动续期、却很久没重新登录」的会话索引提前过期后漏出现在会话列表 / 漏限流
	sessionIndexTTL = 10 * 365 * 24 * time.Hour
)

// 会话作用域：前台会话与后台管理会话完全独立
//
// 为什么要分：前台登录态（INIS_LOGIN_TOKEN）是长期挂在浏览器上的，
// 一旦被 XSS / 共享电脑 / 代理日志拿到，就等于拿到了后台入口。
// 后台另建一条会话（独立 cookie + scope=admin），
// 只有「有后台页面权限」的账号重新输入密码才能签发，并且可以单独撤销 / 单独过期。
const (
	// SessionScopeUser 前台会话
	SessionScopeUser = "user"
	// SessionScopeAdmin 后台管理会话
	SessionScopeAdmin = "admin"
)

// ErrSessionInvalid 会话不存在 / 已过期 / 已被踢下线
var ErrSessionInvalid = errors.New("会话已失效，请重新登录")

// ErrSessionStore 会话存储不可用（缓存写入失败）
var ErrSessionStore = errors.New("会话存储不可用")

// ErrAdminSessionRequired 后台管理会话缺失 / 已失效，需要重新验证密码
//
// 与 ErrSessionInvalid 分开：前台会话过期只需重新登录，
// 后台会话过期要再输一次密码（见 controller/comm.go 的 adminLogin）。
var ErrAdminSessionRequired = errors.New("进入后台需要重新验证密码")

// ErrSessionTargetNotFound 要踢出的登录会话不存在 / 已失效 / 不属于当前账号
var ErrSessionTargetNotFound = errors.New("登录会话不存在或已失效")

// ErrSessionKickSelf 不能通过「踢出设备」把当前正在使用的会话踢掉（应走退出登录）
var ErrSessionKickSelf = errors.New("不能踢出当前登录会话")

// Session 一条服务端会话
type Session struct {
	Uid       int    `json:"uid"`        // 用户 id
	Scope     string `json:"scope"`      // 会话作用域：user 前台 / admin 后台
	Hash      string `json:"hash"`       // 登录时的密码哈希（改密后旧会话立即失效）
	Ver       int    `json:"ver"`        // 创建时的用户会话版本号（强制下线时 +1）
	Ip        string `json:"ip"`         // 登录 IP（仅记录，不强制校验）
	Agent     string `json:"agent"`      // 登录设备（UA，仅记录）
	Method    string `json:"method"`     // 登录方式（密码登录 / 验证码登录 / 第三方登录 …）
	CreatedAt int64  `json:"created_at"` // 创建时间
	LastSeen  int64  `json:"last_seen"`  // 最近一次请求时间（滑动续期用）
	ExpireAt  int64  `json:"expire_at"`  // 过期时间（秒级时间戳）
	Sid       string `json:"-"`          // 会话 id（只用于内部索引，不落缓存 body）
}

// SessionInfo 前台「登录会话」列表项（不暴露原始 sid，用派生的公开 id 标识）
type SessionInfo struct {
	Id         string `json:"id"`
	Current    bool   `json:"current"`
	Device     string `json:"device"`
	LoginTime  int64  `json:"login_time"`
	LastActive int64  `json:"last_active"`
	Ip         string `json:"ip"`
	Method     string `json:"method"`
}

// toMap 会话落缓存的统一结构
//
// 显式转 map 而不是直接缓存结构体：缓存驱动最终走 JSON 编解码，
// 字段名可能按 Go 字段名（Uid）而不是 json tag（uid）落盘，
// 读取时按固定 key 取会拿不到值，表现为「登录成功但立刻失效」。
func (this Session) toMap() map[string]any {
	return map[string]any{
		"uid":        this.Uid,
		"scope":      this.Scope,
		"hash":       this.Hash,
		"ver":        this.Ver,
		"ip":         this.Ip,
		"agent":      this.Agent,
		"method":     this.Method,
		"created_at": this.CreatedAt,
		"last_seen":  this.LastSeen,
		"expire_at":  this.ExpireAt,
	}
}

// AuthIdentity 会话校验结果
type AuthIdentity struct {
	Uid    int    // 用户 id
	Scope  string // 会话作用域：user 前台 / admin 后台
	Hash   string // 登录时的密码哈希（调用方应据此校验密码是否已变更）
	Method string // 登录方式（会话续签时沿用）
	Valid  int64  // 剩余有效期（秒）
	Sid    string // 会话 id
}

var sessionWarnOnce sync.Once

// normalizeScope 归一化会话作用域
//
// 空值按前台处理：升级前已落缓存的会话没有 scope 字段，
// 不归一化会全部因为「作用域不匹配」被判失效，导致所有在线用户被踢下线。
func normalizeScope(scope string) string {
	if strings.TrimSpace(scope) == SessionScopeAdmin {
		return SessionScopeAdmin
	}
	return SessionScopeUser
}

// AdminTokenName 后台管理会话的 cookie 名
func AdminTokenName() string {
	name := strings.TrimSpace(cast.ToString(AppToml.Get("app.admin_token_name", "")))
	if utils.Is.Empty(name) {
		name = DefaultAdminTokenName
	}
	return name
}

// SessionExpireFor 指定作用域的会话有效期（秒）
//
// 后台读取 crypt.toml 的 session.admin_expire（默认 2 小时），未配置时回落到前台有效期。
func SessionExpireFor(scope string) int64 {
	if normalizeScope(scope) != SessionScopeAdmin {
		return SessionExpire()
	}

	raw := cast.ToString(CryptToml.Get("session.admin_expire", ""))
	if utils.Is.Empty(raw) {
		raw = DefaultAdminSessionExpire
	}

	expire := cast.ToInt64(utils.Calc(raw))
	if expire <= 0 {
		expire = cast.ToInt64(utils.Calc(DefaultAdminSessionExpire))
	}
	return expire
}

// SessionExpire 会话有效期（秒）
//
// 读取 crypt.toml 的 session.expire；老站点的配置文件里只有 jwt.expire（JWT 时代遗留），
// 兼容读取一次，等管理员在后台保存过一次配置后会自动改写成 [session]。
func SessionExpire() int64 {
	raw := cast.ToString(CryptToml.Get("session.expire", ""))
	if utils.Is.Empty(raw) {
		raw = cast.ToString(CryptToml.Get("jwt.expire", DefaultSessionExpire))
	}

	expire := cast.ToInt64(utils.Calc(raw))
	if expire <= 0 {
		expire = cast.ToInt64(utils.Calc(DefaultSessionExpire))
	}
	return expire
}

// SessionSingleLogin 是否开启唯一登录
//
// 读 crypt.toml 的 session.single_login（默认 false）：开启后同一账号仅允许一处在线，
// 后登录的会话会把先前的前台会话全部踢下线。
func SessionSingleLogin() bool {
	if CryptToml == nil {
		return false
	}
	raw := strings.ToLower(strings.TrimSpace(cast.ToString(CryptToml.Get("session.single_login", false))))
	return raw == "1" || raw == "true" || raw == "on" || raw == "yes"
}

// SessionMaxDevices 同一账号最多同时在线的设备数
//
// 读 crypt.toml 的 session.max_sessions，默认 5；0 表示不限制。
// 开启唯一登录（SessionSingleLogin）后本项不生效（按 1 处理）。
func SessionMaxDevices() int {
	if CryptToml == nil {
		return DefaultSessionMaxDevices
	}
	raw := strings.TrimSpace(cast.ToString(CryptToml.Get("session.max_sessions", DefaultSessionMaxDevices)))
	if raw == "" {
		return DefaultSessionMaxDevices
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return DefaultSessionMaxDevices
	}
	return value
}

func sessionKey(sid string) string {
	return SessionKeyPrefix + sid
}

func sessionVerKey(uid int) string {
	return SessionVerPrefix + cast.ToString(uid)
}

func userSessionIndexKey(uid int) string {
	return SessionUserIndexPrefix + cast.ToString(uid)
}

func userSessionLockKey(uid int) string {
	return sessionUserLockPrefix + cast.ToString(uid)
}

// SessionPublicID 对外暴露的会话标识：sid 的 SHA-1 摘要
//
// 前端踢会话只需要一个稳定标识，没必要把原始会话令牌（等于登录凭证）发给页面。
func SessionPublicID(sid string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(sid)))
	return hex.EncodeToString(sum[:])
}

// sessionMethod 归一化登录方式文案（空串按作用域给默认值）
func sessionMethod(scope, method string) string {
	if method = strings.TrimSpace(method); method != "" {
		return method
	}
	if normalizeScope(scope) == SessionScopeAdmin {
		return "后台密码验证"
	}
	return "密码登录"
}

// newSessionID 生成会话 id：32 字节 crypto/rand → base64url（43 个字符，无填充）
func newSessionID() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// clipAgent 截断设备信息，避免超长 UA 把会话撑大（按字符截，不产生乱码）
func clipAgent(agent string) string {
	agent = strings.TrimSpace(agent)
	runes := []rune(agent)
	if len(runes) > 255 {
		return string(runes[:255])
	}
	return agent
}

// SessionVersion 读取用户当前会话版本号（不存在时为 0）
func SessionVersion(uid int) int {
	if uid <= 0 || Cache == nil {
		return 0
	}
	return cast.ToInt(Cache.Get(sessionVerKey(uid)))
}

// SessionLogin 登录成功后创建「前台会话」，返回 (sid, 有效期秒数, error)
//
// hash 传 utils.Hash.Sum32(数据库里的密码哈希)：改密后该值变化，旧会话在下次校验时失效。
// method 是登录方式文案（密码登录 / 验证码登录 / 第三方登录 …），省略时按「密码登录」记录。
func SessionLogin(uid int, hash, ip, agent string, method ...string) (string, int64, error) {
	return SessionLoginScope(SessionScopeUser, uid, hash, ip, agent, method...)
}

// SessionLoginReplace 会话续签：作废旧会话 sid，再签发新会话
//
// 与「先登录再销毁旧会话」的区别：在索引与设备数限制里先把旧会话排除掉，
// 否则账号已达到设备上限时，续签顶新后会把另一台正常设备误踢下线。
func SessionLoginReplace(uid int, hash, ip, agent, method, oldSid string) (string, int64, error) {
	if uid <= 0 {
		return "", 0, ErrSessionInvalid
	}
	if err := sessionStoreReady(uid); err != nil {
		return "", 0, err
	}
	return sessionLoginUser(uid, hash, ip, agent, sessionMethod(SessionScopeUser, method), strings.TrimSpace(oldSid))
}

// SessionLoginScope 按作用域创建会话，返回 (sid, 有效期秒数, error)
//
// scope=admin 的会话是后台专用的另一条登录态（独立 cookie + 独立有效期），
// 只能通过「有后台页面权限的账号重新输入密码」签发（见 controller/comm.go 的 adminLogin）。
//
// 前台会话（scope=user）会受「唯一登录 / 最多同时在线设备数」限制并写入用户会话索引；
// 后台会话不参与该限制，也不出现在 /user/security 的登录会话列表里。
func SessionLoginScope(scope string, uid int, hash, ip, agent string, method ...string) (string, int64, error) {
	scope = normalizeScope(scope)
	value := ""
	if len(method) > 0 {
		value = method[0]
	}
	value = sessionMethod(scope, value)

	if scope == SessionScopeUser {
		if err := sessionStoreReady(uid); err != nil {
			return "", 0, err
		}
		return sessionLoginUser(uid, hash, ip, agent, value, "")
	}

	if err := sessionStoreReady(uid); err != nil {
		return "", 0, err
	}

	session, err := buildSession(scope, uid, hash, ip, agent, value)
	if err != nil {
		return "", 0, err
	}
	now := time.Now().Unix()
	expire := session.ExpireAt - now
	if !Cache.Set(sessionKey(session.Sid), session.toMap(), time.Duration(expire)*time.Second) {
		Log.Error(map[string]any{"uid": uid}, "会话写入失败：请检查缓存（redis）是否可用")
		return "", 0, ErrSessionStore
	}
	return session.Sid, expire, nil
}

// sessionStoreReady 会话存储前置检查（缓存是否可用 + 非 redis 多实例提醒）
func sessionStoreReady(uid int) error {
	if uid <= 0 {
		return ErrSessionInvalid
	}
	if Cache == nil {
		Log.Error(map[string]any{"uid": uid}, "会话存储不可用：缓存未初始化，请检查 cache.toml")
		return ErrSessionStore
	}
	sessionWarnOnce.Do(func() {
		if cast.ToString(CacheToml.Get("default")) != CacheModeRedis {
			Log.Warn(map[string]any{
				"cache_driver": cast.ToString(CacheToml.Get("default")),
			}, "当前缓存驱动不是 redis：登录会话无法跨实例共享，多实例部署请把 cache.toml 的 default 改为 redis")
		}
	})
	return nil
}

// buildSession 构造一条待写入的会话（生成 sid、计算过期时间）
func buildSession(scope string, uid int, hash, ip, agent, method string) (Session, error) {
	sid, err := newSessionID()
	if err != nil {
		Log.Error(map[string]any{"error": err.Error(), "uid": uid}, "生成会话 id 失败")
		return Session{}, ErrSessionStore
	}
	now := time.Now().Unix()
	expire := SessionExpireFor(scope)
	if expire <= 0 {
		expire = cast.ToInt64(utils.Calc(DefaultSessionExpire))
	}
	return Session{
		Uid:       uid,
		Scope:     scope,
		Hash:      hash,
		Ver:       SessionVersion(uid),
		Ip:        ip,
		Agent:     clipAgent(agent),
		Method:    method,
		CreatedAt: now,
		LastSeen:  now,
		ExpireAt:  now + expire,
		Sid:       sid,
	}, nil
}

// sessionLoginUser - 创建前台会话：在用户会话锁内维护索引并执行设备数 / 唯一登录限制
//
// replaceSid 非空表示这是一次会话续签：索引里先排除掉它，避免把正常设备误顶下线。
func sessionLoginUser(uid int, hash, ip, agent, method, replaceSid string) (string, int64, error) {
	release, locked := acquireUserSessionLock(uid)
	if !locked {
		Log.Error(map[string]any{"uid": uid}, "获取用户会话索引锁失败，拒绝创建会话")
		return "", 0, ErrSessionStore
	}
	defer release()

	session, err := buildSession(SessionScopeUser, uid, hash, ip, agent, method)
	if err != nil {
		return "", 0, err
	}

	now := time.Now().Unix()
	expire := session.ExpireAt - now
	if !Cache.Set(sessionKey(session.Sid), session.toMap(), time.Duration(expire)*time.Second) {
		Log.Error(map[string]any{"uid": uid}, "会话写入失败：请检查缓存（redis）是否可用")
		return "", 0, ErrSessionStore
	}

	// 读取并校验现有会话（过期 / 版本失效 / 已删除的直接从索引剔除）
	version := SessionVersion(uid)
	alive := make([]Session, 0, DefaultSessionMaxDevices+1)
	seen := make(map[string]bool)
	for _, oldSid := range readUserSessionIndex(uid) {
		oldSid = strings.TrimSpace(oldSid)
		if oldSid == "" || oldSid == session.Sid || oldSid == replaceSid || seen[oldSid] {
			continue
		}
		seen[oldSid] = true
		if item, ok := activeUserSession(oldSid, uid, now, version); ok {
			alive = append(alive, item)
		}
	}
	alive = append(alive, session)

	// 允许同时在线数量：唯一登录固定 1；否则取 max_sessions（0 不限）
	allowed := SessionMaxDevices()
	if SessionSingleLogin() {
		allowed = 1
	}

	kicked := make(map[string]bool)
	if allowed > 0 && len(alive) > allowed {
		// 最旧的会话排前面（同一秒创建时按 sid 排序，保证结果稳定）
		sort.SliceStable(alive, func(i, j int) bool {
			if alive[i].CreatedAt == alive[j].CreatedAt {
				return alive[i].Sid < alive[j].Sid
			}
			return alive[i].CreatedAt < alive[j].CreatedAt
		})
		extra := len(alive) - allowed
		for _, item := range alive {
			if extra <= 0 {
				break
			}
			// 绝不踢掉本次新建的会话
			if item.Sid == session.Sid {
				continue
			}
			kicked[item.Sid] = true
			extra--
		}
		for oldSid := range kicked {
			deleteSessionRaw(oldSid)
			Log.Info(map[string]any{
				"uid":      uid,
				"sid_hash": SessionPublicID(oldSid),
				"allowed":  allowed,
			}, "超出同时在线设备数 / 开启唯一登录，已顶替最旧登录会话")
		}
	}

	// 续签：旧会话从缓存删除（索引里已提前排除）
	if replaceSid != "" && replaceSid != session.Sid {
		deleteSessionRaw(replaceSid)
	}

	remaining := make([]string, 0, len(alive))
	for _, item := range alive {
		if kicked[item.Sid] || item.Sid == replaceSid {
			continue
		}
		remaining = append(remaining, item.Sid)
	}
	saveUserSessionIndex(uid, remaining)

	return session.Sid, expire, nil
}

// acquireUserSessionLock 用缓存 SetNX 抢占用户会话索引锁
func acquireUserSessionLock(uid int) (func(), bool) {
	if Cache == nil || uid <= 0 {
		return nil, false
	}
	lockKey := userSessionLockKey(uid)
	deadline := time.Now().Add(sessionUserLockWait)
	for {
		if Cache.SetNX(lockKey, 1, sessionUserLockTTL) {
			return func() { Cache.Del(lockKey) }, true
		}
		if time.Now().After(deadline) {
			return nil, false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func readUserSessionIndex(uid int) []string {
	if Cache == nil || uid <= 0 {
		return nil
	}
	raw := Cache.Get(userSessionIndexKey(uid))
	if utils.Is.Empty(raw) {
		return nil
	}
	return cast.ToStringSlice(raw)
}

func saveUserSessionIndex(uid int, sids []string) {
	if Cache == nil || uid <= 0 {
		return
	}
	if len(sids) == 0 {
		Cache.Del(userSessionIndexKey(uid))
		return
	}
	Cache.Set(userSessionIndexKey(uid), sids, sessionIndexTTL)
}

// deleteSessionRaw 仅删除会话本体（调用方必须已持有用户会话锁或已确认无并发索引更新）
func deleteSessionRaw(sid string) {
	sid = strings.TrimSpace(sid)
	if sid == "" || Cache == nil {
		return
	}
	Cache.Del(sessionKey(sid))
}

// activeUserSession 校验一条前台会话是否仍然有效（存在 / 未过期 / 版本一致 / 归属当前用户）
func activeUserSession(sid string, uid int, now int64, version int) (Session, bool) {
	session, ok := SessionGet(sid)
	if !ok || session.Scope != SessionScopeUser || session.Uid != uid {
		return Session{}, false
	}
	if session.ExpireAt > 0 && now >= session.ExpireAt {
		return Session{}, false
	}
	if session.Ver != version {
		return Session{}, false
	}
	session.Sid = sid
	return session, true
}

// SessionGet 读取会话（不存在 / 结构异常时 ok=false，不区分原因）
func SessionGet(sid string) (Session, bool) {
	sid = strings.TrimSpace(sid)
	if utils.Is.Empty(sid) || Cache == nil {
		return Session{}, false
	}

	item := Cache.Get(sessionKey(sid))
	if utils.Is.Empty(item) {
		return Session{}, false
	}

	data := cast.ToStringMap(item)
	session := Session{
		Uid:       cast.ToInt(data["uid"]),
		Scope:     normalizeScope(cast.ToString(data["scope"])),
		Hash:      cast.ToString(data["hash"]),
		Ver:       cast.ToInt(data["ver"]),
		Ip:        cast.ToString(data["ip"]),
		Agent:     cast.ToString(data["agent"]),
		Method:    cast.ToString(data["method"]),
		CreatedAt: cast.ToInt64(data["created_at"]),
		LastSeen:  cast.ToInt64(data["last_seen"]),
		ExpireAt:  cast.ToInt64(data["expire_at"]),
		Sid:       sid,
	}
	if session.Uid <= 0 {
		return Session{}, false
	}

	return session, true
}

// SessionTouch 滑动续期：距上次活跃超过 1 小时才回写，降低 Redis 写压力
//
// 后台会话不参与续期：后台默认 2 小时的短有效期本来就是「必须重新验证密码」的设计，
// 每 1 小时续一次等于让它在持续操作时永不过期，等于把这道防线架空了。
func SessionTouch(sid string, session Session) {

	if session.Scope == SessionScopeAdmin {
		return
	}

	now := time.Now().Unix()
	if session.LastSeen > 0 && now-session.LastSeen < sessionTouchInterval {
		return
	}

	// 按会话自身的作用域续期：后台会话必须继续用「短有效期」，
	// 用前台有效期续期会让后台会话悄悄变成 15 天
	expire := SessionExpireFor(session.Scope)
	session.LastSeen = now
	session.ExpireAt = now + expire

	Cache.Set(sessionKey(sid), session.toMap(), time.Duration(expire)*time.Second)
}

// SessionDestroy 退出登录 / 清理指定会话
//
// 同时从用户会话索引里移除该 sid；索引清理只是尽力而为（拿不到锁时交给下次登录 / 列表清理）。
func SessionDestroy(sid string) bool {
	sid = strings.TrimSpace(sid)
	if utils.Is.Empty(sid) || Cache == nil {
		return false
	}
	session, existed := SessionGet(sid)
	deleted := Cache.Del(sessionKey(sid))
	if existed && session.Scope == SessionScopeUser {
		removeSidFromUserIndex(session.Uid, sid)
	}
	return deleted
}

// removeSidFromUserIndex 从用户会话索引里摘掉指定 sid（锁内读改写）
func removeSidFromUserIndex(uid int, sid string) {
	if uid <= 0 || sid == "" || Cache == nil {
		return
	}
	release, locked := acquireUserSessionLock(uid)
	if !locked {
		return
	}
	defer release()

	sids := readUserSessionIndex(uid)
	next := make([]string, 0, len(sids))
	changed := false
	for _, item := range sids {
		if item == sid {
			changed = true
			continue
		}
		next = append(next, item)
	}
	if changed {
		saveUserSessionIndex(uid, next)
	}
}

// SessionList 当前用户的登录会话列表（前台 /user/security 用）
//
// 只返回仍然有效的会话（存在 / 未过期 / 版本一致），当前会话置顶，其余按登录时间倒序。
// 列表项用 SessionPublicID(sid) 作为标识，不暴露原始会话令牌。
func SessionList(uid int, currentSid string) []SessionInfo {
	result := make([]SessionInfo, 0)
	if uid <= 0 || Cache == nil {
		return result
	}

	now := time.Now().Unix()
	currentSid = strings.TrimSpace(currentSid)
	version := SessionVersion(uid)
	seen := make(map[string]bool)

	for _, sid := range readUserSessionIndex(uid) {
		sid = strings.TrimSpace(sid)
		if sid == "" || seen[sid] {
			continue
		}
		seen[sid] = true
		session, ok := activeUserSession(sid, uid, now, version)
		if !ok {
			continue
		}
		method := session.Method
		if method == "" {
			method = "密码登录"
		}
		result = append(result, SessionInfo{
			Id:         SessionPublicID(sid),
			Current:    sid == currentSid,
			Device:     session.Agent,
			LoginTime:  session.CreatedAt,
			LastActive: session.LastSeen,
			Ip:         session.Ip,
			Method:     method,
		})
	}

	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Current != result[j].Current {
			return result[i].Current
		}
		if result[i].LoginTime == result[j].LoginTime {
			return result[i].Id < result[j].Id
		}
		return result[i].LoginTime > result[j].LoginTime
	})

	return result
}

// SessionKick 踢出当前用户的某一条会话（按公开 id 匹配）
//
// 不允许踢当前正在使用的会话（应走退出登录）；目标不存在 / 不属于当前用户时返回 ErrSessionTargetNotFound。
func SessionKick(uid int, targetID, currentSid string) (int, error) {
	targetID = strings.TrimSpace(targetID)
	currentSid = strings.TrimSpace(currentSid)
	if uid <= 0 || targetID == "" {
		return 0, ErrSessionTargetNotFound
	}
	if currentSid != "" && targetID == SessionPublicID(currentSid) {
		return 0, ErrSessionKickSelf
	}
	if Cache == nil {
		return 0, ErrSessionStore
	}

	now := time.Now().Unix()
	version := SessionVersion(uid)
	for _, sid := range readUserSessionIndex(uid) {
		if SessionPublicID(sid) != targetID {
			continue
		}
		if sid == currentSid {
			return 0, ErrSessionKickSelf
		}
		if _, ok := activeUserSession(sid, uid, now, version); !ok {
			break
		}
		SessionDestroy(sid)
		return 1, nil
	}
	return 0, ErrSessionTargetNotFound
}

// SessionKickOthers 踢出除当前会话外的全部前台会话，返回下线数量
func SessionKickOthers(uid int, currentSid string) int {
	if uid <= 0 || Cache == nil {
		return 0
	}

	release, locked := acquireUserSessionLock(uid)
	if !locked {
		return 0
	}
	defer release()

	now := time.Now().Unix()
	currentSid = strings.TrimSpace(currentSid)
	version := SessionVersion(uid)
	removed := 0
	keep := make([]string, 0, 2)
	seen := make(map[string]bool)
	hasCurrent := false

	for _, sid := range readUserSessionIndex(uid) {
		sid = strings.TrimSpace(sid)
		if sid == "" || seen[sid] {
			continue
		}
		seen[sid] = true

		if sid == currentSid {
			hasCurrent = true
			// 当前会话即使刚好版本失效也先保留在索引里，由校验链路决定其失效
			keep = append(keep, sid)
			continue
		}
		if _, ok := activeUserSession(sid, uid, now, version); !ok {
			continue // 失效 / 已删除的旧索引项直接剔除
		}
		deleteSessionRaw(sid)
		removed++
	}

	if currentSid != "" && !hasCurrent {
		if _, ok := activeUserSession(currentSid, uid, now, version); ok {
			keep = append(keep, currentSid)
		}
	}
	saveUserSessionIndex(uid, keep)
	return removed
}

// SessionDestroyUser 踢掉某用户的全部会话（改密、封禁、管理员强制下线）
//
// 实现为版本号 +1：所有旧会话在下次校验时版本不匹配而失效，
// 无需遍历该用户的所有 sid（CacheInterface 没有集合操作）。
func SessionDestroyUser(uid int) bool {
	if uid <= 0 || Cache == nil {
		return false
	}

	// 用缓存的原子自增：多实例同时踢同一个人时不会算出同一个版本号（旧实现是读改写）
	version, ok := Cache.Incr(sessionVerKey(uid))
	if !ok {
		return false
	}

	// Incr 不会带 TTL，这里补上；每次踢人顺带续期，不会因为版本号过期导致旧会话「复活」
	Cache.Expire(sessionVerKey(uid), sessionVerTTL)

	// 版本号已使全部旧会话失效：索引直接删除，避免残留
	Cache.Del(userSessionIndexKey(uid))

	Log.Info(map[string]any{"uid": uid, "session_version": version}, "已失效该用户的全部登录会话")
	return true
}

// AuthenticateToken 校验「前台会话」凭证（只认服务端会话）
//
// 返回的身份信息只做「你是谁」，用户状态（冻结 / 封禁）与密码哈希校验由调用方完成。
func AuthenticateToken(token string) (AuthIdentity, error) {
	return AuthenticateSession(token, SessionScopeUser)
}

// AuthenticateSession 校验指定作用域的会话凭证
//
// 作用域必须严格匹配：前台会话（cookie 长期挂在浏览器上）不能当作后台会话使用，
// 后台会话也不用于前台接口 —— 两条登录态的泄露面相互独立。
// 作用域不匹配时**不销毁**该会话（它本身是合法的，只是用错了地方），
// 否则前台随手带上后台 cookie 就会把后台会话烧掉。
func AuthenticateSession(token, scope string) (AuthIdentity, error) {
	scope = normalizeScope(scope)

	token = strings.TrimSpace(token)
	if utils.Is.Empty(token) {
		return AuthIdentity{}, ErrSessionInvalid
	}

	session, ok := SessionGet(token)
	if !ok {
		return AuthIdentity{}, ErrSessionInvalid
	}

	if session.Scope != scope {
		return AuthIdentity{}, ErrSessionInvalid
	}

	now := time.Now().Unix()

	// 过期（Redis 自动过期之外的兜底，兼容 file / ram 驱动）
	if session.ExpireAt > 0 && now >= session.ExpireAt {
		SessionDestroy(token)
		return AuthIdentity{}, ErrSessionInvalid
	}

	// 版本号不一致 = 已被踢下线 / 改密 / 封禁
	if session.Ver != SessionVersion(session.Uid) {
		SessionDestroy(token)
		return AuthIdentity{}, ErrSessionInvalid
	}

	SessionTouch(token, session)

	valid := session.ExpireAt - now
	if valid <= 0 {
		valid = 1
	}

	return AuthIdentity{
		Uid:    session.Uid,
		Scope:  session.Scope,
		Hash:   session.Hash,
		Method: session.Method,
		Valid:  valid,
		Sid:    token,
	}, nil
}

// SessionCookieExpire Cookie 的 Max-Age 取值（秒）
func SessionCookieExpire() int {
	return SessionCookieExpireFor(SessionScopeUser)
}

// SessionCookieExpireFor 指定作用域的 Cookie Max-Age（秒）
func SessionCookieExpireFor(scope string) int {
	expire := SessionExpireFor(scope)
	if expire <= 0 {
		expire = cast.ToInt64(utils.Calc(DefaultSessionExpire))
	}
	return int(expire)
}
