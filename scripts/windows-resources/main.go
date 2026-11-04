// windows-resources 为已构建的 Windows 程序嵌入原有图标和版本信息。
package main

import (
	"bytes"
	"debug/pe"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"os"
	"regexp"
	"strings"

	"github.com/vivaui/viva/tools/winres"
)

func main() {
	binary := flag.String("binary", "build/bin/bw-lite.exe", "Windows 构建产物")
	output := flag.String("output", "build/bin/bw-lite.exe", "嵌入资源后的程序路径")
	version := flag.String("version", "dev", "Git 版本")
	flag.Parse()
	if err := patch(*binary, *output, *version); err != nil {
		log.Fatal(err)
	}
}

func patch(path, output, version string) error {
	metadata, err := os.ReadFile("build/windows/info.json")
	if err != nil {
		return err
	}
	var config struct {
		Info map[string]map[string]string `json:"info"`
	}
	if err := json.Unmarshal(metadata, &config); err != nil {
		return err
	}
	info := config.Info["0409"]
	if info["ProductName"] == "" || info["CompanyName"] == "" {
		return errors.New("Windows 产品元数据不完整")
	}
	if regexp.MustCompile(`\d+\.\d+\.\d+`).FindString(version) == "" {
		version = info["ProductVersion"]
	}
	program, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	icon, err := os.ReadFile("build/windows/icon.ico")
	if err != nil {
		return err
	}
	program, err = winres.Patch(program, icon, winres.Info{
		Name: info["ProductName"], Description: info["FileDescription"], Publisher: info["CompanyName"],
		Copyright: info["LegalCopyright"], File: info["OriginalFilename"], Version: strings.TrimPrefix(version, "v"),
	})
	if err != nil {
		return err
	}
	if err := verify(program); err != nil {
		return err
	}
	stat, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.WriteFile(output, program, stat.Mode().Perm())
}

func verify(program []byte) error {
	file, err := pe.NewFile(bytes.NewReader(program))
	if err != nil {
		return err
	}
	defer file.Close()
	header, ok := file.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		return errors.New("Windows 构建必须使用 GUI 子系统，避免启动命令行窗口")
	}
	if header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_RESOURCE].Size == 0 {
		return errors.New("Windows 构建缺少图标和版本资源")
	}
	if file.Section(".rsrc") == nil {
		return errors.New("Windows 构建缺少 .rsrc 节")
	}
	return nil
}
