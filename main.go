//go:build !viva

package main

import (
	bw "bw-lite/internal/app"
	"bw-lite/internal/localdata"
	"embed"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

var Version = "dev"

func main() {
	bw.SetPlatformAppIdentity()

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
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.bw-lite.desktop",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				appService.ActivateWindow()
			},
		},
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
			WebviewUserDataPath:           localdata.DefaultDir(),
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
		Height:              700,
		MinWidth:            420,
		MinHeight:           700,
		MaxWidth:            420,
		MaxHeight:           700,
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
