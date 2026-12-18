// Package model 定义 user 模块的 GORM Model 和 DTO。
//
// 设计要点：
//   - Model 层只负责数据结构定义，不包含业务逻辑。
//   - CreateUserRequest / UpdateUserRequest 定义在本包（DTO 与 Model 同包，
//     Handler 构造 body 绑定）。
package model

import "time"

// User 是 GORM 对应的 users 表。
// 邮箱有 UNIQUE 约束，通过 Migration 保证。
type User struct {
	ID        uint      `gorm:"primarykey;column:id" json:"id"`
	Name      string    `gorm:"not null;column:name;size:128" json:"name"`
	Email     string    `gorm:"not null;uniqueIndex;column:email;size:191" json:"email"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 强制表名为 users（默认 GORM 会复数化，但 Migration 已明确为 users）。
func (User) TableName() string { return "users" }

// CreateUserRequest 是创建用户时 Handler 解析的请求体 DTO。
type CreateUserRequest struct {
	Name  string `json:"name" binding:"required"`
	Email string `json:"email" binding:"required"`
}

// UpdateUserRequest 是更新用户时 Handler 解析的请求体 DTO。
type UpdateUserRequest struct {
	Name  *string `json:"name,omitempty"`
	Email *string `json:"email,omitempty"`
}

// ListUserResponse 是分页列表的返回 DTO，纯数据结构不依赖 Gin Context。
type ListUserResponse struct {
	Items []User `json:"items"`
	Total int64  `json:"total"`
	Page  int    `json:"page"`
	Size  int    `json:"size"`
}
