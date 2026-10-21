package logger

import (
	"log/slog"
	"testing"
)

func TestSetLevelHot(t *testing.T) {
	Init("info")
	if slog.Default().Enabled(nil, slog.LevelDebug) {
		t.Fatal("info 级别不应输出 debug")
	}
	SetLevel("debug")
	if !slog.Default().Enabled(nil, slog.LevelDebug) {
		t.Fatal("切换为 debug 后应立即输出 debug")
	}
}
