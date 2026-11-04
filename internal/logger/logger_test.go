package logger

import (
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestLogRemainsInDataDirectoryAfterLevelChange(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	file, err := Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		output = os.Stderr
		SetLevel(LevelNormal)
		log.SetOutput(os.Stderr)
		file.Close()
	})
	Info("启动日志")
	SetLevel(LevelDebug)
	Debug("调试日志")
	SetLevel(LevelNormal)
	Error("错误日志")
	content, err := os.ReadFile(filepath.Join(dir, "bw-lite.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range []string{"启动日志", "调试日志", "错误日志"} {
		if !strings.Contains(string(content), message) {
			t.Fatalf("切换日志等级后遗漏日志: %s", message)
		}
	}
}
