# bw-lite

轻量级 Bitwarden SSH Agent，使用 Wails v3 + Vue3 构建。

仅保留 Bitwarden Desktop 的 **登录** 和 **SSH Key 管理** 功能，作为系统 SSH Agent 运行。

## 功能

- Vaultwarden 登录（邮箱 + 主密码）
- 二步验证验证码输入（TOTP / 邮箱验证码 / YubiKey OTP），并支持保存和复用 2FA 记住令牌
- **登录配置自动填充**（保存服务器地址和邮箱，每次需输入主密码）
- SSH Key 同步（Vault 中 type=5 的条目）
- 标准 SSH Agent 协议（兼容 OpenSSH）
- **GUI 签名确认**（Wails 窗口弹窗确认）
- **记住授权状态**（允许过一次后在锁定前自动允许签名，菜单栏复选框切换）
- 锁定/解锁（锁定时安全清除私钥与敏感数据，解锁需重新输入主密码）
- **系统托盘**（支持右键显示窗口/锁定/解锁/轻量模式/退出，左键点击直接打开主界面，窗口关闭后保持运行）
- **轻量模式**（托盘右键开启，释放 WebView2 资源降低内存占用，点击"打开主界面"恢复）
- **单实例互斥**（同一时刻只允许运行一个 bw-lite 进程）
- SSHSIG 检测（git commit 签名场景）
- 支持 PBKDF2 / Argon2id KDF
- 自动兼容 HKDF-Expand（新版）和 HMAC（旧版）密钥扩展
- 跨平台代码与构建任务（Windows 已按当前环境验证；Linux / macOS 需对应原生环境或可用的交叉编译环境）
- **友好的错误提示**（认证失败时只显示用户友好的消息，不再展示原始 JSON）
- **Material Design 风格界面**（采用 MD3 亮白色设计语言，浮动标签、圆角卡片、涟漪反馈）
- **安全稳定**（关键方法 panic 恢复，避免 GUI 模式下意外闪退）
- **正确的进程名**（Windows 任务管理器和可执行文件属性显示正确的产品名 bw-lite，描述信息仅出现在备注中）

## 技术栈

- **前端**：Vue 3 + Vite + TypeScript（Material Design 3 风格）
- **后端**：Go + Wails v3
- **加密**：Bitwarden 标准（AES-256-CBC + HMAC-SHA-256）

## 开发

```bash
# 安装 Wails CLI
go install github.com/wailsapp/wails/v3/cmd/wails3@latest

# 开发模式（热重载）
task dev

# 构建
task build

# 运行已构建的程序
task run

# Go 测试与检查
task test
task lint
```

前端依赖由 Taskfile 自动通过 npm 安装，也可以通过 `PACKAGE_MANAGER=bun task build` 等方式切换包管理器。

## 使用

```bash
# Windows 构建后运行
.\bin\bw-lite.exe
.\bin\bw-lite.exe -v

# Linux / macOS 构建后运行
./bin/bw-lite
./bin/bw-lite -v
```

### 登录

首次运行时输入服务器地址、邮箱和主密码。登录成功后自动保存服务器和邮箱，下次只需输入密码。

如果服务器要求二步验证，登录页会切换到验证码输入流程。当前支持 TOTP、邮箱验证码和 YubiKey OTP 这类可输入验证码的方式；Duo、U2F、WebAuthn
等需要外部交互的方式会显示为暂不支持。

勾选「记住此设备」后，登录成功时会保存 Vaultwarden 返回的 2FA 记住令牌。下次登录会自动复用该令牌，通常只需输入主密码。

如果已有保存的登录配置（输入主密码状态），界面会显示登出按钮，可以清除保存的配置。

### 主界面

- 查看已加载的 SSH Key 列表
- 查看 Socket 路径（点击复制 export 命令）
- 切换「记住授权」
- 登出/退出

锁定密码库请通过菜单栏「文件 → 锁定密码库（Ctrl+L）」或系统托盘操作。

锁定状态下（需要输入主密码解锁），同样可以点击登出按钮退出登录。

### 系统托盘

窗口关闭后程序继续运行：

- **左键点击**托盘图标：直接打开主界面（如果处于轻量模式则自动恢复）
- **右键点击**托盘图标：显示菜单
    - 打开主界面
    - 锁定/解锁密码库（互斥显示，解锁需输入主密码）
    - 轻量模式（开启后释放 WebView2 资源，界面销毁，直到重新点击"打开主界面"恢复）
    - 退出程序

### 文件菜单

应用菜单栏「文件」菜单提供以下操作：

