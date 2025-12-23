package storage

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	sts "github.com/tencentyun/qcloud-cos-sts-sdk/go"
)

// STSClient 腾讯云 STS 客户端（使用专门的 COS STS SDK）
type STSClient struct {
	client    *sts.Client
	accountID string
	bucket    string
	region    string
	bucketURL string
	logger    *slog.Logger
}

// STSCredentials STS 临时凭证
type STSCredentials struct {
	TmpSecretID  string
	TmpSecretKey string
	SessionToken string
	ExpiredTime  int64
	Bucket       string
	Region       string
	BucketURL    string
}

// NewSTSClient 从环境变量创建 STS 客户端
func NewSTSClient(logger *slog.Logger) (*STSClient, error) {
	secretID := os.Getenv("COS_SECRET_ID")
	secretKey := os.Getenv("COS_SECRET_KEY")
	region := os.Getenv("COS_REGION")
	bucket := os.Getenv("COS_BUCKET")
	accountID := os.Getenv("COS_ACCOUNT_ID")

	if secretID == "" || secretKey == "" || region == "" || bucket == "" {
		return nil, fmt.Errorf("STS configuration incomplete: check COS_SECRET_ID, COS_SECRET_KEY, COS_REGION, COS_BUCKET")
	}

	// 如果没有配置 AccountID，尝试从 bucket 名称中提取
	// bucket 格式通常是 bucketname-appid，例如 mybucket-1367610291
	if accountID == "" {
		// 尝试从环境变量获取，如果没有则留空（后面会使用通配符）
		accountID = os.Getenv("COS_APPID")
	}

	// 使用专门的 COS STS SDK
	client := sts.NewClient(secretID, secretKey, nil)

	// 构造 Bucket URL
	bucketURL := fmt.Sprintf("https://%s.cos.%s.myqcloud.com", bucket, region)

	logger.Info("STS client created",
		slog.String("region", region),
		slog.String("bucket", bucket),
		slog.String("account_id", accountID))

	return &STSClient{
		client:    client,
		accountID: accountID,
		bucket:    bucket,
		region:    region,
		bucketURL: bucketURL,
		logger:    logger,
	}, nil
}

// GetUploadCredentials 获取用于上传音频和图片的临时凭证
func (c *STSClient) GetUploadCredentials(ctx context.Context) (*STSCredentials, error) {
	// 构建资源 ARN，同时支持音频和图片
	// 格式：qcs::cos:region:uid/appid:bucketname-appid/path
	var audioResourceArn, imageResourceArn string
	if c.accountID != "" {
		audioResourceArn = fmt.Sprintf(
			"qcs::cos:%s:uid/%s:%s/audio/*",
			c.region,
			c.accountID,
			c.bucket,
		)
		imageResourceArn = fmt.Sprintf(
			"qcs::cos:%s:uid/%s:%s/images/*",
			c.region,
			c.accountID,
			c.bucket,
		)
	} else {
		// 如果没有 accountID，使用通配符（不推荐用于生产环境）
		audioResourceArn = fmt.Sprintf(
			"qcs::cos:%s:uid/*:%s/audio/*",
			c.region,
			c.bucket,
		)
		imageResourceArn = fmt.Sprintf(
			"qcs::cos:%s:uid/*:%s/images/*",
			c.region,
			c.bucket,
		)
	}

	c.logger.DebugContext(ctx, "Building STS policy",
		slog.String("audio_resource_arn", audioResourceArn),
		slog.String("image_resource_arn", imageResourceArn))

	// 使用 COS STS SDK 的策略格式
	opt := &sts.CredentialOptions{
		DurationSeconds: int64(1800), // 30 分钟
		Region:          c.region,
		Policy: &sts.CredentialPolicy{
			Statement: []sts.CredentialPolicyStatement{
				{
					Action: []string{
						// 简单上传
						"name/cos:PostObject",
						"name/cos:PutObject",
						// 分片上传（大文件需要）
						"name/cos:InitiateMultipartUpload",
						"name/cos:ListMultipartUploads",
						"name/cos:ListParts",
						"name/cos:UploadPart",
						"name/cos:CompleteMultipartUpload",
					},
					Effect: "allow",
					Resource: []string{
						audioResourceArn,
						imageResourceArn,
					},
				},
			},
		},
	}

	// 向腾讯云 STS 请求临时凭证
	result, err := c.client.GetCredential(opt)
	if err != nil {
		return nil, fmt.Errorf("failed to get STS credentials: %w", err)
	}

	// 解析过期时间（RFC3339 格式）
	expiration, err := time.Parse(time.RFC3339, result.Expiration)
	if err != nil {
		// 如果解析失败，使用当前时间 + 30 分钟作为过期时间
		c.logger.WarnContext(ctx, "Failed to parse expiration time, using default",
			slog.String("expiration", result.Expiration),
			slog.String("error", err.Error()))
		expiration = time.Now().Add(30 * time.Minute)
	}

	c.logger.InfoContext(ctx, "STS credentials generated",
		slog.String("tmp_secret_id", result.Credentials.TmpSecretID),
		slog.Time("expired_time", expiration))

	return &STSCredentials{
		TmpSecretID:  result.Credentials.TmpSecretID,
		TmpSecretKey: result.Credentials.TmpSecretKey,
		SessionToken: result.Credentials.SessionToken,
		ExpiredTime:  expiration.Unix(),
		Bucket:       c.bucket,
		Region:       c.region,
		BucketURL:    c.bucketURL,
	}, nil
}

