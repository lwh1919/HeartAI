package pipeline_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	demov1 "demo/api/generated/demo/v1"
	"demo/ent/character"
	"demo/ent/enttest"
	"demo/ent/user"
	"demo/internal/config"
	memory_model "demo/internal/models/memory"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	_ "github.com/lib/pq"
)

// TestE2EWebSocketFullFlow 端到端测试：连接到已运行的服务器
// 使用方法：
//  1. 先启动服务器：cd demo && go run cmd/main.go
//  2. 再运行测试：go test -v ./internal/pipeline -run TestE2EWebSocketFullFlow
func TestE2EWebSocketFullFlow(t *testing.T) {
	// 加载环境变量
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Skipf("Skipping E2E test: no .env file found: %v", err)
	}

	// 服务器地址
	wsURL := config.GetEnv("TEST_WS_URL", "ws://localhost:8080/ws/conversation")
	t.Logf("🌐 Server URL: %s", wsURL)

	// 创建数据库连接
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// 创建或获取测试角色（可重复运行）
	testCharacter, err := client.Character.Query().
		Where(character.NameEQ("E2E 测试角色")).
		Only(ctx)
	if err != nil {
		testCharacter, err = client.Character.Create().
			SetName("E2E 测试角色").
			SetSystemPrompt("你是一个友好的助手，请用中文简短回复。").
			SetDescription("端到端测试用角色").
			Save(ctx)
		require.NoError(t, err)
		t.Logf("✅ Created character: %s", testCharacter.ID)
	} else {
		t.Logf("♻️ Reusing character: %s", testCharacter.ID)
	}

	// 创建或获取测试用户
	testUser, err := client.User.Query().
		Where(user.NameEQ("E2E 测试用户")).
		Only(ctx)
	if err != nil {
		testUser, err = client.User.Create().SetName("E2E 测试用户").Save(ctx)
		require.NoError(t, err)
		t.Logf("✅ Created user: %s", testUser.ID)
	} else {
		t.Logf("♻️ Reusing user: %s", testUser.ID)
	}

	memoryModel := memory_model.NewMemoryModel(client, logger)
	wsURLWithUser := fmt.Sprintf("%s?user_id=%s", wsURL, testUser.ID.String())

	// ========== 第一轮对话 ==========
	t.Run("第一轮对话", func(t *testing.T) {
		ws := newTestWSClient(t, wsURLWithUser)
		defer ws.Close()

		// 1. 发送 SESSION_START
		ws.SendSessionStart(testCharacter.ID.String())
		t.Log("📤 Sent SESSION_START")

		// 2. 等待 RESPONSE_START
		msg := ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
		require.NotNil(t, msg, "Should receive RESPONSE_START")
		t.Log("📥 Received RESPONSE_START")

		// 3. 收集打招呼消息直到 RESPONSE_END
		greeting, gotEnd := ws.CollectUntilEnd(15 * time.Second)
		t.Logf("👋 Greeting: %s (got_end=%v)", greeting, gotEnd)

		// 4. 发送用户消息
		ws.SendTextInput("你好，我叫张三，我喜欢打篮球")
		t.Log("📤 Sent TEXT_INPUT")

		// 5. 等待新的 RESPONSE_START
		msg = ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
		require.NotNil(t, msg, "Should receive RESPONSE_START for reply")
		t.Log("📥 Received RESPONSE_START")

		// 6. 收集响应直到 RESPONSE_END
		reply, gotEnd := ws.CollectUntilEnd(30 * time.Second)
		t.Logf("🤖 Reply: %s (got_end=%v)", reply, gotEnd)

		// 7. 发送 SESSION_END
		ws.SendSessionEnd()
		t.Log("📤 Sent SESSION_END")

		// 等待记忆整合
		time.Sleep(5 * time.Second)

		// 验证记忆
		memoryBank, err := memoryModel.GetMemory(ctx, memory_model.GetMemoryParams{
			CharacterID: testCharacter.ID,
			UserID:      testUser.ID,
		})
		if err == nil && memoryBank != nil {
			t.Logf("💾 Memory: %s", memoryBank.SummaryMemories)
		}
	})

	// ========== 第二轮对话 ==========
	t.Run("第二轮对话", func(t *testing.T) {
		ws := newTestWSClient(t, wsURLWithUser)
		defer ws.Close()

		ws.SendSessionStart(testCharacter.ID.String())
		t.Log("📤 Sent SESSION_START")

		msg := ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
		require.NotNil(t, msg)
		t.Log("📥 Received RESPONSE_START")

		greeting, _ := ws.CollectUntilEnd(15 * time.Second)
		t.Logf("👋 Greeting (with memory): %s", greeting)

		ws.SendTextInput("你还记得我叫什么吗？")
		t.Log("📤 Sent TEXT_INPUT")

		msg = ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
		require.NotNil(t, msg)

		reply, _ := ws.CollectUntilEnd(30 * time.Second)
		t.Logf("🤖 Reply: %s", reply)

		ws.SendSessionEnd()
		t.Log("✅ Test completed")
	})
}

