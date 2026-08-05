# bw-lite

bw-lite 是一个使用 Go 和 Fyne v2 编写的轻量级 Bitwarden/Vaultwarden SSH Agent 桌面应用。它登录兼容 Bitwarden API 的密码库，读取 SSH Key，并通过系统 SSH Agent 协议为 OpenSSH 和 Git 提供签名。

本分支基于 `master` 的 `v1.0.3` 重写，使用纯 Go 的 Fyne 桌面界面替代原有 Web UI。

## 功能

- 登录 Bitwarden 或自建 Vaultwarden，支持保存服务器地址和邮箱供下次预填。
- 支持密码库返回的多种二步验证方式、邮箱验证码和 2FA 记住令牌。
- 加载 Bitwarden SSH Key，展示名称、收藏状态和 SHA256 指纹。
- 复制公钥、指纹、私钥以及 `SSH_AUTH_SOCK` 环境变量命令。
- Windows 使用 OpenSSH Named Pipe，Linux/macOS 使用 Unix socket。
- 每次 SSH 签名前显示密钥、指纹、签名类型和 SSHSIG namespace，由用户允许或拒绝。
- 可选择记住本次运行期间已允许的密钥；关闭该选项或锁定密码库会清除授权记录。
- 锁定时清除内存中的 token、对称密钥和私钥，解锁时使用主密码重新认证。
- 提供窗口菜单和系统托盘；关闭主窗口只会隐藏，选择“退出”才会停止 Agent。
- Windows 使用命名 Mutex，Linux/macOS 使用 `flock` 保证单实例运行。

## 技术栈

- Go 1.26
- Fyne v2.6.3
- `golang.org/x/crypto/ssh/agent`
- Windows Named Pipe：`github.com/Microsoft/go-winio`
- 构建任务：Task v3
- Linux/macOS 打包：Fyne CLI v1.7.2
- Windows 资源：goversioninfo v1.4.0

项目界面与业务逻辑均为 Go 代码，无需额外的 Web 前端工具链。

## 开发环境

Fyne 桌面驱动依赖 CGO 和平台图形库，因此应在目标操作系统上原生构建。

### Windows

安装 Go、Task 和可用的 GCC 工具链（例如 MSYS2 MinGW-w64），并确认：

```powershell
go version
gcc --version
task --version
```

### Linux

Debian/Ubuntu 可安装 Fyne 常用依赖：

```bash
sudo apt install gcc libgl1-mesa-dev xorg-dev
```

其他发行版请安装等价的 OpenGL、X11/Wayland 和 C 编译工具包。

### macOS

安装 Xcode Command Line Tools：

```bash
xcode-select --install
```

## 开发与测试

```bash
# 下载并整理依赖
task deps

# 直接运行开发版本
task dev

# 输出详细日志
task dev -- --verbose

# 测试与静态检查
task check
```

首次编译 Fyne/OpenGL CGO 依赖可能需要数分钟，之后会复用 Go 构建缓存。

## 构建与打包

```bash
# 原生构建当前平台
task build

# 打包当前平台；Windows 会嵌入图标和版本资源
task package

# 运行已构建程序
task run

# 清理产物
task clean
```

默认产物位于 `bin/`：

- Windows：`bin/bw-lite.exe`
- Linux：`bin/bw-lite`，打包后另有 `bin/bw-lite.tar.xz`
- macOS：`bin/bw-lite`，打包后另有 `bin/bw-lite.app`

版本号默认来自 `git describe`，通过链接参数写入程序；发布包的语义版本取最近的 Git tag，没有可用 tag 时回退到 `0.0.0`。

Windows 可执行文件包含多尺寸应用图标、DPI 清单，以及文件说明、文件版本、产品名称、产品版本、原始文件名和版权等属性。数字签名需要发布者提供有效的代码签名证书，不会生成不受信任的自签名证书。

Fyne 依赖平台 CGO 图形工具链，仓库不提供不可靠的跨平台 `build:all`。发布时应分别在 Windows、Linux 和 macOS 构建并验证。

## 使用方法

1. 启动程序，填写 Bitwarden/Vaultwarden 服务器、邮箱和主密码。
2. 如果服务器要求二步验证，选择验证方式并输入验证码；邮箱验证可以直接发送验证码。
3. 登录成功后程序会加载 SSH Key 并启动本地 SSH Agent。
4. Linux/macOS 将界面中提供的 `SSH_AUTH_SOCK` 命令加入当前终端环境；Windows OpenSSH 通常会直接使用默认 Named Pipe。
5. SSH 或 Git 请求签名时，在弹出的确认窗口中核对信息并选择允许或拒绝。

默认 Agent 地址：

