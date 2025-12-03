package websocket

import (
	"log/slog"
	"sync"
)

// Manager 管理所有活跃的 WebSocket 连接
type Manager struct {
	connections map[string]*Connection
	mu          sync.RWMutex
	logger      *slog.Logger
}

// NewManager 创建连接管理器
func NewManager(logger *slog.Logger) *Manager {
	return &Manager{
		connections: make(map[string]*Connection),
		logger:      logger,
	}
}

// Register 注册连接
func (m *Manager) Register(conn *Connection) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.connections[conn.GetID()] = conn
	m.logger.Info("Connection registered",
		slog.String("conn_id", conn.GetID()),
		slog.Int("total_connections", len(m.connections)),
	)
}

// Unregister 注销连接
func (m *Manager) Unregister(connID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if conn, exists := m.connections[connID]; exists {
		conn.Close()
		delete(m.connections, connID)

		m.logger.Info("Connection unregistered",
			slog.String("conn_id", connID),
			slog.Int("total_connections", len(m.connections)),
		)
	}
}

// Get 获取连接
func (m *Manager) Get(connID string) (*Connection, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	conn, exists := m.connections[connID]
	return conn, exists
}

// GetAll 获取所有连接
func (m *Manager) GetAll() []*Connection {
	m.mu.RLock()
	defer m.mu.RUnlock()

	conns := make([]*Connection, 0, len(m.connections))
	for _, conn := range m.connections {
		conns = append(conns, conn)
	}

	return conns
}

// Count 获取连接数
func (m *Manager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return len(m.connections)
}

// CloseAll 关闭所有连接
func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.logger.Info("Closing all connections", slog.Int("count", len(m.connections)))

	for connID, conn := range m.connections {
		conn.Close()
		delete(m.connections, connID)
	}

	m.logger.Info("All connections closed")
}