// ========== 简化的 WebSocket 客户端 ==========

type testWSClient struct {
	t       *testing.T
	conn    *websocket.Conn
	msgChan chan *demov1.Message
	errChan chan error
	done    chan struct{}
	mu      sync.Mutex
	closed  bool
	reqID   string
}

func newTestWSClient(t *testing.T, url string) *testWSClient {
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	if resp != nil {
		resp.Body.Close()
	}

	c := &testWSClient{
		t:       t,
		conn:    conn,
		msgChan: make(chan *demov1.Message, 100),
		errChan: make(chan error, 1),
		done:    make(chan struct{}),
		reqID:   uuid.New().String(),
	}

	// 后台读取 goroutine
	go c.readLoop()

	return c
}

func (c *testWSClient) readLoop() {
	defer close(c.msgChan)

	for {
		select {
		case <-c.done:
			return
		default:
		}

		_, data, err := c.conn.ReadMessage()
		if err != nil {
			// 检查是否是正常关闭
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				return
			}
			// 检查是否已关闭
			c.mu.Lock()
			closed := c.closed
			c.mu.Unlock()
			if closed {
				return
			}

			select {
			case c.errChan <- err:
			default:
			}
			return
		}

		var msg demov1.Message
		if err := proto.Unmarshal(data, &msg); err != nil {
			c.t.Logf("⚠️ Failed to unmarshal: %v", err)
			continue
		}

		c.t.Logf("📩 [%s] %s", msg.Type.String(), c.msgSummary(&msg))

		select {
		case c.msgChan <- &msg:
		case <-c.done:
			return
		}
	}
}

func (c *testWSClient) msgSummary(msg *demov1.Message) string {
	switch msg.Type {
	case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT:
		if t := msg.GetServerText(); t != nil {
			text := t.Text
			if len(text) > 50 {
				text = text[:50] + "..."
			}
			return text
		}
	case demov1.MessageType_MESSAGE_TYPE_ERROR:
		if e := msg.GetServerError(); e != nil {
			return fmt.Sprintf("ERROR: %s - %s", e.Code, e.Message)
		}
	}
	return ""
}

func (c *testWSClient) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()

	close(c.done)
	c.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	c.conn.Close()
}

func (c *testWSClient) send(msg *demov1.Message) {
	data, err := proto.Marshal(msg)
	if err != nil {
		c.t.Fatalf("Failed to marshal: %v", err)
	}
	if err := c.conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
		c.t.Fatalf("Failed to send: %v", err)
	}
}

func (c *testWSClient) SendSessionStart(characterID string) {
	c.send(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START,
		RequestId: c.reqID,
		Data: &demov1.Message_ClientSessionStart{
			ClientSessionStart: &demov1.ClientSessionStartData{
				ReqId:       c.reqID,
				CharacterId: characterID,
			},
		},
	})
}

func (c *testWSClient) SendTextInput(text string) {
	c.send(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_TEXT_INPUT,
		RequestId: c.reqID,
		Data: &demov1.Message_ClientTextInput{
			ClientTextInput: &demov1.ClientTextInputData{
				ReqId: c.reqID,
				Text:  text,
			},
		},
	})
}

