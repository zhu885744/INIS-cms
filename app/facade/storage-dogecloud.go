package facade

/**
 * 多吉云存储（DogeCloud OSS）
 *
 * 多吉云的云存储底层是 S3 兼容接口，但访问凭据不能用固定密钥：
 *   - 先用永久 AccessKey / SecretKey 调 `/auth/tmp_token.json`（HMAC-SHA1 签名）换三段式临时密钥；
 *   - 响应里同时返回底层 `s3Bucket`、`s3Endpoint`（这两个值可能会变，不能写死在配置里）；
 *   - 临时密钥最长 2 小时有效，这里按 `ExpiredAt` 缓存并提前 5 分钟刷新；
 *   - 再用 AWS S3 SDK（虚拟主机寻址）上传 / 删除。
 *
 * 配置项（config/storage.toml 的 [dogecloud] 段）：
 *   access_key / secret_key  多吉云永久密钥（用户中心 → 密钥管理）
 *   bucket                   存储空间名称（控制台空间管理中的名称，不是 s3Bucket）
 *   domain                   绑定的 CDN 加速域名（多吉云需绑定域名才能访问文件，可留空）
 *   path / dir_rule / file_rule  对象键前缀与上传命名规则
 *
 * API 文档：https://docs.dogecloud.com/oss/api-tmp-token
 * 服务端 SDK：https://docs.dogecloud.com/oss/sdk-full-go
 */

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/spf13/cast"
)

const (
	// DogeCloud TmpToken 接口地址与签名路径
	dogeCloudTmpTokenPath = "/auth/tmp_token.json"
	// DogeCloud 临时密钥默认有效期 2 小时，提前 5 分钟刷新，避免临界时刻用到将过期的密钥
	dogeCloudRefreshAhead = 5 * 60
	// 临时密钥接口请求频率有限（80000 次/天），这里给请求本身留 15 秒超时
	dogeCloudAPITimeout = 15 * time.Second
	// 对象上传超时（文件上限默认 50MB）
	dogeCloudUploadTimeout = 3 * time.Minute
	// 删除等管理操作超时
	dogeCloudManageTimeout = 30 * time.Second
)

// 便于测试替换：dogeCloudAPIBaseURL / dogeCloudHTTPClient
var (
	dogeCloudAPIBaseURL = "https://api.dogecloud.com"
	dogeCloudHTTPClient = &http.Client{Timeout: dogeCloudAPITimeout}
)

// dogeCloudCredentials 临时密钥（三段式）
type dogeCloudCredentials struct {
	AccessKeyID     string `json:"accessKeyId"`
	SecretAccessKey string `json:"secretAccessKey"`
	SessionToken    string `json:"sessionToken"`
}

// dogeCloudBucketInfo 存储空间对应的底层 S3 信息
type dogeCloudBucketInfo struct {
	Name       string `json:"name"`
	S3Bucket   string `json:"s3Bucket"`
	S3Endpoint string `json:"s3Endpoint"`
}

// dogeCloudTmpToken 调用 /auth/tmp_token.json 后解析出的数据结构
type dogeCloudTmpToken struct {
	Credentials dogeCloudCredentials
	ExpiredAt   int64
	Buckets     []dogeCloudBucketInfo
}

type dogeCloudTmpTokenResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Credentials dogeCloudCredentials  `json:"Credentials"`
		ExpiredAt   int64                 `json:"ExpiredAt"`
		Buckets     []dogeCloudBucketInfo `json:"Buckets"`
	} `json:"data"`
}

// dogeCloudSign 计算多吉云 API 签名
//
// signStr = apiPath + "\n" + body
// sign    = hex(HMAC-SHA1(secretKey, signStr))
// Authorization: TOKEN <accessKey>:<sign>
func dogeCloudSign(apiPath, body, secretKey string) string {
	mac := hmac.New(sha1.New, []byte(secretKey))
	mac.Write([]byte(apiPath + "\n" + body))
	return hex.EncodeToString(mac.Sum(nil))
}

// dogeCloudToml 读取多吉云配置项（配置未就绪时返回空，避免空指针）
func dogeCloudToml(key string) string {
	if StorageToml == nil {
		return ""
	}
	return strings.TrimSpace(cast.ToString(StorageToml.Get(key)))
}

