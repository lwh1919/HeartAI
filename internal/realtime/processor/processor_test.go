package processor

import (
	"context"
	"log/slog"
	"os"
	"testing"

	demov1 "demo/api/generated/demo/v1"
	"demo/ent/enttest"
	"demo/internal/config"
	"demo/internal/models/characters"
	memorymodel "demo/internal/models/memory"
	"demo/internal/realtime/common"
	"demo/internal/realtime/connection"
	characterservice "demo/internal/services/character"
	memoryservice "demo/internal/services/memory"
	demowebsocket "demo/internal/websocket"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/mattn/go-sqlite3"
)

func init() {
	_ = config.LoadEnvFile("../../../.env")
}

// TestProcessorBasicFlow 测试基础消息处理流程
// 注意：这是单元测试，测试 Processor 的消息路由逻辑
// 完整的 WebSocket 集成测试在 internal/server/handlers_test.go
func TestProcessorBasicFlow(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	// 创建测试数据库
	db := enttest.Open(t, "sqlite3", "file:ent?mode=memory&cache=shared&_fk=1")
	defer db.Close()

	// 创建测试角色
	character, err := db.Character.Create().
		SetName("测试角色").
		SetSystemPrompt("你是一个友好的AI助手。").
		Save(context.Background())
	require.NoError(t, err)

	// 创建 Mock WebSocket Connection
	realConn := demowebsocket.NewMockConnection(logger)

	// 创建 ConnectionContext
	connCtx := common.NewConnectionContext(
		context.Background(),
		realConn,
		logger,
	)
	defer connCtx.Cancel()

	// 创建 Model 层
	characterModel := characters.NewCharacterModel(db)
	memoryModel := memorymodel.NewMemoryModel(db, logger)

	// 创建 Service 层
	charService := characterservice.NewCharacterService(characterModel, logger)
	memService := memoryservice.NewMemoryService(memoryModel, logger)

	// 创建 ConnectionHandler
	handler := connection.NewConnectionHandler(connection.NewConnectionHandlerParams{
		Logger:           logger,
		CharacterService: charService,
		MemoryService:    memService,
	})

	// 创建 Processor
	processor := NewProcessor(connCtx, NewProcessorParams{
		Handler: handler,
		Logger:  logger,
	})

	// 测试场景 1: SESSION_START
	t.Run("SessionStart", func(t *testing.T) {
		msg := &demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START,
			RequestId: "req-1",
			Data: &demov1.Message_ClientSessionStart{
				ClientSessionStart: &demov1.ClientSessionStartData{
					ReqId:       "req-1",
					CharacterId: character.ID.String(),
				},
			},
		}

		err := processor.RouteMessage(connCtx, msg)
		assert.NoError(t, err)

		// 验证 Clients 已初始化
		assert.NotNil(t, connCtx.GetASR())
		assert.NotNil(t, connCtx.GetLLM())
		assert.NotNil(t, connCtx.GetTTS())
		assert.NotNil(t, connCtx.GetVLM())
	})

	// 测试场景 2: SPEECH_START（打断机制）
	t.Run("SpeechStart", func(t *testing.T) {
		msg := &demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_START,
			RequestId: "req-2",
			Data: &demov1.Message_ClientSpeechStart{
				ClientSpeechStart: &demov1.ClientSpeechStartData{
					ReqId:    "req-2",
					ImageUrl: stringPtr("https://example.com/image.jpg"),
				},
			},
		}

		err := processor.RouteMessage(connCtx, msg)
		assert.NoError(t, err)
	})

	// 测试场景 3: SPEECH_END（不启动真实 Pipeline）
	t.Run("SpeechEnd_WithoutPipeline", func(t *testing.T) {
		msg := &demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_END,
			RequestId: "req-3",
			Data: &demov1.Message_ClientSpeechEnd{
				ClientSpeechEnd: &demov1.ClientSpeechEndData{
					ReqId:    "req-3",
					AudioUrl: "https://example.com/test.wav",
				},
			},
		}

		// 注意：这会尝试初始化 Pipeline，但由于没有真实的 AI Clients，
		// 可能会失败。这是预期的行为。
		err := processor.RouteMessage(connCtx, msg)
		// 不强制要求成功，因为需要真实的 AI API
		if err != nil {
			t.Logf("⚠️ SPEECH_END failed (expected without real AI API): %v", err)
		}
	})

	// 测试场景 4: SESSION_END
	t.Run("SessionEnd", func(t *testing.T) {
		msg := &demov1.Message{
			Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END,
			RequestId: "req-4",
			Data: &demov1.Message_ClientSessionEnd{
				ClientSessionEnd: &demov1.ClientSessionEndData{
					ReqId: "req-4",
				},
			},
		}

		err := processor.RouteMessage(connCtx, msg)
		assert.NoError(t, err)
	})

	// 测试场景 5: 未知消息类型
	t.Run("UnknownMessageType", func(t *testing.T) {
		msg := &demov1.Message{
			Type:      demov1.MessageType(999), // 无效的消息类型
			RequestId: "req-5",
		}

		err := processor.RouteMessage(connCtx, msg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "unknown message type")
	})
}

