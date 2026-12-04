package service

import (
	"reflect"
	"testing"

	installedImpl "cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/installed/impl"
	"cnb.cool/mliev/open/go-web/pkg/container"
	configImpl "cnb.cool/mliev/open/go-web/pkg/server/config/impl"
	"github.com/muleiwu/gsr"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type idGenNopLogger struct{}

func (idGenNopLogger) Debug(string, ...gsr.LoggerField)  {}
func (idGenNopLogger) Info(string, ...gsr.LoggerField)   {}
func (idGenNopLogger) Notice(string, ...gsr.LoggerField) {}
func (idGenNopLogger) Error(string, ...gsr.LoggerField)  {}
func (idGenNopLogger) Warn(string, ...gsr.LoggerField)   {}
func (idGenNopLogger) Fatal(string, ...gsr.LoggerField)  {}

var idGenTestPrio = 200

func setupIDGeneratorTestContainer(t *testing.T, isInstalled bool, driver string) {
	t.Helper()
	idGenTestPrio++
	prio := idGenTestPrio
	container.ResetAll()
	t.Cleanup(func() { container.ResetAll() })

	cfg := configImpl.NewConfig()
	cfg.Set("id_generator.driver", driver)

	inst := &installedImpl.Installed{}
	inst.SetInstalled(isInstalled)

	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Provider](), cfg, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Logger](), idGenNopLogger{}, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*installedImpl.Installed](), inst, prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*gorm.DB](), (*gorm.DB)(nil), prio))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*redis.Client](), (*redis.Client)(nil), prio))
}

func TestIDGeneratorFatalOnErrorWhenDBNil(t *testing.T) {
	setupIDGeneratorTestContainer(t, true, "local")

	exitCode := -1
	srv := &IDGenerator{
		FatalOnError: true,
		exitFunc:     func(code int) { exitCode = code },
	}
	err := srv.Run()
	if err == nil {
		t.Fatal("expected error when database is nil")
	}
	if exitCode != 1 {
		t.Fatalf("expected FatalOnError to invoke exit(1), got %d", exitCode)
	}
}

func TestIDGeneratorFatalOnErrorWhenRedisUnavailable(t *testing.T) {
	setupIDGeneratorTestContainer(t, true, "redis")

	exitCode := -1
	srv := &IDGenerator{
		FatalOnError: true,
		exitFunc:     func(code int) { exitCode = code },
	}
	err := srv.Run()
	if err == nil {
		t.Fatal("expected error when redis driver selected without redis client")
	}
	if exitCode != 1 {
		t.Fatalf("expected FatalOnError to invoke exit(1), got %d", exitCode)
	}
}

func TestIDGeneratorPreInstallSkipsWithoutExiting(t *testing.T) {
	setupIDGeneratorTestContainer(t, false, "local")

	exitCode := -1
	srv := &IDGenerator{
		FatalOnError: true,
		exitFunc:     func(code int) { exitCode = code },
	}
	if err := srv.Run(); err != nil {
		t.Fatalf("expected pre-install Run() to succeed, got %v", err)
	}
	if exitCode != -1 {
		t.Fatalf("expected pre-install not to exit, got %d", exitCode)
	}
}
