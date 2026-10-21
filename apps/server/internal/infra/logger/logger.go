// Package logger 初始化 slog。
package logger

import (
	"log/slog"
	"os"
	"strings"
)

// level 全局可变日志级别，系统设置修改 LOG_LEVEL 后即时生效。
var level slog.LevelVar

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// SetLevel 运行时调整日志级别。
func SetLevel(s string) { level.Set(parseLevel(s)) }

// Init 按级别创建并设为默认 logger。
func Init(lv string) *slog.Logger {
	SetLevel(lv)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: &level}))
	slog.SetDefault(logger)
	return logger
}
