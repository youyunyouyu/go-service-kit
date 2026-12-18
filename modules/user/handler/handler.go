// Package handler 封装 user 模块的 HTTP Handler。
//
// 设计要点：
//   - Handler 层可以使用 `*gin.Context`（架构原则 #5 限制的是 Service/Repository 层）。
//   - 通过构造函数注入 Service，不持有全局变量。
//   - 错误处理：用 errors.Is 判断 Service 层哨兵错误 → 映射 HTTP 状态码 + 统一 response.Response。
package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/youyun/go-service-kit/modules/user/model"
	"github.com/youyun/go-service-kit/modules/user/service"
	"github.com/youyun/go-service-kit/pkg/response"
)

// Handler 封装 user 模块的所有 HTTP 路由处理函数。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// Create 处理 POST /api/v1/users。
//
//	@Summary		创建用户
//	@Description	创建新用户，邮箱必须唯一
//	@Tags			user
//	@Accept			json
//	@Produce		json
//	@Param			user	body		model.CreateUserRequest	true	"用户信息"
//	@Success		201		{object}	response.Response{data=model.User}
//	@Failure		400		{object}	response.Response
//	@Failure		409		{object}	response.Response
//	@Router			/api/v1/users [post]
func (h *Handler) Create(c *gin.Context) {
	var req model.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	user, err := h.svc.CreateUser(c.Request.Context(), req)
	if err != nil {
		h.mapError(c, err)
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    http.StatusCreated,
		Message: "created",
		Data:    user,
	})
}

// Get 处理 GET /api/v1/users/:id。
//
//	@Summary		获取单个用户
//	@Description	按 ID 获取用户
//	@Tags			user
//	@Produce		json
//	@Param			id	path		int	true	"用户 ID"
//	@Success		200	{object}	response.Response{data=model.User}
//	@Failure		404	{object}	response.Response
//	@Router			/api/v1/users/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	idStr := c.Param("id")
	user, err := h.svc.GetUserByIDStr(c.Request.Context(), idStr)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, user)
}

// List 处理 GET /api/v1/users?page=1&size=10。
// 参数缺失时使用默认 page=1 / size=10。
//
//	@Summary		分页查询用户列表
//	@Description	支持按 page/size 分页
//	@Tags			user
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200		{object}	response.Response{data=model.ListUserResponse}
//	@Router			/api/v1/users [get]
func (h *Handler) List(c *gin.Context) {
	page := 1
	size := 10
	if v := c.Query("page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			page = p
		}
	}
	if v := c.Query("size"); v != "" {
		if s, err := strconv.Atoi(v); err == nil {
			size = s
		}
	}

	resp, err := h.svc.ListUsers(c.Request.Context(), page, size)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, resp)
}

// Update 处理 PUT /api/v1/users/:id。
//
//	@Summary		更新用户
//	@Description	按 ID 更新用户字段，支持部分更新
//	@Tags			user
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int						true	"用户 ID"
//	@Param			user	body		model.UpdateUserRequest	true	"更新字段"
//	@Success		200		{object}	response.Response{data=model.User}
//	@Failure		404		{object}	response.Response
//	@Router			/api/v1/users/{id} [put]
func (h *Handler) Update(c *gin.Context) {
	idStr := c.Param("id")
	var req model.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	user, err := h.svc.UpdateUserByIDStr(c.Request.Context(), idStr, req)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, user)
}

// Delete 处理 DELETE /api/v1/users/:id。
//
//	@Summary		删除用户
//	@Description	按 ID 删除用户
//	@Tags			user
//	@Produce		json
//	@Param			id	path		int	true	"用户 ID"
//	@Success		200	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/api/v1/users/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	idStr := c.Param("id")
	if err := h.svc.DeleteUserByIDStr(c.Request.Context(), idStr); err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, nil)
}

// mapError 将 Service 层的哨兵错误映射为 HTTP 状态码 + 统一响应。
// 未识别的错误一律按 500 处理。
func (h *Handler) mapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrUserNotFound):
		response.Error(c, http.StatusNotFound, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrEmailConflict):
		response.Error(c, http.StatusConflict, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrInvalidEmail),
		errors.Is(err, service.ErrInvalidName),
		errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrServiceUnavailable):
		response.Error(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, err.Error())
	default:
		response.Fail(c, err)
	}
}
