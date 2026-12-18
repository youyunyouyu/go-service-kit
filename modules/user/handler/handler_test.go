package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/youyun/go-service-kit/modules/user/repository"
	"github.com/youyun/go-service-kit/modules/user/service"
	"github.com/youyun/go-service-kit/pkg/response"
)

func setupHandlerTest(t *testing.T, repo *repository.Repository) (*gin.Engine, *Handler) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc := service.New(repo)
	h := New(svc)
	r := gin.New()
	return r, h
}

// TestCreateUser_IntegrationDBDisabled 验证 DB disabled 时 Handler 返回 503 + 统一 Response。
// repo 为 nil → Service 返回 ErrServiceUnavailable → Handler 映射 503。
func TestCreateUser_IntegrationDBDisabled(t *testing.T) {
	r, h := setupHandlerTest(t, nil)
	r.POST("/api/v1/users", h.Create)

	body := `{"name":"Alice","email":"alice@example.com"}`
	req, _ := http.NewRequest("POST", "/api/v1/users", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Code != 503 {
		t.Errorf("resp.code = %d, want 503", resp.Code)
	}
	if !strings.Contains(resp.Message, "unavailable") {
		t.Errorf("message = %q", resp.Message)
	}
}

// TestGetUserDBDisabled 验证 GET /users/:id DB disabled 时返回 503。
func TestGetUserDBDisabled(t *testing.T) {
	r, h := setupHandlerTest(t, nil)
	r.GET("/api/v1/users/:id", h.Get)

	req, _ := http.NewRequest("GET", "/api/v1/users/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
}

// TestListUsersDBDisabled 验证 GET /users DB disabled 时返回 503。
func TestListUsersDBDisabled(t *testing.T) {
	r, h := setupHandlerTest(t, nil)
	r.GET("/api/v1/users", h.List)

	req, _ := http.NewRequest("GET", "/api/v1/users?page=1&size=10", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
}
