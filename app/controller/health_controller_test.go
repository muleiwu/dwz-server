package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"cnb.cool/mliev/dwz/dwz-server/v2/app/dto"
	"cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/database"
	installedImpl "cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/installed/impl"
	"cnb.cool/mliev/open/go-web/pkg/container"
	cacheDriver "cnb.cool/mliev/open/go-web/pkg/server/cache/driver"
	configImpl "cnb.cool/mliev/open/go-web/pkg/server/config/impl"
	dbConfig "cnb.cool/mliev/open/go-web/pkg/server/database/config"
	httpInterfaces "cnb.cool/mliev/open/go-web/pkg/server/http_server/interfaces"
	"github.com/muleiwu/gsr"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type healthTestLogger struct{}

func (healthTestLogger) Debug(string, ...gsr.LoggerField)  {}
func (healthTestLogger) Info(string, ...gsr.LoggerField)   {}
func (healthTestLogger) Notice(string, ...gsr.LoggerField) {}
func (healthTestLogger) Error(string, ...gsr.LoggerField)  {}
func (healthTestLogger) Warn(string, ...gsr.LoggerField)   {}
func (healthTestLogger) Fatal(string, ...gsr.LoggerField)  {}

type mockRouterContext struct {
	httpInterfaces.RouterContextInterface
	req      *http.Request
	params   map[string]string
	jsonCode int
	jsonBody any
	htmlCode int
	htmlName string
	htmlData any
}

func newMockRouterContext(path string) *mockRouterContext {
	return &mockRouterContext{
		req:    httptest.NewRequest(http.MethodGet, path, nil),
		params: make(map[string]string),
	}
}

func (m *mockRouterContext) Request() *http.Request          { return m.req }
func (m *mockRouterContext) Param(key string) string         { return m.params[key] }
func (m *mockRouterContext) Get(key string) any              { return m.params[key] }
func (m *mockRouterContext) Host() string                    { return "dwz.local" }
func (m *mockRouterContext) ClientIP() string                { return "127.0.0.1" }
func (m *mockRouterContext) GetHeader(string) string         { return "" }
func (m *mockRouterContext) Cookie(string) (string, error)   { return "", http.ErrNoCookie }
func (m *mockRouterContext) JSON(code int, obj any) {
	m.jsonCode = code
	m.jsonBody = obj
}
func (m *mockRouterContext) HTML(code int, name string, obj any) {
	m.htmlCode = code
	m.htmlName = name
	m.htmlData = obj
}

var healthTestPrio = 500

func setupHealthContainer(t *testing.T, isInstalled bool, db *gorm.DB, rdb *redis.Client, settings map[string]any) {
	t.Helper()
	healthTestPrio++
	prio := healthTestPrio
	container.ResetAll()
	t.Cleanup(func() { container.ResetAll() })

	cfg := configImpl.NewConfig()
	for k, v := range settings {
		cfg.Set(k, v)
	}
	inst := &installedImpl.Installed{}
	inst.SetInstalled(isInstalled)

	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Provider](), cfg, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Logger](), healthTestLogger{}, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*installedImpl.Installed](), inst, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*gorm.DB](), db, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*redis.Client](), rdb, prio))
}

func TestGetHealthPreInstallReturns200(t *testing.T) {
	setupHealthContainer(t, false, nil, nil, nil)

	ctx := newMockRouterContext("/health")
	HealthController{}.GetHealth(ctx)

	if ctx.jsonCode != http.StatusOK {
		t.Fatalf("pre-install /health status = %d, want 200", ctx.jsonCode)
	}
	resp, ok := ctx.jsonBody.(dto.Response)
	if !ok {
		t.Fatalf("unexpected response body type %T", ctx.jsonBody)
	}
	status, ok := resp.Data.(dto.HealthStatus)
	if !ok || status.Status != "UP" {
		t.Fatalf("expected UP status pre-install, got %#v", resp.Data)
	}
	if status.Services["installed"] != false {
		t.Fatalf("expected installed=false, got %v", status.Services["installed"])
	}
}

func TestGetHealthInstalledNilDBReturns503(t *testing.T) {
	setupHealthContainer(t, true, nil, nil, map[string]any{
		"database.driver":     "mysql",
		"cache.driver":        "memory",
		"id_generator.driver": "local",
	})

	ctx := newMockRouterContext("/health")
	HealthController{}.GetHealth(ctx)

	if ctx.jsonCode != http.StatusServiceUnavailable {
		t.Fatalf("installed with nil DB /health status = %d, want 503", ctx.jsonCode)
	}
}

func TestGetHealthInstalledHealthyDBWithoutRedisReturns200(t *testing.T) {
	db, err := database.OpenAndPing(context.Background(), &dbConfig.DatabaseConfig{Driver: "memory"})
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})

	setupHealthContainer(t, true, db, nil, map[string]any{
		"database.driver":     "memory",
		"cache.driver":        "memory",
		"id_generator.driver": "local",
	})

	ctx := newMockRouterContext("/health")
	HealthController{}.GetHealth(ctx)

	if ctx.jsonCode != http.StatusOK {
		t.Fatalf("healthy installed /health status = %d, want 200", ctx.jsonCode)
	}
}

func TestGetHealthInstalledClosedDBReturns503(t *testing.T) {
	db, err := database.OpenAndPing(context.Background(), &dbConfig.DatabaseConfig{Driver: "memory"})
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql.DB: %v", err)
	}
	_ = sqlDB.Close()

	setupHealthContainer(t, true, db, nil, map[string]any{
		"database.driver":     "memory",
		"cache.driver":        "memory",
		"id_generator.driver": "local",
	})

	ctx := newMockRouterContext("/health")
	HealthController{}.GetHealth(ctx)

	if ctx.jsonCode != http.StatusServiceUnavailable {
		t.Fatalf("closed DB /health status = %d, want 503", ctx.jsonCode)
	}
}

func TestGetHealthInstalledRequiredRedisNilReturns503(t *testing.T) {
	db, err := database.OpenAndPing(context.Background(), &dbConfig.DatabaseConfig{Driver: "memory"})
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})

	setupHealthContainer(t, true, db, nil, map[string]any{
		"database.driver":     "memory",
		"cache.driver":        "redis",
		"id_generator.driver": "local",
	})

	ctx := newMockRouterContext("/health")
	HealthController{}.GetHealth(ctx)

	if ctx.jsonCode != http.StatusServiceUnavailable {
		t.Fatalf("required redis nil /health status = %d, want 503", ctx.jsonCode)
	}
}

func TestRedirectShortLinkNilDBRenders500ErrorPageWithoutPanic(t *testing.T) {
	setupHealthContainer(t, true, nil, nil, map[string]any{
		"database.driver":     "mysql",
		"cache.driver":        "memory",
		"id_generator.driver": "local",
	})
	// Register an in-memory cache + env so controller/service helpers resolve cleanly
	cacheAsm, err := cacheDriver.CacheDriverManager.Make("memory", nil)
	if err != nil {
		t.Fatalf("make memory cache: %v", err)
	}
	healthTestPrio++
	prio := healthTestPrio
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Cacher](), cacheAsm, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Enver](), configImpl.NewConfig(), prio))

	ctx := newMockRouterContext("/abc123")
	ctx.params["code"] = "abc123"
	ShortLinkController{}.RedirectShortLink(ctx)

	if ctx.htmlCode != http.StatusInternalServerError || ctx.htmlName != "error.html" {
		t.Fatalf("expected 500 error.html on nil DB, got code=%d tpl=%q", ctx.htmlCode, ctx.htmlName)
	}
}
