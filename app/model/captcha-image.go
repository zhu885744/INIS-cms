package model

import (
	"bytes"
	crand "crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"strings"
	"time"

	"github.com/spf13/cast"
	"github.com/unti-io/go-utils/utils"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"inis/app/facade"
)

// ============================== 图片字符验证码（与滑块共存） ==============================
//
// 与滑块共用同一套「取题 → 校验」语义，但题目形态不同：
//   - 答案 6 位字符，由服务端随机生成并画成 PNG，前端只需展示图片、回传用户输入的字符；
//   - 校验不区分大小写（统一转大写比较）；
//   - 一次性 / 可复用两种语义与滑块一致，失败 3 次即作废，取题也有 IP 维度限频。
//
// 与滑块的缓存完全隔离：题目 key 用 captcha-image-<token>，限频 key 用
// captcha-image-issue-<ip>，所以切换题型不会让旧滑块的 token 被当成图片题答案。
//
// 图片用标准库 image/png + 仓库已有的 golang.org/x/image/font/basicfont 绘制，
// 不引入任何新的第三方依赖。

const (
	// ImageCaptchaTTL - 题目有效期
	ImageCaptchaTTL = 5 * time.Minute
	// ImageCaptchaMaxFails - 单题最多校验失败次数（达到即作废）
	ImageCaptchaMaxFails = 3
	// imageCaptchaLength - 答案长度固定 6 位
	imageCaptchaLength = 6
	// imageIssueLimit - 同一 IP 每分钟最多取题次数（与滑块一致）
	imageIssueLimit = 20

	// 画布尺寸：basicfont.Face7x13 字宽 7px，6 个字符按 26px 间距排布仍留有余量
	imageCaptchaWidth  = 180
	imageCaptchaHeight = 60
)

const (
	// imageNumberChars - 纯数字模式
	imageNumberChars = "0123456789"
	// imageLetterChars - 纯字母模式：去掉 O / I / L（与 0 / 1 / l 易混）
	imageLetterChars = "ABCDEFGHJKMNPQRSTUVWXYZ"
)

// imageCaptchaKey - 题目缓存键（与滑块隔离）
func imageCaptchaKey(token string) string {
	return "captcha-image-" + token
}

// imageIssueKey - 取题频率计数键
func imageIssueKey(ip string) string {
	return "captcha-image-issue-" + ip
}

// imageChars - 按字符模式返回候选字符集
func imageChars(mode string) string {
	switch NormalizeImageMode(mode) {
	case ImageModeNumber:
		return imageNumberChars
	case ImageModeLetter:
		return imageLetterChars
	default:
		// mixed：数字 + 去易混大写字母。0/1 保留在数字里，但 O/I/L 不在字母里，
		// 因此不会出现「0 和 O 分不清」的情况。
		return imageNumberChars + imageLetterChars
	}
}

// secureIndex - 返回 [0, n) 内的均匀随机下标
//
// 验证码答案属于安全凭据，用 crypto/rand 而不是 math/rand，避免答案可预测。
func secureIndex(n int) int {
	if n <= 0 {
		return 0
	}
	value, err := crand.Int(crand.Reader, big.NewInt(int64(n)))
	if err != nil {
		// 系统熵极端不可用时退回 utils.Rand，保证取题流程不中断
		return utils.Rand.Int(0, n-1)
	}
	return int(value.Int64())
}

// IssueImageCaptcha - 签发一道图片题
//
// ip 用于取题限频；mode 非法时回退 mixed。返回对象严格按前后端契约：
// { type, token, image, expire, mode }。
// 限频 / 绘制失败时返回 { limited, message }（与滑块 IssueSliderCaptcha 口径一致）。
func IssueImageCaptcha(ip, mode string) facade.H {

	// 取题频率限制：防止被刷 token / 爆破字符
	if !utils.Is.Empty(ip) {
		count := cast.ToInt(facade.Cache.Get(imageIssueKey(ip)))
		if count >= imageIssueLimit {
			return facade.H{
				"limited": true,
				"message": "操作过于频繁，请稍后再试！",
			}
		}
		facade.Cache.Set(imageIssueKey(ip), count+1, time.Minute)
	}

	mode = NormalizeImageMode(mode)
	chars := imageChars(mode)

	answer := make([]byte, imageCaptchaLength)
	for i := range answer {
		answer[i] = chars[secureIndex(len(chars))]
	}

	imageData, err := renderImageCaptcha(string(answer))
	if err != nil {
		return facade.H{
			"limited": true,
			"message": "验证码生成失败，请稍后再试！",
		}
	}

	// 复用滑块的 token 生成方式（crypto/rand → 32 位 hex），只换缓存 key 前缀
	token := sliderCaptchaToken()
	facade.Cache.Set(imageCaptchaKey(token), facade.H{
		"answer": string(answer), // 恒为大写（letter/mixed 本身就是大写，number 无大小写）
		"fails":  0,
	}, ImageCaptchaTTL)

	return facade.H{
		"type":   CaptchaTypeImage,
		"token":  token,
		"image":  imageData,
		"expire": time.Now().Add(ImageCaptchaTTL).Unix(),
		"mode":   mode,
	}
}

