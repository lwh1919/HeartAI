package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	common "demo/internal/infra/a2a/go_common"
)

var (
	host = flag.String("host", "localhost", "Server host")
	port = flag.Int("port", 10031, "Server port") // Use a different port than travel_agent
)

var agentCard = common.AgentCard{
	Name:        "ULearning Agent",
	Description: "Agent for managing ULearning attendance and courses.",
	Version:     "1.0.0",
	Capabilities: common.AgentCapabilities{
		Streaming:         false,
		PushNotifications: false,
	},
	Skills: []common.AgentSkill{
		{
			ID:          "ulearning_management",
			Name:        "ULearning Management",
			Description: "Handles login, checking course activities, and signing in.",
			Tags:        []string{"education", "attendance", "ulearning"},
			Examples: []string{
				"Check my attendance for today",
				"Sign me in to the current class",
			},
		},
	},
}

func main() {
	flag.Parse()
	logger := slog.Default()
	logger.Info("UL Agent starting", slog.String("host", *host), slog.Int("port", *port))

	loadEnvFile(".env")
	agentCard.URL = fmt.Sprintf("http://%s:%d", *host, *port)

	ctx := context.Background()
	agent, err := NewULAgent(ctx)	
	if err != nil {
		logger.Error("Failed to create UL agent", slog.String("error", err.Error()))
		os.Exit(1)
	}

	taskManager := NewULTaskManager(agent)

	http.HandleFunc("/.well-known/agent.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(agentCard)
	})

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		handleJSONRPC(w, r, taskManager)
	})

	addr := fmt.Sprintf("%s:%d", *host, *port)
	logger.Info("Starting UL Agent", slog.String("addr", addr))

	if err := http.ListenAndServe(addr, nil); err != nil {
		logger.Error("Server failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func handleJSONRPC(w http.ResponseWriter, r *http.Request, taskManager *ULTaskManager) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
		ID      interface{}     `json:"id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	var result interface{}
	var err error

	switch req.Method {
	case "agent.process", "tasks/send": // Handle both potential method names

		var params common.TaskSendParams
		if err := json.Unmarshal(req.Params, &params); err != nil {

			err = fmt.Errorf("invalid params: %v", err)
			break
		}
		// Assuming ID is string or we generate one if missing?
		// task_manager expects ID in params.
		result, err = taskManager.SendTask(r.Context(), params)
		if err != nil {
			slog.Error("Task processing failed", "error", err)
		} else {

		}
	default:

		err = fmt.Errorf("method not found: %s", req.Method)
	}

	resp := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      req.ID,
	}

	if err != nil {
		resp["error"] = map[string]interface{}{
			"code":    -32603,
			"message": err.Error(),
		}
	} else {
		resp["result"] = result
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if len(line) == 0 {
			continue
		}
		if line[0] == '#' {
			continue
		}
		for i := 0; i < len(line); i++ {
			if line[i] == '=' {
				k := line[:i]
				v := line[i+1:]
				os.Setenv(k, v)
				break
			}
		}
	}
}
