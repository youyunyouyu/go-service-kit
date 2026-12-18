// Package service 封装 user 模块的业务逻辑。
//
// 设计要点（与架构原则对齐）：
//   - Service 层**不接收** `*gin.Context`。
//     所有方法参数都是 `context.Context` + 普通 Go struct / 基本类型。
//   - 通过构造函数注入 Repository，不持有全局变量。
//   - 参数验证、唯一约束检查、错误映射都在 Service 层完成。
//   - 返回值使用本包定义的哨兵错误（UserNotFound / EmailConflict / ...），
//     Handler 层用 errors.Is 判断后映射 HTTP 状态码。
package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strconv"

	"github.com/youyun/go-service-kit/modules/user/model"
	"github.com/youyun/go-service-kit/modules/user/repository"
)

// Service 封装 user 模块的业务逻辑。
type Service struct {
	repo *repository.Repository
}

// New 通过构造函数注入 Repository。
func New(repo *repository.Repository) *Service {
	return &Service{repo: repo}
}

// 本包定义的哨兵错误，供 Handler 层用 errors.Is 映射 HTTP 状态码。
// Handler 层禁止在本包定义具体错误字符串之外添加新的错误类型。
var (
	// ErrUserNotFound 用户不存在 → Handler 映射为 404。
	ErrUserNotFound = repository.ErrUserNotFound

	// ErrEmailConflict 创建用户时邮箱已存在 → Handler 映射为 409。
	ErrEmailConflict = errors.New("email already exists")

	// ErrInvalidEmail 邮箱格式不合法 → Handler 映射为 400。
	ErrInvalidEmail = errors.New("invalid email format")

	// ErrInvalidName name 为空 → Handler 映射为 400。
	ErrInvalidName = errors.New("name is required")

	// ErrServiceUnavailable Repository / DB 未初始化（DB disabled 时）→ Handler 映射为 503。
	ErrServiceUnavailable = errors.New("user service is unavailable")

	// ErrInvalidPaginationPage page <= 0 或 size <= 0 → 400。
	ErrInvalidPaginationPage = errors.New("page must be positive")
	ErrInvalidPaginationSize = errors.New("size must be positive and <= 100")
)

// CreateUser 创建用户：验证参数 → 邮箱唯一 → 调用 Repository。
// 参数校验（纯逻辑，不依赖 repo）放在最前面，保证服务不可用时非法输入也能得到明确反馈。
func (s *Service) CreateUser(ctx context.Context, req model.CreateUserRequest) (*model.User, error) {
	if err := validateEmail(req.Email); err != nil {
		return nil, err
	}
	if err := validateName(req.Name); err != nil {
		return nil, err
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	// 邮箱唯一检查（并发下可能仍有 race，但 GORM UNIQUE 索引兜底）
	existing, err := s.repo.FindByEmail(ctx, req.Email)
	if err != nil {
		return nil, fmt.Errorf("find by email: %w", err)
	}
	if existing != nil {
		return nil, ErrEmailConflict
	}

	user := &model.User{
		Name:  req.Name,
		Email: req.Email,
	}
	created, err := s.repo.Create(ctx, user)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return created, nil
}

// GetUser 根据 ID 查询。
func (s *Service) GetUser(ctx context.Context, id uint) (*model.User, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	user, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// GetUserByIDStr 供 Handler 层用，把 path param 字符串解析成 uint 再调用 GetUser。
// （Service 层方法本身不关心 path param，Handler 层负责解析）
func (s *Service) GetUserByIDStr(ctx context.Context, idStr string) (*model.User, error) {
	id, err := strconv.ParseUint(idStr, 10, 0)
	if err != nil {
		return nil, ErrUserNotFound // 非法 ID 也返回 not found
	}
	return s.GetUser(ctx, uint(id))
}

// ListUsers 分页查询。page / size 为用户输入，Service 层做合法性校验。
// 分页参数校验（纯逻辑，不依赖 repo）放在最前面。
func (s *Service) ListUsers(ctx context.Context, page, size int) (*model.ListUserResponse, error) {
	if page <= 0 {
		return nil, ErrInvalidPaginationPage
	}
	if size <= 0 || size > 100 {
		return nil, ErrInvalidPaginationSize
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	items, total, err := s.repo.FindPage(ctx, page, size)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return &model.ListUserResponse{
		Items: items,
		Total: total,
		Page:  page,
		Size:  size,
	}, nil
}

// UpdateUser 按 ID 更新。支持只更新部分字段（nil 字段保持不变）。
// 参数校验（纯逻辑，不依赖 repo）放在最前面；邮箱冲突检查依赖 repo，放在后面。
func (s *Service) UpdateUser(ctx context.Context, id uint, req model.UpdateUserRequest) (*model.User, error) {
	updates := make(map[string]any)
	if req.Name != nil {
		if err := validateName(*req.Name); err != nil {
			return nil, err
		}
		updates["name"] = *req.Name
	}
	if req.Email != nil {
		if err := validateEmail(*req.Email); err != nil {
			return nil, err
		}
	}

	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	if req.Email != nil {
		// 不能与其他用户邮箱重复（这个检查依赖 repo，放 repo==nil 之后）
		existing, err := s.repo.FindByEmail(ctx, *req.Email)
		if err != nil {
			return nil, fmt.Errorf("find by email: %w", err)
		}
		if existing != nil && existing.ID != id {
			return nil, ErrEmailConflict
		}
		updates["email"] = *req.Email
	}
	if len(updates) == 0 {
		// 没有字段要更新也视为成功（返回原 user）
		return s.GetUser(ctx, id)
	}

	user, err := s.repo.Update(ctx, id, updates)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// UpdateUserByIDStr Handler 层友好版本：解析字符串 ID。
func (s *Service) UpdateUserByIDStr(ctx context.Context, idStr string, req model.UpdateUserRequest) (*model.User, error) {
	id, err := strconv.ParseUint(idStr, 10, 0)
	if err != nil {
		return nil, ErrUserNotFound
	}
	return s.UpdateUser(ctx, uint(id), req)
}

// DeleteUser 按 ID 删除。
func (s *Service) DeleteUser(ctx context.Context, id uint) error {
	if s.repo == nil {
		return ErrServiceUnavailable
	}
	return s.repo.Delete(ctx, id)
}

// DeleteUserByIDStr Handler 层友好版本：解析字符串 ID。
func (s *Service) DeleteUserByIDStr(ctx context.Context, idStr string) error {
	id, err := strconv.ParseUint(idStr, 10, 0)
	if err != nil {
		return ErrUserNotFound
	}
	return s.DeleteUser(ctx, uint(id))
}

// validateEmail 邮箱格式校验，用 net/mail 避免额外依赖。
func validateEmail(email string) error {
	if email == "" {
		return ErrInvalidEmail
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return ErrInvalidEmail
	}
	return nil
}

// validateName name 非空校验。
func validateName(name string) error {
	if name == "" {
		return ErrInvalidName
	}
	return nil
}
