package storage

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"time"

	"github.com/tencentyun/cos-go-sdk-v5"
)

// COSClient 腾讯云 COS 客户端
type COSClient struct {
	client  *cos.Client
	baseURL string
	logger  *slog.Logger
}

// NewCOSClient 从环境变量创建 COS 客户端
func NewCOSClient(logger *slog.Logger) (*COSClient, error) {
	secretID := os.Getenv("COS_SECRET_ID")
	secretKey := os.Getenv("COS_SECRET_KEY")
	region := os.Getenv("COS_REGION")
	bucketName := os.Getenv("COS_BUCKET")

	if secretID == "" || secretKey == "" || region == "" || bucketName == "" {
		return nil, fmt.Errorf("COS configuration incomplete: check COS_SECRET_ID, COS_SECRET_KEY, COS_REGION, COS_BUCKET")
	}

	// 构造 Bucket URL
	bucketURL := fmt.Sprintf("https://%s.cos.%s.myqcloud.com", bucketName, region)
	u, err := url.Parse(bucketURL)
	if err != nil {
		return nil, fmt.Errorf("invalid bucket URL: %w", err)
	}

	// 创建 COS 客户端
	b := &cos.BaseURL{BucketURL: u}
	client := cos.NewClient(b, &http.Client{
		Transport: &cos.AuthorizationTransport{
			SecretID:  secretID,
			SecretKey: secretKey,
		},
		Timeout: 30 * time.Second,
	})

	logger.Info("COS client created",
		slog.String("region", region),
		slog.String("bucket", bucketName))

	return &COSClient{
		client:  client,
		baseURL: bucketURL,
		logger:  logger,
	}, nil
}

// UploadAudio 上传音频文件到 COS
// 返回公网可访问的 URL
func (c *COSClient) UploadAudio(ctx context.Context, audio []byte, filename string) (string, error) {
	// 生成对象路径（按日期分目录）
	date := time.Now().Format("2006-01-02")
	objectKey := path.Join("audio", date, filename)

	c.logger.Debug("Uploading audio to COS",
		slog.String("key", objectKey),
		slog.Int("size", len(audio)))

	// 上传文件（设置公共读权限）
	opt := &cos.ObjectPutOptions{
		ACLHeaderOptions: &cos.ACLHeaderOptions{
			XCosACL: "public-read", // 设置为公共读
		},
	}

	_, err := c.client.Object.Put(ctx, objectKey, bytes.NewReader(audio), opt)
	if err != nil {
		return "", fmt.Errorf("failed to upload to COS: %w", err)
	}

	// 构造公网访问 URL
	publicURL := fmt.Sprintf("%s/%s", c.baseURL, objectKey)

	c.logger.Info("Audio uploaded to COS",
		slog.String("url", publicURL))

	return publicURL, nil
}

// UploadImage 上传图片文件到 COS
// 返回公网可访问的 URL
func (c *COSClient) UploadImage(ctx context.Context, imageData []byte, filename string) (string, error) {
	// 生成对象路径（按日期分目录）
	date := time.Now().Format("2006-01-02")
	objectKey := path.Join("images", date, filename)

	c.logger.Debug("Uploading image to COS",
		slog.String("key", objectKey),
		slog.Int("size", len(imageData)))

	// 上传文件（设置公共读权限）
	opt := &cos.ObjectPutOptions{
		ACLHeaderOptions: &cos.ACLHeaderOptions{
			XCosACL: "public-read", // 设置为公共读
		},
	}

	_, err := c.client.Object.Put(ctx, objectKey, bytes.NewReader(imageData), opt)
	if err != nil {
		return "", fmt.Errorf("failed to upload image to COS: %w", err)
	}

	// 构造公网访问 URL
	publicURL := fmt.Sprintf("%s/%s", c.baseURL, objectKey)

	c.logger.Info("Image uploaded to COS",
		slog.String("url", publicURL))

	return publicURL, nil
}

// DeleteAudio 删除 COS 上的音频文件
func (c *COSClient) DeleteAudio(ctx context.Context, objectKey string) error {
	_, err := c.client.Object.Delete(ctx, objectKey, nil)
	if err != nil {
		return fmt.Errorf("failed to delete from COS: %w", err)
	}

	c.logger.Debug("Audio deleted from COS",
		slog.String("key", objectKey))

	return nil
}
