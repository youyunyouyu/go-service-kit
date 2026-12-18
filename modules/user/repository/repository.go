// Package repository 封装 user 模块的 GORM 数据访问。
//
// 设计要点：
//   - Repository 层通过构造函数接收 `*gorm.DB`，不持有全局实例。
//   - Repository 方法参数只接收普通 Go struct，不接收 `*gin.Context`。
//   - 错误返回为 error（不做 HTTP 状态码映射），让 Service / Handler 层负责映射。
package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/youyun/go-service-kit/modules/user/model"
)

// ErrUserNotFound Repository 层返回的哨兵错误，Service / Handler 层用 `errors.Is` 判断。
var ErrUserNotFound = errors.New("user not found")

// Repository 封装 User 表的数据访问。
type Repository struct {
	db *gorm.DB
}

// New 通过构造函数注入 `*gorm.DB`。
// 调用方（Service）应传入已开启的连接，Repository 不管理 DB 生命周期。
func New(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Create 创建用户并返回持久化后的完整 User（含 ID 和 created_at / updated_at）。
func (r *Repository) Create(ctx context.Context, user *model.User) (*model.User, error) {
	if err := r.db.WithContext(ctx).Create(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

// FindByID 根据主键查询，不存在时返回 ErrUserNotFound。
func (r *Repository) FindByID(ctx context.Context, id uint) (*model.User, error) {
	var u model.User
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&u).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

// FindByEmail 根据邮箱查询，不存在返回 nil, nil（不是 ErrUserNotFound，
// 因为 Service 层需要区分"不存在用于唯一检查"与"查询一个明确要求存在的用户"两种场景）。
func (r *Repository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&u).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

// FindPage 分页查询 users 表。
// 返回 items 列表和符合条件的总数（用于前端计算总页数）。
func (r *Repository) FindPage(ctx context.Context, page, size int) ([]model.User, int64, error) {
	var items []model.User
	var total int64

	// 先 count 再分页查询；GORM 两个独立查询避免 join 歧义
	if err := r.db.WithContext(ctx).Model(&model.User{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := r.db.WithContext(ctx).
		Order("id DESC").
		Offset((page - 1) * size).
		Limit(size).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// Update 按 ID 选择性更新（只更新非 nil 字段）。
// 不存在时返回 ErrUserNotFound。
func (r *Repository) Update(ctx context.Context, id uint, updates map[string]any) (*model.User, error) {
	result := r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrUserNotFound
	}
	return r.FindByID(ctx, id)
}

// Delete 按 ID 删除，不存在时返回 ErrUserNotFound。
func (r *Repository) Delete(ctx context.Context, id uint) error {
	result := r.db.WithContext(ctx).Delete(&model.User{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}
