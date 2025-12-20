package registry_test

import (
	"fmt"
	"log/slog"
	"os"
	"testing"

	"demo/internal/infra/ai/registry"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ========================================
// 测试辅助
// ========================================

type testClient struct {
	name string
}

func (t *testClient) GetName() string {
	return t.name
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelError,
	}))
}

func testFactory(name string) registry.RegistryFactory[*testClient] {
	return func(l *slog.Logger) (*testClient, error) {
		return &testClient{name: name}, nil
	}
}

// ========================================
// 核心功能测试
// ========================================

func TestRegistry_RegisterAndCreate(t *testing.T) {
	reg := registry.NewRegistry[*testClient]()
	logger := testLogger()

	// 注册
	reg.MustRegister("test", testFactory("test"))
	assert.Contains(t, reg.List(), "test")

	// 创建
	client, err := reg.Create("test", logger, "")
	require.NoError(t, err)
	assert.Equal(t, "test", client.GetName())
}

func TestRegistry_DuplicateRegister_Panic(t *testing.T) {
	reg := registry.NewRegistry[*testClient]()

	reg.MustRegister("test", testFactory("test"))

	assert.Panics(t, func() {
		reg.MustRegister("test", testFactory("test"))
	})
}

func TestRegistry_Create_Scenarios(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(*registry.Registry[*testClient])
		provider string
		fallback string
		wantErr  bool
		wantName string
	}{
		{
			name: "存在的 provider",
			setup: func(r *registry.Registry[*testClient]) {
				r.MustRegister("test", testFactory("test"))
			},
			provider: "test",
			fallback: "",
			wantErr:  false,
			wantName: "test",
		},
		{
			name: "不存在的 provider + fallback",
			setup: func(r *registry.Registry[*testClient]) {
				r.MustRegister("fallback", testFactory("fallback"))
			},
			provider: "unknown",
			fallback: "fallback",
			wantErr:  false,
			wantName: "fallback",
		},
		{
			name:     "不存在的 provider + 无 fallback",
			setup:    func(r *registry.Registry[*testClient]) {},
			provider: "unknown",
			fallback: "",
			wantErr:  true,
		},
		{
			name: "工厂返回错误",
			setup: func(r *registry.Registry[*testClient]) {
				r.MustRegister("error", func(l *slog.Logger) (*testClient, error) {
					return nil, fmt.Errorf("factory error")
				})
			},
			provider: "error",
			fallback: "",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := registry.NewRegistry[*testClient]()
			tt.setup(reg)

			client, err := reg.Create(tt.provider, testLogger(), tt.fallback)

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantName, client.GetName())
		})
	}
}

func TestRegistry_List(t *testing.T) {
	reg := registry.NewRegistry[*testClient]()

	reg.MustRegister("p1", testFactory("p1"))
	reg.MustRegister("p2", testFactory("p2"))
	reg.MustRegister("p3", testFactory("p3"))

	providers := reg.List()
	assert.Len(t, providers, 3)
	assert.ElementsMatch(t, []string{"p1", "p2", "p3"}, providers)
}
