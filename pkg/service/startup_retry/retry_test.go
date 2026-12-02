package startup_retry

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/muleiwu/gsr"
)

type stubLogger struct {
	infos []string
	warns []string
}

func (l *stubLogger) Info(format string, _ ...gsr.LoggerField) {
	l.infos = append(l.infos, format)
}

func (l *stubLogger) Warn(format string, _ ...gsr.LoggerField) {
	l.warns = append(l.warns, format)
}

type mapGetter map[string]string

func (m mapGetter) GetString(key string, defaultValue string) string {
	if v, ok := m[key]; ok {
		return v
	}
	return defaultValue
}

func TestParseTimeout(t *testing.T) {
	cases := []struct {
		raw  string
		def  time.Duration
		want time.Duration
	}{
		{"", 60 * time.Second, 60 * time.Second},
		{"   ", 45 * time.Second, 45 * time.Second},
		{"30s", 60 * time.Second, 30 * time.Second},
		{"1m", 60 * time.Second, time.Minute},
		{"25", 60 * time.Second, 25 * time.Second},
		{"0", 60 * time.Second, 0},
		{"0s", 60 * time.Second, 0},
		{"-5s", 60 * time.Second, 0},
		{"-10", 60 * time.Second, 0},
		{"invalid", 60 * time.Second, 60 * time.Second},
	}
	for _, tc := range cases {
		if got := ParseTimeout(tc.raw, tc.def); got != tc.want {
			t.Errorf("ParseTimeout(%q, %v) = %v, want %v", tc.raw, tc.def, got, tc.want)
		}
	}
}

func TestIsRedisRequired(t *testing.T) {
	if IsRedisRequired(nil) {
		t.Fatal("nil config should not require redis")
	}
	if IsRedisRequired(mapGetter{"cache.driver": "memory", "id_generator.driver": "local"}) {
		t.Fatal("memory+local should not require redis")
	}
	if !IsRedisRequired(mapGetter{"cache.driver": "redis", "id_generator.driver": "local"}) {
		t.Fatal("cache.driver=redis must require redis")
	}
	if !IsRedisRequired(mapGetter{"cache.driver": "memory", "id_generator.driver": "redis"}) {
		t.Fatal("id_generator.driver=redis must require redis")
	}
}

func TestDoImmediateSuccess(t *testing.T) {
	log := &stubLogger{}
	calls := 0
	got, err := Do(context.Background(), Options{
		Component:         "database",
		Timeout:           time.Second,
		InitialInterval:   10 * time.Millisecond,
		MaxInterval:       50 * time.Millisecond,
		Logger:            log,
		DisableSignalTrap: true,
	}, func(context.Context) (string, error) {
		calls++
		return "ok", nil
	})
	if err != nil || got != "ok" || calls != 1 {
		t.Fatalf("unexpected result: got=%q err=%v calls=%d", got, err, calls)
	}
	if len(log.infos) != 0 || len(log.warns) != 0 {
		t.Fatalf("first-try success should not log retry messages, got infos=%v warns=%v", log.infos, log.warns)
	}
}

func TestDoSucceedsAfterRetries(t *testing.T) {
	log := &stubLogger{}
	calls := 0
	got, err := Do(context.Background(), Options{
		Component:         "database",
		Timeout:           time.Second,
		InitialInterval:   10 * time.Millisecond,
		MaxInterval:       30 * time.Millisecond,
		Logger:            log,
		DisableSignalTrap: true,
	}, func(context.Context) (int, error) {
		calls++
		if calls < 3 {
			return 0, errors.New("connection refused")
		}
		return 42, nil
	})
	if err != nil || got != 42 || calls != 3 {
		t.Fatalf("expected success on 3rd attempt: got=%d err=%v calls=%d", got, err, calls)
	}
	if len(log.warns) != 2 || len(log.infos) != 1 {
		t.Fatalf("expected 2 warnings and 1 recovery info, got warns=%d infos=%d", len(log.warns), len(log.infos))
	}
}

func TestDoExhaustsTimeoutAndPreservesError(t *testing.T) {
	wantErr := errors.New("mysql still booting")
	var calls atomic.Int32
	_, err := Do(context.Background(), Options{
		Component:         "database",
		Timeout:           60 * time.Millisecond,
		InitialInterval:   15 * time.Millisecond,
		MaxInterval:       25 * time.Millisecond,
		AttemptTimeout:    20 * time.Millisecond,
		DisableSignalTrap: true,
	}, func(context.Context) (*struct{}, error) {
		calls.Add(1)
		return nil, wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped root error %v, got %v", wantErr, err)
	}
	if calls.Load() < 2 {
		t.Fatalf("expected multiple attempts before timeout, got %d", calls.Load())
	}
}

func TestDoZeroTimeoutRunsSingleAttempt(t *testing.T) {
	wantErr := errors.New("refused")
	calls := 0
	_, err := Do(context.Background(), Options{
		Component:         "redis",
		Timeout:           0,
		DisableSignalTrap: true,
	}, func(context.Context) (int, error) {
		calls++
		return 0, wantErr
	})
	if calls != 1 || !errors.Is(err, wantErr) {
		t.Fatalf("expected single attempt returning %v, got calls=%d err=%v", wantErr, calls, err)
	}
}

func TestDoRespectsContextCancellationDuringBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wantErr := errors.New("dial error")
	start := time.Now()
	_, err := Do(ctx, Options{
		Component:         "database",
		Timeout:           10 * time.Second,
		InitialInterval:   5 * time.Second,
		MaxInterval:       5 * time.Second,
		DisableSignalTrap: true,
	}, func(context.Context) (int, error) {
		go func() {
			time.Sleep(25 * time.Millisecond)
			cancel()
		}()
		return 0, wantErr
	})
	elapsed := time.Since(start)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, wantErr) {
		t.Fatalf("expected both context.Canceled and last error, got %v", err)
	}
	if elapsed > time.Second {
		t.Fatalf("expected prompt cancellation during sleep, took %s", elapsed)
	}
}
