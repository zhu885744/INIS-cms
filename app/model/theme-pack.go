package model

// 主题包（多主题）的持久化与后台接口数据
//
// 与「主题配色」（SYSTEM_THEME，设计 token）区分：
//   - SYSTEM_THEME       换肤：颜色 / 圆角 / 阴影，存一份 json；
//   - SYSTEM_THEME_PACK  换主题：启用哪个主题包（themes/<key>），只存 key。
//
// 解析与文件系统操作在 theme 包（inis/theme）：它不依赖数据库，模型层只负责
// 「读配置 → 设置启用主题」和「安装 / 卸载后刷新缓存」。

import (
	"fmt"
	"inis/app/facade"
	"inis/theme"
	"io"
	"strings"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
)

// ThemePackConfigKey - 启用主题在 config 表里的配置项
const ThemePackConfigKey = "SYSTEM_THEME_PACK"

// ThemePackPayload - 后台「主题管理」页需要的全部数据
func ThemePackPayload() facade.H {
	return facade.H{
		"packs":     theme.ListPacks(),
		"active":    theme.ActivePackKey(),
		"builtin":   theme.PackBuiltinKey,
		"max_size":  theme.PackZipMaxSize,
		"installed": facade.Installed(),
	}
}

// SaveThemePack - 启用指定主题（校验通过后落库并立即生效）
func SaveThemePack(key string) (facade.H, error) {
	if !facade.Installed() {
		return nil, fmt.Errorf("站点尚未完成安装，无法切换主题")
	}

	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return nil, fmt.Errorf("请选择要启用的主题")
	}

	// 先记下原来的主题：落库失败时回滚到这里（通常是另一个主题，而不是内置）
	previous := theme.ActivePackKey()

	// 校验主题确实可用：SetActivePack 会在产物缺失时拒绝，避免把站点切到白屏
	if err := theme.SetActivePack(key); err != nil {
		return nil, err
	}

	if err := writeThemePackKey(key); err != nil {
		// 落库失败就退回原来的主题，保持「内存与配置一致」
		_ = theme.SetActivePack(previous)
		return nil, fmt.Errorf("保存主题配置失败：%v", err)
	}

	// 读配置的接口有缓存（config[KEY] / [GET]config[KEY]），清掉避免回显旧值
	facade.Cache.Del("config[" + ThemePackConfigKey + "]")
	facade.Cache.Del("[GET]config[" + ThemePackConfigKey + "]")

	return ThemePackPayload(), nil
}

// InstallThemePack - 安装上传的主题包（安装完不自动启用，由管理员在列表里点「启用」）
func InstallThemePack(reader io.Reader, size int64, overwrite bool) (facade.H, error) {
	if !facade.Installed() {
		return nil, fmt.Errorf("站点尚未完成安装，无法安装主题")
	}

	pack, err := theme.InstallPack(reader, size, overwrite)
	if err != nil {
		return nil, err
	}

	facade.Log.Info(map[string]any{
		"key":     pack.Key,
		"name":    pack.Name,
		"version": pack.Version,
	}, "主题包已安装")

	return ThemePackPayload(), nil
}

// RemoveThemePack - 卸载主题（正在使用的主题不允许直接删）
func RemoveThemePack(key string) (facade.H, error) {
	if err := theme.RemovePack(key); err != nil {
		return nil, err
	}

	facade.Log.Info(map[string]any{"key": strings.TrimSpace(key)}, "主题包已卸载")

	return ThemePackPayload(), nil
}

// ReloadThemePack - 启动 / 配置热更新时从数据库恢复启用主题
//
// 配置的主题目录被手工删除、清单损坏时回退内置主题并记一条日志 ——
// 启动失败远比「自动落回默认主题」严重，这里不做硬失败。
func ReloadThemePack() {
	key := theme.PackBuiltinKey

	if facade.Installed() {
		if stored := themePackStoredKey(); stored != "" {
			key = stored
		}
	}

	if err := theme.SetActivePack(key); err != nil {
		facade.Log.Error(map[string]any{"key": key, "error": err.Error()}, "启用主题不可用，已回退内置主题")
		_ = theme.SetActivePack(theme.PackBuiltinKey)
	}
}

// themePackStoredKey - 从 config 表读取当前启用的主题 key（读不到返回空串）
//
// 与 themeStoredSettings 相同的取值口径：先直接 Scan json 列的原始文本，
// 再走 Find 兼容不同驱动对 json 字段的形态差异。
func themePackStoredKey() string {
	var payload string
	if err := facade.DB.Drive().
		Model(&Config{}).
		Select("json").
		Where("key = ?", ThemePackConfigKey).
		Limit(1).
		Scan(&payload).Error; err == nil && strings.TrimSpace(payload) != "" {
		if key := themePackKeyOf(ParseConfigJson(payload)); key != "" {
			return key
		}
	}

	item, _ := facade.DB.Model(&Config{}).Where("key", ThemePackConfigKey).Find()
	if key := themePackKeyOf(themeDecodeStored(item["json"])); key != "" {
		return key
	}

	return ""
}

// themePackKeyOf - 从解析出的配置里取 key
func themePackKeyOf(data map[string]any) string {
	if len(data) == 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(cast.ToString(data["key"])))
}

// writeThemePackKey - 把启用主题写进 config 表（不存在则创建）
func writeThemePackKey(key string) error {
	payload := utils.Json.Encode(map[string]any{"key": key})

	exist, _ := facade.DB.Model(&Config{}).WithTrashed().Where("key", ThemePackConfigKey).Exist()

	if exist {
		// 带上 delete_time：记录若曾被「系统配置」软删除，这里顺手恢复，
		// 否则更新的是回收站里的行，读取（默认过滤 delete_time=0）仍拿不到新值
		_, err := facade.DB.Model(&Config{}).WithTrashed().Where("key", ThemePackConfigKey).Update(map[string]any{
			"json":        payload,
			"delete_time": 0,
		})
		return err
	}

	_, err := facade.DB.Model(&Config{}).Create(&Config{
		Key:    ThemePackConfigKey,
		Json:   payload,
		Remark: "当前启用的主题包（themes/<key>）",
	})
	return err
}
