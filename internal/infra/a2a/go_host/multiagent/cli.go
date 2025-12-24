// Package multiagent 提供 Go MultiAgent Host 核心逻辑及 CLI
// TODO 暂时保留命令行交互，后续重构a2a模块
package multiagent

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/google/uuid"
)

// RunCLI 启动交互式 REPL
func RunCLI(agentsFlag, modelFlag, sessionFlag string) {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	// 创建 Host Agent
	host, err := NewHostAgentFromEnv()
	if err != nil {
		log.Fatalf("❌ Failed to create host agent: %v", err)
	}

	if modelFlag != "" {
		host.modelID = modelFlag
	}

	fmt.Println("🚀 Go MultiAgent Host Started")
	fmt.Printf("🤖 Using model: %s\n", host.modelID)

	// 加载初始 Agents
	if agentsFlag != "" {
		agentURLs := strings.Split(agentsFlag, ",")
		if err := host.LoadInitialAgents(agentURLs); err != nil {
			log.Printf("⚠️  Warning: %v", err)
		}
	} else {
		fmt.Println("💡 No agents specified. Use /add <agent_url> to add agents.")
	}

	// 获取或生成 session ID
	sessionID := sessionFlag
	if sessionID == "" {
		sessionID = uuid.New().String()[:8]
	}

	fmt.Printf("📝 Session ID: %s\n", sessionID)
	printHelp()

	// 启动交互式 REPL
	runREPL(host, sessionID)
}

// runREPL 运行交互式 REPL 循环
func runREPL(host *HostAgent, sessionID string) {
	scanner := bufio.NewScanner(os.Stdin)
	ctx := context.Background()

	for {
		// 显示提示符
		fmt.Printf("\n[Session: %s] You: ", sessionID)

		// 读取用户输入
		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		// 处理命令
		if strings.HasPrefix(input, "/") {
			if !handleCommand(input, host, &sessionID) {
				break // /quit 命令
			}
			continue
		}

		// 处理普通消息
		fmt.Print("\n[Host] Thinking...\n")
		response, err := host.ProcessMessage(ctx, input, sessionID)
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			continue
		}

		fmt.Printf("\n[Host] %s\n", response)
	}

	if err := scanner.Err(); err != nil {
		log.Printf("Scanner error: %v", err)
	}

	fmt.Println("\n👋 Goodbye!")
}

// handleCommand 处理 CLI 命令
// 返回 false 表示退出程序
func handleCommand(cmd string, host *HostAgent, currentSessionID *string) bool {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return true
	}

	switch parts[0] {
	case "/quit", "/q", "/exit":
		return false

	case "/help", "/h":
		printHelp()

	case "/list", "/ls":
		handleListAgents(host)

	case "/add":
		if len(parts) < 2 {
			fmt.Println("Usage: /add <agent_url>")
			fmt.Println("Example: /add http://localhost:10000")
			return true
		}
		agentURL := parts[1]
		if err := host.RegisterAgent(agentURL); err != nil {
			fmt.Printf("❌ Failed to add agent: %v\n", err)
		} else {
			fmt.Printf("✅ Agent added successfully\n")
		}

	case "/remove", "/rm":
		if len(parts) < 2 {
			fmt.Println("Usage: /remove <agent_name>")
			return true
		}
		agentName := parts[1]
		if err := host.remoteManager.RemoveAgent(agentName); err != nil {
			fmt.Printf("❌ Failed to remove agent: %v\n", err)
		} else {
			fmt.Printf("✅ Agent '%s' removed successfully\n", agentName)
		}

	case "/session", "/s":
		if len(parts) < 2 {
			fmt.Printf("Current session: %s\n", *currentSessionID)
			return true
		}
		newSessionID := parts[1]
		*currentSessionID = newSessionID
		fmt.Printf("✅ Switched to session: %s\n", newSessionID)

	case "/history", "/hist":
		handleHistory(host, *currentSessionID)

	case "/clear":
		host.sessionManager.ClearHistory(*currentSessionID)
		fmt.Println("✅ Session history cleared")

	case "/sessions":
		sessions := host.sessionManager.ListSessions()
		if len(sessions) == 0 {
			fmt.Println("No active sessions")
		} else {
			fmt.Println("\n📋 Active Sessions:")
			for i, sid := range sessions {
				marker := ""
				if sid == *currentSessionID {
					marker = " (current)"
				}
				fmt.Printf("  %d. %s%s\n", i+1, sid, marker)
			}
		}

	default:
		fmt.Printf("Unknown command: %s\n", parts[0])
		fmt.Println("Type /help for available commands")
	}

	return true
}

// handleListAgents 列出所有已注册的 Agent
func handleListAgents(host *HostAgent) {
	agents := host.remoteManager.ListAgents()
	if len(agents) == 0 {
		fmt.Println("\n📋 No agents registered")
		fmt.Println("Use /add <agent_url> to add agents")
		return
	}

	fmt.Println("\n📋 Registered Agents:")
	for i, agent := range agents {
		streamingMark := ""
		if agent.Streaming {
			streamingMark = " [streaming]"
		}
		fmt.Printf("  %d. %s%s\n", i+1, agent.Name, streamingMark)
		fmt.Printf("     %s\n", agent.Description)
		if agent.URL != "" {
			fmt.Printf("     URL: %s\n", agent.URL)
		}
	}
}

// handleHistory 显示会话历史
func handleHistory(host *HostAgent, sessionID string) {
	history := host.sessionManager.GetHistory(sessionID)
	if len(history) == 0 {
		fmt.Println("\n📜 No conversation history")
		return
	}

	fmt.Println("\n📜 Conversation History:")
	for i, msg := range history {
		role := msg.Role
		content := msg.Content

		// 截断过长的内容
		if len(content) > 200 {
			content = content[:200] + "..."
		}

		fmt.Printf("  %d. [%s] %s\n", i+1, role, content)
	}
}

// printHelp 打印帮助信息
func printHelp() {
	fmt.Println("\n📚 Available Commands:")
	fmt.Println("  /help, /h          - Show this help message")
	fmt.Println("  /list, /ls         - List all registered agents")
	fmt.Println("  /add <url>         - Add a new remote agent")
	fmt.Println("  /remove <name>     - Remove an agent")
	fmt.Println("  /session <id>      - Switch to a different session")
	fmt.Println("  /sessions          - List all active sessions")
	fmt.Println("  /history, /hist    - Show conversation history")
	fmt.Println("  /clear             - Clear current session history")
	fmt.Println("  /quit, /q, /exit   - Exit the program")
	fmt.Println("\nTo send a message, just type normally (without /)")
}
