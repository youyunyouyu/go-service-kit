// Package response 提供 HTTP 统一响应结构与便捷辅助函数。
//
// 所有 Handler 的最终 HTTP 响应都通过 OK / Error / Fail 这三个函数输出，
// 避免各 Handler 手写 gin.Context.JSON 导致响应格式不一致。
package response

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Response 是所有 HTTP 响应的统一 JSON 结构。
//
//	{
//	  "code":    0,          // 业务状态码，默认与 HTTP 状态码一致
//	  "message": "ok",       // 人类可读描述
//	  "data":    {...}       // 业务载荷，可为 null
//	}
type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// OK 返回 200 + 成功响应，data 可以为 nil。
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Response{
		Code:    http.StatusOK,
		Message: "ok",
		Data:    data,
	})
}

// Error 以指定 HTTP status code 和业务 code 返回失败响应。
func Error(c *gin.Context, httpStatus, code int, msg string) {
	c.JSON(httpStatus, Response{
		Code:    code,
		Message: msg,
	})
}

// Fail 用错误对象返回 500 + 业务 code 500 的失败响应。
// 供 Recovery 中间件、未知错误处理等场景调用。
// 对于 context.Canceled，输出更友好的 "context canceled" 文案。
func Fail(c *gin.Context, err error) {
	msg := err.Error()
	if errors.Is(err, context.Canceled) {
		msg = "context canceled"
	}
	c.JSON(http.StatusInternalServerError, Response{
		Code:    http.StatusInternalServerError,
		Message: msg,
	})
}
