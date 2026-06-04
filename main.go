package main

import (
        "embed"
        "os"

        "github.com/wailsapp/wails/v3/pkg/application"
        "github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

var Version = "dev"

func main() {
        // 互斥检查：同一时刻只允许运行一个 bw-lite 进程
        if !acquireSingleInstanceLock() {
                println("bw-lite 已经在运行中，不允许启动多个实例")
                os.Exit(1)
        }
        defer releaseSingleInstanceLock()

        // 命令行参数处理
        verbose := false
        for _, arg := range os.Args[1:] {
                if arg == "-v" || arg == "--verbose" {
                        verbose = true
                }
        }

        // 创建 App 服务实例
        appService := NewApp(Version)
        appService.SetVerbose(verbose)

        // 创建 Wails v3 应用
        app := application.New(application.Options{
                Name:        "bw-lite",
                Description: "轻量级 Bitwarden SSH Agent",
                Services: []application.Service{
                        application.NewService(appService),
                },
                Assets: application.AssetOptions{
                        Handler: application.AssetFileServerFS(assets),
                },
                Mac: application.MacOptions{
                        ApplicationShouldTerminateAfterLastWindowClosed: false,
                },
        })

        // 创建主窗口
        window := app.Window.NewWithOptions(application.WebviewWindowOptions{
                Title:            "bw-lite",
                Width:            420,
                Height:           600,
                MinWidth:         360,
                MinHeight:        500,
                BackgroundColour: application.NewRGB(255, 255, 255),
                URL:              "/",
                Hidden:           false,
        })

        // 将窗口引用传给 App 服务
        appService.SetApp(app)
        appService.SetWindow(window)

        // 构建菜单并保存引用
        menuRefs := buildAppMenu(app, appService, window)
        appService.SetMenu(menuRefs)

        // 构建系统托盘（将托盘菜单项合并到同一个 menuRefs）
        buildSystemTrayInto(app, appService, window, menuRefs)

        // 窗口关闭时隐藏而非退出（除非 forceClose 标志为 true）
        window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
                if appService.forceClose {
                        return // 允许真正关闭
                }
                e.Cancel()
                window.Hide()
        })

        // 运行应用
        err := app.Run()
        if err != nil {
                println("Error:", err.Error())
        }
}
