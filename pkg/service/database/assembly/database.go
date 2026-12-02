package assembly

import (
	"context"
	"reflect"
	"time"

	"cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/database"
	installedImpl "cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/installed/impl"
	"cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/startup_retry"
	"cnb.cool/mliev/open/go-web/pkg/container"
	"cnb.cool/mliev/open/go-web/pkg/server/database/config"
	"github.com/muleiwu/golog"
	"github.com/muleiwu/gsr"
	"gorm.io/gorm"
)

// Database is the dwz-private wrapper around go-web's database driver
// manager. Pre-install (no install.lock yet) it deliberately registers a
// typed-nil *gorm.DB so the rest of the assembly chain succeeds and the
// HTTP server boots into the install flow. Once installed, startup retries
// transient connection failures with exponential backoff and fails fast if
// the database remains unreachable so the process never runs half-alive.
type Database struct {
	InitialInterval   time.Duration
	MaxInterval       time.Duration
	DisableSignalTrap bool
	OpenFunc          func(context.Context, *config.DatabaseConfig) (*gorm.DB, error)
}

func (Database) Type() reflect.Type { return reflect.TypeFor[*gorm.DB]() }
func (Database) DependsOn() []reflect.Type {
	return []reflect.Type{
		reflect.TypeFor[gsr.Provider](),
		reflect.TypeFor[gsr.Logger](),
		reflect.TypeFor[*installedImpl.Installed](),
	}
}

func (d Database) Assembly() (any, error) {
	logger := container.MustGet[gsr.Logger]()
	installed := container.MustGet[*installedImpl.Installed]()
	if !installed.IsInstalled() {
		logger.Notice("[database] 应用未安装，跳过数据库连接，等待安装向导")
		return (*gorm.DB)(nil), nil
	}

	cfg := container.MustGet[gsr.Provider]()
	dbCfg := config.NewConfig(cfg)
	timeout := startup_retry.ParseTimeout(
		cfg.GetString("database.startup_retry_timeout", "60s"),
		startup_retry.DefaultTimeout,
	)

	openFn := d.OpenFunc
	if openFn == nil {
		openFn = database.OpenAndPing
	}

	db, err := startup_retry.Do(context.Background(), startup_retry.Options{
		Component:         "database",
		Timeout:           timeout,
		InitialInterval:   d.InitialInterval,
		MaxInterval:       d.MaxInterval,
		Logger:            logger,
		DisableSignalTrap: d.DisableSignalTrap,
	}, func(attemptCtx context.Context) (*gorm.DB, error) {
		return openFn(attemptCtx, dbCfg)
	})
	if err != nil {
		logger.Error("[database] 已安装但数据库连接失败，拒绝启动: " + err.Error())
		return nil, err
	}
	logger.Info("[database] 数据库连接成功", golog.Field("driver", dbCfg.Driver))
	return db, nil
}
