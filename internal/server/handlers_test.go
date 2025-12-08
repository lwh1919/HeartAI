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
	"demo/ent"
	"demo/ent/enttest"
	"demo/internal/config"
	"demo/internal/models/characters"
	memorymodel "demo/internal/models/memory"
	characterservice "demo/internal/services/character"
	memoryservice "demo/internal/services/memory"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	_ "github.com/lib/pq" // PostgreSQL driver
)

func init() {
	_ = config.LoadEnvFile("../../.env")
}

// ============================================================================
// TestFullE2EFlow 完整端到端全流程测试
//
// 环境要求（必须全部配置）：
//   - PostgreSQL: localhost:5432 (docker-compose up)
//   - .env: 配置真实的 API keys (DeepSeek, 豆包 TTS, 通义千问)
//   - TEST_IMAGE_URL: 测试图片 URL（VLM 测试）
//   - TEST_AUDIO_URL: 测试音频 URL（ASR 测试）
//
// ============================================================================
func TestFullE2EFlow(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// ========================================
	// 检查必需的环境变量
	// ========================================
	imageURL := os.Getenv("TEST_IMAGE_URL")
	audioURL := os.Getenv("TEST_AUDIO_URL")
	require.NotEmpty(t, imageURL, "必须设置 TEST_IMAGE_URL 环境变量")
	require.NotEmpty(t, audioURL, "必须设置 TEST_AUDIO_URL 环境变量")

	// ========================================
	// 初始化：数据库 + 测试数据
	// ========================================
	db := enttest.Open(t, "postgres",
		"host=localhost port=5432 user=postgres password=password dbname=demo sslmode=disable",
		enttest.WithOptions())
	defer db.Close()

	ctx := context.Background()

	// 创建测试角色
	character, err := CreateTestCharacter(ctx, db)
	require.NoError(t, err, "创建测试角色失败")
	t.Logf("✅ 角色创建成功: %s (%s)", character.Name, character.ID)

	// 创建测试用户
	userID := uuid.New()
	user, err := db.User.Create().SetID(userID).SetName("E2E测试用户").Save(ctx)
	require.NoError(t, err, "创建测试用户失败")
	defer db.User.DeleteOneID(user.ID).Exec(ctx)
	t.Logf("✅ 用户创建成功: %s (%s)", user.Name, user.ID)

	// 创建 Model 和 Service
	characterModel := characters.NewCharacterModel(db)
	memoryModel := memorymodel.NewMemoryModel(db, logger)
	charService := characterservice.NewCharacterService(characterModel, logger)
	memService := memoryservice.NewMemoryService(memoryModel, logger)

	// 预先注入历史记忆
	preExistingMemory := "用户叫李华，喜欢看科幻电影，上次聊过《三体》。用户是程序员。"
	preExistingLastRound := "上次用户询问了关于AI发展的问题，我介绍了大语言模型的原理。"
	err = memoryModel.Upsert(ctx, memorymodel.UpsertParams{
		CharacterID:      character.ID,
		UserID:           user.ID,
		SummaryMemories:  preExistingMemory,
		SummaryLastRound: preExistingLastRound,
	})
	require.NoError(t, err, "预注入历史记忆失败")
	t.Log("✅ 预注入历史记忆")

	// 创建测试服务器
	server := NewServer("localhost", 0, logger, ServerDeps{
		CharacterService: charService,
		MemoryService:    memService,
	})
	server.RegisterRoutes()
	testServer := httptest.NewServer(server.Echo())
	defer testServer.Close()

	// ========================================
	// 会话 1：完整对话流程
	// ========================================
	t.Log("\n" + strings.Repeat("=", 60))
	t.Log("🔵 会话 1：完整对话流程")
	t.Log(strings.Repeat("=", 60))

	wsURL := "ws" + strings.TrimPrefix(testServer.URL, "http") + "/ws/conversation?user_id=" + user.ID.String()
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err, "WebSocket 连接失败")
	defer wsConn.Close()
	t.Log("✅ WebSocket 连接建立")

	// Helper: 发送消息
	sendMessage := func(msg *demov1.Message) {
		data, err := proto.Marshal(msg)
		require.NoError(t, err)
		err = wsConn.WriteMessage(websocket.BinaryMessage, data)
		require.NoError(t, err)
	}

	// Helper: 接收消息直到 RESPONSE_END 或超时
	receiveUntilEnd := func(timeout time.Duration) []*demov1.Message {
		var messages []*demov1.Message
		deadline := time.Now().Add(timeout)

		for time.Now().Before(deadline) {
			wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
			_, data, err := wsConn.ReadMessage()
			if err != nil {
				break
			}

			msg := &demov1.Message{}
			if err := proto.Unmarshal(data, msg); err != nil {
				continue
			}

			messages = append(messages, msg)

			switch msg.Type {
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START:
				t.Log("📩 RESPONSE_START")
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT:
				t.Logf("📩 TEXT: %s", msg.GetServerText().GetText())
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_AUDIO:
				audio := msg.GetServerAudio()
				if audio.GetIsLast() {
					t.Log("📩 AUDIO: 完成")
				}
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_END:
				t.Log("📩 RESPONSE_END")
				return messages
			case demov1.MessageType_MESSAGE_TYPE_ERROR:
				t.Errorf("❌ 服务器错误: %s", msg.GetServerError().GetMessage())
			}
		}

		return messages
	}

	// ----------------------------------------
	// 步骤 1: SESSION_START（初始化会话 + 打招呼）
	// ----------------------------------------
	t.Log("\n📍 步骤 1: SESSION_START（打招呼）")
	sendMessage(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START,
		RequestId: "req-session-start",
		Data: &demov1.Message_ClientSessionStart{
			ClientSessionStart: &demov1.ClientSessionStartData{
				ReqId:          "req-session-start",
				CharacterId:    character.ID.String(),
				ClientTimezone: lo.ToPtr("Asia/Shanghai"),
			},
		},
	})

	greetingMessages := receiveUntilEnd(20 * time.Second)
	require.NotEmpty(t, greetingMessages, "应收到打招呼响应")

	hasGreetingStart := lo.ContainsBy(greetingMessages, func(m *demov1.Message) bool {
		return m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START
	})
	hasGreetingText := lo.ContainsBy(greetingMessages, func(m *demov1.Message) bool {
		return m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT
	})
	hasGreetingEnd := lo.ContainsBy(greetingMessages, func(m *demov1.Message) bool {
		return m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_END
	})

	require.True(t, hasGreetingStart, "打招呼必须包含 RESPONSE_START")
	require.True(t, hasGreetingText, "打招呼必须包含 TEXT")
	require.True(t, hasGreetingEnd, "打招呼必须包含 RESPONSE_END")
	t.Logf("✅ 打招呼完成，收到 %d 条消息", len(greetingMessages))

	// ----------------------------------------
	// 步骤 2: TEXT_INPUT + VLM（文本对话 + 图片分析）
	// ----------------------------------------
	t.Log("\n📍 步骤 2: TEXT_INPUT + VLM（文本对话 + 图片分析）")
	t.Logf("🖼️ 测试图片: %s", imageURL)

	sendMessage(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_TEXT_INPUT,
		RequestId: "req-text-1",
		Data: &demov1.Message_ClientTextInput{
			ClientTextInput: &demov1.ClientTextInputData{
				ReqId:    "req-text-1",
				Text:     "我叫张三，我今天想学习 Go 语言",
				ImageUrl: &imageURL,
			},
		},
	})

	textMessages := receiveUntilEnd(30 * time.Second)
	require.NotEmpty(t, textMessages, "应收到 LLM 响应")

	hasText := lo.ContainsBy(textMessages, func(m *demov1.Message) bool {
		return m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT
	})
	hasAudio := lo.ContainsBy(textMessages, func(m *demov1.Message) bool {
		return m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_AUDIO
	})

	require.True(t, hasText, "响应必须包含 TEXT")
	require.True(t, hasAudio, "响应必须包含 AUDIO（TTS）")
	t.Logf("✅ 文本对话 + VLM 完成，收到 %d 条消息", len(textMessages))

	// ----------------------------------------
	// 步骤 3: TEXT_INPUT（测试上下文记忆）
	// ----------------------------------------
	t.Log("\n📍 步骤 3: TEXT_INPUT（测试上下文记忆）")
	sendMessage(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_TEXT_INPUT,
		RequestId: "req-text-2",
		Data: &demov1.Message_ClientTextInput{
			ClientTextInput: &demov1.ClientTextInputData{
				ReqId: "req-text-2",
				Text:  "你还记得我刚才说我叫什么名字吗？我想学什么？",
			},
		},
	})

	text2Messages := receiveUntilEnd(30 * time.Second)
	require.NotEmpty(t, text2Messages, "应收到第二轮响应")

	var responseTexts []string
	for _, m := range text2Messages {
		if m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT {
			responseTexts = append(responseTexts, m.GetServerText().GetText())
		}
	}
	fullResponse := strings.Join(responseTexts, "")
	t.Logf("   完整响应: %s", fullResponse)

	contextMemoryOK := strings.Contains(fullResponse, "张三") || strings.Contains(fullResponse, "Go")
	require.True(t, contextMemoryOK,
		"上下文记忆失败：AI 应该记住用户名字（张三）或学习内容（Go），响应: %s", fullResponse)
	t.Log("✅ 上下文记忆正确")

	// ----------------------------------------
	// 步骤 4: SPEECH_INPUT（语音对话：ASR → LLM → TTS）
	// ----------------------------------------
	t.Log("\n📍 步骤 4: SPEECH_INPUT（语音对话：ASR → LLM → TTS）")
	t.Logf("🎤 测试音频: %s", audioURL)

	sendMessage(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_START,
		RequestId: "req-speech-start",
		Data: &demov1.Message_ClientSpeechStart{
			ClientSpeechStart: &demov1.ClientSpeechStartData{
				ReqId:    "req-speech-start",
				ImageUrl: &imageURL,
			},
		},
	})

	time.Sleep(500 * time.Millisecond)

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

	speechMessages := receiveUntilEnd(60 * time.Second)
	require.NotEmpty(t, speechMessages, "应收到语音响应")

	hasSpeechText := lo.ContainsBy(speechMessages, func(m *demov1.Message) bool {
		return m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT
	})
	hasSpeechAudio := lo.ContainsBy(speechMessages, func(m *demov1.Message) bool {
		return m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_AUDIO
	})

	require.True(t, hasSpeechText, "语音响应必须包含 TEXT")
	require.True(t, hasSpeechAudio, "语音响应必须包含 AUDIO")
	t.Logf("✅ 语音对话完成，收到 %d 条消息", len(speechMessages))

	// ----------------------------------------
	// 步骤 5: SESSION_END（触发记忆整合）
	// ----------------------------------------
	t.Log("\n📍 步骤 5: SESSION_END（触发记忆整合）")
	sendMessage(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END,
		RequestId: "req-session-end",
		Data: &demov1.Message_ClientSessionEnd{
			ClientSessionEnd: &demov1.ClientSessionEndData{
				ReqId: "req-session-end",
			},
		},
	})
	t.Log("   等待记忆整合...")

	// 等待记忆整合后台任务完成
	var memoryBank *ent.MemoryBank
	for i := 0; i < 15; i++ {
		time.Sleep(1 * time.Second)
		memoryBank, err = memoryModel.Get(ctx, memorymodel.GetFilters{
			CharacterID: character.ID,
			UserID:      user.ID,
		})
		if err == nil && memoryBank != nil {
			if memoryBank.SummaryLastRound != preExistingLastRound {
				break
			}
		}
		t.Logf("   等待中... (%d/15)", i+1)
	}

	require.NoError(t, err, "获取记忆失败")
	require.NotNil(t, memoryBank, "记忆记录不存在")

	t.Logf("   长期记忆: %s", memoryBank.SummaryMemories)
	t.Logf("   最近一轮: %s", memoryBank.SummaryLastRound)

	require.NotEqual(t, preExistingLastRound, memoryBank.SummaryLastRound,
		"记忆整合失败：SummaryLastRound 没有更新")
	require.NotEmpty(t, memoryBank.SummaryLastRound,
		"SummaryLastRound 不能为空")

	memoryContainsNewContent := strings.Contains(memoryBank.SummaryMemories, "张三") ||
		strings.Contains(memoryBank.SummaryMemories, "Go") ||
		strings.Contains(memoryBank.SummaryLastRound, "张三") ||
		strings.Contains(memoryBank.SummaryLastRound, "Go")
	require.True(t, memoryContainsNewContent,
		"记忆整合失败：记忆中不包含本次对话内容（张三/Go）")
	t.Log("✅ 记忆整合成功")

	// 关闭第一个会话
	_ = wsConn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	wsConn.Close()

	// ========================================
	// 会话 2：验证跨会话记忆持久化
	// ========================================
	t.Log("\n" + strings.Repeat("=", 60))
	t.Log("🔵 会话 2：验证跨会话记忆持久化")
	t.Log(strings.Repeat("=", 60))

	wsURL2 := "ws" + strings.TrimPrefix(testServer.URL, "http") + "/ws/conversation?user_id=" + user.ID.String()
	wsConn2, _, err := websocket.DefaultDialer.Dial(wsURL2, nil)
	require.NoError(t, err, "新会话 WebSocket 连接失败")
	defer wsConn2.Close()
	t.Log("✅ 新 WebSocket 连接建立")

	sendMessage2 := func(msg *demov1.Message) {
		data, err := proto.Marshal(msg)
		require.NoError(t, err)
		err = wsConn2.WriteMessage(websocket.BinaryMessage, data)
		require.NoError(t, err)
	}

	receiveUntilEnd2 := func(timeout time.Duration) []*demov1.Message {
		var messages []*demov1.Message
		deadline := time.Now().Add(timeout)

		for time.Now().Before(deadline) {
			wsConn2.SetReadDeadline(time.Now().Add(3 * time.Second))
			_, data, err := wsConn2.ReadMessage()
			if err != nil {
				break
			}

			msg := &demov1.Message{}
			if err := proto.Unmarshal(data, msg); err != nil {
				continue
			}

			messages = append(messages, msg)
			if msg.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_END {
				return messages
			}
		}
		return messages
	}

	sendMessage2(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START,
		RequestId: "req-session2-start",
		Data: &demov1.Message_ClientSessionStart{
			ClientSessionStart: &demov1.ClientSessionStartData{
				ReqId:          "req-session2-start",
				CharacterId:    character.ID.String(),
				ClientTimezone: lo.ToPtr("Asia/Shanghai"),
			},
		},
	})

	greeting2 := receiveUntilEnd2(20 * time.Second)
	require.NotEmpty(t, greeting2, "新会话应收到打招呼")
	t.Logf("✅ 新会话打招呼完成，收到 %d 条消息", len(greeting2))

	// 测试跨会话记忆注入
	t.Log("\n📍 测试跨会话记忆注入")
	sendMessage2(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_TEXT_INPUT,
		RequestId: "req-session2-text",
		Data: &demov1.Message_ClientTextInput{
			ClientTextInput: &demov1.ClientTextInputData{
				ReqId: "req-session2-text",
				Text:  "你还记得我上次跟你聊过什么吗？我的名字是什么？",
			},
		},
	})

	session2Response := receiveUntilEnd2(30 * time.Second)
	require.NotEmpty(t, session2Response, "应收到跨会话响应")

	var session2Texts []string
	for _, m := range session2Response {
		if m.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT {
			session2Texts = append(session2Texts, m.GetServerText().GetText())
		}
	}
	session2FullResponse := strings.Join(session2Texts, "")
	t.Logf("   跨会话响应: %s", session2FullResponse)

	// 验证跨会话记忆：AI 应该记住任何历史对话信息
	// 可能包含：张三、Go、李华、三体（预注入记忆）
	// 或者：杨佳岳、喜欢挂科、逃课（本次对话内容）
	crossSessionMemoryOK := strings.Contains(session2FullResponse, "张三") ||
		strings.Contains(session2FullResponse, "Go") ||
		strings.Contains(session2FullResponse, "李华") ||
		strings.Contains(session2FullResponse, "三体") ||
		strings.Contains(session2FullResponse, "杨佳岳") ||
		strings.Contains(session2FullResponse, "喜欢挂科") ||
		strings.Contains(session2FullResponse, "逃课")
	require.True(t, crossSessionMemoryOK,
		"跨会话记忆注入失败：AI 应该记住历史对话，响应: %s", session2FullResponse)
	t.Log("✅ 跨会话记忆注入成功")

	// 关闭新会话
	_ = wsConn2.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))

	// ========================================
	// 最终报告
	// ========================================
	t.Log("\n" + strings.Repeat("=", 60))
	t.Log("🎉 全流程测试通过")
	t.Log(strings.Repeat("=", 60))
	t.Log("测试覆盖功能：")
	t.Log("  ✅ 角色加载与配置")
	t.Log("  ✅ 记忆注入到系统提示词")
	t.Log("  ✅ 打招呼流程（greeting prompt）")
	t.Log("  ✅ 文本对话（LLM → TTS）")
	t.Log("  ✅ VLM 图片分析")
	t.Log("  ✅ 语音对话（ASR → LLM → TTS）")
	t.Log("  ✅ 上下文记忆（同会话）")
	t.Log("  ✅ 记忆总结（最近一轮摘要）")
	t.Log("  ✅ 记忆整合（长期记忆更新）")
	t.Log("  ✅ 跨会话记忆持久化")
}

// ============================================================================
// TestHealthEndpoint 健康检查端点测试
// ============================================================================
func TestHealthEndpoint(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	db := enttest.Open(t, "postgres",
		"host=localhost port=5432 user=postgres password=password dbname=demo sslmode=disable",
		enttest.WithOptions())
	defer db.Close()

	server := NewServer("localhost", 0, logger, ServerDeps{})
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
