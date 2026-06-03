package main

import (
        "embed"
        "os"

        "github.com/wailsapp/wails/v2"
        "github.com/wailsapp/wails/v2/pkg/options"
        "github.com/wailsapp/wails/v2/pkg/options/assetserver"
        "github.com/wailsapp/wails/v2/pkg/options/mac"
        "github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

var Version = "dev"

func main() {
        // 命令行参数处理
        verbose := false
        for _, arg := range os.Args[1:] {
                if arg == "-v" || arg == "--verbose" {
                        verbose = true
                }
        }

        app := NewApp(Version)
        app.SetVerbose(verbose)

        err := wails.Run(&options.App{
                Title:     "bw-lite",
                Width:     420,
                Height:    600,
                MinWidth:  360,
                MinHeight: 500,
                AssetServer: &assetserver.Options{
                        Assets: assets,
                },
                BackgroundColour:         &options.RGBA{R: 239, G: 241, B: 245, A: 255},
                OnStartup:                app.startup,
                Menu:                     app.GetAppMenu(),
                HideWindowOnClose:        true,
                WindowStartState:         options.Normal,
                EnableDefaultContextMenu: false,
                Windows: &windows.Options{
                        WebviewIsTransparent: false,
                        WindowIsTranslucent:  false,
                        DisableWindowIcon:    false,
                },
                Mac: &mac.Options{
                        TitleBar: &mac.TitleBar{
                                HideTitle:            false,
                                HideTitleBar:         false,
                                FullSizeContent:      false,
                                UseToolbar:           false,
                                HideToolbarSeparator: false,
                        },
                        WebviewIsTransparent: false,
                        WindowIsTranslucent:  false,
                },
                Bind: []any{
                        app,
                },
        })

        if err != nil {
                println("Error:", err.Error())
        }
}