// VerifyImageCaptcha - 校验图片题结果
//
// reusable=true：通过后保留题目并刷新 TTL（业务失败重试不必换图）；
// reusable=false：通过后立即删除 token（一次性，防重放）。
// 输入统一转大写后比较，因此不区分大小写。
func VerifyImageCaptcha(token, input string, reusable bool) bool {
	if utils.Is.Empty(token) || utils.Is.Empty(input) {
		return false
	}

	key := imageCaptchaKey(token)
	data := facade.Cache.Get(key)
	if utils.Is.Empty(data) {
		return false
	}

	item := cast.ToStringMap(data)
	answer := cast.ToString(item["answer"])
	fails := cast.ToInt(item["fails"])

	// 题目不存在 / 答案缺失 / 错误次数超限：作废
	if utils.Is.Empty(answer) || fails >= ImageCaptchaMaxFails {
		facade.Cache.Del(key)
		return false
	}

	if subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.TrimSpace(input))), []byte(answer)) == 1 {
		if reusable {
			// 可复用：刷新有效期并清零失败计数（与滑块 Reusable 一致）
			facade.Cache.Set(key, facade.H{"answer": answer, "fails": 0}, ImageCaptchaTTL)
		} else {
			facade.Cache.Del(key)
		}
		return true
	}

	// 失败计数达到 3 次即删题，必须重新取题
	if fails+1 >= ImageCaptchaMaxFails {
		facade.Cache.Del(key)
		return false
	}
	facade.Cache.Set(key, facade.H{"answer": answer, "fails": fails + 1}, time.Minute)
	return false
}

// renderImageCaptcha - 把答案画成 PNG 并返回 data URL
func renderImageCaptcha(answer string) (string, error) {
	img := image.NewRGBA(image.Rect(0, 0, imageCaptchaWidth, imageCaptchaHeight))
	background := color.RGBA{R: 248, G: 250, B: 252, A: 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{background}, image.Point{}, draw.Src)

	// 干扰线：随机端点、随机灰度
	for i := 0; i < 6; i++ {
		shade := uint8(120 + secureIndex(100))
		lineColor := color.RGBA{R: shade, G: shade, B: shade, A: 255}
		drawLine(img,
			secureIndex(imageCaptchaWidth), secureIndex(imageCaptchaHeight),
			secureIndex(imageCaptchaWidth), secureIndex(imageCaptchaHeight),
			lineColor)
	}

	// 噪点：随机散点，进一步降低纯色背景的可分割性
	for i := 0; i < 160; i++ {
		shade := uint8(60 + secureIndex(120))
		img.Set(secureIndex(imageCaptchaWidth), secureIndex(imageCaptchaHeight),
			color.RGBA{R: shade, G: shade, B: shade, A: 255})
	}

	// 字符：每个字符独立颜色 + 轻微纵向错位
	for index, char := range answer {
		drawer := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(color.RGBA{R: uint8(secureIndex(90)), G: uint8(secureIndex(90)), B: uint8(secureIndex(120)), A: 255}),
			Face: basicfont.Face7x13,
			Dot:  fixed.P(18+index*26, 38+secureIndex(9)),
		}
		drawer.DrawString(string(char))
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes()), nil
}

// drawLine - 简单线性插值画线（仅用于干扰，不需要抗锯齿）
func drawLine(img *image.RGBA, x1, y1, x2, y2 int, c color.RGBA) {
	steps := absInt(x2 - x1)
	if vertical := absInt(y2 - y1); vertical > steps {
		steps = vertical
	}
	if steps == 0 {
		img.Set(x1, y1, c)
		return
	}
	for i := 0; i <= steps; i++ {
		img.Set(x1+(x2-x1)*i/steps, y1+(y2-y1)*i/steps, c)
	}
}

// absInt - 整数绝对值
func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