// DogeCloudDomain 多吉云存储的访问域名
//
// 多吉云需要绑定 CDN 加速域名后才能访问存储空间内的文件，所以这里没有可用的默认域名：
// 未配置时返回空串，上传时 full_url 会写入 {{dogecloud}} 模板，之后补上域名历史地址会自动跟随。
// 填了裸域名（如 cdn.example.com）会自动补 https://。
func DogeCloudDomain() string {
	domain := dogeCloudToml("dogecloud.domain")
	if domain == "" || strings.Contains(domain, "{{") {
		return ""
	}
	if !strings.Contains(domain, "://") {
		domain = "https://" + domain
	}
	return strings.TrimRight(domain, "/")
}

// dogeCloudNormalizeEndpoint 规范化 s3Endpoint（补协议、去尾斜杠）
func dogeCloudNormalizeEndpoint(endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return ""
	}
	lower := strings.ToLower(endpoint)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		endpoint = "https://" + endpoint
	}
	return strings.TrimRight(endpoint, "/")
}

// dogeCloudRequestTmpToken 获取临时密钥与底层 Bucket 信息
//
// 服务端管理使用 channel = OSS_FULL，scopes 限定到当前配置的存储空间名称。
func dogeCloudRequestTmpToken(accessKey, secretKey, space string) (*dogeCloudTmpToken, error) {

	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	space = strings.TrimSpace(space)

	if accessKey == "" {
		return nil, errors.New("多吉云 AccessKey 不能为空！")
	}
	if secretKey == "" {
		return nil, errors.New("多吉云 SecretKey 不能为空！")
	}
	if space == "" {
		return nil, errors.New("多吉云存储空间名称不能为空！")
	}

	bodyBytes, err := json.Marshal(struct {
		Channel string   `json:"channel"`
		Scopes  []string `json:"scopes"`
	}{
		Channel: "OSS_FULL",
		Scopes:  []string{space},
	})
	if err != nil {
		return nil, fmt.Errorf("构造多吉云请求参数失败：%v", err)
	}

	body := string(bodyBytes)
	sign := dogeCloudSign(dogeCloudTmpTokenPath, body, secretKey)

	req, err := http.NewRequest(http.MethodPost, dogeCloudAPIBaseURL+dogeCloudTmpTokenPath, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("构造多吉云请求失败：%v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "TOKEN "+accessKey+":"+sign)

	resp, err := dogeCloudHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求多吉云 API 失败：%v", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("读取多吉云 API 响应失败：%v", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("多吉云 API HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed dogeCloudTmpTokenResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("解析多吉云 API 响应失败：%v", err)
	}
	if parsed.Code != 200 {
		msg := strings.TrimSpace(parsed.Msg)
		if msg == "" {
			msg = "未知错误"
		}
		return nil, fmt.Errorf("多吉云 API 返回错误（%d）：%s", parsed.Code, msg)
	}
	if parsed.Data.Credentials.AccessKeyID == "" || parsed.Data.Credentials.SecretAccessKey == "" || parsed.Data.Credentials.SessionToken == "" {
		return nil, errors.New("多吉云 API 未返回有效的临时密钥！")
	}
	if len(parsed.Data.Buckets) == 0 {
		return nil, errors.New("多吉云 API 未返回存储空间信息！")
	}

	token := &dogeCloudTmpToken{
		Credentials: parsed.Data.Credentials,
		ExpiredAt:   parsed.Data.ExpiredAt,
		Buckets:     parsed.Data.Buckets,
	}
	if token.ExpiredAt <= 0 {
		// 响应没带 ExpiredAt 时按默认 2 小时兜底
		token.ExpiredAt = time.Now().Add(2 * time.Hour).Unix()
	}
	return token, nil
}

// bucketInfo 取出当前配置的存储空间对应的底层 S3 信息
func (this *dogeCloudTmpToken) bucketInfo(space string) (*dogeCloudBucketInfo, error) {
	for i := range this.Buckets {
		if this.Buckets[i].Name == space {
			return &this.Buckets[i], nil
		}
	}
	// 有些响应可能不带 name，只有一个空间时直接取第一个
	if len(this.Buckets) == 1 {
		return &this.Buckets[0], nil
	}
	return nil, fmt.Errorf("未在临时密钥响应中找到存储空间：%s", space)
}

// newDogeCloudS3Client 用临时密钥初始化 S3 客户端
//
// 多吉云存储仅支持 Virtual Hosted Style（不支持 Path Style），因此 UsePathStyle 必须为 false；
// 同时把请求/响应校验和改成 when_required，避免 S3 SDK 默认附加的
// x-amz-checksum-* / aws-chunked 编码在第三方 S3 实现上不被支持。
func newDogeCloudS3Client(endpoint string, creds dogeCloudCredentials) *s3.Client {

	provider := aws.CredentialsProviderFunc(func(ctx context.Context) (aws.Credentials, error) {
		return aws.Credentials{
			AccessKeyID:     creds.AccessKeyID,
			SecretAccessKey: creds.SecretAccessKey,
			SessionToken:    creds.SessionToken,
			Source:          "DogeCloudTmpToken",
		}, nil
	})

	return s3.New(s3.Options{
		Region:                     "automatic",
		BaseEndpoint:               aws.String(endpoint),
		Credentials:                provider,
		HTTPClient:                 &http.Client{Timeout: dogeCloudUploadTimeout},
		UsePathStyle:               false,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		APIOptions:                 []func(*middleware.Stack) error{dogeCloudContentMD5Middleware},
	})
}

// dogeCloudContentMD5Middleware - 给 S3 请求补 Content-MD5 头
//
// 新版 AWS SDK v2 已移除 DeleteObjectsInput.ContentMD5，默认只发 CRC32 校验头；
// 但多吉云的 S3 网关强制要求 DeleteObjects 携带 Content-MD5，否则报
// 400 InvalidRequest: Missing required header for this request: Content-MD5。
// 在签名（Finalize）之前对序列化后的请求体算一次 MD5 并写回请求头，
// 这样 SigV4 也会把它纳入签名。
func dogeCloudContentMD5Middleware(stack *middleware.Stack) error {
	return stack.Build.Add(
		middleware.BuildMiddlewareFunc("DogeCloudContentMD5",
			func(ctx context.Context, in middleware.BuildInput, next middleware.BuildHandler) (middleware.BuildOutput, middleware.Metadata, error) {
				req, ok := in.Request.(*smithyhttp.Request)
				if ok && req.GetStream() != nil {
					body, err := io.ReadAll(req.GetStream())
					if err != nil {
						return middleware.BuildOutput{}, middleware.Metadata{}, err
					}
					if len(body) > 0 {
						sum := md5.Sum(body)
						req.Header.Set("Content-MD5", base64.StdEncoding.EncodeToString(sum[:]))
						if cloned, err := req.SetStream(bytes.NewReader(body)); err == nil {
							in.Request = cloned
						}
					}
				}
				return next.HandleBuild(ctx, in)
			}),
		middleware.After,
	)
}

// DogeCloudTestConnection 测试多吉云存储连接（后台「测试连接」用）
//
// 依次验证：临时密钥接口是否可用、存储空间是否存在、S3 列表权限是否正常。
func DogeCloudTestConnection(accessKey, secretKey, space string) error {

	token, err := dogeCloudRequestTmpToken(accessKey, secretKey, space)
	if err != nil {
		return err
	}

	info, err := token.bucketInfo(strings.TrimSpace(space))
	if err != nil {
		return err
	}
	endpoint := dogeCloudNormalizeEndpoint(info.S3Endpoint)
	if strings.TrimSpace(info.S3Bucket) == "" || endpoint == "" {
		return errors.New("多吉云返回的存储空间 S3 参数不完整！")
	}

	client := newDogeCloudS3Client(endpoint, token.Credentials)

	ctx, cancel := context.WithTimeout(context.Background(), dogeCloudManageTimeout)
	defer cancel()

	if _, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket:  aws.String(info.S3Bucket),
		MaxKeys: aws.Int32(1),
	}); err != nil {
		return fmt.Errorf("S3 访问失败：%v", err)
	}

	return nil
}

