package repository

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/youyun/go-service-kit/modules/user/model"
)

// testDB 返回一个 sqlite 内存 DB，自动 migrate users 表。
func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

func TestRepositoryCreateAndFindByID(t *testing.T) {
	db := testDB(t)
	repo := New(db)
	ctx := context.Background()

	user, err := repo.Create(ctx, &model.User{Name: "Alice", Email: "alice@example.com"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if user.ID == 0 {
		t.Fatal("expected non-zero ID")
	}
	if user.Name != "Alice" {
		t.Errorf("name = %q, want Alice", user.Name)
	}

	got, err := repo.FindByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if got.Email != "alice@example.com" {
		t.Errorf("email = %q", got.Email)
	}
}

func TestRepositoryFindByIDNotFound(t *testing.T) {
	db := testDB(t)
	repo := New(db)
	ctx := context.Background()

	_, err := repo.FindByID(ctx, 999)
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestRepositoryFindByEmail(t *testing.T) {
	db := testDB(t)
	repo := New(db)
	ctx := context.Background()

	// 不存在时返回 nil, nil
	got, err := repo.FindByEmail(ctx, "nope@test.com")
	if err != nil {
		t.Fatalf("find by email: %v", err)
	}
	if got != nil {
		t.Error("expected nil for missing email")
	}

	// 存在时返回 user
	_, _ = repo.Create(ctx, &model.User{Name: "Bob", Email: "bob@test.com"})
	got, err = repo.FindByEmail(ctx, "bob@test.com")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Name != "Bob" {
		t.Error("expected Bob")
	}
}

func TestRepositoryFindPage(t *testing.T) {
	db := testDB(t)
	repo := New(db)
	ctx := context.Background()

	for i := 0; i < 15; i++ {
		_, _ = repo.Create(ctx, &model.User{
			Name:  "User",
			Email: fmt.Sprintf("user%d@test.com", i),
		})
	}

	items, total, err := repo.FindPage(ctx, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if total != 15 {
		t.Errorf("total = %d, want 15", total)
	}
	if len(items) != 10 {
		t.Errorf("items len = %d, want 10", len(items))
	}

	// 第二页
	items2, _, err := repo.FindPage(ctx, 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items2) != 5 {
		t.Errorf("second page len = %d, want 5", len(items2))
	}
}

func TestRepositoryUpdate(t *testing.T) {
	db := testDB(t)
	repo := New(db)
	ctx := context.Background()

	user, _ := repo.Create(ctx, &model.User{Name: "Old", Email: "old@test.com"})

	updated, err := repo.Update(ctx, user.ID, map[string]any{"name": "New"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "New" {
		t.Errorf("name = %q, want New", updated.Name)
	}

	// Update 不存在 → ErrUserNotFound
	_, err = repo.Update(ctx, 999, map[string]any{"name": "X"})
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestRepositoryDelete(t *testing.T) {
	db := testDB(t)
	repo := New(db)
	ctx := context.Background()

	user, _ := repo.Create(ctx, &model.User{Name: "Eve", Email: "eve@test.com"})

	if err := repo.Delete(ctx, user.ID); err != nil {
		t.Fatal(err)
	}

	_, err := repo.FindByID(ctx, user.ID)
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound after delete, got %v", err)
	}

	// Delete 不存在 → ErrUserNotFound
	if err := repo.Delete(ctx, 999); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}
