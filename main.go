// Package main 是 bw-lite 的入口，使用 Gio 原生 UI 框架。
//
// bw-lite 是一个轻量级的 Bitwarden SSH Agent，通过 Vaultwarden 服务
// 提供 SSH 私钥的安全存储与签名代理。本文件负责初始化应用实例、
// 单实例锁、命令行参数解析，并启动 Gio 主事件循环。
package main

import (
	"os"

	"gioui.org/app"

	bw "bw-lite/internal/app"
)

// Version 由构建脚本通过 -ldflags 注入；默认 dev。
var Version = "dev"

func main() {
	// 设置 Windows 平台的 AppUserModelID（影响任务栏图标分组）
	bw.SetPlatformAppIdentity()

	// 互斥检查：同一时刻只允许运行一个 bw-lite 进程
	if !bw.AcquireSingleInstanceLock() {
		println("bw-lite 已经在运行中，不允许启动多个实例")
		os.Exit(1)
	}
	defer bw.ReleaseSingleInstanceLock()

	// 命令行参数处理：-v / --verbose 开启调试日志
	verbose := false
	for _, arg := range os.Args[1:] {
		if arg == "-v" || arg == "--verbose" {
			verbose = true
		}
	}

	// 创建应用服务实例并注入版本号、日志级别
	appService := bw.NewApp(Version)
	appService.SetVerbose(verbose)
	menuRefs := bw.BuildAppMenu(appService)
	startTray := bw.BuildSystemTrayInto(appService, menuRefs)
	startTray()

	// 在新 goroutine 中运行 Gio 窗口事件循环
	// app.Main() 会阻塞当前 goroutine（在桌面平台上），
	// 因此 UI 循环必须在另一个 goroutine 中启动。
	go appService.Run()

	// Main 必须从 main 函数最后调用，在桌面平台阻塞，
	// 由平台接管主线程（部分操作系统要求主线程负责窗口事件循环）
	app.Main()
}