- 锁定密码库（Ctrl+L）
- 记住授权（复选框，显示当前开启/关闭状态）
- 刷新密钥列表（Ctrl+R）
- 登出
- 退出（Ctrl+Q）

**注意**：未登录时，锁定密码库、记住授权、刷新密钥列表、登出菜单项会自动隐藏。

### 记住授权

开启后，签名确认时允许过一次的密钥会被记住。之后同一会话中使用该密钥签名时自动通过，无需再次确认。锁定密码库后，所有已记住的授权自动清空。

### 轻量模式

通过托盘右键菜单开启轻量模式后：

1. 主界面窗口关闭，WebView2 资源释放
2. SSH Agent 继续在后台运行，已授权的签名自动通过
3. 点击托盘"打开主界面"或左键点击托盘图标即可恢复窗口和 WebView2

### 单实例互斥

同一时刻只允许运行一个 bw-lite 进程。如果已有实例在运行，再次启动时会提示并退出。Windows 使用命名 Mutex 实现，Unix 使用
flock 实现。

## 验证 SSH Agent

```bash
# Linux / macOS：设置环境变量
export SSH_AUTH_SOCK=~/.bw-lite-ssh-agent.sock

# 列出密钥
ssh-add -l

# 测试 SSH 连接
ssh -T git@github.com

# 测试 Git 签名
git commit --allow-empty -m "test ssh signing"
```

Windows 默认监听 OpenSSH 使用的 Named Pipe：`\\.\pipe\openssh-ssh-agent`，通常直接执行 `ssh-add -l` 验证即可。

## 命令行参数

| 参数   | 说明                           |
|------|------------------------------|
| `-v` | 显示详细调试日志（密钥派生、HTTP 请求、加解密过程） |

## 架构

```
bw-lite/
├── main.go                          # 入口：Wails 应用配置 + 单实例互斥
├── internal/
│   ├── app/
│   │   ├── app.go                   # Wails 服务：前端可调用的 Go 方法
│   │   ├── menu_tray.go             # 菜单与托盘构建（动态隐藏/复选框/轻量模式/左键点击）
│   │   ├── mutex_windows.go         # 单实例互斥（Windows 命名 Mutex 实现）
│   │   ├── mutex_unix.go            # 单实例互斥（Unix flock 实现）
│   │   ├── app_identity_windows.go  # Windows AppUserModelID
│   │   ├── app_identity_other.go    # 非 Windows 平台占位实现
│   │   └── icon.png                 # 托盘图标
│   ├── crypto/crypto.go             # Bitwarden 加解密（PBKDF2/Argon2 + AES-256-CBC-HMAC-SHA256）
│   ├── logger/logger.go             # 日志等级控制（Quiet/Normal/Debug + Error 始终输出）
│   ├── vault/client.go              # Vaultwarden API 客户端（Prelogin/Login/2FA/Sync + 友好错误消息）
│   ├── session/session.go           # 登录配置持久化（服务器/邮箱/2FA令牌）
│   └── sshagent/
│       ├── agent.go                 # SSH Agent 实现（agent.ExtendedAgent + 签名确认回调）
│       ├── socket_unix.go           # Unix Socket 监听（Linux/macOS）
│       └── socket_windows.go        # Named Pipe 监听（Windows）
├── frontend/                        # Vue 3 前端（Material Design 3 风格）
│   ├── src/
│   │   ├── App.vue                  # 根组件（路由登录/主界面 + 登出处理 + MD3 主题变量）
│   │   ├── views/
│   │   │   ├── LoginView.vue        # 登录页面（MD3 填充输入框/浮动标签/登出按钮）
│   │   │   └── MainView.vue         # 主界面（MD3 卡片/密钥列表/状态/操作 + 锁定态登出）
│   │   ├── main.ts                  # 入口
│   │   └── style.css                # 全局样式
│   └── bindings/                    # Wails 自动生成的绑定代码（当前服务入口在 bw-lite/internal/app/index.js）
├── bin/                             # 构建产物输出目录
├── build/                           # 构建资源（图标、Windows 版本信息等）
├── Taskfile.yml                     # 构建任务
└── wails.json                       # Wails 配置
```

## 支持的密钥类型

- Ed25519
- RSA（含 rsa-sha2-256 / rsa-sha2-512）

## 加密实现

- EncString Type 0: AES-256-CBC
- EncString Type 2: AES-256-CBC + HMAC-SHA-256
- KDF: PBKDF2-SHA256 / Argon2id
- 密钥扩展: HKDF-Expand（新版）+ HMAC-SHA-256（旧版兼容，自动回退）

## License

MIT