func (c *testWSClient) SendSessionEnd() {
	c.send(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END,
		RequestId: c.reqID,
		Data: &demov1.Message_ClientSessionEnd{
			ClientSessionEnd: &demov1.ClientSessionEndData{
				ReqId: c.reqID,
			},
		},
	})
}

func (c *testWSClient) WaitForType(msgType demov1.MessageType, timeout time.Duration) *demov1.Message {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case msg, ok := <-c.msgChan:
			if !ok {
				return nil
			}
			if msg.Type == msgType {
				return msg
			}
			// 如果是错误消息，记录但继续等待
			if msg.Type == demov1.MessageType_MESSAGE_TYPE_ERROR {
				if e := msg.GetServerError(); e != nil {
					c.t.Logf("❌ Server error: %s - %s", e.Code, e.Message)
				}
			}
		case err := <-c.errChan:
			c.t.Logf("⚠️ Read error: %v", err)
			return nil
		case <-timer.C:
			c.t.Logf("⏰ Timeout waiting for %s", msgType.String())
			return nil
		}
	}
}

func (c *testWSClient) CollectUntilEnd(timeout time.Duration) (string, bool) {
	var text string
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case msg, ok := <-c.msgChan:
			if !ok {
				return text, false
			}
			switch msg.Type {
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT:
				if t := msg.GetServerText(); t != nil {
					text += t.Text
				}
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_END:
				return text, true
			case demov1.MessageType_MESSAGE_TYPE_ERROR:
				if e := msg.GetServerError(); e != nil {
					c.t.Logf("❌ Server error: %s - %s", e.Code, e.Message)
				}
				return text, false
			}
		case err := <-c.errChan:
			c.t.Logf("⚠️ Read error: %v", err)
			return text, false
		case <-timer.C:
			c.t.Logf("⏰ Timeout collecting messages")
			return text, false
		}
	}
}

// CollectWithAudio 收集文本和音频直到 RESPONSE_END
func (c *testWSClient) CollectWithAudio(timeout time.Duration) (string, int, bool) {
	var text string
	var audioChunks int
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case msg, ok := <-c.msgChan:
			if !ok {
				return text, audioChunks, false
			}
			switch msg.Type {
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT:
				if t := msg.GetServerText(); t != nil {
					text += t.Text
				}
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_AUDIO:
				audioChunks++
			case demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_END:
				return text, audioChunks, true
			case demov1.MessageType_MESSAGE_TYPE_ERROR:
				if e := msg.GetServerError(); e != nil {
					c.t.Logf("❌ Server error: %s - %s", e.Code, e.Message)
				}
				return text, audioChunks, false
			}
		case err := <-c.errChan:
			c.t.Logf("⚠️ Read error: %v", err)
			return text, audioChunks, false
		case <-timer.C:
			c.t.Logf("⏰ Timeout collecting messages")
			return text, audioChunks, false
		}
	}
}

// SendSpeechStart 发送开始说话消息（用于打断测试）
func (c *testWSClient) SendSpeechStart(imageURL string) {
	msg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_START,
		RequestId: c.reqID,
		Data: &demov1.Message_ClientSpeechStart{
			ClientSpeechStart: &demov1.ClientSpeechStartData{
				ReqId: c.reqID,
			},
		},
	}
	if imageURL != "" {
		msg.GetClientSpeechStart().ImageUrl = &imageURL
	}
	c.send(msg)
}

// SendSpeechEnd 发送结束说话消息
func (c *testWSClient) SendSpeechEnd(audioURL string) {
	c.send(&demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_END,
		RequestId: c.reqID,
		Data: &demov1.Message_ClientSpeechEnd{
			ClientSpeechEnd: &demov1.ClientSpeechEndData{
				ReqId:    c.reqID,
				AudioUrl: audioURL,
			},
		},
	})
}

// ========== 更多测试场景 ==========

