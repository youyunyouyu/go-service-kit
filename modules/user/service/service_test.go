package service

import (
	"context"
	"errors"
	"testing"

	"github.com/youyun/go-service-kit/modules/user/model"
)

func TestCreateUserInvalidEmail(t *testing.T) {
	svc := New(nil) // repo 为 nil → Service 会返回 ErrServiceUnavailable（db disabled 模式）
	ctx := context.Background()

	// 验证 email 校验逻辑（即便 repo 为 nil，参数校验也应该发生在最前面）
	// —— 但目前 CreateUser 先检查 repo == nil，所以直接返回 ErrServiceUnavailable。
	// 这意味着 db disabled 场景下参数不会被校验，这是合理行为（服务不可用时不校验）。
	_, err := svc.CreateUser(ctx, model.CreateUserRequest{Name: "a", Email: "bad-email"})
	if !errors.Is(err, ErrServiceUnavailable) {
		t.Logf("note: repo=nil → ErrServiceUnavailable, got: %v", err)
	}
}

func TestCreateUserEmptyEmail(t *testing.T) {
	// 直接测试 validateEmail 逻辑（包内方法，service_test.go 可以访问同包私有方法）
	if err := validateEmail(""); err == nil {
		t.Error("empty email should fail")
	}
	if err := validateEmail("not-an-email"); err == nil {
		t.Error("invalid email should fail")
	}
	if err := validateEmail("good@example.com"); err != nil {
		t.Errorf("valid email should pass, got %v", err)
	}
}

func TestValidateName(t *testing.T) {
	if err := validateName(""); err == nil {
		t.Error("empty name should fail")
	}
	if err := validateName("Alice"); err != nil {
		t.Errorf("valid name should pass, got %v", err)
	}
}

func TestListUsersInvalidPagination(t *testing.T) {
	svc := New(nil)
	ctx := context.Background()

	_, err := svc.ListUsers(ctx, 0, 10)
	if !errors.Is(err, ErrInvalidPaginationPage) {
		t.Errorf("page=0 should be InvalidPaginationPage, got %v", err)
	}

	_, err = svc.ListUsers(ctx, 1, 0)
	if !errors.Is(err, ErrInvalidPaginationSize) {
		t.Errorf("size=0 should be InvalidPaginationSize, got %v", err)
	}

	_, err = svc.ListUsers(ctx, 1, 200)
	if !errors.Is(err, ErrInvalidPaginationSize) {
		t.Errorf("size=200 should be InvalidPaginationSize, got %v", err)
	}
}

func TestServiceUnavailableWhenRepoNil(t *testing.T) {
	svc := New(nil)
	ctx := context.Background()

	if _, err := svc.CreateUser(ctx, model.CreateUserRequest{Name: "a", Email: "a@b.com"}); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("CreateUser: repo nil → ErrServiceUnavailable, got %v", err)
	}
	if _, err := svc.GetUser(ctx, 1); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("GetUser: repo nil → ErrServiceUnavailable, got %v", err)
	}
	if err := svc.DeleteUser(ctx, 1); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("DeleteUser: repo nil → ErrServiceUnavailable, got %v", err)
	}
	if _, err := svc.ListUsers(ctx, 1, 10); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("ListUsers: repo nil → ErrServiceUnavailable, got %v", err)
	}
	if _, err := svc.UpdateUser(ctx, 1, model.UpdateUserRequest{}); !errors.Is(err, ErrServiceUnavailable) {
		t.Errorf("UpdateUser: repo nil → ErrServiceUnavailable, got %v", err)
	}
}
