package assembly

import (
	"errors"
	"reflect"
	"testing"
	"time"

	installedImpl "cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/installed/impl"
	"cnb.cool/mliev/open/go-web/pkg/container"
	configImpl "cnb.cool/mliev/open/go-web/pkg/server/config/impl"
	redisConfig "cnb.cool/mliev/open/go-web/pkg/server/redis/config"
	"github.com/muleiwu/gsr"
	"github.com/redis/go-redis/v9"
)

type nopLogger struct{}

func (nopLogger) Debug(string, ...gsr.LoggerField)  {}
func (nopLogger) Info(string, ...gsr.LoggerField)   {}
func (nopLogger) Notice(string, ...gsr.LoggerField) {}
func (nopLogger) Error(string, ...gsr.LoggerField)  {}
func (nopLogger) Warn(string, ...gsr.LoggerField)   {}
func (nopLogger) Fatal(string, ...gsr.LoggerField)  {}

var testContainerPriority = 100

func setupRedisAssemblyContainer(t *testing.T, isInstalled bool, settings map[string]any) {
	t.Helper()
	testContainerPriority++
	prio := testContainerPriority
	container.ResetAll()
	t.Cleanup(func() { container.ResetAll() })

	cfg := configImpl.NewConfig()
	for k, v := range settings {
		cfg.Set(k, v)
	}
	inst := &installedImpl.Installed{}
	inst.SetInstalled(isInstalled)

	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Provider](), cfg, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Logger](), nopLogger{}, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*installedImpl.Installed](), inst, prio))
}

func TestRedisAssemblySkipsWhenDisabled(t *testing.T) {
	setupRedisAssemblyContainer(t, true, map[string]any{
		"cache.driver":        "memory",
		"id_generator.driver": "local",
	})

	called := false
	got, err := (Redis{
		DisableSignalTrap: true,
		MakeFunc: func(*redisConfig.RedisConfig) (*redis.Client, error) {
			called = true
			return nil, errors.New("should not be called")
		},
	}).Assembly()
	if err != nil {
		t.Fatalf("expected nil error when redis disabled, got %v", err)
	}
	if called {
		t.Fatal("MakeFunc should not be called when redis is not required")
	}
	if client, ok := got.(*redis.Client); !ok || client != nil {
		t.Fatalf("expected typed nil *redis.Client, got %#v", got)
	}
}

func TestRedisAssemblyRetriesAndSucceedsWhenRequired(t *testing.T) {
	setupRedisAssemblyContainer(t, true, map[string]any{
		"cache.driver":                "redis",
		"id_generator.driver":         "local",
		"redis.startup_retry_timeout": "1s",
	})

	wantClient := &redis.Client{}
	attempts := 0
	got, err := (Redis{
		InitialInterval:   10 * time.Millisecond,
		MaxInterval:       20 * time.Millisecond,
		DisableSignalTrap: true,
		MakeFunc: func(*redisConfig.RedisConfig) (*redis.Client, error) {
			attempts++
			if attempts < 3 {
				return nil, errors.New("LOADING Redis is loading the dataset in memory")
			}
			return wantClient, nil
		},
	}).Assembly()
	if err != nil {
		t.Fatalf("expected retry recovery, got error: %v", err)
	}
	if got != wantClient || attempts != 3 {
		t.Fatalf("unexpected result: got=%v attempts=%d", got, attempts)
	}
}

func TestRedisAssemblyFailsFastWhenRequiredAndUnreachable(t *testing.T) {
	setupRedisAssemblyContainer(t, true, map[string]any{
		"cache.driver":                "memory",
		"id_generator.driver":         "redis",
		"redis.startup_retry_timeout": "50ms",
	})

	rootErr := errors.New("dial tcp 127.0.0.1:6379: connect: connection refused")
	attempts := 0
	got, err := (Redis{
		InitialInterval:   15 * time.Millisecond,
		MaxInterval:       20 * time.Millisecond,
		DisableSignalTrap: true,
		MakeFunc: func(*redisConfig.RedisConfig) (*redis.Client, error) {
			attempts++
			return nil, rootErr
		},
	}).Assembly()
	if err == nil || !errors.Is(err, rootErr) {
		t.Fatalf("expected wrapped error %v, got %v", rootErr, err)
	}
	if got != nil || attempts < 2 {
		t.Fatalf("expected nil result after multiple attempts, got=%#v attempts=%d", got, attempts)
	}
}
