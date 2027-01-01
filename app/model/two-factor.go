package model

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"inis/app/facade"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

/**
 * 双因素认证（2FA / TOTP）
 *
 * 三张表：
 *   - inis_user_two_factor          ：每用户一条主配置（主密钥 + 可选备用密钥）
 *   - inis_user_two_factor_recovery ：一次性恢复码（哈希存储，用后即焚）
 *   - inis_user_two_factor_device   ：受信任设备（30 天免验证，Cookie 只存随机票据，库里存哈希）
 *
 * 策略保存在 crypt.toml 的 [session] 段（后台「系统配置 → 登录会话」维护）：
 *   - two_factor              : off / optional / forced
 *   - two_factor_trusted_days : 受信任设备免验证天数，默认 30
 *
 * 备用机制是绑定流程的硬性前置条件：启用 2FA 前必须生成并确认保存一次性恢复码，
 * 同时引导登记第二个认证器（备用密钥），防止主设备丢失后账号被永久锁在门外。
 */

// 2FA 策略模式
const (
	TwoFactorOff      = "off"      // 关闭：不要求 2FA，也不展示绑定入口
	TwoFactorOptional = "optional" // 自愿绑定：绑定后登录需验证，未绑定仅引导
	TwoFactorForced   = "forced"   // 强制绑定：未绑定用户登录后必须完成绑定
	// 受信任设备免验证天数上限（防止配置成 10 年）
	TwoFactorTrustedDaysMax = 365
	// 一次性恢复码数量
	TwoFactorRecoveryCount = 10
	// TOTP 步长（秒）与允许的时钟偏移步数（±1 步 = ±30 秒）
	TwoFactorTotpPeriod = 30
	TwoFactorTotpSkew   = 1
)

// TwoFactorSetting - 2FA 策略设置
type TwoFactorSetting struct {
	Mode        string `json:"mode"`
	TrustedDays int    `json:"trusted_days"`
}

// TwoFactorSettings - 读取 2FA 策略（配置缺失时默认关闭 + 30 天）
func TwoFactorSettings() TwoFactorSetting {
	setting := TwoFactorSetting{
		Mode:        TwoFactorOff,
		TrustedDays: 30,
	}

	if facade.CryptToml == nil {
		return setting
	}

	switch mode := strings.ToLower(strings.TrimSpace(cast.ToString(facade.CryptToml.Get("session.two_factor", "")))); mode {
	case TwoFactorOff, TwoFactorOptional, TwoFactorForced:
		setting.Mode = mode
	}

	days := cast.ToInt(facade.CryptToml.Get("session.two_factor_trusted_days", 30))
	if days > 0 {
		if days > TwoFactorTrustedDaysMax {
			days = TwoFactorTrustedDaysMax
		}
		setting.TrustedDays = days
	}

	return setting
}

// UserTwoFactor - 用户 2FA 主配置
type UserTwoFactor struct {
	Id           int    `gorm:"type:int(32); comment:主键;" json:"id"`
	Uid          int    `gorm:"type:int(32); comment:用户ID; uniqueIndex:idx_two_factor_uid;" json:"uid"`
	Enabled      int    `gorm:"type:tinyint; default:0; comment:是否启用(0否 1是);" json:"enabled"`
	Secret       string `gorm:"size:128; comment:TOTP主密钥(Base32);" json:"secret"`
	BackupSecret string `gorm:"size:128; comment:备用认证器密钥(Base32，可选);" json:"backup_secret"`
	CreatedAt    int64  `gorm:"comment:创建时间;" json:"created_at"`
	UpdateTime   int64  `gorm:"autoUpdateTime; comment:更新时间;" json:"update_time"`
}

// UserTwoFactorRecovery - 一次性恢复码（只存加盐 SHA-256 哈希）
type UserTwoFactorRecovery struct {
	Id         int    `gorm:"type:int(32); comment:主键;" json:"id"`
	Uid        int    `gorm:"type:int(32); comment:用户ID; index:idx_recovery_uid;" json:"uid"`
	Salt       string `gorm:"size:64; comment:随机盐;" json:"salt"`
	CodeHash   string `gorm:"size:128; comment:恢复码哈希;" json:"code_hash"`
	UsedAt     int64  `gorm:"default:0; comment:使用时间(0未使用);" json:"used_at"`
	CreateTime int64  `gorm:"autoCreateTime; comment:创建时间;" json:"create_time"`
}