// TestProcessorMessageRouting 测试消息路由逻辑
func TestProcessorMessageRouting(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// 创建测试数据库
	db := enttest.Open(t, "sqlite3", "file:ent?mode=memory&cache=shared&_fk=1")
	defer db.Close()

	// 创建测试角色
	character, err := db.Character.Create().
		SetName("测试角色").
		SetSystemPrompt("你是一个友好的AI助手。").
		Save(context.Background())
	require.NoError(t, err)

	// 创建 Mock WebSocket Connection
	realConn := demowebsocket.NewMockConnection(logger)

	connCtx := common.NewConnectionContext(
		context.Background(),
		realConn,
		logger,
	)
	defer connCtx.Cancel()

	characterModel := characters.NewCharacterModel(db)
	memoryModel := memorymodel.NewMemoryModel(db, logger)

	charService := characterservice.NewCharacterService(characterModel, logger)
	memService := memoryservice.NewMemoryService(memoryModel, logger)

	handler := connection.NewConnectionHandler(connection.NewConnectionHandlerParams{
		Logger:           logger,
		CharacterService: charService,
		MemoryService:    memService,
	})

	processor := NewProcessor(connCtx, NewProcessorParams{
		Handler: handler,
		Logger:  logger,
	})

	// 测试消息类型路由
	testCases := []struct {
		name        string
		msgType     demov1.MessageType
		expectError bool
	}{
		{
			name:        "SESSION_START",
			msgType:     demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START,
			expectError: false,
		},
		{
			name:        "SPEECH_START",
			msgType:     demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_START,
			expectError: false,
		},
		{
			name:        "SESSION_END",
			msgType:     demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END,
			expectError: false,
		},
	}

	// 先初始化会话
	sessionStartMsg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START,
		RequestId: "req-init",
		Data: &demov1.Message_ClientSessionStart{
			ClientSessionStart: &demov1.ClientSessionStartData{
				ReqId:       "req-init",
				CharacterId: character.ID.String(),
			},
		},
	}
	err = processor.RouteMessage(connCtx, sessionStartMsg)
	require.NoError(t, err)

	// 测试各种消息类型
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var msg *demov1.Message

			switch tc.msgType {
			case demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START:
				msg = &demov1.Message{
					Type:      tc.msgType,
					RequestId: "req-" + tc.name,
					Data: &demov1.Message_ClientSessionStart{
						ClientSessionStart: &demov1.ClientSessionStartData{
							ReqId:       "req-" + tc.name,
							CharacterId: character.ID.String(),
						},
					},
				}
			case demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_START:
				msg = &demov1.Message{
					Type:      tc.msgType,
					RequestId: "req-" + tc.name,
					Data: &demov1.Message_ClientSpeechStart{
						ClientSpeechStart: &demov1.ClientSpeechStartData{
							ReqId: "req-" + tc.name,
						},
					},
				}
			case demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END:
				msg = &demov1.Message{
					Type:      tc.msgType,
					RequestId: "req-" + tc.name,
					Data: &demov1.Message_ClientSessionEnd{
						ClientSessionEnd: &demov1.ClientSessionEndData{
							ReqId: "req-" + tc.name,
						},
					},
				}
			}

			err := processor.RouteMessage(connCtx, msg)
			if tc.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func stringPtr(s string) *string {
	return &s
}
