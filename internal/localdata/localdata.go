package localdata

import (
	"fmt"
	"os"
	"path/filepath"
)

// DefaultDir 返回 bw-lite 可执行文件同级的 data 目录。
func DefaultDir() string {
	executable, err := os.Executable()
	if err != nil {
		executable, err = filepath.Abs(os.Args[0])
		if err != nil {
			return "data"
		}
	}
	return filepath.Join(filepath.Dir(executable), "data")
}

// EnsureDir 创建本地数据目录。
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("创建数据目录失败: %w", err)
	}
	return nil
}

// AtomicWriteFile 在同一目录写入临时文件并原子替换目标文件。
func AtomicWriteFile(path string, data []byte, perm os.FileMode) error {
	if err := EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".bw-lite-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return fmt.Errorf("设置临时文件权限失败: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("同步临时文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := replaceFile(tmpPath, path); err != nil {
		return fmt.Errorf("替换数据文件失败: %w", err)
	}
	return nil
}