// UserTwoFactorDevice - 受信任设备（Cookie 存随机票据，库里存哈希）
type UserTwoFactorDevice struct {
	Id         int    `gorm:"type:int(32); comment:主键;" json:"id"`
	Uid        int    `gorm:"type:int(32); comment:用户ID; index:idx_trusted_uid;" json:"uid"`
	TokenHash  string `gorm:"size:128; comment:设备票据哈希; uniqueIndex:idx_trusted_token;" json:"token_hash"`
	Device     string `gorm:"size:255; comment:设备UA;" json:"device"`
	Ip         string `gorm:"size:64; comment:登记IP;" json:"ip"`
	CreatedAt  int64  `gorm:"comment:登记时间;" json:"created_at"`
	LastUsedAt int64  `gorm:"comment:最近使用时间;" json:"last_used_at"`
	ExpireAt   int64  `gorm:"comment:过期时间(Unix秒);" json:"expire_at"`
}

// InitUser2FA - 初始化 2FA 相关表（幂等 AutoMigrate）
func InitUser2FA() {
	if facade.DB == nil || facade.DB.Drive() == nil {
		return
	}
	drive := facade.DB.Drive()
	for _, item := range []any{&UserTwoFactor{}, &UserTwoFactorRecovery{}, &UserTwoFactorDevice{}} {
		if err := drive.AutoMigrate(item); err != nil {
			facade.Log.Error(map[string]any{"error": err.Error()}, "2FA表迁移失败")
			return
		}
	}
}

// ===== TOTP（RFC 6238，HMAC-SHA1 / 6 位 / 30 秒） =====

var totpBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// TotpSecret - 生成 20 字节随机密钥（Base32 大写，兼容主流认证器）
func TotpSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return totpBase32.EncodeToString(buf), nil
}

// TotpCode - 计算某个时间步的 6 位动态码
func TotpCode(secret string, counter int64) string {
	key, err := totpBase32.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(key) == 0 {
		return ""
	}
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(counter))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(buf)
	sum := mac.Sum(nil)

	offset := int(sum[len(sum)-1] & 0x0f)
	if offset+4 > len(sum) {
		return ""
	}
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", code%1000000)
}

// TotpVerify - 校验 6 位动态码（允许 ±1 步时钟偏移，恒定时间比较）
func TotpVerify(secret, code string, at time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 || !utils.Is.Number(code) {
		return false
	}
	step := at.Unix() / TwoFactorTotpPeriod
	for skew := -TwoFactorTotpSkew; skew <= TwoFactorTotpSkew; skew++ {
		expect := TotpCode(secret, step+int64(skew))
		if expect != "" && subtle.ConstantTimeCompare([]byte(code), []byte(expect)) == 1 {
			return true
		}
	}
	return false
}

// TotpURI - 生成 otpauth:// 链接供认证器扫码
func TotpURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	query := url.Values{}
	query.Set("secret", strings.ToUpper(strings.TrimSpace(secret)))
	query.Set("issuer", issuer)
	query.Set("algorithm", "SHA1")
	query.Set("digits", "6")
	query.Set("period", "30")
	return "otpauth://totp/" + label + "?" + query.Encode()
}

// ===== 一次性恢复码 =====

const recoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// GenerateRecoveryCodes - 生成 n 个 12 位可读恢复码（XXXX-XXXX-XXXX）
func GenerateRecoveryCodes(n int) []string {
	codes := make([]string, 0, n)
	for i := 0; i < n; i++ {
		raw := make([]byte, 12)
		if _, err := rand.Read(raw); err != nil {
			// 极端情况下退化为时间戳加序号，避免返回空码
			codes = append(codes, fmt.Sprintf("RECV-%d-%d", time.Now().UnixNano(), i))
			continue
		}
		for j, b := range raw {
			raw[j] = recoveryAlphabet[int(b)%len(recoveryAlphabet)]
		}
		codes = append(codes, fmt.Sprintf("%s-%s-%s", string(raw[:4]), string(raw[4:8]), string(raw[8:12])))
	}
	return codes
}