// =================================== 多吉云存储 - 开始 ===================================

// DogeCloudStruct 多吉云存储
type DogeCloudStruct struct {
	mu sync.Mutex

	accessKey string
	secretKey string
	space     string

	// 临时密钥缓存与对应的 S3 客户端（过期前 5 分钟自动刷新）
	client   *s3.Client
	s3Bucket string
	endpoint string
	expireAt int64
}

// init 初始化多吉云存储配置
func (this *DogeCloudStruct) init() {

	this.mu.Lock()
	defer this.mu.Unlock()

	this.accessKey = dogeCloudToml("dogecloud.access_key")
	this.secretKey = dogeCloudToml("dogecloud.secret_key")
	this.space = dogeCloudToml("dogecloud.bucket")

	// 配置变更后旧临时密钥 / 客户端作废
	this.client = nil
	this.s3Bucket = ""
	this.endpoint = ""
	this.expireAt = 0

	if this.space == "" {
		Log.Warn(map[string]any{"bucket": this.space}, "多吉云存储空间未配置，多吉云存储不可用")
		return
	}
	if this.accessKey == "" || this.secretKey == "" {
		Log.Warn(map[string]any{"bucket": this.space}, "多吉云 AccessKey / SecretKey 未配置，多吉云存储不可用")
	}
}

