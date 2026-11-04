package main

import (
	"log"
	"os"
	"slices"

	bw "bw-lite/internal/app"
	"bw-lite/internal/localdata"
	"bw-lite/internal/logger"
)

var Version = "dev"

func main() {
	file, err := logger.Init(localdata.DefaultDir())
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	bw.SetPlatformAppIdentity()
	logger.Info("bw-lite %s 启动", Version)
	if err := bw.RunViva(Version, slices.Contains(os.Args[1:], "-v") || slices.Contains(os.Args[1:], "--verbose")); err != nil {
		log.Fatal(err)
	}
}