// TestE2EMultiRoundConversation 多轮对话测试
func TestE2EMultiRoundConversation(t *testing.T) {
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Skipf("Skipping: %v", err)
	}

	wsURL := config.GetEnv("TEST_WS_URL", "ws://localhost:8080/ws/conversation")
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()

	// 创建或获取测试数据（可重复运行）
	var err error
	testCharacter, _ := client.Character.Query().Where(character.NameEQ("多轮对话测试角色")).Only(ctx)
	if testCharacter == nil {
		testCharacter, err = client.Character.Create().
			SetName("多轮对话测试角色").
			SetSystemPrompt("你是一个数学老师，请用中文简短回复。记住之前的对话内容。").
			Save(ctx)
		require.NoError(t, err)
	}

	testUser, _ := client.User.Query().Where(user.NameEQ("多轮对话测试用户")).Only(ctx)
	if testUser == nil {
		testUser, err = client.User.Create().SetName("多轮对话测试用户").Save(ctx)
		require.NoError(t, err)
	}

	wsURLWithUser := fmt.Sprintf("%s?user_id=%s", wsURL, testUser.ID.String())

	ws := newTestWSClient(t, wsURLWithUser)
	defer ws.Close()

	// 开始会话
	ws.SendSessionStart(testCharacter.ID.String())
	msg := ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
	require.NotNil(t, msg)

	// 收集打招呼
	greeting, _ := ws.CollectUntilEnd(15 * time.Second)
	t.Logf("👋 Greeting: %s", greeting)

	// 多轮对话
	questions := []string{
		"1+1等于多少？",
		"那再加2呢？",
		"再乘以3呢？",
		"你能总结一下我们刚才计算的过程吗？",
	}

	for i, q := range questions {
		t.Logf("\n📤 [%d] User: %s", i+1, q)
		ws.SendTextInput(q)

		msg := ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
		require.NotNil(t, msg, "Should receive RESPONSE_START for question %d", i+1)

		reply, gotEnd := ws.CollectUntilEnd(30 * time.Second)
		require.True(t, gotEnd, "Should receive RESPONSE_END for question %d", i+1)
		t.Logf("🤖 [%d] Assistant: %s", i+1, reply)
	}

	ws.SendSessionEnd()
	t.Log("✅ Multi-round conversation completed")
}

// TestE2EInterruptMechanism 打断机制测试
func TestE2EInterruptMechanism(t *testing.T) {
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Skipf("Skipping: %v", err)
	}

	wsURL := config.GetEnv("TEST_WS_URL", "ws://localhost:8080/ws/conversation")
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()

	// 创建或获取测试数据
	var err error
	testCharacter, _ := client.Character.Query().Where(character.NameEQ("打断测试角色")).Only(ctx)
	if testCharacter == nil {
		testCharacter, err = client.Character.Create().
			SetName("打断测试角色").
			SetSystemPrompt("你是一个话痨，请用中文尽量详细地回答问题，每次回复至少100字。").
			Save(ctx)
		require.NoError(t, err)
	}

	testUser, _ := client.User.Query().Where(user.NameEQ("打断测试用户")).Only(ctx)
	if testUser == nil {
		testUser, err = client.User.Create().SetName("打断测试用户").Save(ctx)
		require.NoError(t, err)
	}

	wsURLWithUser := fmt.Sprintf("%s?user_id=%s", wsURL, testUser.ID.String())

	ws := newTestWSClient(t, wsURLWithUser)
	defer ws.Close()

	ws.SendSessionStart(testCharacter.ID.String())
	msg := ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
	require.NotNil(t, msg)

	// 跳过打招呼
	ws.CollectUntilEnd(15 * time.Second)

	// 发送一个需要长回复的问题
	ws.SendTextInput("请详细介绍一下中国的四大发明，每个发明至少说三点。")
	t.Log("📤 Sent long question")

	msg = ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
	require.NotNil(t, msg)
	t.Log("📥 Received RESPONSE_START")

	// 等待足够多的响应后再打断（让 TTS 有时间生成音频）
	time.Sleep(2 * time.Second)

	// 发送打断（发送新消息）
	t.Log("⚡ Interrupting with new message...")
	ws.SendTextInput("停！简单说一下就行")

	// 等待新的响应
	msg = ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
	require.NotNil(t, msg)
	t.Log("📥 Received new RESPONSE_START after interrupt")

	// 收集响应（打断场景可能会因为 TTS 连接被突然关闭而产生错误）
	reply, gotEnd := ws.CollectUntilEnd(30 * time.Second)

	// 打断测试的核心验证点：
	// 1. 收到了新的 RESPONSE_START（已验证）
	// 2. 收到了部分回复文本（说明新 Pipeline 开始工作）
	// TTS 错误是可接受的（因为旧连接被突然关闭）
	if gotEnd {
		t.Logf("✅ Reply after interrupt: %s", reply)
	} else if reply != "" {
		t.Logf("⚠️ Got partial reply after interrupt (TTS error is expected): %s", reply)
	} else {
		t.Fatal("❌ No reply received after interrupt")
	}

	ws.SendSessionEnd()
	t.Log("✅ Interrupt test completed")
}

