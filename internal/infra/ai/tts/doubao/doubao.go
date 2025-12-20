package doubao

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"demo/internal/infra/ai/interfaces"
	"demo/pkg/config"

	"demo/internal/infra/ai/tts"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// 确保 DoubaoTTSClient 实现了 BaseTTSClient 接口
var _ interfaces.BaseTTSClient = &DoubaoTTSClient{}

// 全局协议实例
var protocol = NewBinaryProtocol()

func init() {
	// 初始化二进制协议设置
	protocol.SetVersion(Version1)
	protocol.SetHeaderSize(HeaderSize4)
	protocol.SetSerialization(SerializationJSON)
	protocol.SetCompression(CompressionNone, nil)

	protocol.ContainsSequence = ContainsSequence
}

// DoubaoTTSClient 豆包 TTS 客户端（有状态，维护会话）
type DoubaoTTSClient struct {
	appKey     string
	accessKey  string
	speaker    string
	apiUrl     string
	resourceId string

	// 音高和速度参数
	pitchRate  int32
	speechRate int32

	sessionID string // 从 reqID 获取
}

// NewDoubaoTTSClient 创建豆包 TTS 客户端（从环境变量读取配置）
// 使用统一的 config 包读取环境变量
func NewDoubaoTTSClient() *DoubaoTTSClient {
	return &DoubaoTTSClient{
		appKey:     config.GetEnv("DOUBAO_APP_KEY", ""),
		accessKey:  config.GetEnv("DOUBAO_API_KEY", ""),
		speaker:    config.GetEnv("DOUBAO_SPEAKER", ""),
		resourceId: config.GetEnv("DOUBAO_RESOURCE_ID", "seed-tts-1.0"),
		apiUrl:     config.GetEnv("DOUBAO_WSS_URL", "wss://openspeech.bytedance.com/api/v3/tts/bidirection"),

		pitchRate:  0, // 默认音高
		speechRate: 0, // 默认语速
	}
}

// Init 初始化客户端（每个连接调用一次）
func (c *DoubaoTTSClient) Init(params interfaces.TTSClientParams) {
	c.sessionID = params.ReqID
}

// GetAcceptMessageType 返回期望接收的 WebSocket 消息类型
func (c *DoubaoTTSClient) GetAcceptMessageType() int {
	return websocket.BinaryMessage
}

// GetDialInfo 返回 WebSocket 连接信息
func (c *DoubaoTTSClient) GetDialInfo() (string, http.Header) {
	header := http.Header{}
	header.Add("X-Api-Resource-Id", c.resourceId) // 总是添加，即使为空
	header.Add("X-Api-Access-Key", c.accessKey)
	header.Add("X-Api-App-Key", c.appKey)
	header.Add("X-Api-Connect-Id", uuid.New().String())

	return c.apiUrl, header
}

// SetSession 建立会话（Connection → Session 握手流程）
func (c *DoubaoTTSClient) SetSession(writeMessage func([]byte) error, readMessage func() (messageType int, message []byte, err error)) error {
	// ============ 第一步：StartConnection ============
	msg, err := NewMessage(MsgTypeFullClient, MsgTypeFlagWithEvent)
	if err != nil {
		return err
	}

	msg.Event = int32(EventStartConnection)
	msg.Payload = []byte("{}")

	frame, err := protocol.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal StartConnection request message: %w", err)
	}

	if err := writeMessage(frame); err != nil {
		return fmt.Errorf("send StartConnection request: %w", err)
	}

	// 读取 ConnectionStarted 响应
	mt, frame, err := readMessage()
	if err != nil {
		return fmt.Errorf("read ConnectionStarted response: %w", err)
	}

	if mt != websocket.BinaryMessage && mt != websocket.TextMessage {
		return fmt.Errorf("unexpected Websocket message type: %d", mt)
	}

	msg, _, err = Unmarshal(frame, protocol.ContainsSequence)
	if err != nil {
		return fmt.Errorf("unmarshal ConnectionStarted response message: %w", err)
	}

	if msg.Type != MsgTypeFullServer {
		return fmt.Errorf("unexpected ConnectionStarted message type: %s", msg.Type)
	}

	if Event(msg.Event) != EventConnectionStarted {
		return fmt.Errorf("unexpected response event (%s) for StartConnection request", Event(msg.Event))
	}

	// ============ 第二步：StartSession ============
	namespace := "BidirectionalTTS"

	reqParams := &TTSReqParams{
		Speaker: c.speaker,
		AudioParams: &AudioParams{
			Format:     "pcm",
			SampleRate: 24000,
			SpeechRate: c.speechRate,
		},
	}

	additions := AdditionsParams{
		DisableMarkdownFilter: true,
	}

	// 设置音高参数
	if c.pitchRate != 0 {
		additions.PostProcess = &PostProcessParams{
			Pitch: int(c.pitchRate),
		}
	}

	additionsJSON, err := json.Marshal(additions)
	if err != nil {
		return fmt.Errorf("marshal additions: %w", err)
	}

	reqParams.Additions = string(additionsJSON)

	req := TTSRequest{
		Event:     int32(EventStartSession),
		Namespace: namespace,
		ReqParams: reqParams,
	}

	payload, err := json.Marshal(&req)
	if err != nil {
		return fmt.Errorf("marshal StartSession request message: %w", err)
	}

	msg, err = NewMessage(MsgTypeFullClient, MsgTypeFlagWithEvent)
	if err != nil {
		return fmt.Errorf("create StartSession request message: %w", err)
	}

	msg.Event = req.Event
	msg.SessionID = c.sessionID
	msg.Payload = payload

	frame, err = protocol.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal StartSession request message: %w", err)
	}

	if err := writeMessage(frame); err != nil {
		return fmt.Errorf("send StartSession request: %w", err)
	}

	// 读取 SessionStarted 响应
	mt, frame, err = readMessage()
	if err != nil {
		return fmt.Errorf("read SessionStarted response: %w", err)
	}

	if mt != websocket.BinaryMessage && mt != websocket.TextMessage {
		return fmt.Errorf("unexpected Websocket message type: %d", mt)
	}

	msg, _, err = Unmarshal(frame, protocol.ContainsSequence)
	if err != nil {
		return fmt.Errorf("unmarshal SessionStarted response message: %w", err)
	}

	// 检查是否收到错误响应
	if msg.Type == MsgTypeError {
		// 尝试解析错误详情
		var errorResp struct {
			Code    int32  `json:"code"`
			Message string `json:"message"`
			ReqID   string `json:"req_id"`
		}
		if err := json.Unmarshal(msg.Payload, &errorResp); err == nil && errorResp.Message != "" {
			return fmt.Errorf("TTS server error [code=%d]: %s", errorResp.Code, errorResp.Message)
		}
		// 如果解析失败，直接返回原始 payload
		return fmt.Errorf("TTS server returned error: %s", string(msg.Payload))
	}

	if msg.Type != MsgTypeFullServer {
		return fmt.Errorf("unexpected SessionStarted message type: %s (expected FullServer)", msg.Type)
	}

	if Event(msg.Event) != EventSessionStarted {
		return fmt.Errorf("unexpected response event (%s) for StartSession request (expected SessionStarted)", Event(msg.Event))
	}

	return nil
}

