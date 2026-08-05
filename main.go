package main

import (
	"os"

	bw "bw-lite/internal/app"
	"bw-lite/internal/ui"
)

var Version = "dev"

func main() {
	// 互斥检查：同一时刻只允许运行一个 bw-lite 进程
	if !bw.AcquireSingleInstanceLock() {
		println("bw-lite 已经在运行中，不允许启动多个实例")
		os.Exit(1)
	}
	defer bw.ReleaseSingleInstanceLock()

	// 命令行参数处理
	verbose := false
	for _, arg := range os.Args[1:] {
		if arg == "-v" || arg == "--verbose" {
			verbose = true
		}
	}

	// 创建界面无关的业务核心实例
	core := bw.NewCore(Version)
	core.SetVerbose(verbose)

	// 创建 UI 控制器
	controller := ui.NewController(core)

	// 启动应用（阻塞运行）
	controller.Run()
}
