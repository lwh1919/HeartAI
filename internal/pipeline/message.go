package pipeline

import "encoding/json"

// MessageType WebSocket 消息类型
type MessageType string

const (
	// 客户端消息类型
	MessageTypeAudioStart MessageType = "audio_start" // 音频开始
	MessageTypeAudioChunk MessageType = "audio_chunk" // 音频数据块
	MessageTypeAudioEnd   MessageType = "audio_end"   // 音频结束
	MessageTypeImageData  MessageType = "image_data"  // 图像数据（VLM）

	// 服务器消息类型
	MessageTypeTextOutput  MessageType = "text_output"  // 文本输出（LLM 响应）
	MessageTypeAudioOutput MessageType = "audio_output" // 音频输出（TTS 合成）
	MessageTypeError       MessageType = "error"        // 错误消息
	MessageTypeStatus      MessageType = "status"       // 状态消息
)

// ClientMessage 客户端消息
type ClientMessage struct {
	Type MessageType     `json:"type"`
	Data json.RawMessage `json:"data"`
}

// ServerMessage 服务器消息
type ServerMessage struct {
	Type MessageType `json:"type"`
	Data interface{} `json:"data"`
}

// AudioStartData 音频开始消息数据
type AudioStartData struct {
	SampleRate int    `json:"sample_rate"` // 采样率
	Channels   int    `json:"channels"`    // 声道数
	Format     string `json:"format"`      // 格式（pcm16）
}

// AudioChunkData 音频数据块
type AudioChunkData struct {
	Data []byte `json:"data"` // 音频数据
}

// AudioEndData 音频结束消息数据
type AudioEndData struct {
	// 可选的元数据
}

// ImageData 图像数据
type ImageData struct {
	Data   []byte `json:"data"`   // 图像数据（base64 编码）
	Format string `json:"format"` // 格式（jpeg, png）
}

// TextOutputData 文本输出数据
type TextOutputData struct {
	Text string `json:"text"` // 文本内容
}

// AudioOutputData 音频输出数据
type AudioOutputData struct {
	Data []byte `json:"data"` // 音频数据
}

// ErrorData 错误消息数据
type ErrorData struct {
	Code    string `json:"code"`    // 错误码
	Message string `json:"message"` // 错误消息
}

// StatusData 状态消息数据
type StatusData struct {
	Status  string `json:"status"`  // 状态（processing, completed, etc.）
	Message string `json:"message"` // 状态描述
}