// s3Client 获取可用的 S3 客户端（临时密钥缺失或快过期时自动刷新）
func (this *DogeCloudStruct) s3Client() (*s3.Client, string, error) {

	this.mu.Lock()
	defer this.mu.Unlock()

	if this.accessKey == "" || this.secretKey == "" || this.space == "" {
		return nil, "", errors.New("多吉云存储未配置，请检查 access_key / secret_key / bucket")
	}

	now := time.Now().Unix()
	if this.client != nil && this.s3Bucket != "" && this.endpoint != "" && this.expireAt > now+dogeCloudRefreshAhead {
		return this.client, this.s3Bucket, nil
	}

	token, err := dogeCloudRequestTmpToken(this.accessKey, this.secretKey, this.space)
	if err != nil {
		return nil, "", err
	}

	info, err := token.bucketInfo(this.space)
	if err != nil {
		return nil, "", err
	}
	endpoint := dogeCloudNormalizeEndpoint(info.S3Endpoint)
	if strings.TrimSpace(info.S3Bucket) == "" || endpoint == "" {
		return nil, "", errors.New("多吉云返回的存储空间 S3 参数不完整，请检查存储空间名称！")
	}

	this.client = newDogeCloudS3Client(endpoint, token.Credentials)
	this.s3Bucket = info.S3Bucket
	this.endpoint = endpoint
	this.expireAt = token.ExpiredAt

	return this.client, this.s3Bucket, nil
}

// isDogeCloudNotFound 判断对象不存在的错误（删除幂等用）
func isDogeCloudNotFound(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NotFound", "NoSuchKey", "404":
			return true
		}
	}
	return false
}

// Upload - 上传文件
func (this *DogeCloudStruct) Upload(key string, reader io.Reader) (result *StorageResponse) {

	result = &StorageResponse{}

	defer func() {
		if err := recover(); err != nil {
			result.Error = fmt.Errorf("多吉云存储上传异常：%v", err)
			Log.Error(map[string]any{
				"error": err,
				"key":   key,
				"stack": string(debug.Stack()),
			}, "多吉云存储上传 panic 已被兜底（请检查 SDK 用法 / 配置）")
		}
	}()

	client, bucket, err := this.s3Client()
	if err != nil {
		result.Error = err
		return
	}

	key = NormalizeStorageKey(key)
	if key == "" {
		result.Error = errors.New("对象键不能为空！")
		return
	}

	// 归一化成可获取长度的 reader（附件上传传进来的多为 io.TeeReader），
	// 同时带上 ContentLength，避免依赖 chunked 传输
	body, size, cleanup, err := storageUploadBody(reader)
	defer cleanup()
	if err != nil {
		result.Error = err
		return
	}

	input := &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   body,
	}
	if size > 0 {
		input.ContentLength = aws.Int64(size)
	}
	if contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(key))); contentType != "" {
		input.ContentType = aws.String(contentType)
	}

	ctx, cancel := context.WithTimeout(context.Background(), dogeCloudUploadTimeout)
	defer cancel()

	if _, err := client.PutObject(ctx, input); err != nil {
		result.Error = err
		return
	}

	if domain := DogeCloudDomain(); domain != "" {
		result.Domain = domain
	} else {
		result.Domain = "{{dogecloud}}"
	}
	result.Path = "/" + key

	return
}

