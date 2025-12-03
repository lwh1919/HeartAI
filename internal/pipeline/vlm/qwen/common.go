package qwen

import (
	"errors"
	"net/http"
)

const (
	mimeTypeJPEG = "image/jpeg"
	mimeTypePNG  = "image/png"
	mimeTypeWebP = "image/webp"
	mimeTypeGIF  = "image/gif"
)

// detectImageMimeType 检测图片的 MIME 类型
// 通过读取文件头（magic number）判断格式
func detectImageMimeType(data []byte) (string, error) {
	// 至少需要 12 字节来判断大部分格式
	if len(data) < 12 {
		return "", errors.New("image data too short to detect MIME type")
	}

	// JPEG: FF D8 FF
	if data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return mimeTypeJPEG, nil
	}

	// PNG: 89 50 4E 47 0D 0A 1A 0A
	if data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4E && data[3] == 0x47 {
		return mimeTypePNG, nil
	}

	// WebP: RIFF ... WEBP
	if len(data) >= 12 &&
		data[0] == 0x52 && data[1] == 0x49 && data[2] == 0x46 && data[3] == 0x46 &&
		data[8] == 0x57 && data[9] == 0x45 && data[10] == 0x42 && data[11] == 0x50 {
		return mimeTypeWebP, nil
	}

	// GIF: GIF87a 或 GIF89a
	if len(data) >= 6 &&
		data[0] == 0x47 && data[1] == 0x49 && data[2] == 0x46 &&
		data[3] == 0x38 && (data[4] == 0x37 || data[4] == 0x39) && data[5] == 0x61 {
		return mimeTypeGIF, nil
	}

	// 使用 http.DetectContentType 作为 fallback
	contentType := http.DetectContentType(data)
	if contentType != "application/octet-stream" {
		return contentType, nil
	}

	return "", errors.New("unable to detect image type")
}
