// Package common 提供推送通知监听器
package common

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
)

// PushNotificationListener 推送通知监听器
// 在后台启动 HTTP 服务器，接收 Agent 的主动推送
type PushNotificationListener struct {
	Host             string
	Port             int
	server           *http.Server
	wg               sync.WaitGroup
	notificationChan chan map[string]interface{} // 用于测试接收通知
	validationChan   chan string                 // 用于测试接收验证请求
}

// NewPushNotificationListener 创建推送通知监听器
func NewPushNotificationListener(host string, port int) *PushNotificationListener {
	return &PushNotificationListener{
		Host:             host,
		Port:             port,
		notificationChan: make(chan map[string]interface{}, 10),
		validationChan:   make(chan string, 10),
	}
}

// GetNotificationChannel 获取通知通道（用于测试）
func (l *PushNotificationListener) GetNotificationChannel() <-chan map[string]interface{} {
	return l.notificationChan
}

// GetValidationChannel 获取验证通道（用于测试）
func (l *PushNotificationListener) GetValidationChannel() <-chan string {
	return l.validationChan
}

// Start 启动监听器（非阻塞）
func (l *PushNotificationListener) Start() error {
	// 创建 HTTP 路由
	mux := http.NewServeMux()

	// 统一的 /notify 端点，根据 HTTP 方法分发
	mux.HandleFunc("/notify", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			l.handleValidation(w, r)
		case http.MethodPost:
			l.handleNotification(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// 创建 HTTP 服务器
	l.server = &http.Server{
		Addr:    fmt.Sprintf("%s:%d", l.Host, l.Port),
		Handler: mux,
	}

	// 在 goroutine 中启动服务器
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		if err := l.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("Push notification server error: %v", err)
		}
	}()

	return nil
}

// Stop 停止监听器
func (l *PushNotificationListener) Stop() error {
	if l.server != nil {
		return l.server.Close()
	}
	return nil
}

// handleValidation 处理验证请求（GET /notify）
// Agent 会发送 GET 请求验证 URL 是否可达
func (l *PushNotificationListener) handleValidation(w http.ResponseWriter, r *http.Request) {
	// 获取 validationToken
	validationToken := r.URL.Query().Get("validationToken")

	if validationToken == "" {
		http.Error(w, "Missing validationToken", http.StatusBadRequest)
		return
	}

	// 发送到测试通道
	select {
	case l.validationChan <- validationToken:
	default:
	}

	// 原样返回 validationToken
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(validationToken))
}

// handleNotification 处理推送通知（POST /notify）
func (l *PushNotificationListener) handleNotification(w http.ResponseWriter, r *http.Request) {
	// 读取请求体
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	// 解析 JSON
	var notification map[string]interface{}
	if err := json.Unmarshal(body, &notification); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// 发送到测试通道
	select {
	case l.notificationChan <- notification:
	default:
		// 如果通道满了，不阻塞
	}

	// 返回 200 OK
	w.WriteHeader(http.StatusOK)
}

// GetNotificationURL 获取推送通知 URL
func (l *PushNotificationListener) GetNotificationURL() string {
	return fmt.Sprintf("http://%s:%d/notify", l.Host, l.Port)
}