// Path - 多吉云存储位置 - 按命名规则生成对象键
//
// 目录与文件名都来自 config/storage.toml 的 [dogecloud] 段（dir_rule / file_rule，
// 见 storage-rule.go），dogecloud.path 是固定前缀。
func (this *DogeCloudStruct) Path(ctx StorageRuleContext) string {

	values := NewStorageRuleValues(ctx)

	dir := values.Apply(StorageRule(StorageModeDogeCloud, StorageRuleDir))
	name := values.Apply(StorageRule(StorageModeDogeCloud, StorageRuleFile))

	return StorageObjectKey(
		dogeCloudToml("dogecloud.path"),
		dir,
		StorageNameWithExt(name, ctx.Ext),
	)
}

// Delete - 删除单个对象（对象不存在视为删除成功，保持幂等）
func (this *DogeCloudStruct) Delete(key string) error {

	client, bucket, err := this.s3Client()
	if err != nil {
		return err
	}

	key = NormalizeStorageKey(key)
	if key == "" {
		return errors.New("对象键不能为空！")
	}

	ctx, cancel := context.WithTimeout(context.Background(), dogeCloudManageTimeout)
	defer cancel()

	_, err = client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil && isDogeCloudNotFound(err) {
		return nil
	}

	return err
}

// DeleteMulti - 批量删除对象（按 500 个一批，S3 DeleteObjects 单请求上限 1000）
//
// Quiet 模式只返回失败对象；存在失败时返回错误（调用方据此保留对应记录），
// 避免「以为删掉了、其实还在」的静默失败。
func (this *DogeCloudStruct) DeleteMulti(keys []string) error {

	client, bucket, err := this.s3Client()
	if err != nil {
		return err
	}

	list := make([]string, 0, len(keys))
	for _, key := range keys {
		if key = NormalizeStorageKey(key); key != "" {
			list = append(list, key)
		}
	}
	if len(list) == 0 {
		return nil
	}

	var failed []string

	for start := 0; start < len(list); start += storageDeleteBatch {
		end := start + storageDeleteBatch
		if end > len(list) {
			end = len(list)
		}
		batch := list[start:end]

		objects := make([]types.ObjectIdentifier, 0, len(batch))
		for _, key := range batch {
			objects = append(objects, types.ObjectIdentifier{Key: aws.String(key)})
		}

		ctx, cancel := context.WithTimeout(context.Background(), dogeCloudManageTimeout)
		result, err := client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(bucket),
			Delete: &types.Delete{
				Objects: objects,
				Quiet:   aws.Bool(true),
			},
		})
		cancel()

		if err != nil {
			// 批量接口受网关兼容性影响时，退回逐个 DeleteObject（幂等、同样能删干净）
			Log.Error(map[string]any{"error": err.Error(), "count": len(batch), "first": batch[0]}, "多吉云存储批量删除对象失败，尝试逐个删除")
			for _, key := range batch {
				if singleErr := this.Delete(key); singleErr != nil {
					failed = append(failed, key)
					Log.Error(map[string]any{"error": singleErr.Error(), "key": key}, "多吉云存储逐个删除对象失败")
				}
			}
			continue
		}

		if result != nil {
			for _, item := range result.Errors {
				key := ""
				if item.Key != nil {
					key = *item.Key
				}
				if key == "" {
					key = "未知"
				}
				failed = append(failed, key)
				Log.Error(map[string]any{
					"key":     key,
					"code":    aws.ToString(item.Code),
					"message": aws.ToString(item.Message),
				}, "多吉云存储删除对象失败")
			}
		}
	}

	if len(failed) > 0 {
		return fmt.Errorf("多吉云存储有 %d/%d 个对象删除失败（首个：%s）", len(failed), len(list), failed[0])
	}

	return nil
}
