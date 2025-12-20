package registry

import (
	"fmt"
	"log/slog"
)

type RegistryFactory[T any] func(s *slog.Logger) (T, error)

type Registry[T any] struct {
	providers map[string]RegistryFactory[T] //可以考虑使用线程安全map
}

func NewRegistry[T any]() *Registry[T] {
	return &Registry[T]{
		providers: make(map[string]RegistryFactory[T]),
	}
}

func (r *Registry[T]) register(name string, factory RegistryFactory[T]) {
	if factory == nil {
		panic(fmt.Sprintf("registry: factory for '%s' is nil", name))
	}

	r.providers[name] = factory
}

func (r *Registry[T]) MustRegister(name string, factory RegistryFactory[T]) {
	if r.providers[name] != nil {
		panic(fmt.Sprintf("registry: provider '%s' already registered", name))
	}

	r.register(name, factory)
}

// fallback: 当 name 不存在时使用的降级选项（通常是 "mock"）
func (r *Registry[T]) Create(name string, logger *slog.Logger, fallback string) (T, error) {
	factory := r.providers[name]

	if factory == nil && fallback != "" {
		logger.Warn("Provider not found, using fallback",
			slog.String("requested", name),
			slog.String("fallback", fallback))
		factory = r.providers[fallback]
	}

	if factory == nil {
		var zero T
		return zero, fmt.Errorf("registry: provider '%s' not registered (fallback '%s' also unavailable)", name, fallback)
	}

	return factory(logger)
}

// List 列出所有已注册的 Provider
func (r *Registry[T]) List() []string {
	names := make([]string, 0, len(r.providers))
	for name := range r.providers {
		names = append(names, name)
	}
	return names
}
