package mock

import (
	"net/http"
	"time"

	"demo/internal/infra/ai/interfaces"

	"demo/internal/infra/ai/tts"
	"log/slog"

	"github.com/gorilla/websocket"
)

// MockTTSClient Mock TTS 实现（用于测试）
type MockTTSClient struct {
	reqID string
}

// NewMockTTSClient 创建 Mock TTS Client
func NewMockTTSClient() *MockTTSClient {
	return &MockTTSClient{}
}

// Init 初始化客户端
func (c *MockTTSClient) Init(params interfaces.TTSClientParams) {
	c.reqID = params.ReqID
}

// GetDialInfo 返回 WebSocket 连接信息（Mock 不需要真实连接）
func (c *MockTTSClient) GetDialInfo() (string, http.Header) {
	return "ws://mock-tts-server", http.Header{}
}

// SetSession 建立会话（Mock 直接返回成功）
func (c *MockTTSClient) SetSession(writeMessage func(message []byte) error, readMessage func() (messageType int, message []byte, err error)) error {
	// Mock: 不需要真实握手
	return nil
}

// GetAcceptMessageType 返回期望的消息类型
func (c *MockTTSClient) GetAcceptMessageType() int {
	return websocket.BinaryMessage
}

// MarshalTextMessage 序列化文本消息
func (c *MockTTSClient) MarshalTextMessage(text string) ([]byte, error) {
	// Mock: 返回文本的字节表示
	return []byte(text), nil
}

// MarshalFinishMessage 序列化结束消息
func (c *MockTTSClient) MarshalFinishMessage() ([]byte, error) {
	// Mock: 返回固定的结束标记
	return []byte("FINISH"), nil
}

// ReceiveMessage 接收并解析消息
func (c *MockTTSClient) ReceiveMessage(message []byte, writeMessage func([]byte) error) ([]byte, bool, error) {
	// Mock: 模拟返回 PCM 音频数据
	// 24kHz, mono, PCM16 格式，约 100ms 的静音数据
	audioDataSize := 24000 * 2 * 100 / 1000 // 24kHz * 2 bytes * 100ms / 1000
	mockAudio := make([]byte, audioDataSize)

	// 模拟延迟
	time.Sleep(50 * time.Millisecond)

	// 检查是否是结束消息
	if string(message) == "FINISH" {
		return nil, true, nil
	}

	return mockAudio, false, nil
}

// RegisterTo 注册到指定的注册表
func RegisterTo(registry *tts.Registry) {
	registry.MustRegister("mock", func(logger *slog.Logger) (interfaces.BaseTTSClient, error) {
		return NewMockTTSClient(), nil
	})
}
