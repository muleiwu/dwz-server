package migration

import (
	"reflect"
	"testing"

	ceMigrations "cnb.cool/mliev/dwz/dwz-server/v2/migrations"
	installedImpl "cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/installed/impl"
	"cnb.cool/mliev/open/go-web/pkg/container"
	configImpl "cnb.cool/mliev/open/go-web/pkg/server/config/impl"
	"github.com/muleiwu/gsr"
	"gorm.io/gorm"
)

type migrationNopLogger struct{}

func (migrationNopLogger) Debug(string, ...gsr.LoggerField)  {}
func (migrationNopLogger) Info(string, ...gsr.LoggerField)   {}
func (migrationNopLogger) Notice(string, ...gsr.LoggerField) {}
func (migrationNopLogger) Error(string, ...gsr.LoggerField)  {}
func (migrationNopLogger) Warn(string, ...gsr.LoggerField)   {}
func (migrationNopLogger) Fatal(string, ...gsr.LoggerField)  {}

func TestMariaDBUsesMySQLMigrations(t *testing.T) {
	if dialectMap["mariadb"] != "mysql" {
		t.Fatal("MariaDB must use the MySQL dialect")
	}
	dir, ok := resolveMigrationDir(ceMigrations.FS, dirByDriver["mariadb"])
	if !ok || dir != "mysql" {
		t.Fatalf("MariaDB must resolve to the existing MySQL migrations, got %q (found=%t)", dir, ok)
	}
}

func TestResolveMigrationDirSupportsPackageRootFS(t *testing.T) {
	dir, ok := resolveMigrationDir(ceMigrations.FS, "migrations/mysql")
	if !ok {
		t.Fatal("expected package-root migrations FS to be resolved")
	}
	if dir != "mysql" {
		t.Fatalf("expected mysql dir, got %s", dir)
	}
}

func TestMigrationFatalOnErrorExitsWhenInstalledAndDBNil(t *testing.T) {
	container.ResetAll()
	t.Cleanup(func() { container.ResetAll() })

	cfg := configImpl.NewConfig()
	inst := &installedImpl.Installed{}
	inst.SetInstalled(true)

	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Provider](), cfg, 300))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[gsr.Logger](), migrationNopLogger{}, 300))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*installedImpl.Installed](), inst, 300))
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*gorm.DB](), (*gorm.DB)(nil), 300))

	exitCode := -1
	m := &Migration{
		BaseFS:       ceMigrations.FS,
		FatalOnError: true,
		exitFunc:     func(code int) { exitCode = code },
	}
	err := m.Run()
	if err == nil {
		t.Fatal("expected error when database is nil")
	}
	if exitCode != 1 {
		t.Fatalf("expected exit(1), got %d", exitCode)
	}
}
