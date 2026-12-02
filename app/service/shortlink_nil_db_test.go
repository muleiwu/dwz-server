package service

import (
	"context"
	"strings"
	"testing"

	"cnb.cool/mliev/dwz/dwz-server/v2/app/model"
	"cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/database"
	dbConfig "cnb.cool/mliev/open/go-web/pkg/server/database/config"
)

func TestShortLinkRedirectNilDatabaseDoesNotPanicOrMasqueradeAs404(t *testing.T) {
	h := &shortLinkRegressionHelper{
		db:       nil,
		settings: shortLinkRegressionSettings{"database.driver": "sqlite"},
		cache:    newShortLinkRegressionCache(),
	}
	svc := NewShortLinkService(h, context.Background())

	decision, err := svc.ResolveRedirectWithSecurityAndLanguage("dwz.local", "abc123", "127.0.0.1", "Mozilla/5.0", "", "", "", "")
	if err == nil {
		t.Fatalf("expected error when db is nil, got decision=%+v", decision)
	}
	if strings.Contains(err.Error(), "不存在") {
		t.Fatalf("nil database error must not be disguised as not-found (404): %v", err)
	}
}

func TestShortLinkRedirectClosedDatabasePropagatesDBErrorInsteadOf404(t *testing.T) {
	db, err := database.OpenAndPing(context.Background(), &dbConfig.DatabaseConfig{Driver: "memory"})
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	if err := db.AutoMigrate(&model.ShortLink{}); err != nil {
		t.Fatalf("migrate short_links: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql.DB: %v", err)
	}
	_ = sqlDB.Close()

	h := &shortLinkRegressionHelper{
		db:       db,
		settings: shortLinkRegressionSettings{"database.driver": "sqlite"},
		cache:    newShortLinkRegressionCache(),
	}
	svc := NewShortLinkService(h, context.Background())

	_, err = svc.ResolveRedirectWithSecurityAndLanguage("dwz.local", "abc123", "127.0.0.1", "Mozilla/5.0", "", "", "", "")
	if err == nil {
		t.Fatal("expected error when database connection is closed")
	}
	if strings.Contains(err.Error(), "不存在") {
		t.Fatalf("closed database error must not be converted to 404 not-found: %v", err)
	}
}

func TestShortLinkRedirectMissingCodeStillReturnsNotFound(t *testing.T) {
	db, err := database.OpenAndPing(context.Background(), &dbConfig.DatabaseConfig{Driver: "memory"})
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&model.ShortLink{}); err != nil {
		t.Fatalf("migrate short_links: %v", err)
	}

	h := &shortLinkRegressionHelper{
		db:       db,
		settings: shortLinkRegressionSettings{"database.driver": "sqlite"},
		cache:    newShortLinkRegressionCache(),
	}
	svc := NewShortLinkService(h, context.Background())

	_, err = svc.ResolveRedirectWithSecurityAndLanguage("dwz.local", "nonexistent", "127.0.0.1", "Mozilla/5.0", "", "", "", "")
	if err == nil || !strings.Contains(err.Error(), "短网址不存在") {
		t.Fatalf("expected 短网址不存在 for missing record, got %v", err)
	}
}
