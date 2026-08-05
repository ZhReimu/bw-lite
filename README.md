# bw-lite

bw-lite 是一个使用 Go 和 Gio 编写的轻量级 Bitwarden/Vaultwarden SSH Agent 桌面应用。它登录兼容 Bitwarden API 的密码库，读取 SSH Key，并通过系统 SSH Agent 协议为 OpenSSH 和 Git 提供签名。

本分支基于 `master` 的 `v1.0.3` 重写，桌面界面、业务逻辑和签名确认流程均由 Go 原生实现，不需要 Web 前端工具链。

## 功能

- 登录 Bitwarden 或自建 Vaultwarden，并保存服务器地址和邮箱供下次预填。
- 支持密码库返回的二步验证方式、邮箱验证码和 2FA 记住令牌。
- 加载 SSH Key，展示名称、收藏状态和 SHA256 指纹。
- 复制公钥、指纹、私钥以及 `SSH_AUTH_SOCK` 环境变量命令。
- Windows 使用 OpenSSH Named Pipe，Linux/macOS 使用 Unix socket。
- 每次 SSH 签名前展示密钥、指纹、签名类型和 SSHSIG namespace，由用户允许或拒绝。
- 可在当前运行期间记住已经允许的密钥；锁定密码库或关闭该选项会清除授权记录。
- 锁定时清除内存中的 token、对称密钥和私钥，解锁时使用主密码重新认证。
- Windows 使用命名 Mutex，Linux/macOS 使用文件锁保证单实例运行。

当前 Gio 实现使用窗口内菜单；系统托盘入口暂时保留为空实现。

## 技术栈

- Go 1.26
- Gio v0.10.1
- `golang.org/x/crypto/ssh/agent`
- Windows Named Pipe：`github.com/Microsoft/go-winio`
- 构建任务：Task v3

## 开发环境

安装 Go、Task，并准备目标操作系统所需的原生图形工具链。桌面程序应在目标操作系统上原生构建。

### Windows

安装 Go、Task 和可用的 GCC 工具链，并确认：

```powershell
go version
gcc --version
task --version
```

生成 NSIS 或 MSIX 安装包还需要 NSIS 或 Windows SDK；签名需要 Windows SDK 的 `signtool`。

### Linux

Debian/Ubuntu 可安装 Gio 常用构建依赖：

```bash
sudo apt install gcc libx11-dev libxcursor-dev libxkbcommon-dev libwayland-dev libx11-xcb-dev libvulkan-dev
```

打包工具按需要安装 `appimagetool`、`nfpm`、`dpkg-sig` 和 `rpmsign`。

### macOS

安装 Xcode Command Line Tools：

```bash
xcode-select --install
```

签名和公证使用 `codesign`、`xcrun notarytool` 与 `stapler`。

## 开发与测试

```bash
# 下载并整理依赖
task deps

# 直接运行开发版本
task dev

# 传递详细日志参数
task dev -- --verbose

# 测试与静态检查
task check
```

## 构建与打包

```bash
# 原生构建当前平台
task build

# 运行当前平台已构建程序
task run

# 打包当前平台
task package
```

Windows 默认生成 NSIS 安装程序，也可以运行 `task package FORMAT=msix`。macOS 生成 `.app`，并提供通用架构、Developer ID 签名和公证任务。Linux 的 `task package` 生成 AppImage、DEB、RPM 和 Arch Linux 包。

版本号默认从当前 Git tag 推导；未位于语义化版本 tag 时，安装包版本使用 `0.0.0`，程序内部版本仍保留 Git 描述。

## 常用任务

```bash
task --list
task fmt
task test
task vet
task icons
task clean
```

`task icons` 以 `build/appicon.svg` 为唯一图标源，重新生成应用和平台图标。

## 项目结构

```text
.
├── main.go                  # Gio 应用入口、参数和单实例生命周期
├── internal/
│   ├── app/                 # Gio 界面、菜单和应用状态
│   ├── crypto/              # 密码库密钥派生与解密
│   ├── session/             # 本地会话持久化
│   ├── sshagent/            # SSH Agent 协议与签名确认
│   └── vault/               # Bitwarden/Vaultwarden API 客户端
├── build/                   # 图标及三平台原生打包配置
├── scripts/                 # 图标生成脚本
└── Taskfile.yml             # 开发、测试、构建与打包入口
```

## 安全说明

- 会话和私钥只保存在当前用户可访问的位置或内存中。
- 锁定和退出会清除内存中的敏感数据及已记住的签名授权。
- 默认拒绝没有界面确认回调的签名请求。

## License

[MIT](LICENSE)
