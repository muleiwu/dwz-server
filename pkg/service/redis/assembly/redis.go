package assembly

import (
	"context"
	"reflect"
	"time"

	installedImpl "cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/installed/impl"
	"cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/startup_retry"
	"cnb.cool/mliev/open/go-web/pkg/container"
	redisConfig "cnb.cool/mliev/open/go-web/pkg/server/redis/config"
	redisDriver "cnb.cool/mliev/open/go-web/pkg/server/redis/driver"
	"github.com/muleiwu/gsr"
	"github.com/redis/go-redis/v9"
)

// Redis wraps go-web's redis driver, gated on install state and whether Redis
// is actually configured for cache or ID generation. When enabled, transient
// startup connection failures are retried with exponential backoff before
// failing fast.
type Redis struct {
	InitialInterval   time.Duration
	MaxInterval       time.Duration
	DisableSignalTrap bool
	MakeFunc          func(*redisConfig.RedisConfig) (*redis.Client, error)
}

func (Redis) Type() reflect.Type { return reflect.TypeFor[*redis.Client]() }
func (Redis) DependsOn() []reflect.Type {
	return []reflect.Type{
		reflect.TypeFor[gsr.Provider](),
		reflect.TypeFor[gsr.Logger](),
		reflect.TypeFor[*installedImpl.Installed](),
	}
}

func (r Redis) Assembly() (any, error) {
	logger := container.MustGet[gsr.Logger]()
	installed := container.MustGet[*installedImpl.Installed]()
	if !installed.IsInstalled() {
		logger.Notice("[redis] 应用未安装，跳过 Redis 连接")
		return (*redis.Client)(nil), nil
	}

	cfg := container.MustGet[gsr.Provider]()
	if !startup_retry.IsRedisRequired(cfg) {
		logger.Info("[redis] 未启用 Redis 驱动，跳过 Redis 连接")
		return (*redis.Client)(nil), nil
	}

	rc := redisConfig.NewRedis(cfg)
	timeout := startup_retry.ParseTimeout(
		cfg.GetString("redis.startup_retry_timeout", "60s"),
		startup_retry.DefaultTimeout,
	)

	makeFn := r.MakeFunc
	if makeFn == nil {
		makeFn = func(c *redisConfig.RedisConfig) (*redis.Client, error) {
			return redisDriver.RedisDriverManager.Make("redis", c)
		}
	}

	client, err := startup_retry.Do(context.Background(), startup_retry.Options{
		Component:         "redis",
		Timeout:           timeout,
		InitialInterval:   r.InitialInterval,
		MaxInterval:       r.MaxInterval,
		Logger:            logger,
		DisableSignalTrap: r.DisableSignalTrap,
	}, func(context.Context) (*redis.Client, error) {
		return makeFn(rc)
	})
	if err != nil {
		logger.Error("[redis] Redis 已启用但连接失败，拒绝启动: " + err.Error())
		return nil, err
	}
	logger.Info("[redis] Redis 连接成功")
	return client, nil
}
