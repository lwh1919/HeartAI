package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	demov1 "demo/api/generated/demo/v1"
	"demo/ent/enttest"
	"demo/internal/config"
	memory_model "demo/internal/models/memory"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	_ "github.com/lib/pq"
)

// TestWebSocketPipelineMemory 通过真实 WebSocket 跑一遍完整生命周期，验证记忆写入
func TestWebSocketPipelineMemory(t *testing.T) {
	// 环境检查
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Skipf("skip: .env not found: %v", err)
	}

	// 连接数据库
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(t.LogWriter(), &slog.HandlerOptions{Level: slog.LevelInfo}))

	// 准备测试数据
	characterID := uuid.New()
	userID := uuid.New()

	character, err := client.Character.Create().
		SetID(characterID).
		SetName("WS测试角色").
		SetSystemPrompt("你是一个友好的AI助手，回答简短。").
		SetLanguage("zh").
		SetDescription("WS 测试角色").
		SetScene([]string{"CHAT"}).
		SetBrain(map[string]any{"provider": "deepseek"}).
		SetVoice(map[string]any{"provider": "doubao"}).
		SetEar(map[string]any{"provider": "qwen"}).
		SetEye(map[string]any{"enabled": true, "provider": "qwen"}).
		Save(ctx)
	require.NoError(t, err)

	user, err := client.User.Create().
		SetID(userID).
		SetName("WS测试用户").
		Save(ctx)
	require.NoError(t, err)

	defer func() {
		_ = client.MemoryBank.Delete().Exec(ctx)
		_ = client.Character.DeleteOneID(character.ID).Exec(ctx)
		_ = client.User.DeleteOneID(user.ID).Exec(ctx)
	}()

	// 启动 Echo（使用 httptest Server）
	srv := NewServer("127.0.0.1", 0, logger, client)
	srv.RegisterRoutes()
	ts := startTestEchoServer(t, srv)
	defer ts.Close()

	// 构造 ws URL，传入 user_id 用于记忆
	wsURL, err := url.Parse(ts.URL)
	require.NoError(t, err)
	wsURL.Scheme = "ws"
	wsURL.Path = "/ws/conversation"
	q := wsURL.Query()
	q.Set("character_id", characterID.String())
	q.Set("user_id", userID.String())
	wsURL.RawQuery = q.Encode()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL.String(), nil)
	require.NoError(t, err)
	defer conn.Close()

	// 1) 发送 SESSION_START
	reqIDStart := "req_start"
	startMsg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START,
		RequestId: reqIDStart,
		Data: &demov1.Message_ClientSessionStart{
			ClientSessionStart: &demov1.ClientSessionStartData{
				ReqId:       reqIDStart,
				CharacterId: characterID.String(),
			},
		},
	}
	writeProto(t, conn, startMsg)

	// 2) 发送 TEXT_INPUT
	reqIDText := "req_text"
	textMsg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_TEXT_INPUT,
		RequestId: reqIDText,
		Data: &demov1.Message_ClientTextInput{
			ClientTextInput: &demov1.ClientTextInputData{
				ReqId: reqIDText,
				Text:  "你好，我叫张三，我喜欢打篮球",
			},
		},
	}
	writeProto(t, conn, textMsg)

	// 3) 发送 SESSION_END 触发记忆整合
	reqIDEnd := "req_end"
	endMsg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END,
		RequestId: reqIDEnd,
		Data: &demov1.Message_ClientSessionEnd{
			ClientSessionEnd: &demov1.ClientSessionEndData{
				ReqId: reqIDEnd,
			},
		},
	}
	writeProto(t, conn, endMsg)

	// 读取一段时间的响应后退出
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}

	// 验证记忆已写入
	memoryModel := memory_model.NewMemoryModel(client, logger)
	memoryBank, err := memoryModel.GetMemory(ctx, memory_model.GetMemoryParams{
		CharacterID: characterID,
		UserID:      userID,
	})
	require.NoError(t, err)
	require.NotNil(t, memoryBank)
	require.NotEmpty(t, memoryBank.SummaryLastRound, "last round summary should not be empty")
}

// startTestEchoServer 启动基于 Echo 的 httptest 服务器
func startTestEchoServer(t *testing.T, srv *Server) *httptest.Server {
	t.Helper()
	return httptest.NewServer(srv.echo)
}

// ---- helpers ----

func writeProto(t *testing.T, conn *websocket.Conn, msg *demov1.Message) {
	t.Helper()
	data, err := msg.MarshalVT()
	require.NoError(t, err)
	err = conn.WriteMessage(websocket.BinaryMessage, data)
	require.NoError(t, err)
	fmt.Printf("➡️  sent %s\n", msg.Type.String())
}
