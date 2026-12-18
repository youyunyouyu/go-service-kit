// Package logger 封装 Zap Logger 的构造与全局访问。
//
// 设计要点：
//  1. New 返回一个已配置好的 *zap.Logger，调用方通过构造函数将其注入 HTTP Server、
//     后台任务等组件。本包不提供全局 GetLogger() 变量。
//  2. 禁止通过 log.Fatal 中断服务：初始化失败时返回 error 由上层处理。
//  3. Sync 错误通常发生在进程退出阶段，调用方可选择忽略或记录。
package logger

import (
	"fmt"
	"os"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/youyun/go-service-kit/internal/config"
)

// New 根据 LogOptions 构造一个 *zap.Logger。
// mode="dev" 使用 Console 编码 + 彩色，mode="prod" 使用 JSON 编码。
// 日志输出到 stderr。
func New(cfg config.LogOptions) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(cfg.Level)
	if err != nil {
		return nil, fmt.Errorf("parse log level %q: %w", cfg.Level, err)
	}

	var (
		encoder zapcore.Encoder
		cores   = make([]zapcore.Core, 0, 1)
	)

	switch strings.ToLower(cfg.Mode) {
	case "prod":
		encoder = zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	case "dev":
		encCfg := zap.NewDevelopmentEncoderConfig()
		encCfg.EncodeLevel = zapcore.CapitalColorLevelEncoder
		encCfg.EncodeTime = zapcore.TimeEncoderOfLayout("2006-01-02 15:04:05.000")
		encoder = zapcore.NewConsoleEncoder(encCfg)
	default:
		return nil, fmt.Errorf("unknown log mode %q, expect 'dev' or 'prod'", cfg.Mode)
	}

	cores = append(cores, zapcore.NewCore(encoder, zapcore.AddSync(os.Stderr), level))
	core := zapcore.NewTee(cores...)

	return zap.New(core, zap.AddCaller()), nil
}

// Sync 调用 logger.Sync 并忽略已知的跨平台错误。
// Windows 控制台与 Linux stdout 都会在 Sync 时返回 "invalid argument"，
// 这是 zap 文档中明确提及的情况，不需要作为失败处理。
func Sync(logger *zap.Logger) {
	if logger == nil {
		return
	}
	_ = logger.Sync()
}
