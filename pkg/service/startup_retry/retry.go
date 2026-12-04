package startup_retry

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/muleiwu/gsr"
)

const (
	DefaultTimeout         = 60 * time.Second
	DefaultInitialInterval = 1 * time.Second
	DefaultMaxInterval     = 5 * time.Second
	DefaultAttemptTimeout  = 5 * time.Second
)

// Logger defines the minimal logging contract needed during startup retries.
type Logger interface {
	Info(format string, args ...gsr.LoggerField)
	Warn(format string, args ...gsr.LoggerField)
}

// StringGetter matches gsr.Provider / interfaces.ConfigInterface.
type StringGetter interface {
	GetString(key string, defaultValue string) string
}

// Options configures a startup retry loop.
type Options struct {
	Component         string
	Timeout           time.Duration
	InitialInterval   time.Duration
	MaxInterval       time.Duration
	AttemptTimeout    time.Duration
	Logger            Logger
	DisableSignalTrap bool
}

// ParseTimeout parses a duration string (e.g. "60s", "1m", "0s") or integer
// seconds (e.g. "60", "0"). Non-positive values disable retries (returns 0);
// empty or malformed inputs fall back to defaultVal.
func ParseTimeout(raw string, defaultVal time.Duration) time.Duration {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultVal
	}
	if secs, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if d, err := time.ParseDuration(trimmed); err == nil {
		if d <= 0 {
			return 0
		}
		return d
	}
	return defaultVal
}

// IsRedisRequired reports whether any configured subsystem requires Redis.
func IsRedisRequired(cfg StringGetter) bool {
	if cfg == nil {
		return false
	}
	cacheDriver := strings.ToLower(strings.TrimSpace(cfg.GetString("cache.driver", "memory")))
	idGenDriver := strings.ToLower(strings.TrimSpace(cfg.GetString("id_generator.driver", "local")))
	return cacheDriver == "redis" || idGenDriver == "redis"
}

// Do executes fn until it succeeds, the retry Timeout elapses, or parentCtx /
// SIGINT / SIGTERM cancels execution. When opts.Timeout <= 0, fn runs once.
func Do[T any](parentCtx context.Context, opts Options, fn func(ctx context.Context) (T, error)) (T, error) {
	var zero T
	if parentCtx == nil {
		parentCtx = context.Background()
	}

	ctx := parentCtx
	if !opts.DisableSignalTrap {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(parentCtx, os.Interrupt, syscall.SIGTERM)
		defer stop()
	}

	component := opts.Component
	if component == "" {
		component = "startup"
	}
	initialInterval := opts.InitialInterval
	if initialInterval <= 0 {
		initialInterval = DefaultInitialInterval
	}
	maxInterval := opts.MaxInterval
	if maxInterval <= 0 {
		maxInterval = DefaultMaxInterval
	}
	if maxInterval < initialInterval {
		maxInterval = initialInterval
	}
	attemptTimeout := opts.AttemptTimeout
	if attemptTimeout <= 0 {
		attemptTimeout = DefaultAttemptTimeout
	}

	if opts.Timeout <= 0 {
		attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
		val, err := fn(attemptCtx)
		cancel()
		if err != nil {
			return zero, fmt.Errorf("[%s] 启动连接失败（未启用重试）: %w", component, err)
		}
		return val, nil
	}

	start := time.Now()
	deadline := start.Add(opts.Timeout)
	backoff := initialInterval

	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return zero, fmt.Errorf("[%s] 启动连接被信号或上下文中断（已尝试 %d 次，耗时 %s）: %w",
				component, attempt-1, time.Since(start).Round(time.Millisecond), err)
		}

		perTryTimeout := attemptTimeout
		if remaining := time.Until(deadline); remaining > 0 && remaining < perTryTimeout {
			perTryTimeout = remaining
		}

		attemptCtx, cancel := context.WithTimeout(ctx, perTryTimeout)
		val, err := fn(attemptCtx)
		cancel()
		if err == nil {
			if attempt > 1 && opts.Logger != nil {
				opts.Logger.Info(fmt.Sprintf("[%s] 重试第 %d 次后连接成功（耗时 %s）",
					component, attempt, time.Since(start).Round(time.Millisecond)))
			}
			return val, nil
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			return zero, fmt.Errorf("[%s] 启动连接被信号或上下文中断（已尝试 %d 次，耗时 %s）: %w (last error: %w)",
				component, attempt, time.Since(start).Round(time.Millisecond), ctxErr, err)
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			return zero, fmt.Errorf("[%s] 启动连接失败（共尝试 %d 次，耗时 %s）: %w",
				component, attempt, time.Since(start).Round(time.Millisecond), err)
		}

		wait := backoff
		if wait > remaining {
			wait = remaining
		}

		if opts.Logger != nil {
			opts.Logger.Warn(fmt.Sprintf("[%s] 连接未就绪，将在 %s 后重试 (第 %d 次失败, 剩余等待窗口 %s): %v",
				component, wait.Round(time.Millisecond), attempt, remaining.Round(time.Millisecond), err))
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, fmt.Errorf("[%s] 启动连接被信号或上下文中断（已尝试 %d 次，耗时 %s）: %w (last error: %w)",
				component, attempt, time.Since(start).Round(time.Millisecond), ctx.Err(), err)
		case <-timer.C:
		}

		backoff *= 2
		if backoff > maxInterval {
			backoff = maxInterval
		}
	}
}