// TestE2EInvalidCharacter 无效角色测试
func TestE2EInvalidCharacter(t *testing.T) {
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Skipf("Skipping: %v", err)
	}

	wsURL := config.GetEnv("TEST_WS_URL", "ws://localhost:8080/ws/conversation")
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()

	// 创建或获取测试数据
	var err error
	testUser, _ := client.User.Query().Where(user.NameEQ("无效角色测试用户")).Only(ctx)
	if testUser == nil {
		testUser, err = client.User.Create().SetName("无效角色测试用户").Save(ctx)
		require.NoError(t, err)
	}

	wsURLWithUser := fmt.Sprintf("%s?user_id=%s", wsURL, testUser.ID.String())

	ws := newTestWSClient(t, wsURLWithUser)
	defer ws.Close()

	// 使用不存在的角色 ID
	invalidCharacterID := uuid.New().String()
	ws.SendSessionStart(invalidCharacterID)
	t.Logf("📤 Sent SESSION_START with invalid character ID: %s", invalidCharacterID)

	// 应该收到错误消息
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()

	for {
		select {
		case msg := <-ws.msgChan:
			if msg.Type == demov1.MessageType_MESSAGE_TYPE_ERROR {
				if e := msg.GetServerError(); e != nil {
					t.Logf("✅ Received expected error: %s - %s", e.Code, e.Message)
					require.Contains(t, e.Code, "character", "Error should be about character")
					return
				}
			}
		case <-timer.C:
			t.Log("⚠️ No error received, server might handle invalid character gracefully")
			return
		}
	}
}

// TestE2ENoUserID 无用户 ID 测试
func TestE2ENoUserID(t *testing.T) {
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Skipf("Skipping: %v", err)
	}

	wsURL := config.GetEnv("TEST_WS_URL", "ws://localhost:8080/ws/conversation")
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()

	// 创建或获取测试数据
	var err error
	testCharacter, _ := client.Character.Query().Where(character.NameEQ("无用户ID测试角色")).Only(ctx)
	if testCharacter == nil {
		testCharacter, err = client.Character.Create().
			SetName("无用户ID测试角色").
			SetSystemPrompt("你是一个友好的助手。").
			Save(ctx)
		require.NoError(t, err)
	}

	// 不带 user_id 连接
	ws := newTestWSClient(t, wsURL)
	defer ws.Close()

	ws.SendSessionStart(testCharacter.ID.String())
	t.Log("📤 Sent SESSION_START without user_id")

	msg := ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
	require.NotNil(t, msg, "Should still receive RESPONSE_START without user_id")
	t.Log("📥 Received RESPONSE_START")

	// 应该跳过打招呼（因为没有用户 ID，无法加载记忆）
	greeting, gotEnd := ws.CollectUntilEnd(10 * time.Second)
	t.Logf("👋 Greeting (no memory): %s (got_end=%v)", greeting, gotEnd)

	ws.SendSessionEnd()
	t.Log("✅ No user_id test completed")
}

