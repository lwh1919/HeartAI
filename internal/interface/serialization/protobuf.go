package serialization

import (
	"fmt"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/infra/websocket"

	ws "github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"
)

// SendProtoMessage 发送 Protobuf 消息（公开给所有接口层包使用）
// 在接口层处理序列化，基础设施层只传输字节流
func SendProtoMessage(conn websocket.IConnection, msg *demov1.Message) error {
	data, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal proto message: %w", err)
	}
	return conn.WriteMessage(ws.BinaryMessage, data)
}

// ReadProtoMessage 读取 Protobuf 消息（公开）
// 在接口层处理反序列化
func ReadProtoMessage(conn websocket.IConnection) (*demov1.Message, error) {
	messageType, data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}

	if messageType != ws.BinaryMessage {
		return nil, fmt.Errorf("expected binary message, got %d", messageType)
	}

	var msg demov1.Message
	if err := proto.Unmarshal(data, &msg); err != nil {
		return nil, fmt.Errorf("unmarshal proto message: %w", err)
	}

	return &msg, nil
}