// MarshalFinishMessage 序列化结束消息
func (c *DoubaoTTSClient) MarshalFinishMessage() ([]byte, error) {
	msg, err := NewMessage(MsgTypeFullClient, MsgTypeFlagWithEvent)
	if err != nil {
		return nil, fmt.Errorf("create FinishSession request message: %w", err)
	}

	msg.Event = int32(EventFinishSession)
	msg.SessionID = c.sessionID
	msg.Payload = []byte("{}")

	frame, err := protocol.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal FinishSession request message: %w", err)
	}

	return frame, nil
}

// MarshalTextMessage 序列化文本消息（用于发送待合成的文本）
func (c *DoubaoTTSClient) MarshalTextMessage(text string) ([]byte, error) {
	reqParams := &TTSReqParams{
		Text:    text,
		Speaker: c.speaker,
		AudioParams: &AudioParams{
			Format:     "pcm",
			SampleRate: 24000,
			SpeechRate: c.speechRate,
		},
	}

	// 设置音高参数
	if c.pitchRate != 0 {
		additions := AdditionsParams{
			PostProcess: &PostProcessParams{
				Pitch: int(c.pitchRate),
			},
		}

		additionsJSON, err := json.Marshal(additions)
		if err != nil {
			return nil, fmt.Errorf("marshal additions: %w", err)
		}

		reqParams.Additions = string(additionsJSON)
	}

	req := TTSRequest{
		Event:     int32(EventTaskRequest),
		Namespace: "BidirectionalTTS",
		ReqParams: reqParams,
	}

	payload, err := json.Marshal(&req)
	if err != nil {
		return nil, fmt.Errorf("marshal TaskRequest request payload: %w", err)
	}

	msg, err := NewMessage(MsgTypeFullClient, MsgTypeFlagWithEvent)
	if err != nil {
		return nil, fmt.Errorf("create TaskRequest request message: %w", err)
	}

	msg.Event = req.Event
	msg.SessionID = c.sessionID
	msg.Payload = payload

	frame, err := protocol.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal TaskRequest request message: %w", err)
	}

	return frame, nil
}

// ReceiveMessage 接收并解析服务器消息
func (c *DoubaoTTSClient) ReceiveMessage(message []byte, writeMessage func([]byte) error) ([]byte, bool, error) {
	msg, _, err := Unmarshal(message, protocol.ContainsSequence)
	if err != nil {
		return nil, false, fmt.Errorf("unmarshal message: %w", err)
	}

	switch msg.Type { //nolint:exhaustive
	case MsgTypeFullServer:
		// 收到即将结束的 session 消息
		if msg.Event == int32(EventSessionFinished) {
			// 发送结束连接消息
			msg, err := NewMessage(MsgTypeFullClient, MsgTypeFlagWithEvent)
			if err != nil {
				return nil, false, fmt.Errorf("create FinishConnection request message: %w", err)
			}

			msg.Event = int32(EventFinishConnection)
			msg.Payload = []byte("{}")

			frame, err := protocol.Marshal(msg)
			if err != nil {
				return nil, false, fmt.Errorf("marshal FinishConnection request message: %w", err)
			}

			if err := writeMessage(frame); err != nil {
				return nil, false, fmt.Errorf("send FinishConnection request: %w", err)
			}

			return nil, true, nil
		}

	case MsgTypeAudioOnlyServer:
		// 返回音频数据
		return msg.Payload, false, nil

	case MsgTypeError:
		return nil, false, fmt.Errorf("doubao TTS error (code=%d): %s", msg.ErrorCode, string(msg.Payload))
	}

	return nil, false, nil
}

// RegisterTo 注册到指定的注册表
func RegisterTo(registry *tts.Registry) {
	registry.MustRegister("doubao", func(logger *slog.Logger) (interfaces.BaseTTSClient, error) {
		return NewDoubaoTTSClient(), nil
	})
}
