package assembly

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	installedImpl "cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/installed/impl"
	"cnb.cool/mliev/open/go-web/pkg/container"
	configImpl "cnb.cool/mliev/open/go-web/pkg/server/config/impl"
	dbConfig "cnb.cool/mliev/open/go-web/pkg/server/database/config"
	"github.com/muleiwu/gsr"
	"gorm.io/gorm"
)

type nopLogger struct{}

func (nopLogger) Debug(string, ...gsr.LoggerField)  {}
func (nopLogger) Info(string, ...gsr.LoggerField)   {}
func (nopLogger) Notice(string, ...gsr.LoggerField) {}
func (nopLogger) Error(string, ...gsr.LoggerField)  {}
func (nopLogger) Warn(string, ...gsr.LoggerField)   {}
func (nopLogger) Fatal(string, ...gsr.LoggerField)  {}

var testContainerPriority = 100

func setupDatabaseAssemblyContainer(t *testing.T, isInstalled bool, settings map[string]any) {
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

func TestDatabaseAssemblyPreInstallReturnsTypedNil(t *testing.T) {
	setupDatabaseAssemblyContainer(t, false, nil)

	got, err := (Database{DisableSignalTrap: true}).Assembly()
	if err != nil {
		t.Fatalf("pre-install Assembly() unexpected error: %v", err)
	}
	db, ok := got.(*gorm.DB)
	if !ok || db != nil {
		t.Fatalf("expected typed nil *gorm.DB pre-install, got %#v", got)
	}
}

func TestDatabaseAssemblyRetriesUntilReady(t *testing.T) {
	setupDatabaseAssemblyContainer(t, true, map[string]any{
		"database.driver":                "mysql",
		"database.startup_retry_timeout": "1s",
	})

	wantDB := &gorm.DB{}
	attempts := 0
	got, err := (Database{
		InitialInterval:   10 * time.Millisecond,
		MaxInterval:       20 * time.Millisecond,
		DisableSignalTrap: true,
		OpenFunc: func(context.Context, *dbConfig.DatabaseConfig) (*gorm.DB, error) {
			attempts++
			if attempts < 3 {
				return nil, errors.New("mysql booting")
			}
			return wantDB, nil
		},
	}).Assembly()
	if err != nil {
		t.Fatalf("expected retry recovery, got error: %v", err)
	}
	if got != wantDB || attempts != 3 {
		t.Fatalf("unexpected result: got=%v attempts=%d", got, attempts)
	}
}

func TestDatabaseAssemblyInstalledFailsFastAfterRetries(t *testing.T) {
	setupDatabaseAssemblyContainer(t, true, map[string]any{
		"database.driver":                "mysql",
		"database.startup_retry_timeout": "50ms",
	})

	rootErr := errors.New("connection refused")
	attempts := 0
	got, err := (Database{
		InitialInterval:   15 * time.Millisecond,
		MaxInterval:       20 * time.Millisecond,
		DisableSignalTrap: true,
		OpenFunc: func(context.Context, *dbConfig.DatabaseConfig) (*gorm.DB, error) {
			attempts++
			return nil, rootErr
		},
	}).Assembly()
	if err == nil || !errors.Is(err, rootErr) {
		t.Fatalf("expected wrapped failure error %v, got %v (instance=%v)", rootErr, err, got)
	}
	if got != nil {
		t.Fatalf("expected nil return on error, got %#v", got)
	}
	if attempts < 2 {
		t.Fatalf("expected retries before failing fast, got %d attempt(s)", attempts)
	}
}