// GetUploadCredentialsForUser 获取用于特定用户的上传凭证（可选的扩展方法）
func (c *STSClient) GetUploadCredentialsForUser(ctx context.Context, userID string) (*STSCredentials, error) {
	// 构建用户专属资源 ARN
	var resourceArn string
	if c.accountID != "" {
		resourceArn = fmt.Sprintf(
			"qcs::cos:%s:uid/%s:%s/audio/%s/*",
			c.region,
			c.accountID,
			c.bucket,
			userID,
		)
	} else {
		resourceArn = fmt.Sprintf(
			"qcs::cos:%s:uid/*:%s/audio/%s/*",
			c.region,
			c.bucket,
			userID,
		)
	}

	opt := &sts.CredentialOptions{
		DurationSeconds: int64(1800),
		Region:          c.region,
		Policy: &sts.CredentialPolicy{
			Statement: []sts.CredentialPolicyStatement{
				{
					Action: []string{
						"name/cos:PostObject",
						"name/cos:PutObject",
						"name/cos:InitiateMultipartUpload",
						"name/cos:ListMultipartUploads",
						"name/cos:ListParts",
						"name/cos:UploadPart",
						"name/cos:CompleteMultipartUpload",
					},
					Effect: "allow",
					Resource: []string{
						resourceArn,
					},
				},
			},
		},
	}

	result, err := c.client.GetCredential(opt)
	if err != nil {
		return nil, fmt.Errorf("failed to get STS credentials: %w", err)
	}

	expiration, err := time.Parse(time.RFC3339, result.Expiration)
	if err != nil {
		expiration = time.Now().Add(30 * time.Minute)
	}

	c.logger.InfoContext(ctx, "User-specific STS credentials generated",
		slog.String("user_id", userID),
		slog.String("tmp_secret_id", result.Credentials.TmpSecretID),
		slog.Time("expired_time", expiration))

	return &STSCredentials{
		TmpSecretID:  result.Credentials.TmpSecretID,
		TmpSecretKey: result.Credentials.TmpSecretKey,
		SessionToken: result.Credentials.SessionToken,
		ExpiredTime:  expiration.Unix(),
		Bucket:       c.bucket,
		Region:       c.region,
		BucketURL:    c.bucketURL,
	}, nil
}
