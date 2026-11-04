package logger

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync/atomic"

	"bw-lite/internal/localdata"
)

// Level 日志等级
type Level int

const (
	LevelQuiet  Level = iota // 静默：只输出 fmt 的用户提示
	LevelNormal              // 正常：重要日志（错误、警告、启动信息）
	LevelDebug               // 调试：详细日志（密钥、HTTP 请求、加解密过程）
)

var currentLevel atomic.Int32
var output io.Writer = os.Stderr

func init() { currentLevel.Store(int32(LevelNormal)) }

// Init 将应用日志和 Go 运行时崩溃信息写入数据目录。
func Init(dir string) (*os.File, error) {
	if err := localdata.EnsureDir(dir); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(dir, "bw-lite.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if err := debug.SetCrashOutput(file, debug.CrashOptions{}); err != nil {
		file.Close()
		return nil, err
	}
	output = file
	log.SetOutput(output)
	return file, nil
}

// SetLevel 设置日志等级
func SetLevel(l Level) {
	currentLevel.Store(int32(l))
	switch l {
	case LevelQuiet:
		log.SetOutput(io.Discard)
	case LevelNormal:
		log.SetOutput(output)
	case LevelDebug:
		log.SetOutput(output)
	}
}

// IsDebug 是否为调试模式
func IsDebug() bool {
	return Level(currentLevel.Load()) >= LevelDebug
}

// Debug 调试日志（仅 -v 时输出）
func Debug(format string, args ...any) {
	if IsDebug() {
		log.Printf(format, args...)
	}
}

// Info 普通日志（默认输出）
func Info(format string, args ...any) {
	if Level(currentLevel.Load()) >= LevelNormal {
		log.Printf(format, args...)
	}
}

// Warn 警告日志
func Warn(format string, args ...any) {
	if Level(currentLevel.Load()) >= LevelNormal {
		log.Printf("警告: "+format, args...)
	}
}

// Error 错误日志（始终输出，不受日志等级限制）
func Error(format string, args ...any) {
	log.Printf("错误: "+format, args...)
}
