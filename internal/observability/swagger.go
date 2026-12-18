package observability

import (
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	// docs 是 swag 生成的包（项目根目录执行 `swag init` 后生成）。
	_ "github.com/youyun/go-service-kit/docs"
)

// RegisterSwaggerRoutes 在 Gin Engine 上注册 Swagger UI 和 JSON schema 路由。
//
// 路由：
//   - /docs       → Swagger UI（HTML）
//   - /docs/doc.json → Swagger JSON schema
//
// 前置条件：必须已经在项目根目录执行过 `swag init` 生成 docs/ 包。
// 注释 docs import 会导致编译失败，这是正常的 —— Task 4 完成后再取消注释。
func RegisterSwaggerRoutes(engine *gin.Engine) {
	url := ginSwagger.URL("/docs/doc.json")
	engine.GET("/docs/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, url))
}
