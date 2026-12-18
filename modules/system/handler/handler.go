// Package handler 封装 system 模块的 HTTP Handler。
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/youyun/go-service-kit/modules/system/service"
	"github.com/youyun/go-service-kit/pkg/response"
)

// Handler 封装 system 模块的所有 HTTP Handler。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// Info 处理 GET /api/v1/system/info。
//
//	@Summary		获取系统信息
//	@Description	返回版本、Go 版本、运行时间、goroutine 数量、DB 状态、Redis 状态
//	@Tags			system
//	@Produce		json
//	@Success		200	{object}	response.Response{data=map[string]interface{}}
//	@Router			/api/v1/system/info [get]
func (h *Handler) Info(c *gin.Context) {
	info, err := h.svc.GetInfo(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, err.Error())
		return
	}
	response.OK(c, info)
}
