package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	demov1 "demo/api/generated/demo/v1"
	"demo/ent/enttest"
	"demo/internal/config"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	_ "github.com/lib/pq" // PostgreSQL driver
)

func init() {
	_ = config.LoadEnvFile("../../.env")
}

// TestWebSocketIntegration 端到端 WebSocket 集成测试
// 测试完整的会话流程：SESSION_START → TEXT/SPEECH → SESSION_END
func TestWebSocketIntegration(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// 连接到 docker-compose 创建的数据库
	db := enttest.Open(t, "postgres",
		"host=localhost port=5432 user=postgres password=password dbname=demo sslmode=disable",
		enttest.WithOptions())
	defer db.Close()

	// 清理测试数据
	defer func() {
		db.Character.Delete().ExecX(context.Background())
	}()

	// 创建测试角色
	now := time.Now()
	character, err := db.Character.Create().
		SetName("测试角色").
		SetSystemPrompt("你是一个友好的AI助手，请用简短的语言回答。").
		SetCreatedAt(now).
		SetUpdatedAt(now).
		Save(context.Background())
	require.NoError(t, err)

	// 创建测试服务器
	server := NewServer("localhost", 0, logger, db)
	server.RegisterRoutes()
	testServer := httptest.NewServer(server.echo)
	defer testServer.Close()

	// 建立 WebSocket 连接
	wsURL := "ws" + strings.TrimPrefix(testServer.URL, "http") + "/ws/conversation"
	t.Logf("Connecting to WebSocket: %s", wsURL)

	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer wsConn.Close()
	t.Log("✅ WebSocket connection established")

	// Helper: 发送消息
	sendMessage := func(msg *demov1.Message) {
		data, err := proto.Marshal(msg)
		require.NoError(t, err)
		err = wsConn.WriteMessage(websocket.BinaryMessage, data)
		require.NoError(t, err)
	}

	// Helper: 接收响应直到音频结束
	receiveUntilAudioEnd := func(timeout time.Duration) map[demov1.MessageType]int {
		receivedTypes := make(map[demov1.MessageType]int)
		timeoutChan := time.After(timeout)

		for {
			select {
			case <-timeoutChan:
				t.Log("⚠️ Timeout, but continuing")
				return receivedTypes
			default:
			}

			wsConn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, responseData, err := wsConn.ReadMessage()
			if err != nil {
				if len(receivedTypes) > 0 {
					return receivedTypes
				}
				t.Logf("⚠️ Read error: %v", err)
				return receivedTypes
			}

			responseMsg := &demov1.Message{}
			if err := proto.Unmarshal(responseData, responseMsg); err != nil {
				continue
			}

			receivedTypes[responseMsg.Type]++

			// 简化日志
			switch responseMsg.Type {
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START:
				t.Log("✅ RESPONSE_START")
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT:
				t.Logf("✅ TEXT: %s", responseMsg.GetServerText().Text)
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_AUDIO:
				audioData := responseMsg.GetServerAudio()
				if audioData.IsLast {
					t.Log("✅ AUDIO complete")
					return receivedTypes
				}
			case demov1.MessageType_MESSAGE_TYPE_ERROR:
				t.Logf("⚠️ ERROR: %s", responseMsg.GetServerError().Message)
			}
		}
	}

	// 1. SESSION_START
	t.Run("SessionStart", func(t *testing.T) {
		sendMessage(&demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START,
			RequestId: "req-session-start",
			Data: &demov1.Message_ClientSessionStart{
				ClientSessionStart: &demov1.ClientSessionStartData{
					ReqId:       "req-session-start",
					CharacterId: character.ID.String(),
				},
			},
		})
		t.Log("✅ Sent SESSION_START")

		// 接收 RESPONSE_START
		_, responseData, err := wsConn.ReadMessage()
		require.NoError(t, err)
		responseMsg := &demov1.Message{}
		require.NoError(t, proto.Unmarshal(responseData, responseMsg))
		assert.Equal(t, demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, responseMsg.Type)
	})

	// 2. TEXT_INPUT（如果有图片 URL，则测试多模态）
	t.Run("TextInput", func(t *testing.T) {
		imageURL := os.Getenv("TEST_IMAGE_URL")
		var imageURLPtr *string
		if imageURL != "" {
			imageURLPtr = &imageURL
			t.Logf("✅ Testing with image: %s", imageURL)
		}

		sendMessage(&demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_TEXT_INPUT,
			RequestId: "req-text",
			Data: &demov1.Message_ClientTextInput{
				ClientTextInput: &demov1.ClientTextInputData{
					ReqId:    "req-text",
					Text:     "你好，请介绍一下你自己",
					ImageUrl: imageURLPtr,
				},
			},
		})
		t.Log("✅ Sent TEXT_INPUT")

		// 接收完整响应
		receivedTypes := receiveUntilAudioEnd(30 * time.Second)
		t.Logf("📊 Received: %+v", receivedTypes)
		assert.Greater(t, len(receivedTypes), 0, "Should receive responses")
	})

	// 3. SPEECH_INPUT（如果有音频 URL）
	t.Run("SpeechInput", func(t *testing.T) {
		audioURL := os.Getenv("TEST_AUDIO_URL")
		if audioURL == "" {
			t.Skip("⚠️ TEST_AUDIO_URL not set")
			return
		}

		// SPEECH_START
		imageURL := os.Getenv("TEST_IMAGE_URL")
		var imageURLPtr *string
		if imageURL != "" {
			imageURLPtr = &imageURL
		}

		sendMessage(&demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_START,
			RequestId: "req-speech-start",
			Data: &demov1.Message_ClientSpeechStart{
				ClientSpeechStart: &demov1.ClientSpeechStartData{
					ReqId:    "req-speech-start",
					ImageUrl: imageURLPtr,
				},
			},
		})
		t.Log("✅ Sent SPEECH_START")

		time.Sleep(300 * time.Millisecond)

		// SPEECH_END
		sendMessage(&demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_END,
			RequestId: "req-speech-end",
			Data: &demov1.Message_ClientSpeechEnd{
				ClientSpeechEnd: &demov1.ClientSpeechEndData{
					ReqId:    "req-speech-end",
					AudioUrl: audioURL,
				},
			},
		})
		t.Logf("✅ Sent SPEECH_END: %s", audioURL)

		// 接收完整响应（ASR → LLM → TTS）
		receivedTypes := receiveUntilAudioEnd(60 * time.Second)
		t.Logf("📊 Received: %+v", receivedTypes)
		assert.Contains(t, receivedTypes, demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START)
	})

	// 4. SESSION_END
	t.Run("SessionEnd", func(t *testing.T) {
		sendMessage(&demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END,
			RequestId: "req-session-end",
			Data: &demov1.Message_ClientSessionEnd{
				ClientSessionEnd: &demov1.ClientSessionEndData{
					ReqId: "req-session-end",
				},
			},
		})
		t.Log("✅ Sent SESSION_END")
	})

	// 优雅关闭
	_ = wsConn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	t.Log("✅ WebSocket integration test completed")
}

// TestHealthEndpoint 测试健康检查端点
func TestHealthEndpoint(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	// 使用 PostgreSQL 数据库
	db := enttest.Open(t, "postgres",
		"host=localhost port=5432 user=postgres password=password dbname=demo sslmode=disable",
		enttest.WithOptions())
	defer db.Close()

	server := NewServer("localhost", 0, logger, db)
	server.RegisterRoutes()

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	c := server.echo.NewContext(req, rec)

	err := server.handleHealth(c)
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, rec.Code)

	var response map[string]interface{}
	err = json.Unmarshal(rec.Body.Bytes(), &response)
	require.NoError(t, err)

	assert.Equal(t, "ok", response["status"])
	assert.NotEmpty(t, response["time"])
	assert.NotEmpty(t, response["version"])

	t.Log("✅ Health endpoint test passed")
}