// HashRecoveryCode - 恢复码加盐哈希（规范化：去空格、转大写）
func HashRecoveryCode(salt, code string) string {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), " ", ""))
	sum := sha256.Sum256([]byte(salt + ":" + normalized))
	return hex.EncodeToString(sum[:])
}

// NewRecoverySalt - 生成每码独立的随机盐
func NewRecoverySalt() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// ===== 数据读写 =====

// UserTwoFactorOf - 读取用户的 2FA 主配置（未配置时返回 nil）
func UserTwoFactorOf(uid int) map[string]any {
	if uid <= 0 || facade.DB == nil {
		return nil
	}
	item, _ := facade.DB.Model(&UserTwoFactor{}).Where("uid", uid).Find()
	if utils.Is.Empty(item) {
		return nil
	}
	return item
}

// TwoFactorEnabled - 用户是否已启用 2FA
func TwoFactorEnabled(uid int) bool {
	item := UserTwoFactorOf(uid)
	return item != nil && cast.ToInt(item["enabled"]) == 1
}

// RecoveryCodesLeft - 用户剩余可用恢复码数量
func RecoveryCodesLeft(uid int) int {
	if uid <= 0 || facade.DB == nil {
		return 0
	}
	count, _ := facade.DB.Model(&UserTwoFactorRecovery{}).Where([]any{
		[]any{"uid", "=", uid},
		[]any{"used_at", "=", 0},
	}).Count()
	return cast.ToInt(count)
}

// ConsumeRecoveryCode - 校验并原子消费一枚恢复码（一次性，恒定时间比较）
func ConsumeRecoveryCode(uid int, code string) bool {
	if uid <= 0 || facade.DB == nil {
		return false
	}
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), " ", ""))
	if normalized == "" {
		return false
	}

	rows, err := facade.DB.Model(&[]UserTwoFactorRecovery{}).Where([]any{
		[]any{"uid", "=", uid},
		[]any{"used_at", "=", 0},
	}).Select()
	if err != nil {
		return false
	}

	for _, row := range rows {
		item := cast.ToStringMap(row)
		expect := cast.ToString(item["code_hash"])
		if subtle.ConstantTimeCompare([]byte(expect), []byte(HashRecoveryCode(cast.ToString(item["salt"]), normalized))) != 1 {
			continue
		}
		// 条件更新 used_at=0 保证并发下同一码只能用一次
		_, err := facade.DB.Model(&UserTwoFactorRecovery{}).Where([]any{
			[]any{"id", "=", item["id"]},
			[]any{"used_at", "=", 0},
		}).UpdateColumn("used_at", time.Now().Unix())
		return err == nil
	}
	return false
}

// ReplaceRecoveryCodes - 重置用户的恢复码（先清空旧码，再写入新码哈希）
func ReplaceRecoveryCodes(uid int, codes []string) error {
	if facade.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	if _, err := facade.DB.Model(&UserTwoFactorRecovery{}).Where("uid", uid).Delete(); err != nil {
		return err
	}
	for _, code := range codes {
		salt := NewRecoverySalt()
		row := UserTwoFactorRecovery{
			Uid:        uid,
			Salt:       salt,
			CodeHash:   HashRecoveryCode(salt, code),
			UsedAt:     0,
			CreateTime: time.Now().Unix(),
		}
		if _, err := facade.DB.Model(&UserTwoFactorRecovery{}).Create(&row); err != nil {
			return err
		}
	}
	return nil
}

