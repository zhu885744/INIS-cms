package model

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"inis/app/facade"

	"github.com/unti-io/go-utils/utils"
)

/**
 * 内容分享卡片（私信 / 群聊）
 *
 * 分享的是「指针」不是「副本」：卡片里只放封面、标题、摘要与站内跳转地址，
 * 正文永远在原文页面读取 —— 原文改了可见范围 / 被删除，点进去照样走原来的权限判断，
 * 不会因为聊天记录里存了快照而绕过付费或登录限制。
 *
 * 为什么卡片由服务端生成：
 *   客户端只提交「类型 + id」，标题、封面、作者、跳转地址全部由这里回查拼装。
 *   否则任何人都能给卡片塞任意文案和链接，聊天里就成了钓鱼卡片的生产工具。
 */

// 分享卡片里各字段的长度上限（消息 content 上限 2000，留足余量）
const (
	shareCardTitleMax = 80
	shareCardDescMax  = 80
)

// ShareCardKinds - 允许分享的内容类型
var ShareCardKinds = []string{"article", "page", "moment", "user"}

var (
	shareHTMLTag   = regexp.MustCompile(`<[^>]*>`)
	shareEmojiTag  = regexp.MustCompile(`\[emoji:[^\]]+\]`)
	shareSpaceRuns = regexp.MustCompile(`\s+`)
)

// BuildShareCard - 按「类型 + id」生成一张分享卡片
//
// 返回的 map 就是落库 content 的 JSON，也是前端渲染卡片的数据源：
//
//	{ kind, id, title, desc, cover, url, author }
//
// url 一律是站内相对路径，前端直接 router.push 或拼上 origin 复制。
// 内容不存在（删除 / 草稿 / 未发布）时返回错误，避免把死链发到聊天里。
func BuildShareCard(kind string, id int) (map[string]any, error) {

	kind = strings.ToLower(strings.TrimSpace(kind))
	if id <= 0 || !utils.InArray(kind, ShareCardKinds) {
		return nil, errors.New("要分享的内容不存在！")
	}

	db := facade.DB.Drive()
	if db == nil {
		return nil, errors.New("要分享的内容不存在！")
	}

	switch kind {

	case "article":
		var item Article
		if err := db.Where("id = ? AND status = 1", id).First(&item).Error; err != nil || item.Id <= 0 {
			return nil, errors.New("文章不存在或已下架！")
		}
		return shareCardOf("article", item.Id, item.Title, item.Abstract, firstMedia(item.Covers),
			fmt.Sprintf("/archives/%d", item.Id), item.Uid), nil

	case "page":
		var item Pages
		if err := db.Where("id = ?", id).First(&item).Error; err != nil || item.Id <= 0 {
			return nil, errors.New("页面不存在或已删除！")
		}
		// 页面的 remark 是作者备注，不对外展示，摘要留空
		return shareCardOf("page", item.Id, item.Title, "", "",
			fmt.Sprintf("/page/%d", item.Id), item.Uid), nil

	case "moment":
		var item Moments
		if err := db.Where("id = ? AND status = 1", id).First(&item).Error; err != nil || item.Id <= 0 {
			return nil, errors.New("动态不存在或未发布！")
		}
		text := sharePlainText(item.Content)
		title := text
		if title == "" {
			title = "图片动态"
		}
		return shareCardOf("moment", item.Id, title, text, firstMedia(item.Images),
			fmt.Sprintf("/moments/%d", item.Id), item.Uid), nil

	case "user":
		var item Users
		if err := db.Where("id = ?", id).First(&item).Error; err != nil || item.Id <= 0 {
			return nil, errors.New("用户不存在！")
		}
		url := fmt.Sprintf("/author/%d", item.Id)
		if item.UserNo > 0 {
			// 与前台分享链接同一口径：带 n 前缀的用户号
			url = fmt.Sprintf("/author/n%d", item.UserNo)
		}
		return map[string]any{
			"kind":   "user",
			"id":     item.Id,
			"title":  shareLimit(sharePlainText(item.Nickname), shareCardTitleMax),
			"desc":   shareLimit(sharePlainText(item.Description), shareCardDescMax),
			"cover":  item.Avatar,
			"url":    url,
			"author": "",
		}, nil
	}

	return nil, errors.New("要分享的内容不存在！")
}

// shareCardOf - 文章 / 页面 / 动态的公共卡片结构（补上作者昵称）
func shareCardOf(kind string, id int, title, desc, cover, url string, authorUid int) map[string]any {
	return map[string]any{
		"kind":   kind,
		"id":     id,
		"title":  shareLimit(sharePlainText(title), shareCardTitleMax),
		"desc":   shareLimit(sharePlainText(desc), shareCardDescMax),
		"cover":  strings.TrimSpace(cover),
		"url":    url,
		"author": shareUserName(authorUid),
	}
}

// shareUserName - 卡片上的作者名（查不到就留空，前端不显示这一行）
func shareUserName(uid int) string {
	if uid <= 0 {
		return ""
	}
	var user Users
	if err := facade.DB.Drive().Select("nickname").Where("id = ?", uid).First(&user).Error; err != nil {
		return ""
	}
	return shareLimit(sharePlainText(user.Nickname), 32)
}

// firstMedia - 逗号分隔的多图字段取第一张
//
// 实况图项是「图片::视频」，卡片封面只能取图片那一段
// （与前端 Search / Posts 的 firstImage 同一口径）。
func firstMedia(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	first := strings.Split(value, ",")[0]
	if image, _, exist := strings.Cut(first, "::"); exist {
		first = image
	}
	return strings.TrimSpace(first)
}

// sharePlainText - 去掉 HTML 标签与表情标记，压平成一行文本
//
// 动态正文可能是富文本 / Markdown，卡片里只放纯文本摘要素材；
// 表情是 [emoji:url]，原样塞进摘要会变成一长串链接。
func sharePlainText(value string) string {
	text := shareHTMLTag.ReplaceAllString(value, " ")
	text = shareEmojiTag.ReplaceAllString(text, "")
	text = strings.NewReplacer("*", "", "#", "", "`", "", ">", "", "|", " ").Replace(text)
	text = shareSpaceRuns.ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}

// shareLimit - 按字符数截断（超长补省略号）
func shareLimit(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if limit <= 0 || len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

// shareCardContent - 卡片落库用的 JSON 字符串
func shareCardContent(card map[string]any) string {
	return utils.Json.Encode(card)
}

// ShareCardOf - 解析消息里的卡片 JSON（客户端 / 摘要 / 引用共用）
func ShareCardOf(content string) map[string]any {
	value := utils.Json.Decode(content)
	if card, ok := value.(map[string]any); ok {
		return card
	}
	return nil
}

// ShareCardTitle - 卡片标题（摘要与引用快照用；解析失败给个兜底文案）
func ShareCardTitle(content string) string {
	card := ShareCardOf(content)
	if card == nil {
		return "分享"
	}
	title := shareLimit(sharePlainText(castString(card["title"])), shareCardTitleMax)
	if title == "" {
		return "分享"
	}
	return title
}

// castString - 卡片字段兜底转字符串（JSON 解出来的都是 any）
func castString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprintf("%v", value)
}