- Windows：`\\.\pipe\openssh-ssh-agent`
- Linux/macOS：`~/.bw-lite-ssh-agent.sock`

Linux/macOS 示例：

```bash
export SSH_AUTH_SOCK="$HOME/.bw-lite-ssh-agent.sock"
ssh-add -l
```

Git SSH 签名示例：

```bash
git config --global gpg.format ssh
git config --global user.signingkey "$(ssh-add -L | head -n 1)"
git config --global commit.gpgsign true
```

## 会话与安全

会话配置保存在 `~/.bw-lite-session.json`，权限为 `0600`。文件只保存服务器地址、邮箱和服务器签发的 2FA 记住令牌，不保存主密码、access token、对称密钥或 SSH 私钥。

“复制私钥”会将敏感内容放入系统剪贴板，使用后请及时覆盖或清理剪贴板。

## 已知限制

- 只读取 Bitwarden SSH Key 类型条目，不把普通登录条目转换成密钥。
- 不支持带独立口令的 SSH 私钥。
- Windows 默认面向 Windows OpenSSH；PuTTY/Pageant 等客户端需要额外桥接。
- Linux/macOS 需要为使用 Agent 的 shell 正确设置 `SSH_AUTH_SOCK`。
- 托盘的具体交互和菜单展示受桌面环境支持程度影响。

## 项目结构

```text
.
├── main.go                    # 单实例检查、Core 与 Fyne 启动入口
├── internal/
│   ├── app/                   # 界面无关的业务核心、生命周期与内嵌图标
│   ├── ui/                    # Fyne 登录、2FA、主界面、菜单、托盘与签名对话框
│   │   ├── assets/fonts/      # 内嵌的 Noto Serif SC 与 Sarasa Mono SC 字形
│   │   ├── theme.go           # Material Design 3 亮白主题与字号体系
│   │   ├── fonts.go           # 嵌入字体资源的加载入口
│   │   ├── components.go      # 通用卡片、徽章、信息行等 UI 基础组件
│   │   ├── login.go           # 登录与二步验证界面
│   │   ├── dashboard.go       # 主界面：状态、设置与密钥列表
│   │   ├── sign_dialog.go     # SSH 签名确认对话框
│   │   └── menu_tray.go       # 窗口主菜单与系统托盘
│   ├── vault/                 # Bitwarden/Vaultwarden API 客户端
│   ├── crypto/                # Bitwarden 密钥派生与解密
│   ├── sshagent/              # SSH Agent 协议、密钥与 socket 实现
│   ├── session/               # 本地账户配置
│   └── logger/                # 日志
├── build/
│   ├── appicon.png            # Fyne 打包图标
│   ├── windows/                # Taskfile、ICO、清单和版本信息
│   ├── linux/Taskfile.yml
│   └── darwin/Taskfile.yml
└── Taskfile.yml               # 开发、测试、构建和打包入口
```

## 界面与字体

界面采用 Apple iOS 亮色主题的配色与字号体系，遵循 *Apple Design* skill 中「克制、分组、字号字重建立层次」的设计原则：

- **配色**：主色 `systemBlue #007AFF`，分组背景 `systemGroupedBackground #F2F2F7`，卡片背景白色，分隔线 `separator #C9C9CE`。所有颜色取自 Apple Human Interface Guidelines 的 iOS 亮色模式。
- **层次**：通过背景色对比建立层次，而非边框。白底卡片浮在浅灰背景上，卡片之间留 16pt 间距；列表行用分隔线只在内部出现，最后一行不画分隔线。
- **字号**：Title 22pt Bold、Headline 17pt、Body 15pt、Subhead 13pt、Caption 11pt，对齐 iOS Text Styles；间距遵循 8pt 网格。
- **窗口**：尺寸 380×640，接近 iPhone 竖屏比例，作为常驻托盘应用的辅助主窗口，不提供全屏或最大化入口。

为保证中文与其他 CJK 字符在所有平台一致渲染，UI 包内嵌了以下字体资源（位于 `internal/ui/assets/fonts/`）：

- `NotoSansSC-Regular.ttf`：Noto Sans SC 静态版本（无衬线，对齐 Apple SF Pro 视觉密度），作为正文与标题字形来源。选用静态字体（非 variable font）以兼容 Fyne 当前依赖的 go-text/typesetting 解析器。
- `SarasaMonoSC-Regular.ttf`：等距更纱黑体，用于指纹、Socket 路径等需要对齐的等宽文本。

字体源文件较大（Noto Sans SC 完整版约 8MB），通过 `scripts/subset_fonts.py` 做子集化，仅保留 ASCII、CJK 标点与 GB2312 一级二级常用汉字，最终打包体积约 3MB。

## License

MIT