// TrustedDeviceHash - 设备票据哈希（Cookie 只放原始随机票据）
func TrustedDeviceHash(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

// NewTrustedDeviceToken - 生成 32 字节随机设备票据
func NewTrustedDeviceToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

// TrustedDeviceByHash - 查找有效的受信任设备
func TrustedDeviceByHash(uid int, tokenHash string) map[string]any {
	if uid <= 0 || tokenHash == "" || facade.DB == nil {
		return nil
	}
	item, _ := facade.DB.Model(&UserTwoFactorDevice{}).Where([]any{
		[]any{"uid", "=", uid},
		[]any{"token_hash", "=", tokenHash},
		[]any{"expire_at", ">", time.Now().Unix()},
	}).Find()
	if utils.Is.Empty(item) {
		return nil
	}
	return item
}

// SaveTrustedDevice - 登记 / 续期受信任设备
func SaveTrustedDevice(uid int, token, device, ip string, days int) error {
	if days <= 0 {
		days = 30
	}
	now := time.Now().Unix()
	row := UserTwoFactorDevice{
		Uid:        uid,
		TokenHash:  TrustedDeviceHash(token),
		Device:     clipDevice(device),
		Ip:         ip,
		CreatedAt:  now,
		LastUsedAt: now,
		ExpireAt:   now + int64(days)*86400,
	}
	exist, _ := facade.DB.Model(&UserTwoFactorDevice{}).Where("token_hash", row.TokenHash).Find()
	if utils.Is.Empty(exist) {
		_, err := facade.DB.Model(&UserTwoFactorDevice{}).Create(&row)
		return err
	}
	_, err := facade.DB.Model(&UserTwoFactorDevice{}).Where("id", exist["id"]).Update(map[string]any{
		"uid":          uid,
		"device":       row.Device,
		"ip":           ip,
		"last_used_at": now,
		"expire_at":    row.ExpireAt,
	})
	return err
}

// TouchTrustedDevice - 更新受信任设备最近使用时间
func TouchTrustedDevice(id int) {
	if id <= 0 || facade.DB == nil {
		return
	}
	go func() {
		_, _ = facade.DB.Model(&UserTwoFactorDevice{}).Where("id", id).UpdateColumn("last_used_at", time.Now().Unix())
	}()
}

// TrustedDeviceList - 用户受信任设备列表（含过期时间，供安全页撤销）
func TrustedDeviceList(uid int) []map[string]any {
	result := make([]map[string]any, 0)
	if uid <= 0 || facade.DB == nil {
		return result
	}
	now := time.Now().Unix()
	rows, err := facade.DB.Model(&[]UserTwoFactorDevice{}).Where([]any{
		[]any{"uid", "=", uid},
		[]any{"expire_at", ">", now},
	}).Order("last_used_at desc").Select()
	if err != nil {
		return result
	}
	for _, row := range rows {
		item := cast.ToStringMap(row)
		result = append(result, map[string]any{
			"id":           item["id"],
			"device":       item["device"],
			"ip":           item["ip"],
			"created_at":   item["created_at"],
			"last_used_at": item["last_used_at"],
			"expire_at":    item["expire_at"],
		})
	}
	return result
}

// RevokeTrustedDevice - 撤销指定受信任设备（all=true 撤销该用户全部）
func RevokeTrustedDevice(uid int, id int, all bool) (string, bool) {
	if uid <= 0 || facade.DB == nil {
		return "", false
	}
	if all {
		_, err := facade.DB.Model(&UserTwoFactorDevice{}).Where("uid", uid).Delete()
		return "", err == nil
	}
	item, _ := facade.DB.Model(&UserTwoFactorDevice{}).Where([]any{
		[]any{"id", "=", id},
		[]any{"uid", "=", uid},
	}).Find()
	if utils.Is.Empty(item) {
		return "", false
	}
	_, err := facade.DB.Model(&UserTwoFactorDevice{}).Where("id", id).Delete()
	if err != nil {
		return "", false
	}
	return cast.ToString(item["token_hash"]), true
}

// ClearUserTwoFactor - 关闭 2FA 并清理全部恢复码与受信任设备（管理员重置 / 用户关闭 / 账号注销）
func ClearUserTwoFactor(uid int) {
	if uid <= 0 || facade.DB == nil {
		return
	}
	_, _ = facade.DB.Model(&UserTwoFactor{}).Where("uid", uid).Delete()
	_, _ = facade.DB.Model(&UserTwoFactorRecovery{}).Where("uid", uid).Delete()
	_, _ = facade.DB.Model(&UserTwoFactorDevice{}).Where("uid", uid).Delete()
}

func clipDevice(agent string) string {
	agent = strings.TrimSpace(agent)
	runes := []rune(agent)
	if len(runes) > 255 {
		return string(runes[:255])
	}
	return agent
}
