# bw-lite

轻量级 Bitwarden SSH Agent，使用 Wails2 + Vue3 构建。

仅保留 Bitwarden Desktop 的 **登录** 和 **SSH Key 管理** 功能，作为系统 SSH Agent 运行。

## 功能

- Vaultwarden 登录（邮箱 + 主密码）
- 二步验证支持（TOTP 验证器 / 邮箱验证码）
- **记住二步验证**（首次验证后，下次登录只需主密码）
- **登录配置自动填充**（保存服务器地址和邮箱，每次需输入主密码）
- SSH Key 同步（Vault 中 type=5 的条目）
- 标准 SSH Agent 协议（兼容 OpenSSH）
- **GUI 签名确认**（Wails 窗口弹窗确认）
- **记住授权状态**（允许过一次后在锁定前自动允许签名）
- 锁定/解锁（锁定时安全清除私钥与敏感数据，解锁需重新输入主密码）
- **系统托盘**（支持右键显示窗口/锁定/解锁/退出，窗口关闭后保持运行）
- SSHSIG 检测（git commit 签名场景）
- 支持 PBKDF2 / Argon2id KDF
- 自动兼容 HKDF-Expand（新版）和 HMAC（旧版）密钥扩展
- 跨平台支持（Linux / macOS / Windows）

## 技术栈

- **前端**：Vue 3 + Vite + TypeScript
- **后端**：Go + Wails v2
- **加密**：Bitwarden 标准（AES-256-CBC + HMAC-SHA-256）

## 开发

```bash
# 安装 Wails CLI
go install github.com/wailsapp/wails/v2/cmd/wails@v2.12.0

# 开发模式（热重载）
wails dev

# 构建
wails build

# 或使用 Taskfile
task dev
task build
```

## 使用

```bash
# 构建后运行
./build/bw-lite

# 开启调试日志
./build/bw-lite -v
```

### 登录

首次运行时输入服务器地址、邮箱和主密码。登录成功后自动保存服务器和邮箱，下次只需输入密码。

### 主界面

- 查看已加载的 SSH Key 列表
- 查看 Socket 路径（点击复制 export 命令）
- 锁定/解锁密码库
- 切换「记住授权」
- 登出/退出

### 系统托盘

窗口关闭后程序继续运行，右键托盘图标可：
- 显示窗口
- 锁定/解锁密码库（互斥显示，解锁需输入主密码）
- 退出程序

### 文件菜单

应用菜单栏「文件」菜单提供以下操作：
- 锁定密码库（Ctrl+L）
- 记住授权（切换是否允许签名后自动通过）
- 刷新密钥列表（Ctrl+R）
- 登出
- 退出（Ctrl+Q）

### 记住授权

开启后，签名确认时允许过一次的密钥会被记住。之后同一会话中使用该密钥签名时自动通过，无需再次确认。锁定密码库后，所有已记住的授权自动清空。

## 验证 SSH Agent

```bash
# 设置环境变量
export SSH_AUTH_SOCK=~/.bw-lite-ssh-agent.sock

# 列出密钥
ssh-add -l

# 测试 SSH 连接
ssh -T git@github.com

# 测试 Git 签名
git commit --allow-empty -m "test ssh signing"
```

## 命令行参数

| 参数 | 说明 |
|------|------|
| `-v` | 显示详细调试日志（密钥派生、HTTP 请求、加解密过程） |

## 架构

```
bw-lite/
├── main.go                          # 入口：Wails 应用配置
├── app.go                           # Wails 绑定：前端可调用的 Go 方法
├── internal/
│   ├── crypto/crypto.go             # Bitwarden 加解密（PBKDF2/Argon2 + AES-256-CBC-HMAC-SHA256）
│   ├── logger/logger.go             # 日志等级控制（Normal/Debug）
│   ├── vault/client.go              # Vaultwarden API 客户端（Prelogin/Login/2FA/Sync）
│   ├── session/session.go           # 登录配置持久化（服务器/邮箱/2FA令牌）
│   ├── systray/
│   │   ├── tray.go                 # 系统托盘管理器（TrayManager：显示/锁定/解锁/退出）
│   │   ├── icon_unix.go            # 图标嵌入（Linux/macOS，512×512 PNG）
│   │   └── icon_windows.go         # 图标嵌入（Windows，多尺寸 ICO）
│   └── sshagent/
│       ├── agent.go                 # SSH Agent 实现（agent.ExtendedAgent + 签名确认回调）
│       ├── socket_unix.go           # Unix Socket 监听（Linux/macOS）
│       └── socket_windows.go        # Named Pipe 监听（Windows）
├── frontend/                        # Vue 3 前端
│   ├── src/
│   │   ├── App.vue                  # 根组件（路由登录/主界面）
│   │   ├── views/
│   │   │   ├── LoginView.vue        # 登录页面
│   │   │   └── MainView.vue         # 主界面（密钥列表/状态/操作）
│   │   ├── main.ts                  # 入口
│   │   └── style.css                # 全局样式
│   └── wailsjs/                     # Wails 自动生成的绑定代码
├── build/                           # 构建资源（图标等）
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
