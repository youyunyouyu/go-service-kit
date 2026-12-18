// Package user 是 user 业务模块。
//
// 目录结构：
//
//	model/       GORM Model 和请求/响应 DTO（纯数据结构）
//	repository/  GORM 数据访问封装（不依赖 gin.Context）
//	service/     业务逻辑 + 参数验证 + 错误映射（不依赖 gin.Context）
//	handler/     HTTP Handler（可使用 gin.Context，解析参数 → 调用 Service → 映射 HTTP 状态码）
//	routes.go    RegisterRoutes 将 Handler 绑定到 Gin Engine
//
// 依赖方向：handler → service → repository → db.DB
//         每层都通过构造函数接收下层依赖，无全局单例。
package user

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/youyun/go-service-kit/modules/user/handler"
	"github.com/youyun/go-service-kit/modules/user/repository"
	"github.com/youyun/go-service-kit/modules/user/service"
)

// RegisterRoutes 按 Handler → Service → Repository 组装 user 模块并注册路由。
// db 为 nil（DB disabled）时，repo 也为 nil → Service 各方法返回 ErrServiceUnavailable
// → Handler 映射为 503，不 panic。
func RegisterRoutes(router *gin.Engine, db *gorm.DB) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	svc := service.New(repo)
	h := handler.New(svc)

	g := router.Group("/api/v1/users")
	{
		g.POST("", h.Create)
		g.GET("", h.List)
		g.GET("/:id", h.Get)
		g.PUT("/:id", h.Update)
		g.DELETE("/:id", h.Delete)
	}
}
