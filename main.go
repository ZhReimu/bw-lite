package main

import (
	bw "bw-lite/internal/app"
	"embed"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

var Version = "dev"

func main() {
	bw.SetPlatformAppIdentity()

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

	// 创建 App 服务实例
	appService := bw.NewApp(Version)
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
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{
			DisableQuitOnLastWindowClosed: true,
		},
	})

	// 创建主窗口
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                "main",
		Title:               "bw-lite",
		Width:               420,
		Height:              660,
		MinWidth:            420,
		MinHeight:           660,
		MaxWidth:            420,
		MaxHeight:           660,
		DisableResize:       true,
		MaximiseButtonState: application.ButtonDisabled,
		BackgroundColour:    application.NewRGB(255, 255, 255),
		URL:                 "/",
		Hidden:              false,
	})

	// 将窗口引用传给 App 服务
	appService.SetApp(app)
	appService.SetWindow(window)

	// 构建菜单并保存引用
	menuRefs := bw.BuildAppMenu(app, appService, window)
	appService.SetMenu(menuRefs)

	// 构建系统托盘（将托盘菜单项合并到同一个 menuRefs）
	bw.BuildSystemTrayInto(app, appService, window, menuRefs)

	bw.RegisterMainWindowClosingHook(window, appService)

	// 运行应用
	err := app.Run()
	if err != nil {
		println("Error:", err.Error())
	}
}
