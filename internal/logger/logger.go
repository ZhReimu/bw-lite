package logger

import (
	"io"
	"log"
	"os"
)

// Level 日志等级
type Level int

const (
	LevelQuiet  Level = iota // 静默：只输出 fmt 的用户提示
	LevelNormal              // 正常：重要日志（错误、警告、启动信息）
	LevelDebug               // 调试：详细日志（密钥、HTTP 请求、加解密过程）
)

var currentLevel = LevelNormal

// SetLevel 设置日志等级
func SetLevel(l Level) {
	currentLevel = l
	switch l {
	case LevelQuiet:
		log.SetOutput(io.Discard)
	case LevelNormal:
		log.SetOutput(os.Stderr)
	case LevelDebug:
		log.SetOutput(os.Stderr)
	}
}

// IsDebug 是否为调试模式
func IsDebug() bool {
	return currentLevel >= LevelDebug
}

// Debug 调试日志（仅 -v 时输出）
func Debug(format string, args ...any) {
	if currentLevel >= LevelDebug {
		log.Printf(format, args...)
	}
}

// Info 普通日志（默认输出）
func Info(format string, args ...any) {
	if currentLevel >= LevelNormal {
		log.Printf(format, args...)
	}
}

// Warn 警告日志
func Warn(format string, args ...any) {
	if currentLevel >= LevelNormal {
		log.Printf("警告: "+format, args...)
	}
}

// Error 错误日志（始终输出，不受日志等级限制）
func Error(format string, args ...any) {
	if currentLevel >= LevelQuiet {
		log.Printf("错误: "+format, args...)
	}
}
