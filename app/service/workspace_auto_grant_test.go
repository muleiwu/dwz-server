package service

import (
	"testing"

	"cnb.cool/mliev/dwz/dwz-server/v2/app/dto"
	"cnb.cool/mliev/dwz/dwz-server/v2/app/model"
	"cnb.cool/mliev/open/go-web/pkg/server/database/sqlite"
	"gorm.io/gorm"
)

func newWorkspaceGrantTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.Workspace{}, &model.WorkspaceMember{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	// Seed workspace 1 so the old hidden grant has a valid target to point at.
	if err := db.Create(&model.Workspace{ID: 1, Slug: "default", Name: "Default", Status: 1}).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	return db
}

func workspaceMembershipCount(t *testing.T, db *gorm.DB, userID uint64) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&model.WorkspaceMember{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		t.Fatalf("count workspace memberships: %v", err)
	}
	return count
}

func TestCreateUserDoesNotGrantHiddenWorkspaceMembership(t *testing.T) {
	db := newWorkspaceGrantTestDB(t)
	helper := &userServiceTestHelper{db: db, settings: userServiceTestSettings{}}
	svc := NewUserService(helper)

	info, err := svc.CreateUser(&dto.CreateUserRequest{
		Username: "new-member",
		Password: "password123",
		RealName: "New Member",
		Email:    "new-member@example.com",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if info == nil || info.ID == 0 {
		t.Fatalf("expected created user info, got %+v", info)
	}
	if got := workspaceMembershipCount(t, db, info.ID); got != 0 {
		t.Fatalf("admin-created user received %d hidden workspace membership(s), want 0", got)
	}
}

func TestOIDCProvisioningDoesNotGrantHiddenWorkspaceMembership(t *testing.T) {
	db := newWorkspaceGrantTestDB(t)
	helper := &userServiceTestHelper{db: db, settings: userServiceTestSettings{}}
	svc := NewOIDCService(helper)

	user, err := svc.createUserFromClaims("test-provider", "subject-1", "oidc-user@example.com", "oidc-user", "OIDC User")
	if err != nil {
		t.Fatalf("provision OIDC user: %v", err)
	}
	if user == nil || user.ID == 0 {
		t.Fatalf("expected provisioned user, got %+v", user)
	}
	if got := workspaceMembershipCount(t, db, user.ID); got != 0 {
		t.Fatalf("OIDC-provisioned user received %d hidden workspace membership(s), want 0", got)
	}
}