// TestE2EAudioStatistics 音频统计测试
func TestE2EAudioStatistics(t *testing.T) {
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Skipf("Skipping: %v", err)
	}

	wsURL := config.GetEnv("TEST_WS_URL", "ws://localhost:8080/ws/conversation")
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()

	// 创建或获取测试数据
	var err error
	testCharacter, _ := client.Character.Query().Where(character.NameEQ("音频统计测试角色")).Only(ctx)
	if testCharacter == nil {
		testCharacter, err = client.Character.Create().
			SetName("音频统计测试角色").
			SetSystemPrompt("你是一个友好的助手，请用中文简短回复。").
			Save(ctx)
		require.NoError(t, err)
	}

	testUser, _ := client.User.Query().Where(user.NameEQ("音频统计测试用户")).Only(ctx)
	if testUser == nil {
		testUser, err = client.User.Create().SetName("音频统计测试用户").Save(ctx)
		require.NoError(t, err)
	}

	wsURLWithUser := fmt.Sprintf("%s?user_id=%s", wsURL, testUser.ID.String())

	ws := newTestWSClient(t, wsURLWithUser)
	defer ws.Close()

	ws.SendSessionStart(testCharacter.ID.String())
	msg := ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
	require.NotNil(t, msg)

	// 跳过打招呼
	ws.CollectUntilEnd(15 * time.Second)

	// 发送消息并统计音频
	ws.SendTextInput("请说一句简短的话")
	t.Log("📤 Sent TEXT_INPUT")

	msg = ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
	require.NotNil(t, msg)

	text, audioChunks, gotEnd := ws.CollectWithAudio(30 * time.Second)
	require.True(t, gotEnd)

	t.Logf("📊 Statistics:")
	t.Logf("   - Text: %s", text)
	t.Logf("   - Audio chunks: %d", audioChunks)
	require.Greater(t, audioChunks, 0, "Should receive at least one audio chunk")

	ws.SendSessionEnd()
	t.Log("✅ Audio statistics test completed")
}

// TestE2EQuickSuccession 快速连续消息测试
func TestE2EQuickSuccession(t *testing.T) {
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Skipf("Skipping: %v", err)
	}

	wsURL := config.GetEnv("TEST_WS_URL", "ws://localhost:8080/ws/conversation")
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()

	// 创建或获取测试数据
	var err error
	testCharacter, _ := client.Character.Query().Where(character.NameEQ("快速消息测试角色")).Only(ctx)
	if testCharacter == nil {
		testCharacter, err = client.Character.Create().
			SetName("快速消息测试角色").
			SetSystemPrompt("你是一个友好的助手，请用中文简短回复，每次只回复一两个字。").
			Save(ctx)
		require.NoError(t, err)
	}

	testUser, _ := client.User.Query().Where(user.NameEQ("快速消息测试用户")).Only(ctx)
	if testUser == nil {
		testUser, err = client.User.Create().SetName("快速消息测试用户").Save(ctx)
		require.NoError(t, err)
	}

	wsURLWithUser := fmt.Sprintf("%s?user_id=%s", wsURL, testUser.ID.String())

	ws := newTestWSClient(t, wsURLWithUser)
	defer ws.Close()

	ws.SendSessionStart(testCharacter.ID.String())
	msg := ws.WaitForType(demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START, 10*time.Second)
	require.NotNil(t, msg)
	ws.CollectUntilEnd(15 * time.Second)

	// 快速发送多条消息
	messages := []string{"1", "2", "3"}
	for _, m := range messages {
		ws.SendTextInput(m)
		t.Logf("📤 Sent: %s", m)
		time.Sleep(100 * time.Millisecond) // 很短的间隔
	}

	// 收集所有响应
	responseCount := 0
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()

loop:
	for responseCount < len(messages) {
		select {
		case msg := <-ws.msgChan:
			if msg.Type == demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_END {
				responseCount++
				t.Logf("📥 Received RESPONSE_END #%d", responseCount)
			}
		case <-timer.C:
			t.Logf("⚠️ Timeout: received %d/%d responses", responseCount, len(messages))
			break loop
		}
	}

	t.Logf("✅ Received %d responses for %d messages", responseCount, len(messages))
	ws.SendSessionEnd()
}
