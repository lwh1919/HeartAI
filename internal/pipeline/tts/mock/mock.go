package mock

import (
	"context"
	"time"

	"demo/internal/pipeline/interfaces"
)

// MockTTSClient Mock 文本转语音实现
type MockTTSClient struct {
	ctx          context.Context
	reqID        string
	responseChan chan interfaces.TTSResponse
	textQueue    chan string
}

// NewMockTTSClient 创建 Mock TTS Client
func NewMockTTSClient() *MockTTSClient {
	return &MockTTSClient{}
}

// Init 初始化客户端
func (c *MockTTSClient) Init(params interfaces.TTSClientParams) {
	c.ctx = params.Ctx
	c.reqID = params.ReqID
	c.textQueue = make(chan string, 10)
}

// Connect 建立连接并准备接收文本
func (c *MockTTSClient) Connect(responseChan chan interfaces.TTSResponse, ready chan bool) {
	c.responseChan = responseChan

	go func() {
		// 模拟连接延迟
		time.Sleep(50 * time.Millisecond)
		
		// 发送就绪信号
		ready <- true

		// 处理文本队列
		for {
			select {
			case <-c.ctx.Done():
				c.responseChan <- interfaces.TTSResponse{
					Error: c.ctx.Err(),
				}
				return
			case _, ok := <-c.textQueue:
				if !ok {
					// 文本队列关闭，发送最后一帧
					c.responseChan <- interfaces.TTSResponse{
						Audio:  nil,
						IsLast: true,
					}
					return
				}

				// 模拟处理延迟
				time.Sleep(100 * time.Millisecond)

				// 生成模拟音频数据（静音 PCM16）
				mockAudio := make([]byte, 1024)
				
				c.responseChan <- interfaces.TTSResponse{
					Audio:  mockAudio,
					IsLast: false,
				}
			}
		}
	}()
}

// SendText 发送文本进行合成
func (c *MockTTSClient) SendText(text string) error {
	select {
	case c.textQueue <- text:
		return nil
	case <-c.ctx.Done():
		return c.ctx.Err()
	}
}

// Finish 标记文本发送完成
func (c *MockTTSClient) Finish() error {
	close(c.textQueue)
	return nil
}

// ProviderName 返回 Provider 名称
func (c *MockTTSClient) ProviderName() string {
	return "mock"
}

